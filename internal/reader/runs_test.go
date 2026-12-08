package reader

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestRunsAsCharacters checks that the characters of text and \'hh
// escapes put a run at a time (emitChar, putRun), and runs of ASCII taken
// as they are (text, PageDecoder.ASCII), give the document that decoding
// every byte and putting the characters one at a time gives: with and
// without spans, and with text budgets that cut the document at many
// places, so that the check of the text's length after each character is
// covered (flow.addRun, and the check before each token in run), as is the
// cut of stored strings at their bound (strbuf.addRun). The inputs are
// made here and, when the public corpus is there (GOFAST_CORPUS, or
// ../.testdata/corpus), its dev set's RTF files.
func TestRunsAsCharacters(t *testing.T) {
	head := `{\rtf1\ansi\ansicpg1252\deff0{\fonttbl{\f0\froman\fcharset0 Times;}{\f1\fnil\fcharset128 MS Mincho;}` +
		`{\f2\fnil\fcharset204 Cyr;}{\f3\fnil\fcharset161 Greek;}{\f4\fnil\fcharset2 Symbol;}}` +
		`{\info{\title ` + strings.Repeat("A long title ", 40) + `}{\author Someone}}`
	cyr := strings.Repeat(`\'cf\'f0\'e8\'e2\'e5\'f2 \'ec\'e8\'f0 `, 60)
	inputs := map[string][]byte{
		"spaces":   []byte(head + `\pard First paragraph.\par\pard                    ab\par\pard cd  \par}`),
		"spans":    []byte(head + `\pard plain {\b bold text} {\i  italic } {\v hidden words} and {\field{\*\fldinst HYPERLINK "http://example.com/"}{\fldrslt a link}} end.\par}`),
		"deleted":  []byte(head + `\pard kept {\deleted ` + strings.Repeat("removed words ", 400) + `} kept\par}`),
		"escapes":  []byte(head + `\pard caf\'e9 na\u239?ve \f1 \'82\'a0abc\'82 xyz\f0  \u55357?\u56832? and \u55357?plain\par}`),
		"tabs":     []byte(head + `\pard a\tab b` + "\t" + `c` + "\x01" + `d\~e\-f\_g\line h\par}`),
		"verbatim": []byte(head + `{\stylesheet{\s5 HTML Code;}}\pard\s5     indented code  \par}`),
		// Runs of escapes, alone and mixed with text, across tokens.
		"cyrillic": []byte(head + `\pard\f2 ` + cyr + `\par\pard {\b\f2 \'c0\'c1}{\f2 \'c2}x\'e9 y\par\pard\f2 a` + cyr + `\par}`),
		"greek":    []byte(head + `\pard\f3 ` + strings.Repeat(`\'c1\'eb\'f6\'e1 \'e2\'de\'f4\'e1, `, 80) + `\par}`),
		"japanese": []byte(head + `\pard\f1 ` + strings.Repeat(`\'82\'a0\'82\'a2\'93\'fa\'96\'7b abc `, 60) + `\'82\par}`),
		"latin":    []byte(head + `\pard ` + strings.Repeat(`r\'e9sum\'e9 na\'efve \'e0 la fa\'e7on `, 80) + `\par}`),
		"long":     []byte(head + `\pard ` + strings.Repeat(`\'e9`, 10000) + `x` + strings.Repeat(`\'e8`, 5000) + `\par}`),
		// Spaces at the start of a paragraph, held back and dropped.
		"leading": []byte(head + `\pard    \'e9\'e8  abc\par\pard\'a0\'a0 x\par\pard   ` + strings.Repeat(" ", 300) + `\'e9\par\pard\'20\'20\'20 \'e9\par\pard` + strings.Repeat(" ", 300) + `x\'e9\par}`),
		// Characters a run does not take: a soft hyphen, C1 controls, a
		// byte the code page does not have, a symbol font, \uN with its
		// fallback, a lone high surrogate before escapes.
		"others":         []byte(head + `\pard co\'adop\'a0\'80\'81\'9d\'ff {\f4 \'61\'b7a} \u1055\'3f\'e9 \uc2\u1055\'3f\'3f\'e9 \uc1\u55357\'e9\'e8 \'09\'0a end\par}`),
		"deletedEscapes": []byte(head + `\pard kept {\deleted ` + strings.Repeat(`r\'e9t\'e8 `, 300) + `} kept\'e9\par}`),
		// A deletion past its bound (maxDeletion), cut inside a run.
		"deletedLong": []byte(head + `\pard kept {\deleted x` + strings.Repeat(`\'e9`, maxDeletion/2+10) + `} kept\par}`),
		// Stored strings, cut at their bound inside a character: an
		// author of a comment (1,024 bytes), a style name (512).
		"stored": []byte(head + `{\stylesheet{\s7\f2 x` + strings.Repeat(`\'cf`, 700) + `;}}\pard\s7 a {\*\atnid x}{\*\atnauthor\f2 x` + strings.Repeat(`\'cf\'f0`, 600) + `}{\*\annotation\pard\f2 \'cf\'f0 note\par}b\par}`),
		// Bytes of a double-byte code page in text, not escaped, with
		// ASCII after a lead byte (a trail byte) and after a whole
		// character; code pages that change between runs of ASCII; and a
		// code page that does not read ASCII as ASCII (UTF-16).
		"raw":    []byte(head + "\\pard\\f1 \x82\xa0abc\x82xyz\x93\xfa\\f0 abc\\f1 de\\f2 fg\\f1 \x82\\par}"),
		"utf16":  []byte(`{\rtf1\ansi\ansicpg1200\deff0{\fonttbl{\f0\fnil Arial;}}\pard abc \'41\'00 def\par\pard xyz\par}`),
		"header": []byte(head + `{\header \pard\f2 \'cf\'f0\'e8 \'e2\par}{\footnote\pard\f2 \'cf\'f0 \'e8\par}\pard {\field{\*\fldinst HYPERLINK "http://x/\'e9"}{\fldrslt caf\'e9 \'e8}}\par}`),
	}
	// Ligatures in Mac Roman (\'de, \'df): a run does not take them; in
	// a paragraph of code they are kept.
	inputs["ligatures"] = []byte(`{\rtf1\mac{\stylesheet{\s5 HTML Code;}}\pard o\'de ce \'df ow\par\pard\s5 o\'de ce\'e9\par}`)
	made := len(inputs)
	root := os.Getenv("GOFAST_CORPUS")
	if root == "" {
		root = filepath.Join("..", "..", "..", ".testdata", "corpus")
	}
	madeNames := make([]string, 0, made)
	for name := range inputs {
		madeNames = append(madeNames, name)
	}
	files, _ := filepath.Glob(filepath.Join(root, "dev", "rtf", "*.rtf"))
	for _, f := range files {
		if data, err := os.ReadFile(f); err == nil {
			inputs[filepath.Base(f)] = data
		}
	}
	defer func() { charByChar = false }()
	read := func(src []byte, opts *gofastcore.Options, perChar bool) []byte {
		charByChar = perChar
		ctx, text := gofastcore.WithTextBudget(context.Background(), opts.Limits)
		defer text.Close()
		ctx, dec := gofastcore.WithDecodeBudget(ctx, opts.Limits, 1<<30)
		defer dec.Close()
		start := bytes.Index(src, []byte(`{\rtf`))
		if start < 0 {
			return nil
		}
		doc, err := Read(ctx, bytes.NewReader(src[start:]), Config{Opts: opts, MaxGroupDepth: 1024, Decode: dec, Text: text})
		if err != nil {
			return []byte(err.Error())
		}
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for name, src := range inputs {
		for _, spans := range []bool{false, true} {
			for _, limit := range []int64{0, 1, 40, 70, 100, 130, 140, 150, 200, 250, 400, 1000, 2000, 4000, 10000} {
				opts := &gofastcore.Options{Spans: spans, Limits: gofastcore.Limits{MaxTextBytes: limit}}
				if runs, chars := read(src, opts, false), read(src, opts, true); !bytes.Equal(runs, chars) {
					t.Errorf("%s, spans %v, text limit %d: runs give\n%s\none character at a time\n%s", name, spans, limit, runs, chars)
				}
			}
		}
	}
	// The inputs made here at text limits close together, so that the
	// text is cut at many places inside runs and between their tokens.
	if testing.Short() {
		return
	}
	for _, name := range madeNames {
		src := inputs[name]
		if len(src) > 64<<10 {
			continue // the deletion past its bound: the limits above
		}
		for limit := int64(2); limit < int64(len(src))+400; limit += 23 {
			opts := &gofastcore.Options{Spans: limit%2 == 0, Limits: gofastcore.Limits{MaxTextBytes: limit}}
			if runs, chars := read(src, opts, false), read(src, opts, true); !bytes.Equal(runs, chars) {
				t.Fatalf("%s, spans %v, text limit %d: runs give\n%s\none character at a time\n%s", name, opts.Spans, limit, runs, chars)
			}
		}
	}
}
