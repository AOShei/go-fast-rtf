// Package reader reads the tokens of an RTF file into the shared document
// model: the group stack with its character and paragraph properties, the
// destinations, and what each one becomes.
package reader

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/numbering"
	"github.com/go-fast-docs/go-fast-core/symbol"
	"github.com/go-fast-docs/go-fast-rtf/internal/token"
)

// Config is what the reader is told besides the input.
type Config struct {
	Opts          *gofastcore.Options
	MaxGroupDepth int // groups nested deeper are skipped
	Decode        *gofastcore.DecodeBudget
	Text          *gofastcore.TextBudget
	// DropBody: the body gives no blocks, because the document's content
	// was read another way (the HTML it encapsulates).
	DropBody bool
	// Base is where the stream begins in the file: blocks' offsets are in
	// the file's bytes.
	Base int64
	// ChildrenBefore is the number of children the caller puts before the
	// document's own (the HTML a \fromhtml1 document encapsulates), so
	// that an object's picture numbers its document among them all.
	ChildrenBefore int
}

// chr holds the character properties.
type chr struct {
	font             int32
	hidden           bool // \v
	deleted          bool
	bold, italic, ul bool
	strike, sup, sub bool
	revDel, dttmDel  int32
}

// para holds the paragraph properties.
type para struct {
	style   int32
	outline int32 // -1 none
	ls      int32
	ilvl    int32
	itap    int32
	intbl   bool
}

// dest says what kind of destination a group is, where that matters to
// how its control words and text are read.
type dest uint8

const (
	dBody dest = iota
	dFontTbl
	dColorTbl
	dStyleSheet
	dListTable
	dListOverrideTable
	dInfo
	dDate
	dRevTbl
	dPict
	dObjData
	dWords // control words are read, text is not
	dUserProps
	dDocVar
	dLevelText // \leveltext: its bytes and characters are the label's template
)

// group is the state a group saves and restores.
type group struct {
	c       chr
	p       para
	uc      int32
	dest    dest
	flow    *flow   // paragraph-structured sink, or nil
	buf     *strbuf // plain-text sink, or nil
	href    string  // link of the field result being read
	star    bool    // the group began with \*
	first   bool    // no control word has been read in the group yet
	onClose func()
	uprSkip bool      // the next child group is the ANSI half of \upr
	nest    bool      // inside \nesttableprops
	style   *style    // the style being defined, in the style sheet
	kids    []*strbuf // where the text of the next child groups goes
	kidN    int
	// facingp (a document property) and titlepg (a section property), as
	// groups scope them: a \sectd in a header's text resets them only
	// there.
	facingp, titlepg bool
	// at is where the group's opening brace is in the file.
	at int64
}

// strbuf collects plain text up to a bound. A buffer of limit 0 takes
// nothing: it is where text that is not kept goes.
type strbuf struct {
	b     []byte
	limit int
	full  bool  // text was left out at the bound
	lost  int64 // the bytes of UTF-8 left out
}

func newBuf(limit int) *strbuf { return &strbuf{limit: limit} }

// addRune appends r if it fits in the bound. Once a rune does not fit,
// none after it is taken either: the text is cut there.
func (s *strbuf) addRune(r rune) {
	n := runeBytes(r)
	if s.full || len(s.b)+n > s.limit {
		s.full = true
		s.lost += int64(n)
		return
	}
	s.b = appendRune(s.b, r)
}

// addRun appends a run of characters, in UTF-8, as addRune would one
// character at a time: the characters that fit in the bound are taken,
// and the text is cut before the first that does not. A run has no
// ligature (see plainRune), so each character takes the bytes it has.
func (s *strbuf) addRun(t []byte) {
	if !s.full {
		room := max(s.limit-len(s.b), 0)
		if len(t) <= room {
			s.b = append(s.b, t...)
			return
		}
		n := room
		for n > 0 && !utf8.RuneStart(t[n]) {
			n--
		}
		s.b = append(s.b, t[:n]...)
		t = t[n:]
		s.full = true
	}
	s.lost += int64(len(t))
}

// runeBytes is the number of bytes appendRune writes for c.
func runeBytes(c rune) int {
	if l := gofastcore.Ligature(c); l != "" {
		return len(l)
	}
	if n := utf8.RuneLen(c); n > 0 {
		return n
	}
	return utf8.RuneLen(utf8.RuneError) // what an invalid rune is written as
}

func (s *strbuf) String() string { return string(s.b) }

type font struct {
	cp  int
	cpg int // set by \cpg, which wins over \fcharset
	// sym is the symbol font its name names (Symbol, Wingdings,
	// Webdings), whose codes are translated to Unicode by core's symbol,
	// as go-fast-ooxml and go-fast-msbin translate them; symbol.None for
	// any other.
	sym symbol.Font
}

// maxFontName bounds the name of a font that is read: it is used only to
// know a symbol font, and none is longer.
const maxFontName = 64

type style struct {
	num     int32
	name    *strbuf
	outline int32
	basedOn int32
	// What the style declares (styleKind), worked out once: kinded says
	// it has been.
	kinded bool
	role   uint8
	level  int
	char   bool // a character, section or table style, not a paragraph style
	cs     bool // a character style
	// The character formatting the style sets: has says which of the
	// properties (propHidden, propBold, ...) it sets, on to what; vert is
	// its \super, \sub or \nosupersub (vertUnset where it sets none).
	has, on uint8
	vert    int8
}

type reader struct {
	// objects counts the objects begun (object.id), and objChild gives
	// each one's document number among the children (linkObjectPictures).
	objects  int
	objChild map[int]int
	ctx      context.Context
	cfg      Config
	// tokFrom and tokTo are where the token being read begins and ends in
	// the file: a paragraph's place runs from the token that gives it its
	// first character to the end of the one that ends it.
	tokFrom, tokTo int64
	opts           *gofastcore.Options
	lex            *token.Lexer
	doc            *gofastcore.Document
	part           *gofastcore.Part
	store          *gofastcore.Part

	stack []group
	skip  int // groups being skipped, when above zero
	// firstWord: the control word being read is the first of its group
	firstWord bool

	body *flow

	ansicpg int
	deff    int32
	fonts   map[int32]font
	// fontDropped: the font table entry being read names a font past
	// maxDefs; it is counted when the entry's group ends.
	fontDropped bool
	curFont     int32 // font being defined in the font table
	// fontGen counts the changes to the font table and the document's
	// code page; fontInfo keeps what it gave for cacheFont until it
	// changes.
	fontGen, cacheGen uint32
	cacheFont         int32
	cacheCP           int
	cacheSym          symbol.Font
	fontName          []byte           // the name of the font being defined, up to maxFontName
	styles            map[int32]*style // paragraph styles (and section and table styles)
	cstyles           map[int32]*style // character styles
	// numbering holds the lists by their \listid and the overrides by
	// their \ls; num counts the labels.
	lists *numbering.Lists
	num   numbering.Counter
	revs  []string
	lang  int32

	form        *formField
	curList     *listDef
	curOverride *overrideDef
	curLevel    *numbering.Level // the level being defined
	curRaw      *levelRaw        // and what this library keeps of it
	levelText   *levelRaw        // the level whose \leveltext is being read
	props       [][2]*strbuf
	propDropped bool        // the custom property being read is past maxStoredItems
	docvars     [][2]string // text, name
	userprops   [][2]string
	unsupported int
	// endAt is the offset just after the document's closing brace;
	// trailingData says that more than white space follows it.
	endAt        int64
	trailingData bool

	dec charset.PageDecoder
	// inRun says a run of characters is being gathered (see emitChar):
	// its first is put, and pend holds the rest, in UTF-8, until putRun.
	inRun    bool
	pend     []byte
	pend0    [256]byte // pend's first store, which most runs fit in
	ucLeft   int32
	hiSurr   rune
	unmapped map[int]int // replacements by code page; see miss
	// unmappedMore counts the replacements in code pages met once
	// unmapped held maxCodePages of them.
	unmappedMore int
	removed      int

	fields           []*field
	shape            *shape
	pict             *pict
	sp               *spState
	obj              *object
	date             *dateBuf
	atnAuthor, atnID string
	// the buffers atnAuthor and atnID were read from, to report a cut
	atnAuthorCut, atnIDCut *strbuf
	ftnNum, endNum         int
	ftnFmt, endFmt         string

	// counts for warnings
	deleted, inserted int
	clamped           int
	external          int
	// damagedObjects counts the embedded objects whose file could not be
	// read to its end.
	damagedObjects int
	// dde counts DDE and DDEAUTO fields, activeX ActiveX controls
	// (\objocx): what asks another program to run; formMacros the form
	// fields that name a macro to run on entry or exit (\ffentrymcr,
	// \ffexitmcr); macroButtons MACROBUTTON fields, which run a macro when
	// clicked (both fields that run a macro);
	// scriptLinks HYPERLINK fields whose address runs a script.
	dde, activeX    int
	formMacros      int
	macroButtons    int
	scriptLinks     int
	printFields     int               // PRINT fields, which send code to the printer
	unread          map[[2]string]int // by the names of one and several
	sawImage        bool
	pictN           int
	textCut, decCut bool
	storeCut        bool // the text limit was reached in the stored data; no more is added
	// held is the cost of the blocks and table rows read but not yet
	// added, since the last paragraph of the body ended; stop is set when
	// it would not fit the text budget, and reading ends there.
	held      int
	stop      bool
	depthCut  bool
	repaired  string
	delivered map[string]bool
	// cuts are the fixed bounds of this library that left content out,
	// each reported once, on the part that lost it.
	cuts []capCut

	// The running headers and footers, each text once (furniture), and
	// the settings that switch some off.
	headers, footers []gofastcore.Block
	furnished        map[furnitureKey]*furnished

	// code builds the text of the run of code paragraphs that ends the
	// body at block codeAt (joinCode).
	code   strings.Builder
	codeAt int

	// metadata being read
	info      map[string]*strbuf
	dates     map[string]*dateBuf
	generator *strbuf
	trailing  *strbuf
	ended     bool
}

// Read reads an RTF stream into a document. The stream must begin with
// "{\rtf"; the caller has checked that.
func Read(ctx context.Context, src io.Reader, cfg Config) (*gofastcore.Document, error) {
	r := &reader{
		ctx: ctx, cfg: cfg, opts: cfg.Opts,
		lex:       token.New(src),
		doc:       gofastcore.New("rtf"),
		part:      &gofastcore.Part{Kind: gofastcore.PartBody, Number: 1},
		store:     &gofastcore.Part{Kind: gofastcore.PartStored, Number: 2},
		ansicpg:   1252,
		fontGen:   1,
		fonts:     map[int32]font{},
		styles:    map[int32]*style{},
		cstyles:   map[int32]*style{},
		lists:     numbering.New(),
		unmapped:  map[int]int{},
		unread:    map[[2]string]int{},
		delivered: map[string]bool{},
		info:      map[string]*strbuf{},
		dates:     map[string]*dateBuf{},
		ftnFmt:    "arabic", endFmt: "roman",
	}
	if r.opts == nil {
		r.opts = &gofastcore.Options{}
	}
	r.body = &flow{r: r, kind: flowBody}
	r.pend = r.pend0[:0]
	defer r.lex.Release()
	if err := r.run(); err != nil {
		return nil, err
	}
	r.finish()
	return r.doc, nil
}

func defaultChr() chr { return chr{} }

func defaultPara() para { return para{outline: -1} }

func (r *reader) top() *group { return &r.stack[len(r.stack)-1] }

func (r *reader) run() error {
	n := 0
	var t token.Token
	for {
		// A run of characters is put before the token after it is read
		// when the text could reach the limit with it, as each character
		// put on its own would: reading stops at the end of the token
		// where the text is cut.
		if r.inRun && (r.textCut || r.stop || r.runMayCut()) {
			r.putRun()
		}
		if r.textCut || r.stop {
			break
		}
		if n++; n&4095 == 0 {
			if err := r.ctx.Err(); err != nil {
				return err
			}
		}
		r.lex.KeepBin = r.keepBin()
		r.lex.Next(&t)
		r.tokFrom, r.tokTo = r.cfg.Base+r.lex.Start, r.cfg.Base+r.lex.Read
		if r.inRun && t.Kind != token.Text && t.Kind != token.Hex {
			// Text and \'hh escapes are gathered across tokens; any other
			// token puts the run first.
			r.putRun()
		}
		if t.Kind == token.EOF {
			break
		}
		if r.skip > 0 {
			switch t.Kind {
			case token.Open:
				r.skip++
			case token.Close:
				r.skip--
			}
			continue
		}
		if r.ended {
			r.afterEnd(&t)
			continue
		}
		switch t.Kind {
		case token.Open:
			r.open()
		case token.Close:
			r.close()
		case token.Word:
			r.word(&t)
		case token.Symbol:
			r.symbol(t.Sym)
		case token.Text:
			r.text(t.Data)
		case token.Hex:
			r.hex(t.Sym)
		case token.Bin:
			r.bin(&t)
		}
	}
	if err := r.lex.Err(); err != nil && r.lex.Read == 0 {
		return err
	}
	if !r.ended && !r.textCut && !r.stop {
		depth := len(r.stack) + r.skip
		r.repaired = fmt.Sprintf("the file ends inside %d groups; it was read as far as it goes", depth)
		r.skip = 0
		for len(r.stack) > 0 {
			r.close()
		}
	}
	return nil
}

// keepBin is how many bytes of the data of a \binN to keep.
func (r *reader) keepBin() int64 {
	if r.skip > 0 || len(r.stack) == 0 {
		return 0
	}
	switch r.top().dest {
	case dPict:
		if p := r.pict; p != nil {
			return p.room()
		}
	case dObjData:
		if o := r.obj; o != nil {
			return o.room()
		}
	}
	return 0
}

// open begins a group.
// groupLoc is the place in the file of the group that opened at, up to
// the end of the token being read (its closing brace, when it closes).
func (r *reader) groupLoc(at int64) gofastcore.Location {
	return gofastcore.Location{Offset: at, Length: max(r.tokTo-at, 1)}
}

func (r *reader) open() {
	r.flushBytes()
	r.ucLeft = 0
	if len(r.stack) == 0 {
		g := group{c: defaultChr(), p: defaultPara(), uc: 1, flow: r.body, first: true, at: r.tokFrom}
		r.stack = append(r.stack, g)
		return
	}
	parent := r.top()
	if parent.uprSkip {
		parent.uprSkip = false
		r.skip = 1
		return
	}
	if len(r.stack) >= r.cfg.MaxGroupDepth {
		r.depthCut = true
		r.skip = 1
		return
	}
	g := *parent
	g.onClose, g.star, g.first, g.uprSkip, g.kids, g.kidN = nil, false, true, false, nil, 0
	g.at = r.tokFrom
	switch {
	case parent.kids != nil:
		if parent.kidN < len(parent.kids) {
			g.buf, g.dest = parent.kids[parent.kidN], dBody
			parent.kidN++
		} else {
			g.buf = newBuf(0)
		}
	case parent.dest == dStyleSheet && parent.style == nil:
		st := &style{outline: -1, basedOn: -1, name: newBuf(512)}
		g.style, g.buf = st, st.name
		g.onClose = func() {
			table := r.styles
			if st.cs {
				table = r.cstyles
			}
			_, dup := table[st.num]
			switch {
			case !dup && len(table) >= maxDefs:
				r.cutItems(atBody, "styles past %d in the style sheet were not read; text in them takes no heading level or hidden property from them", maxDefs)
			case st.cs || !dup || !st.char:
				table[st.num] = st
			}
		}
	case parent.dest == dRevTbl && parent.buf == nil:
		b := newBuf(512)
		g.buf = b
		g.onClose = func() {
			if len(r.revs) < maxRevs {
				r.revs = append(r.revs, strings.TrimSuffix(cleanText(b.String()), ";"))
				r.cutBuf(atBody, "revision table entries (author names) are cut at", b)
			} else {
				r.cutItems(atBody, "revision table entries (author names) past %d were not read", maxRevs)
			}
		}
	}
	r.stack = append(r.stack, g)
}

// maxDefs bounds the fonts, the paragraph styles, the character styles,
// the lists and the list overrides that are kept, each.
const maxDefs = 1 << 16

// fontsCut is what fonts past maxDefs are reported as.
const fontsCut = "fonts past %d in the font table were not read; text in them is decoded in the document's code page"

// maxCodePages bounds the code pages text.unmapped_glyphs counts one by
// one; the rest are counted together.
const maxCodePages = 64

// maxRevs bounds the entries of the revision table that are kept.
const maxRevs = 1 << 14

// close ends a group.
func (r *reader) close() {
	r.flushBytes()
	r.ucLeft = 0
	if len(r.stack) == 0 {
		return
	}
	g := r.top()
	if f := g.onClose; f != nil {
		g.onClose = nil
		f()
	}
	if g.dest == dFontTbl {
		if r.fontDropped {
			r.fontDropped = false
			r.cutItems(atBody, fontsCut, maxDefs)
		}
		r.fontNamed() // an entry that ends without its ";"
	}
	r.stack = r.stack[:len(r.stack)-1]
	if len(r.stack) == 0 {
		r.body.end()
		r.ended, r.endAt = true, r.lex.Read
	}
}

// skipGroup drops the group just begun, and everything in it. A
// destination word that does not begin its group, or that stands in the
// document's own group, is ignored instead.
func (r *reader) skipGroup() {
	if !r.firstWord || len(r.stack) <= 1 {
		return
	}
	r.stack = r.stack[:len(r.stack)-1]
	r.skip = 1
}

// afterEnd reads what follows the closing brace of the document. Its text
// is kept in the stored part, as after_end, with the warning
// input.trailing_data. Only white space, NUL bytes and 0x1A (Ctrl-Z, the
// DOS end-of-file mark) are ignored: when nothing else follows the brace
// there is neither a stored block nor a warning. There is no threshold on
// how much else may follow; any other byte counts.
func (r *reader) afterEnd(t *token.Token) {
	switch t.Kind {
	case token.Text:
		for _, b := range t.Data {
			if b != ' ' && b != '\t' && b != '\r' && b != '\n' && b != 0 && b != 0x1A {
				r.trailingData = true
				break
			}
		}
	case token.Hex:
		r.trailingData = true
	default:
		r.trailingData = true
		return
	}
	if r.trailing == nil {
		r.trailing = newBuf(1 << 20)
	}
	emit := func(c rune, ok bool) {
		if !ok {
			r.miss(r.ansicpg)
		}
		r.trailing.addRune(c)
	}
	if t.Kind == token.Hex {
		r.dec.Byte(r.ansicpg, t.Sym, emit)
		return
	}
	for _, b := range t.Data {
		r.dec.Byte(r.ansicpg, b, emit)
	}
}

// fontNamed ends the name of the font being defined: a symbol font is
// known by its name.
func (r *reader) fontNamed() {
	if len(r.fontName) == 0 {
		return
	}
	if sym := symbol.ByName(string(r.fontName)); sym != symbol.None {
		if f, ok := r.fonts[r.curFont]; ok {
			f.sym = sym
			r.setFont(r.curFont, f)
		}
	}
	r.fontName = r.fontName[:0]
}

// symFont is the symbol font of the current font, or symbol.None.
func (r *reader) symFont() symbol.Font {
	_, sym := r.fontInfo()
	return sym
}

// fontInfo is the code page and the symbol font of the current font. It
// is asked for every run of text and every escape, and the font changes
// far less often: what it was last asked for is kept until the font, the
// font table or the document's code page changes (fontGen).
func (r *reader) fontInfo() (cp int, sym symbol.Font) {
	font := r.top().c.font
	if r.cacheGen != r.fontGen || r.cacheFont != font {
		cp, sym = r.ansicpg, symbol.None
		if f, ok := r.fonts[font]; ok {
			if f.cp != 0 {
				cp = f.cp
			}
			sym = f.sym
		}
		r.cacheFont, r.cacheGen, r.cacheCP, r.cacheSym = font, r.fontGen, cp, sym
	}
	return r.cacheCP, r.cacheSym
}

// setFont changes the font table's entry id.
func (r *reader) setFont(id int32, f font) {
	r.fonts[id] = f
	r.fontGen++
}

// setCodePage changes the document's code page.
func (r *reader) setCodePage(cp int) {
	r.ansicpg = cp
	r.fontGen++
}

// symbolByte gives the character that code b stands for in the symbol
// font sym, or U+FFFD, counted with text.unmapped_glyphs, for a code the
// font gives none.
func (r *reader) symbolByte(sym symbol.Font, b byte) {
	if c, ok := sym.Rune(b); ok {
		r.put(c)
		return
	}
	r.miss(charset.Symbol)
	r.put(unmapped)
}

// codePage is the code page of text in the current font.
func (r *reader) codePage() int {
	cp, _ := r.fontInfo()
	return cp
}

// text reads a run of text bytes.
func (r *reader) text(data []byte) {
	g := r.top()
	switch g.dest {
	case dFontTbl:
		// A font table entry ends with ";", in a group of its own or not.
		end := bytes.IndexByte(data, ';')
		if r.fontDropped && end >= 0 {
			r.fontDropped = false
			r.cutItems(atBody, fontsCut, maxDefs)
		}
		if g.star {
			return // \*\falt and the like: not the font's name
		}
		name := data
		if end >= 0 {
			name = data[:end]
		}
		if room := maxFontName - len(r.fontName); room > 0 {
			r.fontName = append(r.fontName, name[:min(len(name), room)]...)
		}
		if end >= 0 {
			r.fontNamed()
		}
		return
	case dPict:
		if r.pict != nil {
			r.pict.hex(data)
		}
		return
	case dObjData:
		if r.obj != nil {
			r.obj.hex(data)
		}
		return
	case dLevelText:
		if r.ucLeft > 0 {
			n := min(int(r.ucLeft), len(data))
			r.ucLeft -= int32(n)
			data = data[n:]
		}
		for _, b := range data {
			r.levelByte(b)
		}
		return
	case dColorTbl, dListTable, dListOverrideTable, dWords, dRevTbl:
		if g.dest == dRevTbl && g.buf != nil {
			break
		}
		return
	case dStyleSheet:
		if g.buf == nil {
			return
		}
	}
	if r.dropped(g) {
		return
	}
	if r.ucLeft > 0 {
		n := min(int(r.ucLeft), len(data))
		r.ucLeft -= int32(n)
		data = data[n:]
	}
	if len(data) == 0 {
		return
	}
	if sym := r.symFont(); sym != symbol.None {
		// Text typed in a symbol font: each byte is a code of the font.
		r.flushBytes()
		for _, b := range data {
			switch {
			case b == '\t':
				r.put('\t')
			case b < 0x20:
				r.removed++
			default:
				r.symbolByte(sym, b)
			}
		}
		return
	}
	cp := r.codePage()
	emit := func(c rune, ok bool) {
		// Printable ASCII in a run, most text, without the call.
		if c >= ' ' && c < 0x7F && r.inRun && len(r.pend) < cap(r.pend) && ok {
			r.pend = append(r.pend, byte(c))
			return
		}
		r.emitChar(c, ok, cp)
	}
	for i := 0; i < len(data); {
		b := data[i]
		if b >= ' ' && b < 0x7F && !charByChar && r.dec.ASCII(cp) {
			// A run of printable ASCII that the decoder would give back
			// byte for byte: each byte goes where emit would put it,
			// with no call to Byte, and as much of the run as pend has
			// room for is appended at once.
			j := i + 1
			for j < len(data) && data[j] >= ' ' && data[j] < 0x7F {
				j++
			}
			for i < j {
				if r.inRun && len(r.pend) < cap(r.pend) {
					n := min(j-i, cap(r.pend)-len(r.pend))
					r.pend = append(r.pend, data[i:i+n]...)
					i += n
					continue
				}
				r.emitChar(rune(data[i]), true, cp)
				i++
			}
			continue
		}
		i++
		if b == '\t' {
			r.flushBytes()
			r.put('\t')
			continue
		}
		if b < 0x20 {
			r.removed++
			continue
		}
		r.dec.Byte(cp, b, emit)
	}
}

// charByChar, set by a test, makes emitChar put one character at a time,
// as the reader did before it gathered runs, and text give every byte to
// the decoder, as it did before it took runs of ASCII as they are
// (TestRunsAsCharacters).
var charByChar bool

// maxRun bounds the bytes of a run held before they are put: pend's
// store once runs outgrow pend0.
const maxRun = 4096

// emitChar puts a character the code-page decoder gives, of text or of a
// \'hh escape. Most text is characters put as they are (plainRune): a
// run of them, across the tokens of text and escapes that follow one
// another, is put at once. In a paragraph the first is put on its own,
// which settles the paragraph and the span as each character would; the
// rest are gathered in r.pend and put by putRun, before any other
// character is put and before any token but text and escapes is read
// (run). So the characters keep their order and go where they would have
// gone. For a stored string (a group's buf), the run is gathered whole.
func (r *reader) emitChar(c rune, ok bool, cp int) {
	if !ok || !plainRune(c) || charByChar {
		if !ok {
			r.miss(cp)
		}
		r.put(c)
		return
	}
	if !r.inRun {
		if r.top().buf == nil {
			r.put(c) // the first of the run, on its own
			r.inRun = true
			return
		}
		if r.hiSurr != 0 {
			r.hiSurr = 0
			r.put1(unmapped)
		}
		r.inRun = true
	} else if cap(r.pend)-len(r.pend) < utf8.UTFMax {
		if cap(r.pend) >= maxRun {
			r.putRun()
			r.inRun = true // the character is still in the run
		} else {
			// Past pend0, a store of maxRun at once.
			r.pend = append(make([]byte, 0, maxRun), r.pend...)
		}
	}
	r.pend = utf8.AppendRune(r.pend, c)
}

// plainRune says whether put1 would add c as it is, and core's blocktext
// write it as it is, one byte of text for each of its bytes: not a
// control character or a soft hyphen (put1), not a ligature (written as
// letters), not a line or paragraph separator (a line end), not white
// space other than a space (held back, see flow.addRun).
func plainRune(c rune) bool {
	if c < 0x7F {
		return c >= ' '
	}
	return c >= 0xA0 && c != 0xAD && c != 0x2028 && c != 0x2029 &&
		(c < 0xFB00 || c > 0xFB06) && (c < 0xD800 || c >= 0xE000) && c <= 0x10FFFF
}

// putRun puts the characters of the run gathered (in a paragraph, those
// after its first), as put would one at a time, and ends the run.
func (r *reader) putRun() {
	r.inRun = false
	s := r.pend
	if len(s) == 0 {
		return
	}
	r.pend = s[:0]
	g := r.top()
	if g.buf != nil {
		g.buf.addRun(s)
		return
	}
	if g.flow == nil || g.dest != dBody || r.cfg.DropBody {
		return
	}
	g.flow.addRun(s, g)
}

// runMayCut says whether the run gathered could take the text past the
// limit, when put: a run puts no more bytes in the paragraph's text than
// it has (see plainRune).
func (r *reader) runMayCut() bool {
	g := r.top()
	if g.buf != nil || g.flow == nil || g.dest != dBody || r.cfg.DropBody || g.c.deleted {
		return false
	}
	return int64(g.flow.t.Len()+len(r.pend)) > r.cfg.Text.Left()
}

// dropped says that text read in g is not kept: the body gives no
// blocks, and g is body text.
func (r *reader) dropped(g *group) bool {
	return r.cfg.DropBody && g.buf == nil && g.dest == dBody
}

// hex reads \'hh.
func (r *reader) hex(b byte) {
	g := r.top()
	switch g.dest {
	case dPict, dObjData, dColorTbl, dFontTbl, dListTable, dListOverrideTable, dWords:
		return
	case dLevelText:
		if r.ucLeft > 0 {
			r.ucLeft--
			return
		}
		r.levelByte(b)
		return
	}
	if r.dropped(g) {
		return
	}
	if r.ucLeft > 0 {
		r.ucLeft--
		return
	}
	if sym := r.symFont(); sym != symbol.None && b >= 0x20 {
		r.flushBytes()
		r.symbolByte(sym, b)
		return
	}
	cp := r.codePage()
	r.dec.Byte(cp, b, func(c rune, ok bool) { r.emitChar(c, ok, cp) })
}

// flushBytes ends a run of bytes: a lead byte left alone is not decoded.
func (r *reader) flushBytes() {
	if len(r.stack) == 0 {
		return
	}
	r.dec.Flush(func(c rune, ok bool) {
		r.miss(r.codePage())
		r.put(c)
	})
}

// bin reads the data of \binN.
func (r *reader) bin(t *token.Token) {
	if r.ucLeft > 0 {
		r.ucLeft--
		return
	}
	switch r.top().dest {
	case dPict:
		if r.pict != nil {
			r.pict.raw(t.Data, t.BinLen)
		}
	case dObjData:
		if r.obj != nil {
			r.obj.raw(t.Data, t.BinLen)
		}
	}
}

// put sends one character to where the current group's text goes, after
// the run being gathered (emitChar).
func (r *reader) put(c rune) {
	if r.inRun {
		r.putRun()
	}
	if r.hiSurr != 0 {
		r.hiSurr = 0
		r.put1(unmapped)
	}
	r.put1(c)
}

func (r *reader) put1(c rune) {
	if r.inRun {
		r.putRun()
	}
	if c < 0x20 && c != '\t' && c != '\n' || c >= 0x7F && c < 0xA0 {
		r.removed++
		return
	}
	if c == 0xAD { // soft hyphen: shown only where a line breaks
		return
	}
	g := r.top()
	if g.buf != nil {
		g.buf.addRune(c)
		return
	}
	if g.flow == nil || g.dest != dBody || r.cfg.DropBody {
		return
	}
	g.flow.add(c, g)
}

// unicode reads \uN.
func (r *reader) unicode(v int32) {
	c := rune(v)
	if c < 0 {
		c += 65536
	}
	r.flushBytes()
	r.ucLeft = r.top().uc
	if r.top().dest == dLevelText {
		r.levelRune(c)
		return
	}
	switch {
	case c >= 0xD800 && c < 0xDC00:
		if r.hiSurr != 0 {
			r.put1(unmapped)
		}
		r.hiSurr = c
		return
	case c >= 0xDC00 && c < 0xE000:
		if r.hiSurr != 0 {
			hi := r.hiSurr
			r.hiSurr = 0
			r.put1((hi-0xD800)<<10 | (c - 0xDC00) + 0x10000)
			return
		}
		r.put1(unmapped)
		r.miss(-1)
		return
	case c > 0x10FFFF:
		c = unmapped
	}
	if sym := r.symFont(); sym != symbol.None {
		// In a symbol font, a character of 0x20 to 0xFF, or of U+F020 to
		// U+F0FF where Word puts the font's codes, is a code of the font.
		if code, ok := symbol.Code(c); ok {
			r.symbolByte(sym, code)
			return
		}
	}
	r.put(c)
}

// symbol reads a control symbol.
func (r *reader) symbol(s byte) {
	if s == '*' {
		r.top().star = true
		return
	}
	r.flushBytes()
	if r.ucLeft > 0 {
		r.ucLeft--
		return
	}
	switch s {
	case '\\', '{', '}':
		g := r.top()
		if g.dest == dBody || g.buf != nil {
			r.put(rune(s))
		}
	case '~':
		r.put(0xA0)
	case '_':
		r.put(0x2011)
	case '-', ':', '|':
	}
	r.top().first = false
}

// finish puts together the document once the input is read.
func (r *reader) finish() {
	r.body.end()
	r.placeFurniture()
	part := r.part
	r.linkObjectPictures(part.Blocks)
	r.metadata()
	hasText, hasImage := false, false
	for i := range part.Blocks {
		switch b := &part.Blocks[i]; {
		case b.Kind == gofastcore.KindImage:
			hasImage = true
		case b.Text != "" || b.Table != nil:
			hasText = true
		}
	}
	if r.repaired != "" {
		r.doc.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired, r.repaired)
	}
	if r.textCut || r.stop {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.TextLimitMessage("the document is cut off there"))
	}
	if r.decCut {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.DecodeLimitMessage("pictures past it have no data, and embedded objects past it are listed and not read"))
	}
	if r.depthCut {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf("groups nested deeper than %d levels were not read", r.cfg.MaxGroupDepth))
	}
	if !r.cfg.DropBody { // else the body's blocks are the HTML's
		r.cutWarnings(atBody, part.Warn)
	}
	if !hasText {
		switch {
		case hasImage || r.sawImage:
			part.Warn(gofastcore.SeverityWarning, gofastcore.WarnPartImageOnly, "")
		default:
			part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "")
		}
	}
	if r.inserted+r.deleted > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextTrackedChanges,
			trackedMessage(r.inserted, r.deleted))
	}
	if r.removed > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, controlsMessage(r.removed))
	}
	r.unmappedWarnings(part)
	if r.unsupported > 0 {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnImageUnsupportedEncoding,
			strconv.Itoa(r.unsupported)+" pictures in a device-dependent bitmap, OS/2 metafile or unnamed format have no data")
	}
	if r.clamped > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnHeadingLevelClamped, strconv.Itoa(r.clamped)+" headings deeper than level 6")
	}
	if len(r.unread) > 0 {
		// Worded by core, the same in every library: "2 equations".
		items := make([]gofastcore.Unread, 0, len(r.unread))
		for k, n := range r.unread {
			items = append(items, gofastcore.Unread{N: n, One: k[0], Many: k[1]})
		}
		if msg := gofastcore.UnreadContentMessage(items); msg != "" {
			part.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputUnreadContent, msg)
		}
	}
	if r.external > 0 {
		// Worded by core, the same in every library; hyperlinks are not
		// counted (core's README, input.external_reference).
		r.doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputExternalReference, gofastcore.ExternalReferenceMessage(r.external, ""))
	}
	// Worded by core, the same in every library: "1 DDE field; none of it
	// is run".
	if msg := gofastcore.ActiveContentMessage([]gofastcore.Active{
		{N: r.dde, One: "DDE field", Many: "DDE fields"},
		{N: r.activeX, One: "ActiveX control", Many: "ActiveX controls"},
		// Form fields with macros and MACROBUTTON fields, worded as
		// go-fast-msbin and go-fast-ooxml word them, and go-fast-odf a
		// text:execute-macro field.
		{N: r.formMacros + r.macroButtons, One: "field that runs a macro", Many: "fields that run a macro"},
		// Worded as go-fast-html words a link to such an address.
		{N: r.printFields, One: "field that sends code to the printer", Many: "fields that send code to the printer"},
		{N: r.scriptLinks, One: "address that runs a script (javascript:, vbscript:)", Many: "addresses that run a script (javascript:, vbscript:)"},
	}); msg != "" {
		r.doc.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputActiveContent, msg)
	}
	if n := r.damagedObjects; n > 0 {
		msg := "1 embedded object could not be read to its end; what was read of it is handed on"
		if n > 1 {
			msg = strconv.Itoa(n) + " embedded objects could not be read to their end; what was read of them is handed on"
		}
		r.doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged, msg)
	}
	part.Finish()
	r.doc.Parts = append(r.doc.Parts, *part)
	r.storedPart()
	r.cutWarnings(atDoc, r.doc.Warn)
}

// maxListed is how many code pages a text.unmapped_glyphs warning names
// one by one.
const maxListed = 8

// miss counts a U+FFFD given for text in code page cp: -1 for an unpaired
// surrogate, charset.Symbol for a Symbol font. The first maxCodePages
// code pages met are counted one by one, and the two negative values
// always; replacements in the code pages met after them are counted
// together, so that a file switching among many code pages takes no more
// memory.
func (r *reader) miss(cp int) {
	if _, ok := r.unmapped[cp]; ok || cp < 0 || len(r.unmapped) < maxCodePages {
		r.unmapped[cp]++
		return
	}
	r.unmappedMore++
}

// unmappedWarnings gives one text.unmapped_glyphs warning for the part,
// whatever the number of code pages: with one, it says what happened in
// it; with more, it gives the total and says it for each of the first
// maxListed, in the order of their numbers, and counts the rest. With
// more than maxCodePages, the first maxListed are those of the code pages
// counted one by one (see miss), and the rest are at least so many.
func (r *reader) unmappedWarnings(part *gofastcore.Part) {
	if len(r.unmapped) == 0 {
		return
	}
	cps := make([]int, 0, len(r.unmapped))
	for cp := range r.unmapped {
		cps = append(cps, cp)
	}
	sort.Ints(cps)
	if len(cps) == 1 && r.unmappedMore == 0 {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs, unmappedMessage(cps[0], r.unmapped[cps[0]]))
		return
	}
	total, listed := r.unmappedMore, 0
	msgs := make([]string, 0, maxListed)
	for i, cp := range cps {
		n := r.unmapped[cp]
		total += n
		if i < maxListed {
			listed += n
			msgs = append(msgs, unmappedMessage(cp, n))
		}
	}
	msg := fmt.Sprintf("%d characters or bytes in all are U+FFFD: %s", total, strings.Join(msgs, "; "))
	switch more := len(cps) - maxListed; {
	case r.unmappedMore > 0:
		// The code pages past maxCodePages are not told apart: at least
		// one of them was met.
		msg += fmt.Sprintf("; and at least %d more code pages (past the first %d met they are not told apart), with %d more U+FFFD", max(more, 0)+1, maxCodePages, total-listed)
	case more > 0:
		msg += fmt.Sprintf("; and %d more code pages, with %d more U+FFFD", more, total-listed)
	}
	part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs, msg)
}

func unmappedMessage(cp, n int) string {
	switch {
	case cp == -1:
		return fmt.Sprintf("%d unpaired surrogate code units in \\u escapes are U+FFFD", n)
	case cp == charset.Symbol:
		return fmt.Sprintf("%d characters in symbol fonts (Symbol, Wingdings, Webdings, or with \\fcharset2) are U+FFFD", n)
	case doubleByte(cp):
		return fmt.Sprintf("%d characters have no mapping in code page %d, or are a lead byte with no trail byte, and are U+FFFD", n, cp)
	case !known(cp):
		return fmt.Sprintf("code page %d was not decoded: %d bytes are U+FFFD", cp, n)
	}
	return fmt.Sprintf("%d bytes have no character in code page %d and are U+FFFD", n, cp)
}

// Where a fixed bound of this library left content out.
const (
	atDoc   uint8 = iota // the document: metadata, embedded objects' names
	atBody               // the body part
	atStore              // the stored part, or the document without one
)

// capCut counts what one fixed bound left out.
type capCut struct {
	at    uint8
	what  string // with limit, says what the bound is; see cutWarnings
	limit int
	n     int64
	bytes int64 // the bytes of text left out; -1 when n counts items
}

// cut records that the bound limit cut n strings, leaving out that many
// bytes of text, or, with bytes negative, that it left out n items.
func (r *reader) cut(at uint8, what string, limit int, n, bytes int64) {
	for i := range r.cuts {
		if c := &r.cuts[i]; c.at == at && c.what == what && c.limit == limit {
			c.n += n
			if bytes >= 0 {
				c.bytes += bytes
			}
			return
		}
	}
	r.cuts = append(r.cuts, capCut{at: at, what: what, limit: limit, n: n, bytes: bytes})
}

// cutItems records that the bound limit left out an item. what holds a %d
// for the bound: "table rows past %d in one table were not read".
func (r *reader) cutItems(at uint8, what string, limit int) { r.cut(at, what, limit, 1, -1) }

// cutBuf records that b was cut at its bound, if it was. what says what
// the buffer holds and is followed by the bound: "field instructions are
// cut at".
func (r *reader) cutBuf(at uint8, what string, b *strbuf) {
	if b != nil && b.full && b.limit > 0 {
		r.cut(at, what, b.limit, 1, b.lost)
	}
}

// cutWarnings gives one limit.exceeded warning for each bound that left
// out content reported at at.
func (r *reader) cutWarnings(at uint8, warn func(gofastcore.Severity, string, string)) {
	for _, c := range r.cuts {
		if c.at != at {
			continue
		}
		var msg string
		if c.bytes >= 0 {
			msg = fmt.Sprintf("%s %d bytes: %d cut, %d bytes left out", c.what, c.limit, c.n, c.bytes)
		} else {
			msg = fmt.Sprintf(c.what, c.limit) + fmt.Sprintf(" (%d)", c.n)
		}
		warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, msg)
	}
}

// hold counts the cost of a block or table row that is kept until its
// paragraph or table ends, and reports whether it fits what is left of the
// text budget. When it does not, reading stops: what is held is added as
// far as the budget goes.
func (r *reader) hold(cost int) bool {
	if int64(r.held+cost+gofastcore.BlockCost) > r.cfg.Text.Left() {
		r.stop = true
		return false
	}
	r.held += cost
	return true
}

// holdBlock is hold for a block.
func (r *reader) holdBlock(b *gofastcore.Block) bool {
	cost := gofastcore.BlockCost + len(b.Text) + len(b.Marker)
	if b.Image != nil {
		cost += len(b.Image.Href)
	}
	return r.hold(cost)
}

// add appends a finished block to the body part, taking its cost from the
// text budget.
func (r *reader) add(b gofastcore.Block) {
	if r.textCut || r.cfg.DropBody {
		return
	}
	cost := blockCost(&b)
	if r.joinCode(&b, cost) {
		return
	}
	if !r.cfg.Text.Take(cost) {
		r.textCut = true
		return
	}
	r.part.Blocks = append(r.part.Blocks, b)
}

// furnitureKey is a header's or footer's text block by its kind and text.
type furnitureKey struct {
	kind gofastcore.Kind
	text string
}

// furnished is where a header's or footer's text block is, and whether a
// header or footer that has it is shown.
type furnished struct {
	at    int
	shown bool
}

// furniture keeps a block of a running header or footer. Headers come
// before the body and footers after it, each text once however many
// sections repeat it, as go-fast-ooxml, go-fast-msbin and go-fast-odf give
// them. A text that only headers or footers the document's settings
// switch off have is hidden (placeFurniture). A picture or a note is given
// each time a header or footer has it, hidden if that one is off, as
// go-fast-msbin gives them.
func (r *reader) furniture(f *flow, b gofastcore.Block) {
	if r.textCut || r.cfg.DropBody {
		return
	}
	list := &r.headers
	if f.kind == flowFooter {
		list = &r.footers
	}
	text := b.Kind == gofastcore.KindHeader || b.Kind == gofastcore.KindFooter
	var key furnitureKey
	if text {
		key = furnitureKey{b.Kind, b.Text}
		if seen := r.furnished[key]; seen != nil {
			seen.shown = seen.shown || !f.off
			return
		}
	} else if f.off {
		b.SetDisplayWhole(gofastcore.DisplayHidden)
	}
	if !r.cfg.Text.Take(blockCost(&b)) {
		r.textCut = true
		return
	}
	// Where the text is only once it is in the list: a block cut at the
	// text limit is not there for placeFurniture to hide.
	if text {
		if r.furnished == nil {
			r.furnished = map[furnitureKey]*furnished{}
		}
		r.furnished[key] = &furnished{at: len(*list), shown: !f.off}
	}
	*list = append(*list, b)
}

// placeFurniture puts the headers before the body's blocks and the
// footers after them, the texts that no header or footer shown has
// hidden.
func (r *reader) placeFurniture() {
	if len(r.headers)+len(r.footers) == 0 {
		return
	}
	for k, seen := range r.furnished {
		if seen.shown {
			continue
		}
		list := r.headers
		if k.kind == gofastcore.KindFooter {
			list = r.footers
		}
		list[seen.at].SetDisplayWhole(gofastcore.DisplayHidden)
	}
	// In place where the body's list has room, as it often has.
	r.part.Blocks = append(slices.Insert(r.part.Blocks, 0, r.headers...), r.footers...)
}

// blockCost is what a block takes from the text budget.
func blockCost(b *gofastcore.Block) int {
	cost := gofastcore.BlockCost + len(b.Text) + len(b.Marker)
	for _, s := range b.Spans {
		cost += len(s.Href)
	}
	if b.Image != nil {
		cost += len(b.Image.Href) // a link target, as a span's
	}
	if t := b.Table; t != nil {
		for _, row := range t.Rows {
			for _, c := range row {
				cost += gofastcore.CellCost + len(c)
			}
		}
		for _, c := range t.Cells {
			cost += len(c.Href)
		}
	}
	return cost
}

// joinCode makes a paragraph of code that follows one one block with it,
// its text on a line of its own, as go-fast-ooxml and go-fast-msbin join
// consecutive paragraphs of code. Paragraphs with something declared of
// them stay blocks of their own. The text is built in r.code, so a run of
// n paragraphs costs time in proportion to its length. It reports
// whether b was joined (or, at the text limit, dropped).
func (r *reader) joinCode(b *gofastcore.Block, cost int) bool {
	n := len(r.part.Blocks)
	if n == 0 || b.Kind != gofastcore.KindCode || b.Display != 0 {
		return false
	}
	last := &r.part.Blocks[n-1]
	if last.Kind != gofastcore.KindCode || last.Display != 0 {
		return false
	}
	// The block's own cost but one line feed for its own.
	if !r.cfg.Text.Take(cost - gofastcore.BlockCost + 1) {
		r.textCut = true
		return true
	}
	at := len(last.Text) + 1
	if r.codeAt != n-1 || r.code.Len() != len(last.Text) {
		r.code = strings.Builder{}
		r.code.WriteString(last.Text)
		r.codeAt = n - 1
	}
	r.code.WriteByte('\n')
	r.code.WriteString(b.Text)
	last.Text = r.code.String()
	last.Spans = gofastcore.AppendSpansShifted(last.Spans, b.Spans, at)
	return true
}

// addStored appends a block to the stored part. Stored data carries no
// display reason: it is where it came from, and the file says no more.
func (r *reader) addStored(text, kind, name string) {
	text = cleanText(text)
	if text == "" || r.textCut || r.storeCut {
		return
	}
	attrs := map[string]string{gofastcore.AttrStored: kind}
	if name != "" {
		attrs[gofastcore.AttrName] = name
	}
	b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Attrs: attrs}
	if !r.cfg.Text.Take(gofastcore.BlockCost + len(text) + len(name)) {
		// The body is complete: this stops only the stored data.
		r.storeCut = true
		return
	}
	r.store.Blocks = append(r.store.Blocks, b)
}

func (r *reader) storedPart() {
	if r.trailing != nil && r.trailingData {
		r.addStored(r.trailing.String(), gofastcore.StoredAfterEnd, "")
		r.cutBuf(atStore, "the text after the end of the document is cut at", r.trailing)
	}
	// Data after the closing brace is stated in a warning on the stored
	// part, or on the document when there is no stored part to carry it.
	trailing := ""
	if r.trailingData && !r.textCut {
		n := r.lex.Read - r.endAt
		noun := "bytes follow"
		if n == 1 {
			noun = "byte follows"
		}
		trailing = fmt.Sprintf("%d %s the end of the document", n, noun)
	}
	storeCut := gofastcore.TextLimitMessage("the stored data is cut off there")
	warnDoc := func() {
		if r.storeCut {
			r.doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, storeCut)
		}
		if trailing != "" {
			r.doc.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputTrailingData, trailing)
		}
		r.cutWarnings(atStore, r.doc.Warn)
	}
	if len(r.store.Blocks) == 0 || !r.opts.Parts.Contains(2) || r.opts.Parts != (gofastcore.PartRange{}) {
		warnDoc()
		return
	}
	if m := r.opts.Limits.MaxParts; m > 0 && m < 2 {
		r.doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, "the part limit was reached; the stored part is left out")
		warnDoc()
		return
	}
	if r.storeCut {
		r.store.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, storeCut)
	}
	if trailing != "" {
		r.store.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputTrailingData, trailing)
	}
	r.cutWarnings(atStore, r.store.Warn)
	r.store.Finish()
	r.doc.Parts = append(r.doc.Parts, *r.store)
}

// controlsMessage says that n control characters were removed.
func controlsMessage(n int) string {
	if n == 1 {
		return "1 control character with no meaning as text was removed from the text"
	}
	return strconv.Itoa(n) + " control characters with no meaning as text were removed from the text"
}

// trackedMessage words the tracked-changes warning, each count in the
// singular or plural by its number, as go-fast-ooxml words it.
func trackedMessage(inserted, deleted int) string {
	return counted(inserted, " insertion", " insertions") + ", " +
		counted(deleted, " deletion", " deletions") +
		"; text is given with all changes accepted"
}

// counted is n followed by one when n is 1, by many otherwise (each with
// its leading space, so that neither reads as a control word's name).
func counted(n int, one, many string) string {
	if n == 1 {
		return "1" + one
	}
	return strconv.Itoa(n) + many
}

// unmapped is the character of a byte or a pair of bytes that is not
// decoded.
const unmapped = 0xFFFD

// known reports whether bytes in code page cp are decoded.
func known(cp int) bool {
	_, ok := charset.CodePage(cp)
	return ok
}

// doubleByte reports whether cp is one of the double-byte code pages
// decoded: 932, 936, 949 and 950.
func doubleByte(cp int) bool {
	enc, ok := charset.CodePage(cp)
	return ok && (enc == charset.ShiftJIS || enc == charset.GBK || enc == charset.EUCKR || enc == charset.Big5)
}
