package token

// The lexer as it was before it read from a window of its own: the
// reference that TestSameTokens and FuzzSameTokens compare the lexer with.

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

// Lexer reads tokens.
type refLexer struct {
	r    *bufio.Reader
	buf  []byte
	name []byte
	// KeepBin is how many bytes of the data of the next \binN to keep in
	// Token.Data; the rest is read and dropped. The caller sets it.
	KeepBin int64
	// Read is the number of bytes consumed so far.
	Read int64
	err  error
	dash bool // a '-' read after a control word is the next text
}

// New returns a lexer reading from r.
func newRef(r io.Reader) *refLexer {
	br, ok := r.(*bufio.Reader)
	if !ok {
		br = bufio.NewReaderSize(r, 64<<10)
	}
	return &refLexer{r: br, buf: make([]byte, 0, maxText), name: make([]byte, 0, maxName)}
}

// Err returns the read error that ended the stream, other than io.EOF.
func (l *refLexer) Err() error {
	if l.err == io.EOF {
		return nil
	}
	return l.err
}

func (l *refLexer) readByte() (byte, bool) {
	c, err := l.r.ReadByte()
	if err != nil {
		l.err = err
		return 0, false
	}
	l.Read++
	return c, true
}

func (l *refLexer) unread() {
	if l.r.UnreadByte() == nil {
		l.Read--
	}
}

// Next returns the next token. At the end of the input it returns a token
// of Kind EOF, and keeps doing so.
func (l *refLexer) Next() Token {
	for {
		var c byte
		if l.dash {
			l.dash, c = false, '-'
		} else {
			var ok bool
			if c, ok = l.readByte(); !ok {
				return Token{Kind: EOF}
			}
		}
		switch c {
		case '{':
			return Token{Kind: Open}
		case '}':
			return Token{Kind: Close}
		case '\\':
			return l.control()
		case '\r', '\n':
			continue // line ends in RTF source mean nothing
		}
		l.buf = append(l.buf[:0], c)
		for len(l.buf) < maxText {
			c, ok := l.readByte()
			if !ok {
				break
			}
			if c == '{' || c == '}' || c == '\\' || c == '\r' || c == '\n' {
				l.unread()
				break
			}
			l.buf = append(l.buf, c)
		}
		return Token{Kind: Text, Data: l.buf}
	}
}

func (l *refLexer) control() Token {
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
	l.name = append(l.name[:0], c)
	for {
		c, ok = l.readByte()
		if !ok {
			break
		}
		if !isLetter(c) {
			break
		}
		if len(l.name) < maxName {
			l.name = append(l.name, c)
		}
	}
	t := Token{Kind: Word, Name: string(l.name)}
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
			// The '-' is text; the reader cannot take back two bytes, so
			// it is held for the next token.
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

// bin reads the data of \binN, which follows the word directly.
func (l *refLexer) bin(t Token) Token {
	if t.Name != "bin" {
		return t
	}
	n := int64(max(t.Param, 0))
	keep := min(n, max(l.KeepBin, 0))
	out := Token{Kind: Bin}
	if keep > 0 {
		data := make([]byte, 0, min(keep, 1<<20))
		for int64(len(data)) < keep {
			c, ok := l.readByte()
			if !ok {
				break
			}
			data = append(data, c)
		}
		out.Data = data
	}
	read := int64(len(out.Data))
	if rest := n - read; rest > 0 && l.err == nil {
		for rest > 0 {
			step := int(min(rest, 1<<20))
			d, err := l.r.Discard(step)
			l.Read += int64(d)
			read += int64(d)
			rest -= int64(d)
			if err != nil {
				l.err = err
				break
			}
		}
	}
	out.BinLen = read
	return out
}

// same reports where the lexer, reading src through a window of size n
// (0 for the default) and, with oneByte, a reader that gives one byte at
// a time, first gives a token, a count or an error that the reference
// lexer does not.
func same(src []byte, n int, oneByte bool, keep int64) string {
	var r1, r2 io.Reader = bytes.NewReader(src), bytes.NewReader(src)
	if oneByte {
		r2 = iotest.OneByteReader(r2)
	}
	ref, l := newRef(r1), newSize(r2, n)
	defer l.Release()
	ref.KeepBin, l.KeepBin = keep, keep
	for i := 0; ; i++ {
		var b Token
		a := ref.Next()
		l.Next(&b)
		a.Name = words[a.Name] // "" for a name no reader looks for
		if a.Kind != b.Kind || a.Name != b.Name || a.Param != b.Param || a.HasParam != b.HasParam || a.Sym != b.Sym ||
			!bytes.Equal(a.Data, b.Data) || a.BinLen != b.BinLen || ref.Read != l.Read {
			return fmt.Sprintf("token %d: %+v (read %d), want %+v (read %d)", i, b, l.Read, a, ref.Read)
		}
		if a.Kind == EOF {
			break
		}
	}
	if (ref.Err() == nil) != (l.Err() == nil) {
		return fmt.Sprintf("error %v, want %v", l.Err(), ref.Err())
	}
	return ""
}

// windows to compare: the smallest that holds a run of text and the byte
// kept before it, one a little larger, and the default.
var testWindows = []int{maxText + 1, maxText + 7, 0}

func TestSameTokens(t *testing.T) {
	long := strings.Repeat("abc", 3000)
	for _, src := range []string{
		"{\\rtf1\\b0 Hi\\'e9\\u-3913?\\\\\\{\r\n\\par\\*\\x-y\\bin3 abcZ}",
		"\\" + strings.Repeat("a", 100) + "123456789012345 x",
		"\\bin5 abcdeX\\bin999999 ab",
		long + "\\par " + long + "{" + long + "\\x-" + long + "}\\x-",
		strings.Repeat("\\b-", 3000) + strings.Repeat("\\'4", 1000),
		"\\x-", "\\", "\\'", "\\'4", "-", "\r\n",
	} {
		for _, n := range testWindows {
			for _, one := range []bool{false, true} {
				for _, keep := range []int64{0, 2, 1 << 20} {
					if msg := same([]byte(src), n, one, keep); msg != "" {
						t.Errorf("%.40q, window %d, one byte %v, keep %d: %s", src, n, one, keep, msg)
					}
				}
			}
		}
	}
}

func FuzzSameTokens(f *testing.F) {
	f.Add([]byte("{\\rtf1\\ansi{\\fonttbl\\f0 x;}\\'e9\\u-10\\bin2 ab}"), uint8(0))
	f.Add([]byte("\\x-y\\bin3 abc\\'4z"), uint8(5))
	f.Fuzz(func(t *testing.T, b []byte, pad uint8) {
		// Text that crosses the window's end.
		src := append(bytes.Repeat([]byte("t"), int(pad)*31), b...)
		for _, n := range testWindows {
			if msg := same(src, n, pad%2 == 1, int64(pad)); msg != "" {
				t.Fatalf("window %d: %s", n, msg)
			}
		}
	})
}
