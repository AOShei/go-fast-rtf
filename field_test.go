package gofastrtf

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// fieldCounts returns the numbers that input.external_reference and
// input.active_content give, 0 for a warning not raised.
func fieldCounts(t *testing.T, doc *gofastcore.Document) (ext, act int) {
	t.Helper()
	for _, w := range doc.Warnings {
		var n *int
		switch w.Code {
		case gofastcore.WarnInputExternalReference:
			n = &ext
		case gofastcore.WarnInputActiveContent:
			n = &act
		default:
			continue
		}
		if _, err := fmt.Sscanf(w.Message, "%d", n); err != nil {
			t.Fatalf("%s: %q: %v", w.Code, w.Message, err)
		}
	}
	return ext, act
}

// TestFieldWarnings checks that fields are counted by their type as core's
// fieldcode reads it, the same as go-fast-msbin and go-fast-ooxml count
// them, and that a field nested in another's instruction is counted once,
// by its own instruction.
func TestFieldWarnings(t *testing.T) {
	field := func(instr string) string { return `{\field{\*\fldinst ` + instr + `}{\fldrslt r}}` }
	for _, c := range []struct {
		name     string
		body     string
		ext, act int
	}{
		{"include text", field(`INCLUDETEXT "a.doc"`), 1, 0},
		{"lower case", field(`includepicture "a.png"`), 1, 0},
		{"leading space", field(`  LINK Excel.Sheet.8 "a.xls"`), 1, 0},
		{"quoted type", field(`"DDEAUTO" excel "a.xls"`), 0, 1},
		{"all kinds", field(`INCLUDE "a"`) + field(`IMPORT "b"`) + field(`DDE excel "c"`), 2, 1},
		// The type ends at a quote and at a backslash: rtf's old
		// splitter read INCLUDETEXTa.doc and INCLUDEPICTURE\d.
		{"quote ends the type", field(`INCLUDETEXT"a.doc"`), 1, 0},
		{"backslash ends the type", field(`INCLUDEPICTURE\\d "a.png"`), 1, 0},
		{"switch in braces", field(`{INCLUDEPICTURE}{\\d "a.png"}`), 1, 0},
		{"longer word", field(`INCLUDETEXTS "a.doc"`), 0, 0},
		{"macro button", field(`MACROBUTTON Envoyer Cliquez ici`), 0, 1},
		{"macro buttons", field(`macrobutton "Normal.NewMacros.Run" Click`) + field(`MACROBUTTON Save Save`), 0, 2},
		{"go to button", field(`GOTOBUTTON Fin Aller a la fin`), 0, 0},
		{"script link", field(`HYPERLINK "javascript:alert(1)"`), 0, 1},
		{"script links", field(`hyperlink "VBScript:MsgBox(1)" \\o "Tip"`) + field(`HYPERLINK \\h "javascript:x"`), 0, 2},
		{"place link", field(`HYPERLINK \\l "javascript"`), 0, 0},
		{"web link", field(`HYPERLINK "https://example.org/"`), 0, 0},
		{"print", field(`PRINT \\p page "0 0 moveto"`) + field(`print 27`), 0, 2},
		{"print date", field(`PRINTDATE`), 0, 0},
		{"database", field(`DATABASE \\d "C:\\\\data\\\\orders.mdb" \\s "SELECT * FROM Orders"`), 1, 0},
		{"referenced document", field(`RD "chapter2.doc" \\f`) + field(`rd chapter3.doc`), 2, 0},
		// Counted by the \objocx object of its result, not its instruction.
		{"control", field(`CONTROL Forms.CommandButton.1 \\s`), 0, 0},
		{"other fields", field(`PAGE`) + field(`HYPERLINK "https://example.com/"`) + field(`MERGEFIELD DDE`), 0, 0},
		// Nested fields count once each, by their own instruction.
		{"nested", field(`IF x = 1 ` + field(`INCLUDETEXT "a.doc"`) + ` ""`), 1, 0},
		{"nested twice", field(`IF 1 = 1 ` + field(`IF 2 = 2 `+field(`DDE excel "a.xls"`)+` ""`) + ` ""`), 0, 1},
		{"nested first", field(field(`INCLUDETEXT "a.doc"`)), 1, 0},
		{"nested in external", field(`INCLUDETEXT ` + field(`DDE excel "a.xls"`) + ` "x"`), 1, 1},
		{"nested and top", field(`INCLUDETEXT "a.doc"`) + field(`IF 1 = 1 `+field(`INCLUDETEXT "b.doc"`)+` ""`), 2, 0},
	} {
		doc := extract(t, wrap(`\pard A `+c.body+`\par`), nil)
		if ext, act := fieldCounts(t, doc); ext != c.ext || act != c.act {
			t.Errorf("%s: external %d active %d, want %d %d\n%s", c.name, ext, act, c.ext, c.act, dump(doc))
		}
	}
}

// TestMacroButton checks that a MACROBUTTON field, which runs a macro
// when clicked, and a HYPERLINK field whose address is javascript:, which
// runs a script when followed, are active content, worded as
// go-fast-msbin and go-fast-ooxml word them (and go-fast-odf a
// text:execute-macro field, go-fast-html such a link), that their
// instructions are their notes, and that the address is the link's.
func TestMacroButton(t *testing.T) {
	doc := extract(t, wrap(`\pard A {\field{\*\fldinst MACROBUTTON Envoyer Cliquez ici}{\fldrslt Cliquez ici}} `+
		`{\field{\*\fldinst DDE excel "a.xls"}{\fldrslt 1}} {\field{\*\fldinst HYPERLINK "javascript:alert(1)"}{\fldrslt Click}}\par`),
		&gofastcore.Options{Spans: true})
	var got string
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputActiveContent {
			got = w.Message
		}
	}
	if want := "1 DDE field, 1 address that runs a script (javascript:, vbscript:), 1 field that runs a macro; none of it is run"; got != want {
		t.Errorf("active content: %q, want %q", got, want)
	}
	var notes []string
	for _, b := range blocks(doc) {
		if b.Kind == gofastcore.KindNote {
			notes = append(notes, b.Text)
		}
	}
	if len(notes) != 3 || notes[0] != "MACROBUTTON Envoyer Cliquez ici" || notes[2] != `HYPERLINK "javascript:alert(1)"` {
		t.Errorf("notes %q\n%s", notes, dump(doc))
	}
	links := 0
	for _, b := range blocks(doc) {
		for _, sp := range b.Spans {
			if sp.Href == "javascript:alert(1)" && b.Text[sp.Start:sp.End] == "Click" {
				links++
			}
		}
	}
	if links != 1 {
		t.Errorf("the javascript: address is not the link's\n%s", dump(doc))
	}
}

// TestNestedFieldNote checks that a nested field is still written into its
// parent's instruction, and only there.
func TestNestedFieldNote(t *testing.T) {
	doc := extract(t, wrap(`\pard A {\field{\*\fldinst IF x = 1 {\field{\*\fldinst INCLUDETEXT "a.doc"}{\fldrslt in}} ""}{\fldrslt out}}\par`), nil)
	var notes []string
	for _, b := range blocks(doc) {
		if b.Kind == gofastcore.KindNote {
			notes = append(notes, b.Text)
		}
	}
	if len(notes) != 1 || notes[0] != `IF x = 1 { INCLUDETEXT "a.doc" } ""` {
		t.Fatalf("notes %q\n%s", notes, dump(doc))
	}
	if got := blocks(doc)[0].Text; !strings.HasPrefix(got, "A out") {
		t.Errorf("text %q", got)
	}
}

// TestExternalReferenceMessage checks that input.external_reference is
// worded by core's ExternalReferenceMessage, as in every library.
func TestExternalReferenceMessage(t *testing.T) {
	field := func(instr string) string { return `{\field{\*\fldinst ` + instr + `}{\fldrslt r}}` }
	for _, c := range []struct {
		body string
		want string
	}{
		{field(`INCLUDETEXT "a.doc"`), "1 reference to a file or address outside the document; nothing was fetched"},
		{field(`INCLUDETEXT "a.doc"`) + field(`INCLUDEPICTURE "b.png"`) + field(`INCLUDETEXT "a.doc"`),
			"3 references to files or addresses outside the document; nothing was fetched"},
	} {
		doc := extract(t, wrap(`\pard A `+c.body+`\par`), nil)
		var got []string
		for _, w := range doc.Warnings {
			if w.Code == gofastcore.WarnInputExternalReference {
				got = append(got, w.Message)
			}
		}
		if len(got) != 1 || got[0] != c.want || got[0] != gofastcore.ExternalReferenceMessage(len(strings.Split(c.body, `\field`))-1, "") {
			t.Errorf("messages %q, want %q", got, c.want)
		}
	}
}

// TestImageHref checks that a picture in a HYPERLINK field's result, inline
// (\pict, \shppict) or a shape's, links where the field links
// (Image.Href), with or without Spans, and that a picture outside one does
// not.
func TestImageHref(t *testing.T) {
	pict := `{\pict\pngblip 89504e47}`
	link := func(instr, result string) string {
		return `{\field{\*\fldinst HYPERLINK ` + instr + `}{\fldrslt ` + result + `}}`
	}
	for _, c := range []struct {
		name, body string
		want       []string // the Href of each image, in order
	}{
		{"inline picture", link(`"https://example.com/a"`, pict), []string{"https://example.com/a"}},
		{"shppict", link(`"https://example.com/b"`, `{\*\shppict`+pict+`}{\nonshppict{\pict\wmetafile8 0100}}`), []string{"https://example.com/b"}},
		{"shape picture", link(`"https://example.com/c"`, `{\shp{\*\shpinst{\sp{\sn pib}{\sv `+pict+`}}}}`), []string{"https://example.com/c"}},
		{"place in the document", link(`\\l "Top"`, pict), []string{"#Top"}},
		{"through INCLUDEPICTURE", link(`"https://example.com/d"`, `{\field{\*\fldinst INCLUDEPICTURE "a.png"}{\fldrslt `+pict+`}}`), []string{"https://example.com/d"}},
		{"text and picture", link(`"https://example.com/e"`, `Click `+pict), []string{"https://example.com/e"}},
		{"outside the field", link(`"https://example.com/f"`, `text`) + pict, []string{""}},
		{"in the instruction", `{\field{\*\fldinst HYPERLINK "https://example.com/g" ` + pict + `}{\fldrslt x}}`, []string{""}},
		{"other field", `{\field{\*\fldinst INCLUDEPICTURE "a.png"}{\fldrslt ` + pict + `}}`, []string{""}},
	} {
		for _, spans := range []bool{false, true} {
			doc := extract(t, wrap(`\pard A `+c.body+`\par`), &gofastcore.Options{Spans: spans})
			var got []string
			for _, b := range doc.AllBlocks() {
				if b.Kind == gofastcore.KindImage {
					got = append(got, b.Image.Href)
				}
			}
			if strings.Join(got, "|") != strings.Join(c.want, "|") {
				t.Errorf("%s (spans %v): hrefs %q, want %q\n%s", c.name, spans, got, c.want, dump(doc))
			}
		}
	}
}

// TestImageHrefMarkdown checks that Markdown writes a linked picture as a
// link around the image.
func TestImageHrefMarkdown(t *testing.T) {
	doc := extract(t, wrap(`\pard {\field{\*\fldinst HYPERLINK "https://example.com/"}{\fldrslt {\pict\pngblip 89504e47}}}\par`), nil)
	if md := doc.Markdown(); !strings.HasPrefix(md, "[![](pict-1)](<https://example.com/>)") {
		t.Errorf("markdown %q", md)
	}
}

// TestImageHrefBudget checks that a picture's link counts against the
// text budget as other link targets do.
func TestImageHrefBudget(t *testing.T) {
	href := `"https://example.com/` + strings.Repeat("x", 4000) + `"`
	one := `\pard {\field{\*\fldinst HYPERLINK ` + href + `}{\fldrslt {\pict\pngblip 89504e47}}}\par`
	doc := extract(t, wrap(strings.Repeat(one, 100)), &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 64 << 10}})
	n := 0
	for _, b := range doc.AllBlocks() {
		if b.Kind == gofastcore.KindImage {
			n++
		}
	}
	// 64 KB holds 500 images without their links and 15 with them.
	if n == 0 || n > 16 || !doc.Parts[0].Has(gofastcore.WarnLimitExceeded) {
		t.Errorf("%d images under a 64 KB budget, warnings %+v", n, doc.Parts[0].Warnings)
	}
}

// TestLinkFieldWithObject checks core's counting rule: a LINK field
// together with the linked object it shows is one place, as go-fast-msbin
// and go-fast-ooxml count it; either alone is one, and an embedded object
// does not change the field's count.
func TestLinkFieldWithObject(t *testing.T) {
	obj := func(kind string) string {
		return `{\object\` + kind + `\objw100\objh100{\*\objclass Excel.Sheet.8}{\result 42}}`
	}
	link := func(result string) string {
		return `{\field{\*\fldinst LINK Excel.Sheet.8 "C:\\\\a.xls" "Sheet1!R1C1" \\a \\f 0}{\fldrslt ` + result + `}}`
	}
	for _, c := range []struct {
		name string
		body string
		ext  int
	}{
		{"LINK and linked object", link(obj("objlink")), 1},
		{"LINK and automatic link", link(obj("objautlink")), 1},
		{"two of them", link(obj("objlink")) + link(obj("objautlink")), 2},
		{"LINK alone", link("42"), 1},
		{"linked object alone", obj("objlink"), 1},
		{"LINK and embedded object", link(obj("objemb")), 1},
		{"object after the field", link("42") + obj("objlink"), 2},
		{"INCLUDETEXT and linked object", `{\field{\*\fldinst INCLUDETEXT "a.doc"}{\fldrslt ` + obj("objlink") + `}}`, 2},
		{"LINK nested in a result", `{\field{\*\fldinst IF 1 = 1}{\fldrslt ` + link(obj("objlink")) + `}}`, 1},
	} {
		doc := extract(t, wrap(`\pard A `+c.body+`\par`), nil)
		if ext, _ := fieldCounts(t, doc); ext != c.ext {
			t.Errorf("%s: external %d, want %d\n%s", c.name, ext, c.ext, dump(doc))
		}
	}
}

// TestLinkedPictures checks that a picture linked to a file or address
// (pibFlags with msoblipflagLinkToFile, of a shape or of a picture's
// \picprop) is counted as an outside reference, as go-fast-msbin counts
// one, once with the INCLUDEPICTURE field that shows it; and that a
// shape's own hyperlink (pihlShape) is its picture's Image.Href.
func TestLinkedPictures(t *testing.T) {
	pict := func(props string) string {
		return `{\pict{\*\picprop` + props + `}\pngblip 89504e470d0a1a0a}`
	}
	linked := `{\sp{\sn pibName}{\sv http://example.com/a.png}}{\sp{\sn pibFlags}{\sv 10}}`
	shape := func(props, inner string) string {
		return `{\shp{\*\shpinst` + props + `{\sp{\sn pib}{\sv ` + inner + `}}}}`
	}
	include := func(result string) string {
		return `{\field{\*\fldinst INCLUDEPICTURE "http://example.com/a.png" \\d}{\fldrslt ` + result + `}}`
	}
	for _, c := range []struct {
		name string
		body string
		ext  int
	}{
		{"linked picture", pict(linked), 1},
		{"stored picture", pict(`{\sp{\sn pibFlags}{\sv 2}}`), 0},
		{"linked shape", shape(linked, pict(``)), 1},
		{"shape and its picture both flagged", shape(linked, pict(linked)), 1},
		{"INCLUDEPICTURE showing it", include(pict(linked)), 1},
		{"INCLUDEPICTURE showing a linked shape", include(shape(linked, pict(``))), 1},
		{"INCLUDEPICTURE alone", include(`x`), 1},
		{"two pictures", pict(linked) + pict(linked), 2},
	} {
		doc := extract(t, wrap(`\pard A `+c.body+`\par`), nil)
		if ext, _ := fieldCounts(t, doc); ext != c.ext {
			t.Errorf("%s: external %d, want %d\n%s", c.name, ext, c.ext, dump(doc))
		}
	}
	hl := `{\sp{\sn pihlShape}{\sv {\*\hl{\hlfr Example - #}{\hlsrc http://example.com/}{\hlloc #part}}}}`
	doc := extract(t, wrap(`\pard A `+shape(hl, pict(``))+pict(hl)+`\par`), nil)
	var hrefs []string
	for _, b := range blocks(doc) {
		if b.Image != nil {
			hrefs = append(hrefs, b.Image.Href)
		}
	}
	if len(hrefs) != 2 || hrefs[0] != "http://example.com/#part" || hrefs[1] != "http://example.com/#part" {
		t.Errorf("hrefs %q", hrefs)
	}
	if ext, _ := fieldCounts(t, doc); ext != 0 {
		t.Errorf("a hyperlink is counted: %d", ext)
	}
}

// TestHyperlinkEmptyPlace checks that \l "#", which Word writes for no
// place in the target, adds nothing to the address.
func TestHyperlinkEmptyPlace(t *testing.T) {
	doc := extract(t, wrap(`\pard {\field{\*\fldinst HYPERLINK "http://example.com/" \\l "#"}{\fldrslt {\pict\pngblip 89504e47}}}`+
		`{\field{\*\fldinst HYPERLINK \\l "#top"}{\fldrslt {\pict\pngblip 89504e47}}}\par`), nil)
	var hrefs []string
	for _, b := range blocks(doc) {
		if b.Image != nil {
			hrefs = append(hrefs, b.Image.Href)
		}
	}
	if len(hrefs) != 2 || hrefs[0] != "http://example.com/" || hrefs[1] != "#top" {
		t.Errorf("hrefs %q", hrefs)
	}
}
