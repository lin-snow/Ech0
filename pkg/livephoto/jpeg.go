package livephoto

import (
	"bytes"
	"encoding/binary"
)

const (
	jpegSOI  = 0xd8
	jpegSOS  = 0xda
	jpegEOI  = 0xd9
	jpegAPP1 = 0xe1
)

// xmpAPP1 is the namespace header that introduces a standard XMP packet inside
// an APP1 segment. Extended XMP (the xmpnote:HasExtendedXMP form) is ignored:
// the motion photo fields are small and every vendor writes them in the
// standard packet.
var xmpAPP1 = []byte("http://ns.adobe.com/xap/1.0/\x00")

// exifAPP1 introduces the Exif block, which carries Apple's identifier in its
// MakerNote.
var exifAPP1 = []byte("Exif\x00\x00")

// jpegXMP returns the XMP packet that starts the file, or nil. Only the head
// window is walked, which is where vendors put it: the segment follows SOI,
// after at most a few APPn segments.
func jpegXMP(head []byte) []byte {
	return jpegAPP1Payload(head, xmpAPP1)
}

// jpegExif returns the TIFF block of the Exif APP1 segment, or nil.
func jpegExif(head []byte) []byte {
	return jpegAPP1Payload(head, exifAPP1)
}

func jpegAPP1Payload(head []byte, prefix []byte) []byte {
	if len(head) < 4 || head[0] != 0xff || head[1] != jpegSOI {
		return nil
	}
	for i := 2; i+4 <= len(head); {
		if head[i] != 0xff {
			return nil
		}
		marker := head[i+1]
		switch {
		case marker == 0xff:
			i++ // fill byte
			continue
		case marker == jpegSOI || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7):
			i += 2 // standalone marker, no length
			continue
		case marker == jpegSOS || marker == jpegEOI:
			return nil
		}
		segLen := int(binary.BigEndian.Uint16(head[i+2:]))
		if segLen < 2 {
			return nil
		}
		segEnd := i + 2 + segLen
		if segEnd > len(head) {
			return nil
		}
		payload := head[i+4 : segEnd]
		if marker == jpegAPP1 && bytes.HasPrefix(payload, prefix) {
			return payload[len(prefix):]
		}
		i = segEnd
	}
	return nil
}
