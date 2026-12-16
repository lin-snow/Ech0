# livephoto

Extracts Live Photos from raw bytes, identifying the still image, its associated video, and the video's byte range.

Header-only parsing. No decoding, copying, extraction, or transcoding.

Supports two formats:

| Format | Input | Video location |
|---|---|---|
| Single (Android) | JPEG, HEIC, or AVIF with an appended MP4 | `Motion.VideoOffset` and `Motion.VideoLength` |
| Pair (Apple) | Still image (JPEG or HEIC) + MOV sharing a `ContentIdentifier` | The MOV file itself |

## Usage

```go
src, err := livephoto.File(f) // or livephoto.Bytes(b)
if err != nil {
    return err
}

res, err := livephoto.Analyze(livephoto.FamilySingle, src)
switch {
case errors.Is(err, livephoto.ErrNotLivePhoto):
    // Not a Live Photo: serve as a regular image or video.
case err != nil:
    // ErrSourceCount or ErrUnsupportedFamily: caller error.
}

for _, file := range res.Files {
    // file.Role: RoleMotion, RoleStill, or RoleVideo.
    // file.Motion: byte range for RoleMotion.
    // file.PairID: identifier of a verified pair.
}
```

`Analyze` requires exactly one source for `FamilySingle` and two for `FamilyPair`. Invalid source counts return `ErrSourceCount` before reading any bytes.

`Family` is explicit, not inferred. It declares the expected format; the input bytes determine the file roles. A mismatch returns `ErrNotLivePhoto`.

For Apple pairs, both files have a zero-value `Motion`: the still is the image, and the MOV is the video. Use `Role`, not `VideoLength`, to determine whether a file carries motion data.

## Supported Formats

- Google Motion Photo 1.0 (Android 16+) and legacy `GCamera:MicroVideoOffset`
- Samsung JPEG (SEF tag) and HEIC (`mpvd` + versionless SEF trailer)
- OPPO / OnePlus / realme (`OpCamera:VideoLength`)
- Xiaomi / Redmi / POCO
- vivo / iQOO single-file (`VCamera:VideoLength`)
- Huawei / Honor (`LIVE_` trailer)
- Apple pairs (JPEG or HEIC + MOV)

Not supported: vivo dual-file format, `.livp`, or pixel decoding of HEIF / HEVC.

## Guarantees

- Standard library only. No cgo or external processes.
- Stateless and safe for concurrent use.
- Malformed or hostile input returns `ErrNotLivePhoto`, never a panic.
- Bounded reads: at most 768 KiB at known offsets per file, plus up to 64 MiB of forward scanning when no usable length is declared by the vendor.
- Source lengths are caller-supplied via `Source.Size`. Offsets are absolute and never guessed.

## Tests

```sh
go test ./pkg/livephoto
```

`TestSamples` validates real-world captures listed in `samples/manifest.json`, including their measured video ranges. Expected results are pinned by SHA-256.

Missing samples are skipped. See [`samples/README.md`](samples/README.md) for provenance and licensing details.
