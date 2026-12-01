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

// Token is one token. Data is valid until the next call of Next.
type Token struct {
	Kind     Kind
	Name     string // Word: the name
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
	// Read is the number of bytes consumed so far.
	Read int64
	err  error
	dash bool // a '-' read after a control word is the next text
	name [maxName]byte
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

// Next returns the next token. At the end of the input it returns a token
// of Kind EOF, and keeps doing so.
func (l *Lexer) Next() Token {
	for {
		start := l.pos
		if l.dash {
			l.dash = false
			// The '-' is the byte before pos, kept in the window: the run
			// starts there.
			start = l.pos - 1
		} else {
			if l.pos >= l.end && !l.fill() {
				return Token{Kind: EOF}
			}
			c := l.buf[l.pos]
			switch c {
			case '{':
				l.pos++
				l.Read++
				return Token{Kind: Open}
			case '}':
				l.pos++
				l.Read++
				return Token{Kind: Close}
			case '\\':
				l.pos++
				l.Read++
				return l.control()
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
		limit := min(l.end, start+maxText)
		for i < limit {
			c := l.buf[i]
			if c == '{' || c == '}' || c == '\\' || c == '\r' || c == '\n' {
				break
			}
			i++
		}
		l.Read += int64(i - l.pos)
		l.pos = i
		return Token{Kind: Text, Data: l.buf[start:i]}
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

func (l *Lexer) control() Token {
	c, ok := l.readByte()
	if !ok {
		return Token{Kind: EOF}
	}
	if !isLetter(c) {
		switch c {
		case '\'':
			var v byte
			for i := 0; i < 2; i++ {
				d, ok := l.readByte()
				if !ok {
					return Token{Kind: EOF}
				}
				h, ok := hexVal(d)
				if !ok {
					// A damaged escape: what follows is read as text.
					l.unread()
					if i == 0 {
						return Token{Kind: Symbol, Sym: '\''}
					}
					return Token{Kind: Hex, Sym: v}
				}
				v = v<<4 | h
			}
			return Token{Kind: Hex, Sym: v}
		case '\r', '\n':
			// A backslash before a line end is \par.
			return Token{Kind: Word, Name: "par"}
		}
		return Token{Kind: Symbol, Sym: c}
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
	t := Token{Kind: Word, Name: wordName(l.name[:n])}
	if !ok {
		return t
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
			return t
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
			return l.bin(t)
		}
	}
	if c != ' ' {
		l.unread()
	}
	return l.bin(t)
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

// bin reads the data of \binN, which follows the word directly.
func (l *Lexer) bin(t Token) Token {
	if t.Name != "bin" {
		return t
	}
	n := int64(max(t.Param, 0))
	keep := min(n, max(l.KeepBin, 0))
	out := Token{Kind: Bin}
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
	return out
}

// words interns the control words met most often, so that reading them
// does not allocate.
var words = func() map[string]string {
	m := map[string]string{}
	for _, w := range []string{
		"par", "pard", "plain", "f", "fs", "b", "i", "ul", "ulnone", "cf", "cb", "u", "uc",
		"tab", "line", "cell", "row", "intbl", "cellx", "trowd", "s", "lang", "langfe",
		"loch", "hich", "dbch", "af", "rtlch", "ltrch", "fcs", "insrsid", "charrsid",
		"pararsid", "rsid", "sectrsid", "highlight", "v", "strike", "super", "sub",
		"nosupersub", "ls", "ilvl", "outlinelevel", "itap", "bin", "field", "fldinst",
		"fldrslt", "pict", "listtext", "pntext", "sp", "sn", "sv", "shp", "shpinst",
		"chcbpat", "cbpat", "kerning", "expnd", "expndtw", "sa", "sb", "li", "ri", "fi",
		"ql", "qr", "qc", "qj", "sl", "slmult", "widctlpar", "nowidctlpar", "wrapdefault",
		"aspalpha", "aspnum", "faauto", "adjustright", "rin", "lin", "itap", "noproof",
		"cgrid", "alang", "hyphpar", "webhidden", "deleted", "revised",
	} {
		m[w] = w
	}
	return m
}()

func wordName(b []byte) string {
	if s, ok := words[string(b)]; ok {
		return s
	}
	return string(b)
}
