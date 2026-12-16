package livephoto

import (
	"bytes"
	"encoding/binary"
	"strconv"
)

// The fixtures are byte builders rather than checked-in files: what each test
// needs is a specific layout mistake (a declared length that is off by a header,
// a trailer after the clip), and a real sample would not show which field a
// failure came from.

func boxOf(typ string, payload []byte) []byte {
	b := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(b, uint32(len(b)))
	copy(b[4:8], typ)
	copy(b[8:], payload)
	return b
}

func fullBoxOf(typ string, payload []byte) []byte {
	return boxOf(typ, append([]byte{0, 0, 0, 0}, payload...))
}

func cat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}

func u16(v uint16) []byte {
	b := make([]byte, 2)
	binary.BigEndian.PutUint16(b, v)
	return b
}

func le32(v uint32) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	return b
}

// sefTrailerFile appends Samsung's SEF trailer: a motion video block wrapped
// in the MotionPhoto_Data name, a directory that points back at it, and the
// length+"SEFT" footer at EOF.
func sefTrailerFile(base, video []byte) []byte {
	name := []byte("MotionPhoto_Data")
	block := cat(le32(0), le32(uint32(len(name))), name, video)
	file := cat(base, block)
	entry := cat([]byte{0, 0}, []byte{0x30, 0x0a}, le32(uint32(len(block))), le32(uint32(len(block))))
	payload := cat([]byte("SEFH"), le32(106), le32(1), entry)
	return cat(file, payload, le32(uint32(len(payload))), []byte("SEFT"))
}

func u32(v uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, v)
	return b
}

// videoFile is a minimal but valid movie: ftyp, then an mdat.
// videoFile is a minimal MP4 that satisfies Motion Photo 1.0: an ftyp, an
// mdat, and a moov whose single track is a video track. The hdlr handler type
// is what hasVideoTrackIn looks for.
func videoFile(brand string) []byte {
	ftyp := append([]byte(brand), 0, 0, 0)
	ftyp = append(ftyp, []byte("isom")...)
	hdlr := fullBoxOf("hdlr", cat(u32(0), []byte("vide"), make([]byte, 12), []byte("VideoHandler\x00")))
	moov := boxOf("moov", boxOf("trak", boxOf("mdia", hdlr)))
	return cat(
		boxOf("ftyp", ftyp),
		boxOf("mdat", bytes.Repeat([]byte{0xab}, 64)),
		moov,
	)
}

var googleVideo = videoFile("mp42")

const (
	xmpOpen = `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>` +
		`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
		`<rdf:Description rdf:about="" xmlns:GCamera="http://ns.google.com/photos/1.0/camera/" ` +
		`xmlns:Container="http://ns.google.com/photos/1.0/container/" xmlns:Item="http://ns.google.com/photos/1.0/container/item/" `
	xmpClose = `</rdf:Description></rdf:RDF></x:xmpmeta>`
)

// packet wraps a description body. tagAttrs is appended inside the description
// start tag, so vendor namespaces can be declared there.
func packet(tagAttrs, body string) []byte {
	return []byte(xmpOpen + tagAttrs + ">" + body + xmpClose)
}

// googleItem is one Container:Item. Length is omitted when zero, which is how
// Motion Photo 1.0 leaves a primary's length undefined.
func googleItem(mime, semantic string, length int) string {
	s := `<rdf:li rdf:parseType="Resource"><Container:Item Item:Mime="` + mime +
		`" Item:Semantic="` + semantic + `"`
	if length > 0 {
		s += ` Item:Length="` + strconv.Itoa(length) + `"`
	}
	return s + ` /></rdf:li>`
}

func googlePacketWith(motion string, ts int64, items string) []byte {
	body := `<GCamera:MotionPhoto>` + motion + `</GCamera:MotionPhoto>`
	if ts != 0 {
		body += `<GCamera:MotionPhotoPresentationTimestampUs>` + strconv.FormatInt(ts, 10) +
			`</GCamera:MotionPhotoPresentationTimestampUs>`
	}
	body += `<Container:Directory><rdf:Seq>` + items + `</rdf:Seq></Container:Directory>`
	return packet("", body)
}

// googlePacket is the Container:Directory form. The primary item length must
// equal the size of the JPEG that carries this packet, which is why the caller
// iterates until the size is stable.
func googlePacket(primaryLen int, ts int64) []byte {
	return googlePacketWith("1", ts,
		googleItem("image/jpeg", "Primary", primaryLen)+
			googleItem("video/mp4", "MotionPhoto", len(googleVideo)))
}

func jpegWithXMP(packet []byte) []byte {
	payload := cat(xmpAPP1, packet)
	return cat(
		[]byte{0xff, jpegSOI},
		[]byte{0xff, jpegAPP1}, u16(uint16(len(payload)+2)), payload,
		[]byte{0xff, jpegSOS, 0, 2, 0xff, jpegEOI},
	)
}

// googleJPEGWith appends video to a still whose packet is built from the
// still's own length, so the directory can declare the primary length the way
// Google's writers do.
func googleJPEGWith(build func(primaryLen int) []byte, video []byte) ([]byte, int64) {
	n := 0
	var photo []byte
	for range 8 {
		photo = jpegWithXMP(build(n))
		if len(photo) == n {
			break
		}
		n = len(photo)
	}
	return cat(photo, video), int64(len(photo))
}

// googleJPEG returns the file and the offset its clip starts at.
func googleJPEG(ts int64) ([]byte, int64) {
	return googleJPEGWith(func(primaryLen int) []byte { return googlePacket(primaryLen, ts) }, googleVideo)
}

// sefTag is Samsung's JPEG trailer: a 24-byte header whose total length counts
// the header, then the video.
func sefTag(video []byte) []byte {
	h := make([]byte, sefHeaderBytes)
	binary.BigEndian.PutUint32(h[0:], 0x4d4f5449)
	binary.BigEndian.PutUint32(h[4:], uint32(sefHeaderBytes+len(video)))
	copy(h[sefNameOffset:], "MotionPhoto_Data")
	return cat(h, video)
}

func samsungJPEG() ([]byte, int64) {
	photo := jpegWithXMP(packet("", ""))
	return cat(photo, sefTag(googleVideo), boxOf("SEFH", make([]byte, 8))), int64(len(photo) + sefHeaderBytes)
}

func huaweiJPEG() ([]byte, int64, int64) {
	video := videoFile("mp42")
	photo := jpegWithXMP(packet("", `<GCamera:MicroVideo>1</GCamera:MicroVideo><GCamera:MicroVideoOffset>`+
		strconv.Itoa(len(video))+`</GCamera:MicroVideoOffset>`))
	// The tail is exactly huaweiTailBytes long and starts with the marker.
	tail := append([]byte("LIVE_"), make([]byte, huaweiTailBytes-5)...)
	return cat(photo, video, tail), int64(len(photo)), int64(len(video))
}

func oplusJPEG() ([]byte, int64) {
	video := videoFile("mp42")
	photo := jpegWithXMP(packet(`xmlns:OpCamera="http://ns.oplus.com/photos/1.0/camera/" `,
		`<OpCamera:VideoLength>`+strconv.Itoa(len(video))+`</OpCamera:VideoLength>`))
	return cat(photo, video), int64(len(photo))
}

// searchJPEG declares a clip but gives no length, with the clip placed far
// enough from EOF that only the block scan can reach it.
func searchJPEG() ([]byte, int64) {
	photo := jpegWithXMP(packet("", `<GCamera:MotionPhoto>1</GCamera:MotionPhoto>`))
	pad := bytes.Repeat([]byte{0}, 300<<10)
	off := int64(len(photo) + len(pad))
	return cat(photo, pad, googleVideo), off
}

type heifItem struct {
	id    uint32
	typ   [4]byte
	ctype string
	name  string
	data  []byte
}

func heifItemAt(typ string, ctype, name string, data []byte) heifItem {
	it := heifItem{typ: [4]byte{typ[0], typ[1], typ[2], typ[3]}, ctype: ctype, name: name, data: data}
	return it
}

// heifFile builds ftyp | mdat(items) | [mpvd] | meta. Items are addressed by
// absolute iloc offsets, which is the only form the package trusts. It returns
// the file and the offset of the mpvd payload (zero when there is none).
func heifFile(brand string, items []heifItem, mpvd []byte) (file []byte, mpvdOff int64) {
	if brand == "" {
		brand = "heic"
	}
	ftypPayload := append([]byte(brand), 0, 0, 0)
	ftypPayload = append(ftypPayload, []byte("mif1")...)
	ftyp := boxOf("ftyp", ftypPayload)

	var payload []byte
	rel := make(map[uint32]int64, len(items))
	for i := range items {
		items[i].id = uint32(i + 1)
		rel[items[i].id] = int64(len(payload))
		payload = append(payload, items[i].data...)
	}
	var mdat []byte
	if len(payload) > 0 {
		mdat = boxOf("mdat", payload)
	}
	dataOff := int64(len(ftyp)) + 8

	var tail []byte
	if mpvd != nil {
		mpvdOff = int64(len(ftyp) + len(mdat) + 8)
		tail = boxOf("mpvd", mpvd)
	}
	itemOff := make(map[uint32]int64, len(items))
	for id, o := range rel {
		itemOff[id] = dataOff + o
	}
	return cat(ftyp, mdat, tail, heifMeta(items, itemOff)), mpvdOff
}

func heifMeta(items []heifItem, absOff map[uint32]int64) []byte {
	var infes []byte
	for _, it := range items {
		b := []byte{2, 0, 0, 0} // version 2, flags
		b = append(b, u16(uint16(it.id))...)
		b = append(b, u16(0)...) // protection index
		b = append(b, it.typ[:]...)
		b = append(b, it.name...)
		b = append(b, 0)
		if it.ctype != "" {
			b = append(b, it.ctype...)
			b = append(b, 0)
		}
		infes = append(infes, boxOf("infe", b)...)
	}
	iinf := cat([]byte{0, 0, 0, 0}, u16(uint16(len(items))), infes)

	iloc := []byte{0, 0, 0, 0, 0x44, 0x00}
	iloc = append(iloc, u16(uint16(len(items)))...)
	for _, it := range items {
		iloc = append(iloc, u16(uint16(it.id))...)
		iloc = append(iloc, u16(0)...) // data reference index
		iloc = append(iloc, u16(1)...) // one extent
		iloc = append(iloc, u32(uint32(absOff[it.id]))...)
		iloc = append(iloc, u32(uint32(len(it.data)))...)
	}
	return fullBoxOf("meta", cat(boxOf("iinf", iinf), boxOf("iloc", iloc)))
}

// Exif item of a HEIC: a 32-bit offset to the TIFF header, then the header.
func heicExifItem(tiff []byte) []byte {
	return cat(u32(4), tiff)
}

const testID = "6f1c2d3e-0000-4000-8000-aaaaaaaaaaaa"

// appleMakerNote is the Exif MakerNote Apple writes: a signature, then a TIFF
// block whose first IFD holds tag 0x0011.
func appleMakerNote(id string) []byte {
	value := append([]byte(id), 0)
	const (
		hdrLen = 8
		ifdLen = 2 + 12 + 4
	)
	valOff := hdrLen + ifdLen
	b := make([]byte, valOff+len(value))
	copy(b, "MM")
	binary.BigEndian.PutUint16(b[2:], 42)
	binary.BigEndian.PutUint32(b[4:], hdrLen)
	binary.BigEndian.PutUint16(b[hdrLen:], 1)        // one entry
	binary.BigEndian.PutUint16(b[hdrLen+2:], 0x0011) // Apple's identifier tag
	binary.BigEndian.PutUint16(b[hdrLen+4:], 2)      // ASCII
	binary.BigEndian.PutUint32(b[hdrLen+6:], uint32(len(value)))
	binary.BigEndian.PutUint32(b[hdrLen+10:], uint32(valOff))
	copy(b[valOff:], value)
	return append([]byte("Apple iOS\x00"), b...)
}

// exifTIFF is the block an Exif segment carries: IFD0 points at the Exif IFD
// (0x8769), which points at the MakerNote (0x927C).
func exifTIFF() []byte {
	note := appleMakerNote(testID)
	const (
		hdrLen  = 8
		ifdLen  = 2 + 12 + 4
		exifOff = hdrLen + ifdLen
		noteOff = exifOff + ifdLen
	)
	b := make([]byte, noteOff+len(note))
	copy(b, "MM")
	binary.BigEndian.PutUint16(b[2:], 42)
	binary.BigEndian.PutUint32(b[4:], hdrLen)

	binary.BigEndian.PutUint16(b[hdrLen:], 1)
	binary.BigEndian.PutUint16(b[hdrLen+2:], 0x8769)
	binary.BigEndian.PutUint16(b[hdrLen+4:], 4) // LONG
	binary.BigEndian.PutUint32(b[hdrLen+6:], 1)
	binary.BigEndian.PutUint32(b[hdrLen+10:], exifOff)

	binary.BigEndian.PutUint16(b[exifOff:], 1)
	binary.BigEndian.PutUint16(b[exifOff+2:], 0x927C)
	binary.BigEndian.PutUint16(b[exifOff+4:], 7) // UNDEFINED
	binary.BigEndian.PutUint32(b[exifOff+6:], uint32(len(note)))
	binary.BigEndian.PutUint32(b[exifOff+10:], noteOff)

	copy(b[noteOff:], note)
	return b
}

func jpegWithExif(tiff []byte, xmpPacket []byte) []byte {
	out := []byte{0xff, jpegSOI}
	if tiff != nil {
		exifPayload := cat(exifAPP1, tiff)
		out = cat(out, []byte{0xff, jpegAPP1}, u16(uint16(len(exifPayload)+2)), exifPayload)
	}
	if xmpPacket != nil {
		payload := cat(xmpAPP1, xmpPacket)
		out = cat(out, []byte{0xff, jpegAPP1}, u16(uint16(len(payload)+2)), payload)
	}
	return cat(out, []byte{0xff, jpegSOS, 0, 2, 0xff, jpegEOI})
}

// movieFile is a QuickTime/ISO movie with the given metadata keys, an optional
// identifier value (the value of the first key, stored in ilst) and an optional
// video track.
func movieFile(brand string, keys []string, id string, withTrack bool) []byte {
	var keyBox, ilst []byte
	if len(keys) > 0 {
		var entries []byte
		for _, k := range keys {
			entry := make([]byte, 8+len(k))
			binary.BigEndian.PutUint32(entry, uint32(len(entry)))
			copy(entry[4:8], "mdta")
			copy(entry[8:], k)
			entries = cat(entries, entry)
		}
		keyBox = fullBoxOf("keys", cat(u32(uint32(len(keys))), entries))
	}
	if id != "" {
		data := boxOf("data", cat([]byte{0, 0, 0, 1}, []byte{0, 0, 0, 0}, []byte(id)))
		ilst = boxOf("ilst", boxOf("\x00\x00\x00\x01", data))
	}
	metaHdlr := fullBoxOf("hdlr", cat([]byte{0, 0, 0, 0}, []byte("mdta"), make([]byte, 12), []byte{0}))
	moov := cat(fullBoxOf("meta", cat(metaHdlr, keyBox, ilst)))
	if withTrack {
		videoHdlr := fullBoxOf("hdlr", cat([]byte{0, 0, 0, 0}, []byte("vide"), make([]byte, 12), []byte{0}))
		moov = cat(moov, boxOf("trak", boxOf("mdia", videoHdlr)))
	}
	ftyp := append([]byte(brand), 0, 0, 0)
	ftyp = append(ftyp, []byte("qt  ")...)
	return cat(boxOf("ftyp", ftyp), boxOf("moov", moov), boxOf("mdat", bytes.Repeat([]byte{0x11}, 32)))
}

func appleMovieFile(id string, withTrack bool) []byte {
	var keys []string
	if id != "" {
		keys = []string{appleContentIDKey}
	}
	return movieFile("qt  ", keys, id, withTrack)
}
