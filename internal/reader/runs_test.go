package reader

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AOShei/go-fast-core"
)

// TestRunsAsCharacters checks that printable ASCII put a run at a time
// (putASCII) gives the document that putting it one character at a time
// gives: with and without spans, and with text budgets that cut the
// document at many places, so that the check of the text's length after
// each character is covered (flow.addASCII). The inputs are made here
// and, when the public corpus is there (GOFAST_CORPUS, or
// ../.testdata/corpus), its dev set's RTF files.
func TestRunsAsCharacters(t *testing.T) {
	head := `{\rtf1\ansi\ansicpg1252\deff0{\fonttbl{\f0\froman\fcharset0 Times;}{\f1\fnil\fcharset128 MS Mincho;}}` +
		`{\info{\title ` + strings.Repeat("A long title ", 40) + `}{\author Someone}}`
	inputs := map[string][]byte{
		"spaces":   []byte(head + `\pard First paragraph.\par\pard                    ab\par\pard cd  \par}`),
		"spans":    []byte(head + `\pard plain {\b bold text} {\i  italic } {\v hidden words} and {\field{\*\fldinst HYPERLINK "http://example.com/"}{\fldrslt a link}} end.\par}`),
		"deleted":  []byte(head + `\pard kept {\deleted ` + strings.Repeat("removed words ", 400) + `} kept\par}`),
		"escapes":  []byte(head + `\pard caf\'e9 na\u239?ve \f1 \'82\'a0abc\'82 xyz\f0  \u55357?\u56832? and \u55357?plain\par}`),
		"tabs":     []byte(head + `\pard a\tab b` + "\t" + `c` + "\x01" + `d\~e\-f\_g\line h\par}`),
		"verbatim": []byte(head + `{\stylesheet{\s5 HTML Code;}}\pard\s5     indented code  \par}`),
	}
	root := os.Getenv("GOFAST_CORPUS")
	if root == "" {
		root = filepath.Join("..", "..", "..", ".testdata", "corpus")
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
			for _, limit := range []int64{0, 1, 40, 70, 100, 150, 250, 400, 1000, 4000} {
				opts := &gofastcore.Options{Spans: spans, Limits: gofastcore.Limits{MaxTextBytes: limit}}
				if runs, chars := read(src, opts, false), read(src, opts, true); !bytes.Equal(runs, chars) {
					t.Errorf("%s, spans %v, text limit %d: runs give\n%s\none character at a time\n%s", name, spans, limit, runs, chars)
				}
			}
		}
	}
}
