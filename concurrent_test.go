package gofastrtf

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// TestConcurrentExtract checks that documents extracted at once, each
// with an embedded RTF document read by a child extractor while its
// parent is being read, give what they give one at a time: the lexers'
// windows come from a pool and must never be shared. Run it with -race.
func TestConcurrentExtract(t *testing.T) {
	inner := `{\rtf1\ansi\pard Inner ` + strings.Repeat("words ", 3000) + `\par}`
	var docs []string
	for i := range 8 {
		docs = append(docs, wrap(`\pard Doc `+strings.Repeat(string(rune('a'+i)), 5000+i*977)+`\par`+
			`{\object\objemb{\*\objclass Package}{\*\objdata `+packageHexWithData("in.rtf", inner)+`}{\result r}}`+
			`\pard `+strings.Repeat(`x\'e9 `, 3000)+`\par`))
	}
	opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		return Extract(ctx, r, size, o)
	}}
	render := func(src string) string {
		doc, err := Extract(context.Background(), strings.NewReader(src), int64(len(src)), opts)
		if err != nil {
			return err.Error()
		}
		b, _ := json.Marshal(doc)
		return string(b)
	}
	want := make([]string, len(docs))
	for i, d := range docs {
		want[i] = render(d)
		if !strings.Contains(want[i], "Inner words") {
			t.Fatalf("document %d: the child was not read", i)
		}
	}
	var wg sync.WaitGroup
	for round := range 4 {
		for i, d := range docs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if got := render(d); got != want[i] {
					t.Errorf("round %d, document %d differs", round, i)
				}
			}()
		}
	}
	wg.Wait()
}

// packageHexWithData is packageHexWith holding data in a file of the
// given label.
func packageHexWithData(label, data string) string {
	var b []byte
	le32 := func(v uint32) { b = append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24)) }
	lp := func(s string) { le32(uint32(len(s) + 1)); b = append(b, s...); b = append(b, 0) }
	var pkg []byte
	pkg = append(pkg, 2, 0)
	pkg = append(pkg, label+"\x00C:\\"+label+"\x00"...)
	pkg = append(pkg, 0, 0, 3, 0)
	tmp := "C:\\t\\" + label + "\x00"
	pkg = append(pkg, byte(len(tmp)), 0, 0, 0)
	pkg = append(pkg, tmp...)
	n := len(data)
	pkg = append(pkg, byte(n), byte(n>>8), byte(n>>16), byte(n>>24))
	pkg = append(pkg, data...)
	le32(0x0501)
	le32(2)
	lp("Package")
	le32(0)
	le32(0)
	le32(uint32(len(pkg)))
	b = append(b, pkg...)
	var hex bytes.Buffer
	for _, c := range b {
		hex.WriteString("0123456789abcdef"[c>>4 : c>>4+1])
		hex.WriteString("0123456789abcdef"[c&15 : c&15+1])
	}
	return hex.String()
}
