package livephoto

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func analyzeOne(t *testing.T, file []byte) Motion {
	t.Helper()
	res, err := Analyze(FamilySingle, Bytes(file))
	if err != nil {
		t.Fatalf("Analyze(android) rejected a valid file: %v", err)
	}
	if res.Family != FamilySingle || len(res.Files) != 1 {
		t.Fatalf("Analyze(android) = %+v, want one file", res)
	}
	if res.Files[0].Role != RoleMotion {
		t.Fatalf("role = %q, want %q", res.Files[0].Role, RoleMotion)
	}
	return res.Files[0].Motion
}

func TestAnalyzeAndroid(t *testing.T) {
	t.Run("google directory", func(t *testing.T) {
		file, off := googleJPEG(250000)
		m := analyzeOne(t, file)
		want := Motion{VideoOffset: off, VideoLength: int64(len(googleVideo)), TimestampUS: 250000, HasTimestamp: true}
		if m != want {
			t.Fatalf("motion = %+v, want %+v", m, want)
		}
	})

	t.Run("google ultra hdr gain map", func(t *testing.T) {
		items := googleItem("image/jpeg", "Primary", 0) +
			googleItem("image/jpeg", "GainMap", 100) +
			googleItem("video/mp4", "MotionPhoto", len(googleVideo))
		file, off := googleJPEGWith(func(n int) []byte { return googlePacketWith("1", 0, items) }, googleVideo)
		m := analyzeOne(t, file)
		if m.VideoOffset != off || m.VideoLength != int64(len(googleVideo)) {
			t.Fatalf("window = [%d,%d), want [%d,%d)",
				m.VideoOffset, m.VideoOffset+m.VideoLength, off, off+int64(len(googleVideo)))
		}
	})

	t.Run("google unset timestamp", func(t *testing.T) {
		file, _ := googleJPEG(-1)
		m := analyzeOne(t, file)
		if m.HasTimestamp || m.TimestampUS != 0 {
			t.Fatalf("timestamp = %d/%v, want unset", m.TimestampUS, m.HasTimestamp)
		}
	})

	t.Run("samsung sef", func(t *testing.T) {
		file, off := samsungJPEG()
		m := analyzeOne(t, file)
		if m.VideoOffset != off || m.VideoLength != int64(len(googleVideo)) {
			t.Fatalf("window = [%d,%d), want [%d,%d)",
				m.VideoOffset, m.VideoOffset+m.VideoLength, off, off+int64(len(googleVideo)))
		}
		if m.HasTimestamp {
			t.Fatal("Samsung SEF declares no timestamp")
		}
	})

	t.Run("huawei trailer", func(t *testing.T) {
		file, off, length := huaweiJPEG()
		m := analyzeOne(t, file)
		if m.VideoOffset != off || m.VideoLength != length {
			t.Fatalf("window = [%d,%d), want [%d,%d)",
				m.VideoOffset, m.VideoOffset+m.VideoLength, off, off+length)
		}
	})

	t.Run("oplus length", func(t *testing.T) {
		file, off := oplusJPEG()
		m := analyzeOne(t, file)
		if m.VideoOffset != off || m.VideoLength != int64(len(googleVideo)) {
			t.Fatalf("window = [%d,%d), want [%d,%d)",
				m.VideoOffset, m.VideoOffset+m.VideoLength, off, off+int64(len(googleVideo)))
		}
	})

	t.Run("search far from eof", func(t *testing.T) {
		file, off := searchJPEG()
		m := analyzeOne(t, file)
		if m.VideoOffset != off || m.VideoLength != int64(len(googleVideo)) {
			t.Fatalf("window = [%d,%d), want [%d,%d)",
				m.VideoOffset, m.VideoOffset+m.VideoLength, off, off+int64(len(googleVideo)))
		}
	})

	t.Run("samsung heic sef trailer", func(t *testing.T) {
		video := videoFile("mp42")
		base, _ := heifFile("heic", nil, nil)
		m := analyzeOne(t, sefTrailerFile(base, video))
		off := int64(len(base)) + 8 + int64(len("MotionPhoto_Data"))
		if m.VideoOffset != off || m.VideoLength != int64(len(video)) {
			t.Fatalf("window = [%d,%d), want [%d,%d)",
				m.VideoOffset, m.VideoOffset+m.VideoLength, off, off+int64(len(video)))
		}
	})

	t.Run("avif mpvd", func(t *testing.T) {
		video := videoFile("avif")
		file, mpvdOff := heifFile("avif", nil, video)
		m := analyzeOne(t, file)
		if m.VideoOffset != mpvdOff || m.VideoLength != int64(len(video)) {
			t.Fatalf("window = [%d,%d), want [%d,%d)",
				m.VideoOffset, m.VideoOffset+m.VideoLength, mpvdOff, mpvdOff+int64(len(video)))
		}
	})

	t.Run("samsung heic mpvd with trailer", func(t *testing.T) {
		video := videoFile("mp42")
		mpvd := cat(video, boxOf("sefd", make([]byte, 8)))
		file, mpvdOff := heifFile("heic", nil, mpvd)
		m := analyzeOne(t, file)
		off := mpvdOff
		if m.VideoOffset != off || m.VideoLength != int64(len(video)) {
			t.Fatalf("window = [%d,%d), want [%d,%d)",
				m.VideoOffset, m.VideoOffset+m.VideoLength, off, off+int64(len(video)))
		}
	})
}

func TestAnalyzeAndroidRejects(t *testing.T) {
	truncated, _ := googleJPEG(0)
	truncated = truncated[:len(truncated)-16]
	heicNoClip, _ := heifFile("heic", nil, nil)
	bareVideo := cat(
		boxOf("ftyp", cat([]byte("mp42"), []byte{0, 0, 0, 0}, []byte("isom"))),
		boxOf("mdat", make([]byte, 64)),
	)
	videoNoTrack, _ := googleJPEGWith(func(n int) []byte {
		return googlePacketWith("1", 0, googleItem("image/jpeg", "Primary", 0)+
			googleItem("video/mp4", "MotionPhoto", len(bareVideo)))
	}, bareVideo)
	disabledMotion, _ := googleJPEGWith(func(n int) []byte {
		return googlePacketWith("0", 0, googleItem("image/jpeg", "Primary", 0)+
			googleItem("video/mp4", "MotionPhoto", len(googleVideo)))
	}, googleVideo)
	motionBeforeGainMap, _ := googleJPEGWith(func(n int) []byte {
		return googlePacketWith("1", 0, googleItem("image/jpeg", "Primary", 0)+
			googleItem("video/mp4", "MotionPhoto", len(googleVideo))+
			googleItem("image/jpeg", "GainMap", 100))
	}, googleVideo)
	motionWrongMime, _ := googleJPEGWith(func(n int) []byte {
		return googlePacketWith("1", 0, googleItem("image/jpeg", "Primary", 0)+
			googleItem("image/jpeg", "MotionPhoto", len(googleVideo)))
	}, googleVideo)
	tests := []struct {
		name string
		file []byte
	}{
		{"bare movie", appleMovieFile(testID, true)},
		{"motion photo disabled", disabledMotion},
		{"motion item not last", motionBeforeGainMap},
		{"motion item not video", motionWrongMime},
		{"clip without video track", videoNoTrack},
		{"still without clip", jpegWithXMP(packet("", ""))},
		{"heic without mpvd", heicNoClip},
		{"truncated clip", truncated},
		{"empty", nil},
		{"text", []byte("this is not a photo")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Analyze(FamilySingle, Bytes(tt.file))
			if !errors.Is(err, ErrNotLivePhoto) {
				t.Fatalf("err = %v, want %v", err, ErrNotLivePhoto)
			}
			if res.Family != "" || res.Files != nil {
				t.Fatalf("rejection returned %+v, want the zero Result", res)
			}
		})
	}
}

func assertPair(t *testing.T, res Result, wantID string) {
	t.Helper()
	if res.Family != FamilyPair || len(res.Files) != 2 {
		t.Fatalf("Analyze(apple) = %+v, want two files", res)
	}
	if res.Files[0].Role != RoleStill || res.Files[1].Role != RoleVideo {
		t.Fatalf("roles = [%q %q], want [%q %q]",
			res.Files[0].Role, res.Files[1].Role, RoleStill, RoleVideo)
	}
	for _, f := range res.Files {
		if f.Motion != (Motion{}) {
			t.Fatalf("role %q carries a clip window %+v; the whole file is the asset", f.Role, f.Motion)
		}
	}
	if res.Files[0].PairID != wantID || res.Files[1].PairID != wantID {
		t.Fatalf("pair ids = [%q %q], want [%q %q]",
			res.Files[0].PairID, res.Files[1].PairID, wantID, wantID)
	}
}

func pairOK(t *testing.T, a, b []byte) Result {
	t.Helper()
	res, err := Analyze(FamilyPair, Bytes(a), Bytes(b))
	if err != nil {
		t.Fatalf("Analyze(apple) rejected a valid pair: %v", err)
	}
	assertPair(t, res, testID)
	return res
}

func TestAnalyzePair(t *testing.T) {
	movie := appleMovieFile(testID, true)

	t.Run("jpeg exif still", func(t *testing.T) {
		still := jpegWithExif(exifTIFF(), nil)
		pairOK(t, still, movie)
	})

	t.Run("jpeg xmp still", func(t *testing.T) {
		xmpPacket := packet(`xmlns:xmp="http://ns.adobe.com/xap/1.0/" `,
			`<xmp:ContentIdentifier>`+testID+`</xmp:ContentIdentifier>`)
		still := jpegWithExif(nil, xmpPacket)
		pairOK(t, still, movie)
	})

	t.Run("heic exif still", func(t *testing.T) {
		still, _ := heifFile("heic", []heifItem{
			heifItemAt("Exif", "", "Exif", heicExifItem(exifTIFF())),
		}, nil)
		pairOK(t, still, movie)
	})

	t.Run("input order is preserved", func(t *testing.T) {
		still := jpegWithExif(exifTIFF(), nil)
		res, err := Analyze(FamilyPair, Bytes(movie), Bytes(still))
		if err != nil {
			t.Fatalf("Analyze(apple) rejected a valid pair: %v", err)
		}
		if res.Files[0].Role != RoleVideo || res.Files[1].Role != RoleStill {
			t.Fatalf("roles = [%q %q], want [%q %q]",
				res.Files[0].Role, res.Files[1].Role, RoleVideo, RoleStill)
		}
	})

	t.Run("mismatched identifiers", func(t *testing.T) {
		still := jpegWithExif(exifTIFF(), nil)
		other := appleMovieFile("0f1c2d3e-0000-4000-8000-aaaaaaaaaaaa", true)
		if _, err := Analyze(FamilyPair, Bytes(still), Bytes(other)); err == nil {
			t.Fatal("accepted two different Live Photos")
		}
	})

	t.Run("still identifiers disagree", func(t *testing.T) {
		xmpPacket := packet(`xmlns:xmp="http://ns.adobe.com/xap/1.0/" `,
			`<xmp:ContentIdentifier>0f1c2d3e-0000-4000-8000-aaaaaaaaaaaa</xmp:ContentIdentifier>`)
		still := jpegWithExif(exifTIFF(), xmpPacket)
		if _, err := Analyze(FamilyPair, Bytes(still), Bytes(movie)); err == nil {
			t.Fatal("accepted a still whose two identifiers disagree")
		}
	})

	t.Run("still carrying a clip is ambiguous", func(t *testing.T) {
		still, _ := heifFile("heic", []heifItem{
			heifItemAt("Exif", "", "Exif", heicExifItem(exifTIFF())),
			heifItemAt("mime", "application/rdf+xml", "", googlePacket(100, 0)),
		}, nil)
		if _, err := Analyze(FamilyPair, Bytes(still), Bytes(movie)); err == nil {
			t.Fatal("accepted a single-file still as half of a pair")
		}
	})
}

func TestAnalyzePairRejects(t *testing.T) {
	still := jpegWithExif(exifTIFF(), nil)
	movie := appleMovieFile(testID, true)
	noID := appleMovieFile("", true)
	noTrack := appleMovieFile(testID, false)
	second := appleMovieFile(testID, true)
	tests := []struct {
		name    string
		sources []Source
	}{
		{"two stills", []Source{Bytes(still), Bytes(jpegWithExif(exifTIFF(), nil))}},
		{"two movies", []Source{Bytes(movie), Bytes(second)}},
		{"movie without identifier", []Source{Bytes(still), Bytes(noID)}},
		{"movie without video track", []Source{Bytes(still), Bytes(noTrack)}},
		{"anonymous still with apple movie", []Source{Bytes(jpegWithXMP(packet("", ""))), Bytes(movie)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Analyze(FamilyPair, tt.sources...)
			if !errors.Is(err, ErrNotLivePhoto) {
				t.Fatalf("err = %v, want %v", err, ErrNotLivePhoto)
			}
			if res.Family != "" || res.Files != nil {
				t.Fatalf("rejection returned %+v, want the zero Result", res)
			}
		})
	}
}

// panicReader fails the test on the first read: Analyze must reject a wrong
// source count before it starts detection.
type panicReader struct{ t *testing.T }

func (r panicReader) ReadAt([]byte, int64) (int, error) {
	r.t.Fatal("Analyze read bytes before rejecting the source count")
	return 0, io.EOF
}

func TestAnalyzeSourceCount(t *testing.T) {
	still := jpegWithExif(exifTIFF(), nil)
	movie := appleMovieFile(testID, true)
	guard := Source{R: panicReader{t}, Size: 1 << 20}
	tests := []struct {
		name    string
		family  Family
		sources []Source
		want    error
	}{
		{"android none", FamilySingle, nil, ErrSourceCount},
		{"android two", FamilySingle, []Source{Bytes(still), Bytes(movie)}, ErrSourceCount},
		{"apple none", FamilyPair, nil, ErrSourceCount},
		{"apple one is not detected", FamilyPair, []Source{guard}, ErrSourceCount},
		{"apple three", FamilyPair, []Source{Bytes(still), Bytes(movie), Bytes(still)}, ErrSourceCount},
		{"unknown family", Family("nope"), []Source{guard}, ErrUnsupportedFamily},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Analyze(tt.family, tt.sources...)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if res.Family != "" || res.Files != nil {
				t.Fatalf("error returned %+v, want the zero Result", res)
			}
		})
	}
}

func TestFile(t *testing.T) {
	file, _ := googleJPEG(0)
	path := filepath.Join(t.TempDir(), "still.jpg")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	source, err := File(f)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Analyze(FamilySingle, source)
	if err != nil {
		t.Fatalf("Analyze rejected a valid file read through File: %v", err)
	}
	if res.Files[0].Motion.HasTimestamp {
		t.Fatal("fixture declares no timestamp")
	}
}

func FuzzAnalyze(f *testing.F) {
	google, _ := googleJPEG(0)
	f.Add(google, []byte{})
	f.Add(appleMovieFile(testID, true), jpegWithExif(exifTIFF(), nil))
	f.Fuzz(func(t *testing.T, a, b []byte) {
		_, _ = Analyze(FamilySingle, Bytes(a))
		_, _ = Analyze(FamilyPair, Bytes(a), Bytes(b))
	})
}
