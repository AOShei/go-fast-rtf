package gofastrtf

import (
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/symbol"
)

// TestSymbolFonts checks that text in Symbol, Wingdings and Webdings is
// translated to the characters the fonts draw, by core's symbol and the
// font's name, as go-fast-ooxml and go-fast-msbin translate it: typed
// bytes, \'hh escapes, \uN in the private range where Word puts the
// fonts' codes, list markers and a SYMBOL field's result.
func TestSymbolFonts(t *testing.T) {
	src := `{\rtf1\ansi\deff0{\fonttbl{\f0\froman\fcharset0 Times;}{\f1\froman\fcharset2\fprq2{\*\panose 05050102010706020507}Symbol;}` +
		`{\f2\fnil\fcharset2 Wingdings;}{\f3\fnil\fcharset2 Webdings;}{\f4\fnil\fcharset2 Marlett;}}` +
		`\pard {\f1 a b p} = {\f1\'b3} {\f1` + "\\u" + `61623\'b7}\par` +
		`\pard {\f2 J\'fc\'a7}\par` +
		`\pard\ls1{\listtext\f2\'a7\tab}Item\par` +
		`\pard {\field{\*\fldinst SYMBOL 179 \\f "Symbol" \\s 12}{\fldrslt\f1\'b3}} done\par` +
		`\pard {\f3\'a0}{\f4 x\'e9}\par}`
	doc := extract(t, src, nil)
	bs := blocks(doc)
	r := func(f symbol.Font, code byte) string {
		c, ok := f.Rune(code)
		if !ok {
			t.Fatalf("no character for %x", code)
		}
		return string(c)
	}
	want := []string{
		r(symbol.Symbol, 'a') + " " + r(symbol.Symbol, 'b') + " " + r(symbol.Symbol, 'p') + " = " + r(symbol.Symbol, 0xB3) + " " + r(symbol.Symbol, 0xB7),
		r(symbol.Wingdings, 'J') + r(symbol.Wingdings, 0xFC) + r(symbol.Wingdings, 0xA7),
		"Item", r(symbol.Symbol, 0xB3) + " done", r(symbol.Webdings, 0xA0) + "x\ufffd",
	}
	if want[0] != "\u03b1 \u03b2 \u03c0 = \u2265 \u2022" {
		t.Fatalf("core's Symbol: %q", want[0])
	}
	var texts []string
	for _, b := range bs {
		if b.Kind != gofastcore.KindNote {
			texts = append(texts, b.Text)
		}
	}
	if len(texts) != len(want) {
		t.Fatalf("%q", texts)
	}
	for i := range want {
		if texts[i] != want[i] {
			t.Errorf("block %d: %q, want %q", i, texts[i], want[i])
		}
	}
	if bs[2].Marker != r(symbol.Wingdings, 0xA7) {
		t.Errorf("Wingdings bullet: %q", bs[2].Marker)
	}
	// Only the byte that Marlett, a symbol font core's symbol does not
	// know, gives no character for is unmapped.
	if w, ok := warningOf(doc.Parts[0].Warnings, gofastcore.WarnTextUnmappedGlyphs); !ok ||
		w != `1 characters in symbol fonts (Symbol, Wingdings, Webdings, or with \fcharset2) are U+FFFD` {
		t.Errorf("unmapped: %q", w)
	}
}
