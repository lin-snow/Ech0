package livephoto

import (
	"bytes"
	"encoding/xml"
	"strconv"
	"strings"
)

const (
	maxXMPItems       = 64
	maxXMPValueBytes  = 64
	maxPresentationUS = 24 * 60 * 60 * 1e6 // one day, in microseconds
)

// xmpItem is one Container:Directory entry, in document order.
type xmpItem struct {
	mime     string
	semantic string
	length   int64
	padding  int64
}

// xmpFacts is everything Detect needs from the XMP packet. Vendors write the
// same fields under different prefixes (Camera, GCamera, OpCamera, VCamera), so
// matching is on the local name; the vendor prefixes only differ where the
// meaning differs, and those fields have distinct names.
type xmpFacts struct {
	motionPhoto     int64
	motionPhotoSet  bool
	microVideo      bool
	microOffset     int64 // MicroVideoOffset: video length, measured from EOF
	videoLength     int64 // VideoLength: same, under the OPPO and vivo prefixes
	presentationUS  int64
	hasPresentation bool
	contentID       string
	items           []xmpItem
}

// declaresMotion reports whether the packet says the still carries a video.
// Motion Photo 1.0 (Android 16 and later) treats any declared value other than
// 1 as "not a motion photo", even when a clip is appended, because editors
// leave stale values behind after stripping the video.
func (f xmpFacts) declaresMotion() bool {
	if f.motionPhotoSet {
		return f.motionPhoto == 1
	}
	return f.microVideo || f.microOffset > 0 || f.videoLength > 0 || len(f.items) > 0
}

// motionVeto reports the same rule for the vendor paths: an explicit value
// other than 1 must not be rescued by a trailer or an item that happens to
// parse.
func (f xmpFacts) motionVeto() bool {
	return f.motionPhotoSet && f.motionPhoto != 1
}

// hasMotionItem reports whether the directory names a MotionPhoto item at all.
func (f xmpFacts) hasMotionItem() bool {
	for _, it := range f.items {
		if strings.EqualFold(it.semantic, "MotionPhoto") {
			return true
		}
	}
	return false
}

// motionItemValid reports whether the directory ends in a usable video item.
func (f xmpFacts) motionItemValid() bool {
	_, ok := f.motionItem()
	return ok
}

// motionItem returns the directory entry that carries the video. Motion Photo
// 1.0 puts it last, gives it a video MIME type, and makes its Length the
// distance from the frame's end, so all three are checked before the length is
// trusted.
func (f xmpFacts) motionItem() (xmpItem, bool) {
	if len(f.items) == 0 {
		return xmpItem{}, false
	}
	it := f.items[len(f.items)-1]
	if !strings.EqualFold(it.semantic, "MotionPhoto") || it.length <= 0 {
		return xmpItem{}, false
	}
	if it.mime != "" && !strings.HasPrefix(strings.ToLower(it.mime), "video/") {
		return xmpItem{}, false
	}
	return it, true
}

// parseXMP decodes the fields it needs from a packet. It is deliberately
// tolerant: a packet that stops parsing halfway keeps the fields read so far,
// because a missing timestamp must not lose a video that the directory already
// located.
func parseXMP(packet []byte) xmpFacts {
	var f xmpFacts
	if len(packet) == 0 {
		return f
	}
	d := xml.NewDecoder(bytes.NewReader(packet))
	d.Strict = false
	inDirectory := false
	property := ""
	for {
		tok, err := d.Token()
		if err != nil {
			return f
		}
		switch t := tok.(type) {
		case xml.StartElement:
			property = ""
			switch t.Name.Local {
			case "Description":
				f.readAttrs(t.Attr)
			case "Directory":
				inDirectory = true
			case "li", "Item":
				if !inDirectory || len(f.items) >= maxXMPItems {
					continue
				}
				if it, ok := itemFromAttrs(t.Attr); ok {
					f.items = append(f.items, it)
				}
			case "MotionPhoto", "MicroVideo", "MicroVideoOffset", "VideoLength",
				"MotionPhotoPresentationTimestampUs", "MicroVideoPresentationTimestampUs",
				"ContentIdentifier":
				property = t.Name.Local
			}
		case xml.CharData:
			if property != "" {
				f.set(property, string(t))
				property = ""
			}
		case xml.EndElement:
			property = ""
			if t.Name.Local == "Directory" {
				inDirectory = false
			}
		}
	}
}

func (f *xmpFacts) readAttrs(attrs []xml.Attr) {
	for _, a := range attrs {
		f.set(a.Name.Local, a.Value)
	}
}

func (f *xmpFacts) set(name, value string) {
	switch name {
	case "MotionPhoto":
		// Signed: a negative value is a veto, not an absence.
		if v, ok := parseSigned(value); ok {
			f.motionPhoto, f.motionPhotoSet = v, true
		}
	case "MicroVideo":
		f.microVideo = truthy(value)
	case "MicroVideoOffset":
		f.microOffset = nonNegative(value)
	case "VideoLength":
		f.videoLength = nonNegative(value)
	case "MotionPhotoPresentationTimestampUs", "MicroVideoPresentationTimestampUs":
		// A still can sit anywhere in a day-long clip; anything beyond that
		// is not a position the camera wrote.
		if v, ok := parseCount(value); ok && v <= maxPresentationUS {
			f.presentationUS, f.hasPresentation = v, true
		}
	case "ContentIdentifier":
		f.contentID = clampID(strings.TrimSpace(value))
	}
}

func itemFromAttrs(attrs []xml.Attr) (xmpItem, bool) {
	var it xmpItem
	for _, a := range attrs {
		switch a.Name.Local {
		case "Mime":
			it.mime = a.Value
		case "Semantic":
			it.semantic = a.Value
		case "Length":
			it.length = nonNegative(a.Value)
		case "Padding":
			it.padding = nonNegative(a.Value)
		}
	}
	return it, it.semantic != "" || it.mime != ""
}

func truthy(v string) bool {
	v = strings.TrimSpace(v)
	return v == "1" || strings.EqualFold(v, "true")
}

// nonNegative parses a byte count, returning zero for anything unparsable or
// negative: a negative offset is never usable, and zero is rejected downstream.
func nonNegative(v string) int64 {
	n, ok := parseCount(v)
	if !ok {
		return 0
	}
	return n
}

func parseCount(v string) (int64, bool) {
	n, ok := parseSigned(v)
	if !ok || n < 0 {
		return 0, false
	}
	return n, true
}

func parseSigned(v string) (int64, bool) {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > maxXMPValueBytes {
		return 0, false
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
