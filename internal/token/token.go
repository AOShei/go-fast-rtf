// Package token splits an RTF stream into tokens: group delimiters,
// control words, control symbols, runs of text, hexadecimal bytes (\'hh)
// and binary data (\binN). It reads the stream into a window of its own,
// taken from a pool and handed back by Release, and holds no more than
// that window, except for binary data, of which it keeps only as much as
// its caller asks for.
package token

import (
	"io"
	"sync"
)

// Kind is the type of a token.
type Kind uint8

const (
	EOF    Kind = iota
	Open        // {
	Close       // }
	Word        // \name or \nameN
	Symbol      // \ followed by one character that is not a letter
	Text        // a run of text bytes
	Hex         // \'hh
	Bin         // the data of \binN
)

// Limits from the specification: a control word's name is at most 32
// letters and its parameter at most 10 digits. Longer ones are read to
// their end and cut there.
const (
	maxName   = 32
	maxDigits = 10
	// maxText bounds one Text token; longer runs come as several.
	maxText = 4096
)

// Token is one token. Its Data is valid until the next call of Next.
type Token struct {
	Kind     Kind
	Name     string // Word: the name; "" for a word no reader of this module looks for
	Param    int32  // Word: the parameter, clamped to the range of int32
	HasParam bool   // Word: a parameter was given
	Sym      byte   // Symbol: the character; Hex: the byte
	Data     []byte // Text: the bytes; Bin: the bytes kept
	BinLen   int64  // Bin: the length the file declared and that was read
}

// windowSize is the size of the window the input is read into. A run of
// text is a token of its own up to maxText bytes, so the window holds at
// least that much more than one byte kept back for unread.
const windowSize = 32 << 10

// windows are the windows of lexers that were released, so that a
// document does not allocate one of its own.
var windows = sync.Pool{New: func() any { b := make([]byte, windowSize); return &b }}

// Lexer reads tokens.
type Lexer struct {
	src io.Reader
	win *[]byte // the window, from the pool
	buf []byte  // *win
	pos int     // the next byte to read in buf
	end int     // the end of what buf holds
	eof bool    // src has nothing more
	// KeepBin is how many bytes of the data of the next \binN to keep in
	// Token.Data; the rest is read and dropped. The caller sets it.
	KeepBin int64
	// Read is the number of bytes consumed so far, and Start the number
	// before the token Next gave last: where it begins in the input, past
	// the line ends before it, which mean nothing in RTF.
	Read, Start int64
	err         error
	dash        bool // a '-' read after a control word is the next text
	name        [maxName]byte
}

// New returns a lexer reading from r. Release hands its window back when
// it is no longer needed.
func New(r io.Reader) *Lexer {
	return newSize(r, 0)
}

// newSize is New with a window of n bytes, for tests; 0 is windowSize.
func newSize(r io.Reader, n int) *Lexer {
	l := &Lexer{src: r}
	if n == 0 {
		l.win = windows.Get().(*[]byte)
		l.buf = *l.win
	} else {
		l.buf = make([]byte, n)
	}
	return l
}

// Release hands the lexer's window back to the pool. The lexer is not
// used after it, nor the Data of its last token.
func (l *Lexer) Release() {
	if l.win != nil {
		windows.Put(l.win)
		l.win = nil
	}
	l.buf, l.pos, l.end, l.eof = nil, 0, 0, true
}

// Err returns the read error that ended the stream, other than io.EOF.
func (l *Lexer) Err() error {
	if l.err == io.EOF {
		return nil
	}
	return l.err
}

// fill reads more of the input into the window, keeping the byte before
// pos, which unread may give back. It reports whether there is a byte to
// read.
func (l *Lexer) fill() bool {
	for l.pos >= l.end {
		if l.eof || l.buf == nil {
			return false
		}
		keep := 0
		if l.pos > 0 {
			l.buf[0] = l.buf[l.pos-1]
			keep = 1
		}
		l.pos, l.end = keep, keep
		l.read()
	}
	return true
}

// read reads once from the input into the window after end. A reader
// that gives nothing a hundred times running ends the input, with
// io.ErrNoProgress, as bufio.Reader ends it.
func (l *Lexer) read() {
	for range 100 {
		n, err := l.src.Read(l.buf[l.end:])
		l.end += n
		if err != nil {
			l.eof = true
			if l.err == nil {
				l.err = err
			}
			return
		}
		if n > 0 {
			return
		}
	}
	l.eof, l.err = true, io.ErrNoProgress
}

// more makes the window hold at least n bytes from pos, or what is left
// of the input, keeping the byte before pos. n is at most the window's
// size less one.
func (l *Lexer) more(n int) {
	if l.end-l.pos >= n || l.eof || l.buf == nil {
		return
	}
	keep := 0
	if l.pos > 0 {
		keep = 1
	}
	copy(l.buf, l.buf[l.pos-keep:l.end])
	l.end -= l.pos - keep
	l.pos = keep
	for l.end-l.pos < n && !l.eof {
		l.read()
	}
}

func (l *Lexer) readByte() (byte, bool) {
	if l.pos >= l.end && !l.fill() {
		return 0, false
	}
	c := l.buf[l.pos]
	l.pos++
	l.Read++
	return c, true
}

// unread gives back the byte read last.
func (l *Lexer) unread() {
	l.pos--
	l.Read--
}

// Next reads the next token into t, which it sets whole. The caller
// holds t, so that the token is not copied from call to call. At the end
// of the input it gives a token of Kind EOF, and keeps doing so.
func (l *Lexer) Next(t *Token) {
	for {
		var start int
		if l.dash {
			l.dash = false
			// The '-' is the byte before pos, kept in the window: the run
			// starts there.
			start = l.pos - 1
			l.Start = l.Read - 1
		} else {
			if l.pos >= l.end && !l.fill() {
				*t = Token{Kind: EOF}
				return
			}
			c := l.buf[l.pos]
			l.Start = l.Read
			switch c {
			case '{':
				l.pos++
				l.Read++
				*t = Token{Kind: Open}
				return
			case '}':
				l.pos++
				l.Read++
				*t = Token{Kind: Close}
				return
			case '\\':
				l.pos++
				l.Read++
				l.control(t)
				return
			case '\r', '\n':
				l.pos++
				l.Read++
				continue // line ends in RTF source mean nothing
			}
			start = l.pos
		}
		// A run of text, up to maxText bytes: as much of it as is there
		// is in the window, which is filled first so that a run is cut
		// only at maxText or where the input ends.
		have := l.pos - start // the '-' held back, if any
		if l.end-l.pos < maxText-have && !l.eof {
			// Moving the window keeps the byte before pos: the '-'.
			l.more(maxText - have)
			start = l.pos - have
		}
		i := l.pos
		if have == 0 {
			i++ // the first byte is text whatever it is
		}
		run := l.buf[:min(l.end, start+maxText)]
		for i < len(run) && !delim[run[i]] {
			i++
		}
		l.Read += int64(i - l.pos)
		l.pos = i
		*t = Token{Kind: Text, Data: l.buf[start:i]}
		return
	}
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// delim marks the bytes that end a run of text.
var delim = [256]bool{'{': true, '}': true, '\\': true, '\r': true, '\n': true}

// fastWindow is how much of the window control reads from by index: a
// name of 32 letters, a sign, 10 digits and a space, with room to spare.
const fastWindow = 64

// control reads what follows a backslash into t.
func (l *Lexer) control(t *Token) {
	if l.end-l.pos < fastWindow || !l.controlFast(t) {
		l.controlSlow(t)
	}
}

// controlFast reads a control word, a control symbol or an escape after
// the backslash from the window by index, as controlSlow reads it byte
// by byte. It reports false, and reads nothing, where what it reads runs
// past the window before the input ends: controlSlow reads it then,
// setting the whole of t.
func (l *Lexer) controlFast(t *Token) bool {
	b, i, end := l.buf, l.pos, l.end
	c := b[i]
	if !isLetter(c) {
		switch c {
		case '\'':
			h1, ok1 := hexVal(b[i+1])
			h2, ok2 := hexVal(b[i+2])
			if !ok1 || !ok2 {
				return false // a damaged escape: as controlSlow has it
			}
			l.pos += 3
			l.Read += 3
			*t = Token{Kind: Hex, Sym: h1<<4 | h2}
			return true
		case '\r', '\n':
			l.pos++
			l.Read++
			*t = Token{Kind: Word, Name: "par"}
			return true
		}
		l.pos++
		l.Read++
		*t = Token{Kind: Symbol, Sym: c}
		return true
	}
	j := i + 1
	for j < end && isLetter(b[j]) {
		j++
	}
	if j == end && !l.eof {
		return false
	}
	*t = Token{Kind: Word, Name: wordName(b[i:min(j, i+maxName)])}
	done := func(at int) {
		l.Read += int64(at - l.pos)
		l.pos = at
	}
	if j == end {
		done(j) // the input ends after the name
		return true
	}
	k := j
	neg := false
	if b[k] == '-' {
		switch {
		case k+1 < end && isDigit(b[k+1]):
			neg = true
			k++
		case k+1 == end && !l.eof:
			return false
		default:
			// The '-' is text, the byte before pos, kept in the window
			// for the next token.
			done(k + 1)
			l.dash = true
			return true
		}
	}
	m := k
	if isDigit(b[m]) {
		var v int64
		for m < end && isDigit(b[m]) {
			if m-k < maxDigits {
				v = v*10 + int64(b[m]-'0')
			}
			m++
		}
		if m == end && !l.eof {
			return false
		}
		if m-k > maxDigits {
			v = 1 << 40 // clamped below
		}
		if neg {
			v = -v
		}
		t.Param, t.HasParam = clamp32(v), true
		if m == end {
			done(m) // the input ends after the number
			l.bin(t)
			return true
		}
	}
	if b[m] == ' ' {
		m++ // the space that ends a control word is part of it
	}
	done(m)
	l.bin(t)
	return true
}

// controlSlow reads what follows a backslash byte by byte into t.
func (l *Lexer) controlSlow(t *Token) {
	c, ok := l.readByte()
	if !ok {
		*t = Token{Kind: EOF}
		return
	}
	if !isLetter(c) {
		switch c {
		case '\'':
			var v byte
			for i := 0; i < 2; i++ {
				d, ok := l.readByte()
				if !ok {
					*t = Token{Kind: EOF}
					return
				}
				h, ok := hexVal(d)
				if !ok {
					// A damaged escape: what follows is read as text.
					l.unread()
					if i == 0 {
						*t = Token{Kind: Symbol, Sym: '\''}
						return
					}
					*t = Token{Kind: Hex, Sym: v}
					return
				}
				v = v<<4 | h
			}
			*t = Token{Kind: Hex, Sym: v}
			return
		case '\r', '\n':
			// A backslash before a line end is \par.
			*t = Token{Kind: Word, Name: "par"}
			return
		}
		*t = Token{Kind: Symbol, Sym: c}
		return
	}
	l.name[0] = c
	n := 1
	for {
		c, ok = l.readByte()
		if !ok {
			break
		}
		if !isLetter(c) {
			break
		}
		if n < maxName {
			l.name[n] = c
			n++
		}
	}
	*t = Token{Kind: Word, Name: wordName(l.name[:n])}
	if !ok {
		return
	}
	neg := false
	if c == '-' {
		d, ok2 := l.readByte()
		if ok2 && isDigit(d) {
			neg = true
			c = d
		} else {
			if ok2 {
				l.unread()
			}
			// The '-' is text, the byte before pos, kept in the window
			// for the next token.
			l.dash = true
			return
		}
	}
	if isDigit(c) {
		var v int64
		n := 0
		for {
			if n < maxDigits {
				v = v*10 + int64(c-'0')
			}
			n++
			c, ok = l.readByte()
			if !ok || !isDigit(c) {
				break
			}
		}
		if n > maxDigits {
			v = 1 << 40 // clamped below
		}
		if neg {
			v = -v
		}
		t.Param, t.HasParam = clamp32(v), true
		if !ok {
			l.bin(t)
			return
		}
	}
	if c != ' ' {
		l.unread()
	}
	l.bin(t)
}

func clamp32(v int64) int32 {
	switch {
	case v > 1<<31-1:
		return 1<<31 - 1
	case v < -1<<31:
		return -1 << 31
	}
	return int32(v)
}

// bin reads the data of \binN, which follows the word directly, when t,
// a word just read, is \bin: it makes t a token of Kind Bin. The test of
// the name is all that it costs any other word.
func (l *Lexer) bin(t *Token) {
	if t.Name != "bin" {
		return
	}
	l.readBin(t)
}

// readBin reads the data of \binN into out.
func (l *Lexer) readBin(out *Token) {
	n := int64(max(out.Param, 0))
	keep := min(n, max(l.KeepBin, 0))
	*out = Token{Kind: Bin}
	read := int64(0)
	if keep > 0 {
		data := make([]byte, 0, min(keep, 1<<20))
		for int64(len(data)) < keep {
			if l.pos >= l.end && !l.fill() {
				break
			}
			take := min(int64(l.end-l.pos), keep-int64(len(data)))
			data = append(data, l.buf[l.pos:l.pos+int(take)]...)
			l.pos += int(take)
			l.Read += take
		}
		out.Data = data
		read = int64(len(data))
	}
	for rest := n - read; rest > 0; rest = n - read {
		if l.pos >= l.end && !l.fill() {
			break
		}
		take := min(int64(l.end-l.pos), rest)
		l.pos += int(take)
		l.Read += take
		read += take
	}
	out.BinLen = read
}

// names are the names of the control words that the readers of this
// module (internal/reader and internal/htmlrtf) look for: every string
// those packages hold that could be one, which TestNamesKnown checks. A
// word with another name is one no reader reads, and its name is not
// given: it would be allocated for nothing.
var names = []string{
	"ALPHA", "HYPERLINK", "IHDR", "INCLUDEPICTURE", "LINK", "Package",
	"ROMAN", "Symbol", "TC", "Webdings", "Wingdings", "XE", "aftncn",
	"aftnnalc", "aftnnar", "aftnnauc", "aftnnrlc", "aftnnruc", "aftnsep",
	"aftnsepc", "alc", "alpha", "annotation", "ansi", "ansicpg", "arabic",
	"atnauthor", "atndate", "atnid", "auc", "author", "b", "background",
	"bin", "bkmkstart", "bullet", "buptim", "bytes", "c", "cardinalText",
	"category", "cd", "cell", "cellx", "checkbox", "checked", "chftn", "chicago", "clmgf", "clmrg",
	"clvmgf", "clvmrg", "cm", "colorschememapping", "colortbl", "column",
	"comment", "company", "context", "control", "cpg", "creatim", "cs", "d",
	"datastore", "ddb", "decimal", "decimalEnclosedCircle", "decimalZero",
	"deff", "deflang", "deleted", "dib", "dibitmap", "do", "doccomm", "docm",
	"docvar", "docx", "dotm", "dotx", "dptxbxtext", "ds", "dy", "eight",
	"eighteen", "eighteenth", "eighth", "eightieth", "eighty", "eleven",
	"eleventh", "emdash", "emf", "emfblip", "emspace", "endash", "enspace",
	"equation", "equations", "errors", "f", "fHidden", "fHorizRule",
	"facingp", "fcharset", "ffdefres", "ffentrymcr", "ffexitmcr", "ffl", "ffname", "ffres", "fftype", "field", "fifteen", "fifteenth",
	"fifth", "fiftieth", "fifty", "filetbl", "first", "five", "fldinst",
	"fldrslt", "fmt", "fonttbl", "footer", "footerf", "footerl", "footerr",
	"footnote", "formfield", "fortieth", "forty", "four", "fourteen",
	"fourteenth", "fourth", "fromhtml", "ftnalt", "ftncn", "ftnnalc",
	"ftnnar", "ftnnauc", "ftnnrlc", "ftnnruc", "ftnsep", "ftnsepc", "gbk",
	"generator", "gtextUNICODE", "header", "headerf", "headerl", "headerr",
	"hl", "hlfr", "hlinkbase", "hlloc", "hlsrc", "hr", "htmlrtf", "htmltag",
	"i", "ilvl", "info", "intbl", "io", "itap", "iv", "ix", "jpeg",
	"jpegblip", "keywords", "l", "latentstyles", "lbr", "ldblquote",
	"levellegal", "levelnfc", "levelnfcn", "levelnorestart", "levelstartat",
	"leveltext", "lfolevel", "line", "list", "listid", "listlevel",
	"listoverride", "listoverridestartat", "listoverridetable", "listtable",
	"listtext", "lowerLetter", "lowerRoman", "lquote", "ls", "ltrmark", "m",
	"mac", "macintosh", "macpict", "manager", "min", "mmath", "mo", "moMath",
	"moMathPara", "nd", "nestcell", "nestrow", "nesttableprops", "nine",
	"nineteen", "nineteenth", "ninetieth", "ninety", "ninth", "none",
	"nonesttables", "nonshppict", "nosupersub", "objautlink", "objclass",
	"objdata", "object", "objemb", "objhtml", "objicemb", "objlink",
	"objname", "objocx", "objpub", "objsub", "one", "operator", "ordinal",
	"ordinalText", "outlinelevel", "page", "par", "pard", "pc", "pca", "pdf",
	"pgdsctbl", "pibFlags", "pich", "picprop", "pict", "picw", "pihlShape",
	"plain", "pmmetafile", "pn", "pncard", "pndec", "png", "pngblip",
	"pnlcltr", "pnlcrm", "pnlvl", "pnlvlblt", "pnlvlbody", "pnord", "pnordt",
	"pntext", "pnucltr", "pnucrm", "pptm", "pptx", "printed", "printim",
	"propname", "qmspace", "rd", "rdblquote", "result", "revauthdel",
	"revdttmdel", "revised", "revtbl", "revtim", "rlc", "roman", "row",
	"rquote", "rsidtbl", "rtf", "rtlmark", "ruc", "s", "sbasedon", "sec",
	"second", "sect", "sectd", "seven", "seventeen", "seventeenth",
	"seventh", "seventieth", "seventy", "shp", "shpgrp", "shpinst",
	"shppict", "shprslt", "shptxt", "six", "sixteen", "sixteenth", "sixth",
	"sixtieth", "sixty", "sn", "softline", "sort", "sp", "st", "staticval",
	"strconv", "strike", "striked", "strings", "stylesheet", "sub",
	"subject", "super", "sv", "tab", "tc", "tcn", "template", "ten", "tenth",
	"th", "themedata", "third", "thirteen", "thirteenth", "thirtieth",
	"thirty", "three", "time", "title", "titlepg", "trhdr", "trowd", "ts",
	"twelfth", "twelve", "twentieth", "twenty", "two", "u", "uc", "ud", "ul",
	"uld", "uldash", "uldashd", "uldashdd", "uldb", "ulhwave", "ulldash",
	"ulnone", "ulth", "ulthd", "ulthdash", "ulthdashd", "ulthdashdd",
	"ulthldash", "ululdbwave", "ulw", "ulwave", "unicode", "upperLetter",
	"upperRoman", "upr", "userprops", "v", "wbitmap", "wmetafile", "wmf",
	"wzDescription", "x", "xc", "xe", "xl", "xlsb", "xlsm", "xlsx",
	"xmlnstbl", "yr", "zwbo", "zwj", "zwnbo", "zwnj",
}

// words is names by name, for the tests.
var words = func() map[string]string {
	m := make(map[string]string, len(names))
	for _, w := range names {
		m[w] = w
	}
	return m
}()

// table holds the names in a hash table of its own, open addressing with
// a hash of a few of a name's bytes: a control word is looked up for
// every one read, and most are not there, which this finds in a probe or
// two without hashing the whole name.
var table = func() *[tableSize]string {
	var t [tableSize]string
	for _, w := range names {
		h := hashName(w)
		for t[h] != "" {
			h = (h + 1) & (tableSize - 1)
		}
		t[h] = w
	}
	return &t
}()

// tableSize is a power of two more than twice the number of names.
const tableSize = 1024

// hashName hashes a name by its length and three of its bytes.
func hashName[S string | []byte](b S) int {
	n := len(b)
	return (n*61 + int(b[0])*7 + int(b[n-1])*31 + int(b[n/2])*131) & (tableSize - 1)
}

// wordName is the name of a control word, interned, or "" for a word no
// reader of this module looks for.
func wordName(b []byte) string {
	for h := hashName(b); ; h = (h + 1) & (tableSize - 1) {
		w := table[h]
		if w == "" {
			return ""
		}
		if w == string(b) {
			return w
		}
	}
}
