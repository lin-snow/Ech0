package livephoto

import "bytes"

// Huawei and Honor end the file with a trailer that starts with "LIVE_". The
// clip stops before it, so the declared length is measured from the end of the
// file with the trailer excluded.
const huaweiTailBytes = 60

var liveTailMark = []byte("LIVE_")

func hasLIVETail(tail []byte) bool {
	if len(tail) < huaweiTailBytes {
		return false
	}
	return bytes.HasPrefix(tail[len(tail)-huaweiTailBytes:], liveTailMark)
}
