package gofastrtf

import (
	"fmt"
	"strings"
	"testing"

	"github.com/AOShei/go-fast-core"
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
