package gofastrtf

import (
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// TestStyleKinds checks that a paragraph style's name declares its kind
// through core's KindOfStyle, as go-fast-ooxml and go-fast-msbin read
// Word's styles: a title, a subtitle, a quote, code, a heading by its
// name (aliases after a comma), followed through \sbasedon.
func TestStyleKinds(t *testing.T) {
	src := `{\rtf1\ansi{\fonttbl{\f0 Times;}}{\stylesheet{\s0 Normal;}{\s1\sbasedon0 Title;}{\s2 Subtitle;}{\s3 Quote;}` +
		`{\s4\sbasedon3 My Quote;}{\s5 HTML Preformatted;}{\s6 heading 2,Chapter;}{\s7 Horizontal Line;}{\s8\outlinelevel3 Title;}` +
		`{\s9 heading 10;}}` +
		`\pard\plain\s1 The Title\par` +
		`\pard\plain\s2 A subtitle\par` +
		`\pard\plain\s3 Quoted.\par` +
		`\pard\plain\s4 Quoted too.\par` +
		`\pard\plain\s6 Chapter one\par` +
		`\pard\plain\s5     indented();\par` +
		`\pard\plain\s5 \u-1279?nal(); \par` +
		`\pard\plain\s0 Body.\par` +
		`\pard\plain\s7\par` +
		`\pard\plain\s8 Titled outline\par` +
		`\pard\plain\s9 Deep\par` +
		`\trowd\cellx3000\pard\intbl\plain\s5   cell code\cell\row` +
		`\pard\plain\s5\ls1\ilvl0 listed code\par` +
		`}`
	doc := extract(t, src, nil)
	bs := blocks(doc)
	want := []struct {
		kind  gofastcore.Kind
		level uint8
		style string
		text  string
	}{
		{gofastcore.KindHeading, 1, "title", "The Title"},
		{gofastcore.KindHeading, 2, "subtitle", "A subtitle"},
		{gofastcore.KindQuote, 1, "", "Quoted."},
		{gofastcore.KindQuote, 1, "", "Quoted too."},
		{gofastcore.KindHeading, 2, "", "Chapter one"},
		// Two paragraphs of code are one block, kept as written: the
		// indentation, and the ligature (U+FB01).
		{gofastcore.KindCode, 0, "", "    indented();\n\ufb01nal();"},
		{gofastcore.KindParagraph, 0, "", "Body."},
		{gofastcore.KindThematicBreak, 0, "", ""},
		{gofastcore.KindHeading, 1, "title", "Titled outline"},
		{gofastcore.KindHeading, 6, "", "Deep"},
		// In a table, code is text like any other.
		{gofastcore.KindTable, 0, "", ""},
		{gofastcore.KindListItem, 1, "", "listed code"},
	}
	if len(bs) != len(want) {
		t.Fatalf("%d blocks: %s", len(bs), dump(doc))
	}
	for i, w := range want {
		b := bs[i]
		if b.Kind != w.kind || b.Level != w.level || b.Attrs[gofastcore.AttrStyle] != w.style || w.text != "" && b.Text != w.text {
			t.Errorf("block %d: %s %d %q %q, want %s %d %q %q", i, b.Kind, b.Level, b.Attrs[gofastcore.AttrStyle], b.Text, w.kind, w.level, w.style, w.text)
		}
	}
	if bs[9].Attrs[gofastcore.AttrLevel] != "10" {
		t.Errorf("heading 10: %+v", bs[9].Attrs)
	}
	if got := bs[10].Table.Rows[0][0]; got != "cell code" {
		t.Errorf("cell %q", got)
	}
	if err := doc.Validate(); err != nil {
		t.Error(err)
	}
}

// TestStyleKindsInFurniture checks that a header's or a note's paragraphs
// in a quote or code style are lines of the header or the note.
func TestStyleKindsInFurniture(t *testing.T) {
	src := `{\rtf1\ansi{\stylesheet{\s5 Plain Text;}{\s3 Quote;}}` +
		`{\header\pard\plain\s5   Head code\par}` +
		`\pard Body{\footnote\pard\plain\s3 Quoted note\par\pard\plain\s5 \u-1279?x\par}\par}`
	doc := extract(t, src, nil)
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	var kinds []gofastcore.Kind
	var texts []string
	for _, b := range blocks(doc) {
		kinds = append(kinds, b.Kind)
		texts = append(texts, b.Text)
	}
	if len(kinds) != 3 || kinds[0] != gofastcore.KindHeader || texts[0] != "Head code" ||
		kinds[2] != gofastcore.KindFootnote || texts[2] != "Quoted note\nfix" {
		t.Errorf("%v %q", kinds, texts)
	}
}

// TestStyleFormatting checks that bold, italic, underline, strikethrough
// and the vertical position that a character style sets, itself or
// through \sbasedon, are spans, as go-fast-ooxml gives a run's character
// style, and that a paragraph style's are not: they describe the whole
// paragraph. A paragraph style's \v is hidden text all the same. What is
// written after a style wins, and \plain ends it.
func TestStyleFormatting(t *testing.T) {
	src := `{\rtf1\ansi{\stylesheet{\s0 Normal;}{\s1\b\i\sbasedon0 Emphatic;}{\s2\sbasedon1\i0 Bold only;}{\s3\v\b Hidden;}` +
		`{\*\cs10\ul Underlined;}{\*\cs11\strike\super\sbasedon10 Struck;}}` +
		`\pard\plain\s1 Both\par` +
		`\pard\plain\s2 Bold\par` +
		`\pard\plain\s0 A {\cs10 line} and {\cs11 struck} and {\cs10\ul0 plain}.\par` +
		`\pard\plain\s1\i Italic{\plain  none}\par` +
		`\pard\plain\s3 Hidden\par}`
	doc := extract(t, src, &gofastcore.Options{Spans: true})
	bs := blocks(doc)
	if len(bs) != 5 || bs[4].Display != gofastcore.DisplayHidden || len(bs[4].Spans) != 0 {
		t.Fatalf("%s", dump(doc))
	}
	type span struct {
		text  string
		style gofastcore.Style
	}
	got := func(b gofastcore.Block) []span {
		var out []span
		for _, s := range b.Spans {
			out = append(out, span{b.Text[s.Start:s.End], s.Style})
		}
		return out
	}
	for i, want := range [][]span{
		nil,
		nil,
		{{"line", gofastcore.StyleUnderline}, {"struck", gofastcore.StyleUnderline | gofastcore.StyleStrike | gofastcore.StyleSuper}},
		{{"Italic", gofastcore.StyleItalic}},
	} {
		g := got(bs[i])
		if len(g) != len(want) {
			t.Errorf("block %d %q: spans %+v, want %+v", i, bs[i].Text, g, want)
			continue
		}
		for j := range want {
			if g[j] != want[j] {
				t.Errorf("block %d: span %+v, want %+v", i, g[j], want[j])
			}
		}
	}
	if err := doc.Validate(); err != nil {
		t.Error(err)
	}
}
