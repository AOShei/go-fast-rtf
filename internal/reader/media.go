package reader

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/oleobject"
)

// Shapes and their properties.

type shape struct {
	prev   *shape
	alt    string
	altBuf *strbuf // where alt was read, to report a cut
	hidden bool    // fHidden: the shape declares itself hidden
	hrule  bool    // fHorizRule: the shape is Word's horizontal line
	images []gofastcore.Block
	boxed  []boxed // the blocks of its text box (\shptxt), and of shapes in it
	// wordArt is the text of a WordArt shape (gtextUNICODE), which draws
	// its letters as a picture; textBox says the shape has a text box.
	wordArt    string
	wordArtBuf *strbuf
	textBox    bool
	// linked says its picture is linked to a file outside (pibFlags, of
	// the shape or of its picture); href is its hyperlink (pihlShape).
	linked bool
	href   string
}

// boxed is a block of a shape's text box and the flow it goes to.
type boxed struct {
	parent *flow
	b      gofastcore.Block
}

type spState struct {
	prev        *spState
	name, value *strbuf
	// hl is the hyperlink a value holds ({\*\hl ...}, of pihlShape).
	hl *hlink
}

// hlink is a hyperlink of a shape's property: its target (\hlsrc) and the
// place in it (\hlloc).
type hlink struct {
	src, loc *strbuf
}

// href is where the hyperlink leads, as go-fast-msbin writes a shape's
// pihlShape: the target, with "#place" for a place in it, or only
// "#place" for a place in the document.
func (h *hlink) href() string {
	if h == nil {
		return ""
	}
	src := cleanText(h.src.String())
	loc := strings.TrimPrefix(cleanText(h.loc.String()), "#")
	if loc != "" {
		src += "#" + loc
	}
	return clean.Address(src)
}

func (r *reader) openShape(g *group) {
	s := &shape{prev: r.shape}
	r.shape = s
	at := g.at
	g.onClose = func() {
		r.shape = s.prev
		if s.hrule {
			// Word's horizontal line declares a break; its picture is
			// only how the line is drawn. Its place is the shape's group.
			s.images = []gofastcore.Block{{Kind: gofastcore.KindThematicBreak, Loc: r.groupLoc(at)}}
		}
		top := r.top()
		// The shape's picture comes before the text of its text box
		// (core's rule for authors 10), as the shape's content reads.
		out := make([]boxed, 0, len(s.images)+len(s.boxed))
		altUsed := false
		if s.linked {
			r.external++
			r.linkedInFields(true)
		}
		for _, b := range s.images {
			if b.Kind == gofastcore.KindImage && b.Text == "" && s.alt != "" {
				b.Text = s.alt
				altUsed = true
			}
			if b.Image != nil && b.Image.Href == "" && s.href != "" {
				// A shape with a hyperlink of its own: its picture is a
				// link, as go-fast-msbin gives it.
				img := *b.Image
				img.Href = s.href
				b.Image = &img
			}
			r.holdBlock(&b)
			out = append(out, boxed{parent: top.flow, b: b})
		}
		if !s.textBox {
			// WordArt: the shape's text, where a text box's would be.
			for _, b := range r.wordArtBlocks(s.wordArt, s.wordArtBuf, r.groupLoc(at)) {
				r.holdBlock(&b)
				out = append(out, boxed{parent: top.flow, b: b})
			}
		}
		out = append(out, s.boxed...)
		box := top.flow
		for i := range out {
			if s.hidden {
				displayWhole(&out[i].b, gofastcore.DisplayHidden)
			}
			switch {
			case s.prev != nil && box != nil && box.kind == flowBox && box.shape == s.prev:
				// A shape in another shape's text box: its blocks are
				// that text's, after the paragraph the shape stands in.
				box.after = append(box.after, out[i].b)
			case s.prev != nil:
				// A shape in a group: the group may be hidden too.
				s.prev.boxed = append(s.prev.boxed, out[i])
			case out[i].parent != nil:
				out[i].parent.after = append(out[i].parent.after, out[i].b)
			default:
				r.add(out[i].b)
			}
		}
		if altUsed {
			r.cutBuf(atBody, altCut, s.altBuf)
		}
	}
}

// wordArtBlocks gives the text of WordArt (gtextUNICODE), which a shape
// or a picture draws as a picture of letters, as a paragraph for each of
// its lines, as go-fast-msbin reads it in a slide and a sheet; in a
// header they become header blocks. buf is where it was read, to report a
// cut; loc is the location of the shape or picture that draws it, which
// each block records. The caller holds their cost.
func (r *reader) wordArtBlocks(text string, buf *strbuf, loc gofastcore.Location) []gofastcore.Block {
	if text == "" || r.cfg.DropBody {
		return nil
	}
	var out []gofastcore.Block
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, gofastcore.Block{Kind: gofastcore.KindParagraph, Text: line, Loc: loc})
		}
	}
	r.cutBuf(atBody, "WordArt text (gtextUNICODE) is cut at", buf)
	return out
}

// inShapeBox reports whether what is being read is in the text box of the
// shape being read, which holds its pictures as it holds its text.
func (r *reader) inShapeBox() bool {
	f := r.top().flow
	return r.shape != nil && f != nil && f.kind == flowBox && f.shape == r.shape
}

// altCut is what a cut wzDescription is reported as.
const altCut = "picture and shape descriptions (wzDescription) are cut at"

// displayWhole gives the whole of block b the reason d, taking it off the
// spans and table regions that had it for part of the block (core's
// SetDisplayWhole).
func displayWhole(b *gofastcore.Block, d gofastcore.Display) { b.SetDisplayWhole(d) }

// deliver puts a block after the paragraph being read in flow f.
func (r *reader) deliver(f *flow, b gofastcore.Block) {
	if f != nil {
		r.holdBlock(&b)
		f.after = append(f.after, b)
		return
	}
	r.add(b)
}

func (r *reader) openSp(g *group) {
	sp := &spState{prev: r.sp, name: newBuf(256), value: newBuf(64 << 10)}
	r.sp = sp
	g.dest, g.buf = dWords, nil
	g.onClose = func() {
		r.sp = sp.prev
		r.shapeProp(strings.TrimSpace(sp.name.String()), cleanText(sp.value.String()), sp.value, sp.hl)
	}
}

// shapeProp reads one property of a shape or picture; buf is where its
// value was read.
func (r *reader) shapeProp(name, value string, buf *strbuf, hl *hlink) {
	switch {
	case name == "pibFlags":
		// msoblipflagLinkToFile: the picture is taken from the file or
		// address pibName names, outside the document, as go-fast-msbin
		// reads it (officeart's Linked). It is counted, and nothing is
		// fetched.
		n, err := strconv.ParseInt(value, 10, 64)
		linked := err == nil && n&blipLinkToFile != 0
		if r.pict != nil {
			r.pict.linked = r.pict.linked || linked
		} else if r.shape != nil {
			r.shape.linked = r.shape.linked || linked
		}
	case name == "pihlShape":
		// The shape's own hyperlink: its picture is a link (Image.Href).
		if href := hl.href(); href != "" {
			if r.pict != nil {
				r.pict.href = href
			} else if r.shape != nil {
				r.shape.href = href
			}
		}
	case name == "wzDescription" && value == "":
		if r.pict != nil || r.shape != nil {
			// Not kept, being white space where it was cut.
			r.cutBuf(atBody, altCut, buf)
		}
	case name == "wzDescription":
		if r.pict != nil {
			r.pict.alt, r.pict.altBuf = value, buf
		} else if r.shape != nil {
			r.shape.alt, r.shape.altBuf = value, buf
		}
	case name == "gtextUNICODE":
		// The text of WordArt, of a shape or of a picture's \picprop
		// (WordArt in the line of the text); the last one counts.
		if r.pict != nil {
			r.pict.wordArt, r.pict.wordArtBuf = value, buf
		} else if r.shape != nil {
			r.shape.wordArt, r.shape.wordArtBuf = value, buf
		}
	case name == "fHidden" && r.pict == nil && r.shape != nil:
		// A boolean: 0 is false, anything else true; the last one counts.
		n, err := strconv.Atoi(value)
		r.shape.hidden = err == nil && n != 0
	case name == "fHorizRule":
		// Word's horizontal line (Format, Borders and Shading, Horizontal
		// Line; also Word's reading of HTML <hr>): on a shape, or on an
		// inline picture's \picprop. It declares a thematic break.
		n, err := strconv.Atoi(value)
		on := err == nil && n != 0
		if r.pict != nil {
			r.pict.hrule = on
		} else if r.shape != nil {
			r.shape.hrule = on
		}
	}
}

// blipLinkToFile is msoblipflagLinkToFile, of pibFlags ([MS-ODRAW]
// 2.4.8).
const blipLinkToFile = 0x8

// Pictures.

type pict struct {
	at     int64 // where its group opens in the file
	depth  int
	format string
	picw   int32
	pich   int32
	data   []byte
	keep   int64
	n      int64
	half   byte
	odd    bool
	alt    string
	altBuf *strbuf // where alt was read, to report a cut
	cut    bool    // the data was more than could be kept
	hrule  bool    // fHorizRule in its \picprop: Word's horizontal line
	// wordArt is the text of WordArt the picture draws (gtextUNICODE in
	// its \picprop).
	wordArt    string
	wordArtBuf *strbuf
	// linked says it is linked to a file outside (pibFlags in its
	// \picprop); href is its hyperlink (pihlShape).
	linked bool
	href   string
}

// sniffBytes is how much of a picture is kept, when its data is not
// asked for, to read its size from its header.
const sniffBytes = 64 << 10

func (r *reader) openPict(g *group) {
	p := &pict{depth: len(r.stack), keep: sniffBytes, at: g.at}
	if r.opts.Images == gofastcore.ImagesData {
		p.keep = max(r.cfg.Decode.Left(), 0)
	}
	prev := r.pict
	r.pict = p
	g.dest, g.buf = dPict, nil
	g.onClose = func() {
		r.pict = prev
		r.endPict(p)
	}
}

func (p *pict) room() int64 { return max(p.keep-int64(len(p.data)), 0) }

func (p *pict) word(name string, v int32) bool {
	switch name {
	case "pngblip":
		p.format = "png"
	case "jpegblip":
		p.format = "jpeg"
	case "emfblip":
		p.format = "emf"
	case "wmetafile":
		p.format = "wmf"
	case "macpict":
		p.format = "pict"
	case "dibitmap":
		p.format = "dib"
	case "wbitmap":
		p.format = "ddb"
	case "pmmetafile":
		p.format = "os2"
	case "picw":
		p.picw = v
	case "pich":
		p.pich = v
	default:
		return false
	}
	return true
}

// notHex marks, in hexDigit, a byte that is not a hexadecimal digit.
const notHex = 0xFF

// hexDigit is the value of each byte as a hexadecimal digit, or notHex.
var hexDigit = func() (t [256]byte) {
	for c := range t {
		t[c] = notHex
	}
	for c := '0'; c <= '9'; c++ {
		t[c] = byte(c - '0')
	}
	for c := 'a'; c <= 'f'; c++ {
		t[c] = byte(c-'a') + 10
		t[c-'a'+'A'] = byte(c-'a') + 10
	}
	return t
}()

// isHex is 1 for a hexadecimal digit and 0 for any other byte.
var isHex = func() (t [256]uint8) {
	for c, v := range hexDigit {
		if v != notHex {
			t[c] = 1
		}
	}
	return t
}()

// hexData decodes the hexadecimal digits in data, skipping any other
// byte, and appends the bytes they make to out while it holds fewer than
// keep. A byte whose first digit ends data is completed at the next
// call: *odd says one is begun, *half holds its first digit. It returns
// the number of bytes decoded, kept or not, and whether one was not
// kept.
func hexData(data []byte, out *[]byte, keep int64, half *byte, odd *bool) (n int64, cut bool) {
	buf, h, o := *out, *half, *odd
	i := 0
	// While there is room, decode: two digits side by side at a time,
	// and a digit at a time where a byte is begun or anything else is
	// between them.
	for i < len(data) && int64(len(buf)) < keep {
		if !o && i+1 < len(data) {
			a, b := hexDigit[data[i]], hexDigit[data[i+1]]
			if a|b < 0x10 {
				buf = append(buf, a<<4|b)
				h = a
				n++
				i += 2
				continue
			}
		}
		v := hexDigit[data[i]]
		i++
		switch {
		case v == notHex:
		case !o:
			h, o = v, true
		default:
			buf = append(buf, h<<4|v)
			o = false
			n++
		}
	}
	*out = buf
	if i < len(data) {
		// No more room: the digits left are counted, and the state set as
		// decoding them would set it.
		rest := data[i:]
		d := 0
		for _, c := range rest {
			d += int(isHex[c])
		}
		if d > 0 {
			total := d
			if o {
				total++
			}
			n += int64(total / 2)
			cut = total >= 2
			// The first digit of the last byte begun: the last digit
			// when the count is odd, else the one before it, which is
			// *half itself when that byte was begun before rest.
			switch {
			case total%2 == 1:
				h = lastHex(rest, 1)
			case d >= 2:
				h = lastHex(rest, 2)
			}
			o = total%2 == 1
		}
	}
	*half, *odd = h, o
	return n, cut
}

// lastHex is the value of the k-th hexadecimal digit from the end of
// data, which has at least k.
func lastHex(data []byte, k int) byte {
	for i := len(data) - 1; ; i-- {
		if v := hexDigit[data[i]]; v != notHex {
			if k--; k == 0 {
				return v
			}
		}
	}
}

func (p *pict) hex(data []byte) {
	n, cut := hexData(data, &p.data, p.keep, &p.half, &p.odd)
	p.n += n
	p.cut = p.cut || cut
}

func (p *pict) raw(data []byte, n int64) {
	room := p.room()
	if int64(len(data)) > room {
		data = data[:room]
	}
	p.data = append(p.data, data...)
	p.n += n
	if n > int64(len(data)) {
		p.cut = true
	}
}

var pictMIME = map[string]string{
	"png": "image/png", "jpeg": "image/jpeg", "emf": "image/emf", "wmf": "image/wmf",
	"pict": "image/x-pict", "dib": "image/bmp", "ddb": "image/bmp", "os2": "image/x-os2-metafile",
}

func (r *reader) endPict(p *pict) {
	if p.linked {
		if r.shape != nil && !r.inShapeBox() {
			r.shape.linked = true // the shape's picture: counted with it, once
		} else {
			r.external++
			r.linkedInFields(true)
		}
	}
	if p.hrule {
		b := gofastcore.Block{Kind: gofastcore.KindThematicBreak, Loc: r.groupLoc(p.at)}
		if r.shape != nil && !r.inShapeBox() {
			r.holdBlock(&b)
			r.shape.images = append(r.shape.images, b)
			return
		}
		r.deliver(r.top().flow, b)
		return
	}
	r.sawImage = true
	// The text of WordArt drawn as this picture follows it (core's rule
	// for authors 10), and stands alone with ImagesNone.
	defer func() {
		for _, b := range r.wordArtBlocks(p.wordArt, p.wordArtBuf, r.groupLoc(p.at)) {
			if r.shape != nil && !r.inShapeBox() {
				r.shape.images = append(r.shape.images, b)
			} else {
				r.deliver(r.top().flow, b)
			}
		}
	}()
	if r.opts.Images == gofastcore.ImagesNone {
		return
	}
	r.pictN++
	// A picture in a HYPERLINK field's result is itself a link.
	img := &gofastcore.Image{ID: "pict-" + strconv.Itoa(r.pictN), MIME: pictMIME[p.format], Href: r.linkHref()}
	if img.Href == "" {
		img.Href = p.href // its own hyperlink (pihlShape in \picprop)
	}
	switch p.format {
	case "png":
		img.Width, img.Height = pngSize(p.data)
	case "jpeg":
		img.Width, img.Height = jpegSize(p.data)
	case "dib", "ddb":
		img.Width, img.Height = int(max(p.picw, 0)), int(max(p.pich, 0))
	}
	if r.opts.Images == gofastcore.ImagesData && p.n > 0 {
		switch {
		case p.cut:
			r.decCut = true
		case p.format == "ddb" || p.format == "os2" || p.format == "":
			r.unsupported++
		case !r.cfg.Decode.Take(int64(len(p.data))):
			r.decCut = true
		case p.format == "dib":
			if bmp := dibToBMP(p.data); bmp != nil {
				img.Data = bmp
			} else {
				r.unsupported++
			}
		default:
			img.Data = p.data
		}
	}
	b := gofastcore.Block{Kind: gofastcore.KindImage, Text: cleanText(p.alt), Image: img, Loc: r.groupLoc(p.at)}
	if r.obj != nil {
		// The picture an object shows (its \result): it names the
		// object's document once that is known (linkObjectPictures).
		b.Attrs = map[string]string{objectAttr: strconv.Itoa(r.obj.id)}
	}
	if b.Text != "" {
		r.cutBuf(atBody, altCut, p.altBuf)
	}
	if r.shape != nil && !r.inShapeBox() {
		r.holdBlock(&b)
		r.shape.images = append(r.shape.images, b)
		return
	}
	r.deliver(r.top().flow, b)
}

func pngSize(b []byte) (int, int) {
	if len(b) < 24 || !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) || string(b[12:16]) != "IHDR" {
		return 0, 0
	}
	w, h := binary.BigEndian.Uint32(b[16:20]), binary.BigEndian.Uint32(b[20:24])
	if w > 1<<31-1 || h > 1<<31-1 { // past the largest the PNG specification allows
		return 0, 0
	}
	return int(w), int(h)
}

func jpegSize(b []byte) (int, int) {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 0, 0
	}
	i := 2
	for i+9 < len(b) {
		if b[i] != 0xFF {
			return 0, 0
		}
		m := b[i+1]
		if m == 0xFF {
			i++
			continue
		}
		l := int(binary.BigEndian.Uint16(b[i+2 : i+4]))
		if m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC {
			h, w := binary.BigEndian.Uint16(b[i+5:i+7]), binary.BigEndian.Uint16(b[i+7:i+9])
			return int(w), int(h)
		}
		if l < 2 {
			return 0, 0
		}
		i += 2 + l
	}
	return 0, 0
}

// dibToBMP puts the file header of a BMP file in front of a device
// independent bitmap, which is what \dibitmap holds.
func dibToBMP(dib []byte) []byte {
	if len(dib) < 40 {
		return nil
	}
	size := binary.LittleEndian.Uint32(dib[0:4])
	if size < 12 || int64(size) > int64(len(dib)) {
		return nil
	}
	var bits, colors, compression uint32
	if size == 12 {
		bits = uint32(binary.LittleEndian.Uint16(dib[10:12]))
	} else {
		bits = uint32(binary.LittleEndian.Uint16(dib[14:16]))
		compression = binary.LittleEndian.Uint32(dib[16:20])
		colors = binary.LittleEndian.Uint32(dib[32:36])
	}
	if colors == 0 && bits <= 8 {
		colors = 1 << bits
	}
	entry := uint32(4)
	if size == 12 {
		entry = 3
	}
	off := 14 + size + colors*entry
	if size == 40 && (compression == 3 || compression == 6) {
		off += 12
	}
	if int64(off)-14 > int64(len(dib)) {
		return nil
	}
	out := make([]byte, 14, 14+len(dib))
	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(14+len(dib)))
	binary.LittleEndian.PutUint32(out[10:14], off)
	return append(out, dib...)
}

// Embedded objects.

type object struct {
	id    int // from 1, in the order the objects begin (objectAttr)
	kind  string
	class *strbuf
	name  *strbuf
	data  []byte
	keep  int64
	n     int64
	half  byte
	odd   bool
	cut   bool
	read  bool
}

func (r *reader) openObject(g *group) {
	r.objects++
	o := &object{id: r.objects, class: newBuf(256), name: newBuf(1024)}
	prev := r.obj
	r.obj = o
	at := g.at
	g.onClose = func() {
		r.obj = prev
		r.endObject(o, r.groupLoc(at)) // its group, closing now
	}
}

func (o *object) start(r *reader) {
	o.read = true
	o.keep = max(r.cfg.Decode.Left(), 0)
}

func (o *object) room() int64 { return max(o.keep-int64(len(o.data)), 0) }

func (o *object) hex(data []byte) {
	n, cut := hexData(data, &o.data, o.keep, &o.half, &o.odd)
	o.n += n
	o.cut = o.cut || cut
}

func (o *object) raw(data []byte, n int64) {
	room := o.room()
	if int64(len(data)) > room {
		data = data[:room]
	}
	o.data = append(o.data, data...)
	o.n += n
	if n > int64(len(data)) {
		o.cut = true
	}
}

func (r *reader) endObject(o *object, loc gofastcore.Location) {
	class := cleanText(o.class.String())
	name := cleanText(o.name.String())
	switch o.kind {
	case "objlink", "objautlink":
		r.external++
		// The fields whose results show it are one place with it.
		r.linkedInFields(false)
	case "objocx":
		r.activeX++
	}
	// The cut of a name is reported only where that name is the
	// child's: a Package's label replaces both.
	fromName := name != "" || o.name.full
	nameCut := func() {
		if fromName {
			r.cutBuf(atDoc, "embedded object names (\\objname) are cut at", o.name)
		} else {
			r.cutBuf(atDoc, "embedded object classes (\\objclass) are cut at", o.class)
		}
	}
	if name == "" {
		name = class
	}
	if o.kind == "objlink" || o.kind == "objautlink" || !o.read || len(o.data) == 0 {
		nameCut()
		r.addChild(o, r.opts.ExtractChild(r.ctx, name, mimeOfClass(class), nil, 0), loc)
		return
	}
	if o.cut || !r.cfg.Decode.Take(int64(len(o.data))) {
		nameCut()
		r.decCut = true
		r.addChild(o, r.opts.ExtractChild(r.ctx, name, mimeOfClass(class), nil, o.n), loc)
		return
	}
	file, fileName, mime, what := r.unwrap(o.data, class, name)
	switch what {
	case objEquation:
		// An equation of Equation Editor or MathType: no extractor reads
		// it, so it is counted as an equation, as go-fast-msbin counts
		// one, and not handed on. Its \result, the picture of it, is read
		// as content.
		r.unread[[2]string{"equation", "equations"}]++
		return
	case objLink:
		// An embedded object that is a link to a file outside, by its
		// own flag: counted, and listed without being read.
		r.external++
		r.linkedInFields(false)
		nameCut()
		r.addChild(o, r.opts.ExtractChild(r.ctx, name, mime, nil, 0), loc)
		return
	case objPackaged:
		// The packaged file's own label names it.
		if fileName == "" {
			nameCut()
			fileName = name
		}
	default:
		nameCut()
	}
	// file is the object's own: o.data, which \objdata was decoded into
	// for this object alone, a slice of it, or what oleobject reads out
	// of it; nothing writes into it again.
	r.addChild(o, r.opts.ExtractChild(r.ctx, fileName, mime, gofastcore.OwnedBytes(file), int64(len(file))), loc)
}

// linkedInFields marks the fields whose results are being read as showing
// a linked object, or with picture a picture linked to a file: such a
// field is one place with what it shows (core's README,
// input.external_reference).
func (r *reader) linkedInFields(picture bool) {
	for _, f := range r.fields {
		if !f.inResult {
			continue
		}
		if picture {
			f.pictured = true
		} else {
			f.linked = true
		}
	}
}

// What the data of an embedded object holds, as unwrap finds it.
const (
	objFile     = iota // a file, handed on
	objPackaged        // a file the object packager wrapped, with its label
	objEquation        // an equation, counted and not handed on
	objLink            // a link to a file outside, by the object's flag
)

// unwrap takes the file out of the data of an embedded object (\objdata),
// an OLE 1.0 object, with go-fast-core's oleobject, as go-fast-msbin and
// go-fast-ooxml take it out of theirs: the file a Package wraps, with its
// label; the file in a stream of an OLE2 object's compound file (an Office
// Open XML package, what the program wrote, a PDF), or the compound
// document itself, a Word, Excel or PowerPoint document named with its
// extension. mime is the media type the object's class or the file's
// contents give, and empty where neither says. Data not in the form of
// OLE 1.0 is handed on whole, as the file says nothing more of it.
func (r *reader) unwrap(data []byte, class, name string) (file []byte, fileName, mime string, what int) {
	ole1Class, native, ok := oleobject.OLE1(data)
	if !ok {
		return data, name, sniffMIME(data), objFile
	}
	if ole1Class != "" {
		class = ole1Class
	}
	switch {
	case oleobject.EquationClass(class):
		return nil, "", "", objEquation
	case strings.EqualFold(class, "Package"):
		label, f, cut, ok := oleobject.Unpackage(native)
		if !ok {
			return native, name, sniffMIME(native), objFile
		}
		if cut {
			r.cutItems(atDoc, "embedded file labels (Package) are cut at %d bytes", clean.MaxLabel)
		}
		return f, label, sniffMIME(f), objPackaged
	}
	cf, err := cfb.Open(bytes.NewReader(native), int64(len(native)))
	if err != nil {
		// The native data of a program that does not store in compound
		// files.
		return native, name, mimeOr(mimeOfClass(class), sniffMIME(native)), objFile
	}
	obj := oleobject.Inspect(cf, name)
	switch {
	case obj.Kind == oleobject.Equation:
		return nil, "", "", objEquation
	case obj.Link:
		return nil, "", mimeOr(mimeOfClass(class), obj.MIME), objLink
	}
	fileName, f, cut, err := obj.Read(cf, int64(len(native)))
	switch {
	case errors.Is(err, oleobject.ErrWhole):
		// A compound document: the native data is the file.
		return native, obj.Name, mimeOr(obj.MIME, mimeOfClass(class)), objFile
	case err != nil && len(f) == 0:
		// Nothing could be read of the stream: the compound file is
		// handed on as it is.
		r.damagedObjects++
		return native, name, mimeOr(mimeOfClass(class), "application/x-ole-storage"), objFile
	case err != nil:
		// What was read before the damage is handed on.
		r.damagedObjects++
	}
	if obj.Kind == oleobject.Native && fileName != obj.Name {
		// A file the packager wrapped in an OLE2 object, with its label.
		if cut {
			r.cutItems(atDoc, "embedded file labels (Package) are cut at %d bytes", clean.MaxLabel)
		}
		return f, fileName, sniffMIME(f), objPackaged
	}
	if m := mimeOfClass(class); m != "" {
		return f, withExtension(fileName, class), m, objFile
	}
	return f, fileName, sniffMIME(f), objFile
}

func mimeOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// classFile gives the extension and the media type of the file an object
// of a class holds in its Package stream, an Office Open XML package, or
// in its CONTENTS stream: the classes of Office 2007 and later and of
// Acrobat. The classes of Word, Excel and PowerPoint 97-2003 store
// compound documents, whose type oleobject reads from their streams.
var classFile = map[string][2]string{
	"word.document.12":                 {"docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
	"word.documentmacroenabled.12":     {"docm", "application/vnd.ms-word.document.macroEnabled.12"},
	"word.template.12":                 {"dotx", "application/vnd.openxmlformats-officedocument.wordprocessingml.template"},
	"word.templatemacroenabled.12":     {"dotm", "application/vnd.ms-word.template.macroEnabled.12"},
	"excel.sheet.12":                   {"xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	"excel.sheetmacroenabled.12":       {"xlsm", "application/vnd.ms-excel.sheet.macroEnabled.12"},
	"excel.sheetbinarymacroenabled.12": {"xlsb", "application/vnd.ms-excel.sheet.binary.macroEnabled.12"},
	"excel.chart.12":                   {"xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	"powerpoint.show.12":               {"pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
	"powerpoint.showmacroenabled.12":   {"pptm", "application/vnd.ms-powerpoint.presentation.macroEnabled.12"},
	"powerpoint.slide.12":              {"pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
	"powerpoint.slidemacroenabled.12":  {"pptm", "application/vnd.ms-powerpoint.presentation.macroEnabled.12"},
	"acroexch.document":                {"pdf", "application/pdf"},
	"acroexch.document.7":              {"pdf", "application/pdf"},
	"acroexch.document.11":             {"pdf", "application/pdf"},
	"acroexch.document.dc":             {"pdf", "application/pdf"},
}

// mimeOfClass is the media type classFile gives an object's class, or
// empty.
func mimeOfClass(class string) string { return classFile[strings.ToLower(class)][1] }

// withExtension names the file of an object of a class that classFile
// knows with the extension of its format, as oleobject names a Word,
// Excel or PowerPoint 97-2003 document: Excel.Sheet.12 gives
// "Excel.Sheet.12.xlsx". A name that has the extension already is kept.
func withExtension(name, class string) string {
	ext := classFile[strings.ToLower(class)][0]
	if ext == "" || strings.HasSuffix(strings.ToLower(name), "."+ext) {
		return name
	}
	return name + "." + ext
}

// sniffMIME gives the media type of a file whose first bytes say it
// beyond doubt: a PDF, an RTF document, a compound file. A zip archive
// is not named: it may be any of the Office Open XML or OpenDocument
// formats, or none.
func sniffMIME(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return "application/pdf"
	case bytes.HasPrefix(b, []byte(`{\rtf`)):
		return "application/rtf"
	case bytes.HasPrefix(b, []byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1")):
		return "application/x-ole-storage"
	}
	return ""
}

// addChild adds an embedded document, which stands in the body where its
// group is in the file (Source.Origin).
func (r *reader) addChild(o *object, d *gofastcore.Document, loc gofastcore.Location) {
	if d != nil && d.Source.Origin == nil {
		d.Source.Origin = &gofastcore.ChildPlace{Part: r.part.Number, Loc: loc}
	}
	r.doc.Children = append(r.doc.Children, d)
	if d != nil {
		if r.objChild == nil {
			r.objChild = map[int]int{}
		}
		r.objChild[o.id] = r.cfg.ChildrenBefore + len(r.doc.Children) // from 1, as AttrChild
	}
}

// objectAttr is the key, never written out, by which the picture of an
// object waits for the number of the object's document.
const objectAttr = "\x00object"

// linkObjectPictures gives each picture an object shows the number of
// the object's document among the children (gofastcore.AttrChild), and
// takes the waiting key away from every picture.
func (r *reader) linkObjectPictures(blocks []gofastcore.Block) {
	for i := range blocks {
		b := &blocks[i]
		v, ok := b.Attrs[objectAttr]
		if !ok {
			continue
		}
		delete(b.Attrs, objectAttr)
		if id, err := strconv.Atoi(v); err == nil {
			if n, ok := r.objChild[id]; ok {
				b.Attrs[gofastcore.AttrChild] = strconv.Itoa(n)
			}
		}
		if len(b.Attrs) == 0 {
			b.Attrs = nil
		}
	}
}
