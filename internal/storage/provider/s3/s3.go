// Package s3 stores bytes in any S3-compatible bucket: AWS, MinIO, R2, OSS.
// It speaks the S3 protocol through the AWS SDK; no vendor SDK, no vendor
// semantics. Keys are flat random hex: S3 auto-scales hot prefixes, so a
// fanout buys nothing here.
package s3

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/lin-snow/ech0/internal/storage"
)

const caps = storage.CapRead | storage.CapWrite | storage.CapDelete | storage.CapStat

// Config is one mount. Credentials left empty fall back to the default chain
// (environment, shared config, instance role).
type Config struct {
	ID            string
	Label         string
	Bucket        string
	Region        string // default "us-east-1"
	Endpoint      string // empty = AWS; set for S3-compatible services
	PathStyle     *bool  // nil = path style when Endpoint is set; override for virtual-host endpoints
	AccessKey     string
	SecretKey     string
	SessionToken  string
	MaxObjectSize int64 // 0 = provider limit
	Enabled       bool  // mount state; false keeps the provider readable
	HTTPClient    aws.HTTPClient
}

// FS is one bucket.
type FS struct {
	id     string
	label  string
	bucket string
	max    int64
	api    *awss3.Client
}

var (
	_ storage.FS      = (*FS)(nil)
	_ storage.Reader  = (*FS)(nil)
	_ storage.Writer  = (*FS)(nil)
	_ storage.Deleter = (*FS)(nil)
	_ storage.Statter = (*FS)(nil)
)

func New(ctx context.Context, cfg Config) (*FS, error) {
	switch {
	case cfg.ID == "":
		return nil, errors.New("s3: id is required")
	case cfg.Bucket == "":
		return nil, errors.New("s3: bucket is required")
	case cfg.Endpoint != "" && cfg.Region == "":
		return nil, errors.New("s3: region is required with a custom endpoint")
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}

	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(region),
		// PutObject carries its own checksum semantics; the default
		// "when supported" mode wraps every body in aws-chunked, which breaks
		// straight streaming and puzzles non-AWS endpoints.
		awsconfig.WithRequestChecksumCalculation(aws.RequestChecksumCalculationWhenRequired),
	}
	if cfg.AccessKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, cfg.SessionToken),
		))
	}
	if cfg.HTTPClient != nil {
		opts = append(opts, awsconfig.WithHTTPClient(cfg.HTTPClient))
	}
	ac, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("s3: %w", err)
	}

	endpoint := ""
	if cfg.Endpoint != "" {
		u, err := url.Parse(cfg.Endpoint)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("s3: invalid endpoint %q", cfg.Endpoint)
		}
		endpoint = strings.TrimSuffix(cfg.Endpoint, "/")
	}

	pathStyle := cfg.Endpoint != ""
	if cfg.PathStyle != nil {
		pathStyle = *cfg.PathStyle
	}

	api := awss3.NewFromConfig(ac, func(o *awss3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
		o.UsePathStyle = pathStyle
	})

	return &FS{
		id:     cfg.ID,
		label:  cfg.Label,
		bucket: cfg.Bucket,
		max:    cfg.MaxObjectSize,
		api:    api,
	}, nil
}

func (f *FS) Describe() storage.Descriptor {
	return storage.Descriptor{
		ID:            f.id,
		Kind:          storage.KindS3,
		Label:         f.label,
		Caps:          caps,
		MaxObjectSize: f.max,
	}
}

// Ready reports whether the client and bucket are configured. Credentials and
// reachability are deliberately not probed here.
func (f *FS) Ready() bool { return f.api != nil && f.bucket != "" }

// Close is a no-op: the SDK client holds only an HTTP transport.
func (f *FS) Close() error { return nil }

func (f *FS) Put(ctx context.Context, p storage.Put) (storage.ObjectInfo, error) {
	body, size, cleanup, err := f.uploadBody(p)
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	defer cleanup()

	segment, err := newSegment()
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	in := &awss3.PutObjectInput{
		Bucket:        aws.String(f.bucket),
		Key:           aws.String(segment),
		Body:          body,
		ContentLength: aws.Int64(size),
	}
	if p.ContentType != "" {
		in.ContentType = aws.String(p.ContentType)
	}
	if _, err := f.api.PutObject(ctx, in); err != nil {
		return storage.ObjectInfo{}, fmt.Errorf("s3: put: %w", err)
	}
	return storage.ObjectInfo{
		Key:     storage.Key(segment),
		Size:    size,
		ModTime: time.Now(),
	}, nil
}

func (f *FS) Get(ctx context.Context, segment string, rng *storage.Range) (*storage.Object, error) {
	in := &awss3.GetObjectInput{
		Bucket: aws.String(f.bucket),
		Key:    aws.String(segment),
	}
	if rng != nil {
		switch {
		case rng.Offset < 0 || rng.Length < 0:
			return nil, fmt.Errorf("%w: offset %d length %d", storage.ErrInvalidRange, rng.Offset, rng.Length)
		case rng.Length > 0:
			in.Range = aws.String(fmt.Sprintf("bytes=%d-%d", rng.Offset, rng.Offset+rng.Length-1))
		default:
			in.Range = aws.String(fmt.Sprintf("bytes=%d-", rng.Offset))
		}
	}
	out, err := f.api.GetObject(ctx, in)
	if err != nil {
		return nil, fmt.Errorf("s3: get: %w", mapError(err))
	}

	obj := &storage.Object{
		ObjectInfo: storage.ObjectInfo{
			Key:     storage.Key(segment),
			Size:    totalSize(out.ContentRange, out.ContentLength),
			ModTime: aws.ToTime(out.LastModified),
		},
		ContentType: aws.ToString(out.ContentType),
		Body:        out.Body,
	}
	if rng != nil {
		served := storage.Range{Offset: rng.Offset, Length: aws.ToInt64(out.ContentLength)}
		obj.Range = &served
	}
	return obj, nil
}

func (f *FS) Stat(ctx context.Context, segment string) (storage.ObjectInfo, error) {
	out, err := f.api.HeadObject(ctx, &awss3.HeadObjectInput{
		Bucket: aws.String(f.bucket),
		Key:    aws.String(segment),
	})
	if err != nil {
		return storage.ObjectInfo{}, fmt.Errorf("s3: stat: %w", mapError(err))
	}
	return storage.ObjectInfo{
		Key:     storage.Key(segment),
		Size:    aws.ToInt64(out.ContentLength),
		ModTime: aws.ToTime(out.LastModified),
	}, nil
}

// Delete is idempotent by protocol: S3 answers 204 for a missing key.
func (f *FS) Delete(ctx context.Context, segment string) error {
	_, err := f.api.DeleteObject(ctx, &awss3.DeleteObjectInput{
		Bucket: aws.String(f.bucket),
		Key:    aws.String(segment),
	})
	if err != nil {
		return fmt.Errorf("s3: delete: %w", mapError(err))
	}
	return nil
}

// uploadBody returns a body with a known length. A stream of unknown size is
// spooled to a temp file: S3 wants Content-Length, and buffering an unbounded
// upload in memory is not an option.
func (f *FS) uploadBody(p storage.Put) (io.Reader, int64, func(), error) {
	if p.Size >= 0 {
		if err := f.checkSize(p.Size); err != nil {
			return nil, 0, nil, err
		}
		// The SDK hashes the payload and seeks the body back to the start
		// before sending. Non-seekable readers (for example the sniffing
		// bufio.Reader built by the file service) must be spooled first.
		if _, ok := p.Body.(io.Seeker); ok {
			return p.Body, p.Size, func() {}, nil
		}
	}
	tmp, err := os.CreateTemp("", "ech0-s3-*")
	if err != nil {
		return nil, 0, nil, fmt.Errorf("s3: %w", err)
	}
	name := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(name)
	}

	src := p.Body
	if f.max > 0 {
		src = io.LimitReader(p.Body, f.max+1)
	}
	written, err := io.Copy(tmp, src)
	if err != nil {
		cleanup()
		return nil, 0, nil, fmt.Errorf("s3: spool: %w", err)
	}
	if err := f.checkSize(written); err != nil {
		cleanup()
		return nil, 0, nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, 0, nil, fmt.Errorf("s3: %w", err)
	}
	return tmp, written, cleanup, nil
}

func (f *FS) checkSize(size int64) error {
	if f.max > 0 && size > f.max {
		return fmt.Errorf("s3: object size %d exceeds limit %d", size, f.max)
	}
	return nil
}

func newSegment() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("s3: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// totalSize prefers the total in Content-Range ("bytes 0-4/11"); a ranged
// response reports only the segment in Content-Length.
func totalSize(contentRange *string, contentLength *int64) int64 {
	if contentRange != nil {
		if _, total, ok := strings.Cut(*contentRange, "/"); ok {
			if n, err := strconv.ParseInt(total, 10, 64); err == nil {
				return n
			}
		}
	}
	return aws.ToInt64(contentLength)
}

// mapError turns protocol errors into the contract sentinels. Everything else
// stays visible: a misconfigured endpoint must not look like a missing file.
func mapError(err error) error {
	if err == nil {
		return nil
	}
	if apiErr, ok := errors.AsType[smithy.APIError](err); ok {
		switch apiErr.ErrorCode() {
		case "NoSuchKey", "NotFound", "NoSuchBucket":
			return storage.ErrNotFound
		case "InvalidRange":
			return storage.ErrRangeNotSatisfiable
		}
	}
	if respErr, ok := errors.AsType[*awshttp.ResponseError](err); ok {
		switch respErr.HTTPStatusCode() {
		case http.StatusNotFound:
			return storage.ErrNotFound
		case http.StatusRequestedRangeNotSatisfiable:
			return storage.ErrRangeNotSatisfiable
		}
	}
	return err
}
