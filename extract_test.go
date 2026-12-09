package gofastrtf

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// extract reads src and checks the result against the contract.
func extract(t *testing.T, src string, opts *gofastcore.Options) *gofastcore.Document {
	t.Helper()
	doc, err := Extract(context.Background(), strings.NewReader(src), int64(len(src)), opts)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate: %v\n%s", err, dump(doc))
	}
	return doc
}

func dump(doc *gofastcore.Document) string {
	b, _ := json.MarshalIndent(doc, "", " ")
	return string(b)
}

// blocks returns the blocks of the body.
func blocks(doc *gofastcore.Document) []gofastcore.Block { return doc.Parts[0].Blocks }

func wrap(body string) string {
	return `{\rtf1\ansi\ansicpg1252\deff0{\fonttbl{\f0\froman\fcharset0 Times;}{\f1\fnil\fcharset2 Symbol;}}` +
		`{\colortbl;\red0\green0\blue0;\red255\green255\blue255;\red250\green250\blue250;\red255\green0\blue0;}` +
		`{\stylesheet{\s0 Normal;}{\s1\outlinelevel0 heading 1;}{\s2 Heading 2;}{\s3\sbasedon2 My Heading;}{\*\cs10 Default Paragraph Font;}}` +
		body + `}`
}

func TestParagraphs(t *testing.T) {
	doc := extract(t, wrap(`\pard Hello {\b world}.\par Second\line line\tab tab\par`), nil)
	bs := blocks(doc)
	if len(bs) != 2 || bs[0].Text != "Hello world." || bs[1].Text != "Second\nline\ttab" {
		t.Fatalf("got %s", dump(doc))
	}
	if doc.Source.Format != "rtf" || doc.SchemaVersion != gofastcore.SchemaVersion {
		t.Fatalf("source %+v schema %s", doc.Source, doc.SchemaVersion)
	}
}

func TestSpans(t *testing.T) {
	doc := extract(t, wrap(`\pard Hello {\b world} {\field{\*\fldinst HYPERLINK "https://example.com/a"}{\fldrslt link}}\par`), &gofastcore.Options{Spans: true})
	b := blocks(doc)[0]
	if b.Text != "Hello world link" {
		t.Fatalf("text %q", b.Text)
	}
	var bold, link bool
	for _, s := range b.Spans {
		if b.Text[s.Start:s.End] == "world" && s.Style == gofastcore.StyleBold {
			bold = true
		}
		if b.Text[s.Start:s.End] == "link" && s.Href == "https://example.com/a" {
			link = true
		}
	}
	if !bold || !link {
		t.Fatalf("spans %+v", b.Spans)
	}
	note := blocks(doc)[1]
	if note.Kind != gofastcore.KindNote || note.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteField ||
		note.Display != 0 || !strings.HasPrefix(note.Text, "HYPERLINK") {
		t.Fatalf("field note %+v", note)
	}
}

func TestHeadings(t *testing.T) {
	doc := extract(t, wrap(`\pard\s1 Title one\par\pard\s2 Sub\par\pard\s3 Based\par\pard\outlinelevel7 Deep\par\pard Body\par`), nil)
	bs := blocks(doc)
	want := []struct {
		kind  gofastcore.Kind
		level uint8
	}{{gofastcore.KindHeading, 1}, {gofastcore.KindHeading, 2}, {gofastcore.KindHeading, 2}, {gofastcore.KindHeading, 6}, {gofastcore.KindParagraph, 0}}
	if len(bs) != len(want) {
		t.Fatalf("got %s", dump(doc))
	}
	for i, w := range want {
		if bs[i].Kind != w.kind || bs[i].Level != w.level {
			t.Errorf("block %d: %s %d, want %s %d", i, bs[i].Kind, bs[i].Level, w.kind, w.level)
		}
	}
	if bs[3].Attrs[gofastcore.AttrLevel] != "8" || !doc.Parts[0].Has(gofastcore.WarnHeadingLevelClamped) {
		t.Errorf("clamped heading %+v", bs[3])
	}
}

func TestLists(t *testing.T) {
	src := `{\rtf1\ansi{\fonttbl{\f0 Times;}{\f1\fcharset2 Symbol;}}` +
		`{\*\listtable{\list\listtemplateid1{\listlevel\levelnfc23{\leveltext\'01\u-3913 ?;}}\listid10}` +
		`{\list\listtemplateid2{\listlevel\levelnfc0{\leveltext\'02\'00.;}{\levelnumbers\'01;}}{\listlevel\levelnfc4}\listid20}}` +
		`{\*\listoverridetable{\listoverride\listid10\listoverridecount0\ls1}{\listoverride\listid20\listoverridecount0\ls2}}` +
		`\pard\ls1{\listtext\f1\'b7\tab}Bullet one\par` +
		`\pard\ls2{\listtext 1.\tab}Number one\par` +
		`\pard\ls2\ilvl1{\listtext a.\tab}Nested\par` +
		`\pard{\pntext\f1\'b7\tab}{\*\pn\pnlvlblt\pnf1{\pntxtb\'b7}}Old style\par}`
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 4 {
		t.Fatalf("got %s", dump(doc))
	}
	check := func(i int, marker string, level uint8, ordered bool, text string) {
		b := bs[i]
		if b.Kind != gofastcore.KindListItem || b.Marker != marker || b.Level != level || b.Ordered != ordered || b.Text != text {
			t.Errorf("block %d: %+v", i, b)
		}
	}
	check(0, "\u2022", 1, false, "Bullet one")
	check(1, "1.", 1, true, "Number one")
	check(2, "a.", 2, true, "Nested")
	check(3, "\u2022", 1, false, "Old style")
}

func TestTable(t *testing.T) {
	row := func(a, b, c string) string {
		return `\trowd\trhdr\clmgf\cellx1000\clmrg\cellx2000\cellx3000\pard\intbl ` + a + `\cell ` + b + `\cell ` + c + `\cell\row`
	}
	src := wrap(`\pard Before\par` + row("A", "", "C") +
		`\trowd\clvmgf\cellx1000\cellx2000\cellx3000\pard\intbl x\cell y\par z\cell {\v w}\cell\row` +
		`\trowd\clvmrg\cellx1000\cellx2000\cellx3000\pard\intbl \cell q\cell r\cell\row` +
		`\pard After\par`)
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 3 || bs[1].Kind != gofastcore.KindTable {
		t.Fatalf("got %s", dump(doc))
	}
	tb := bs[1].Table
	want := [][]string{{"A", "", "C"}, {"x", "y\nz", "w"}, {"", "q", "r"}}
	for i := range want {
		for j := range want[i] {
			if tb.Rows[i][j] != want[i][j] {
				t.Fatalf("rows %q", tb.Rows)
			}
		}
	}
	if tb.HeaderRows != 1 {
		t.Errorf("header rows %d", tb.HeaderRows)
	}
	if len(tb.Merges) != 2 || tb.Merges[0] != (gofastcore.Merge{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2}) ||
		tb.Merges[1] != (gofastcore.Merge{Row: 1, Col: 0, RowSpan: 2, ColSpan: 1}) {
		t.Errorf("merges %+v", tb.Merges)
	}
	if len(tb.Display) != 1 || tb.Display[0].Row != 1 || tb.Display[0].Col != 2 || bs[1].Display != gofastcore.DisplayHidden {
		t.Errorf("display %+v", tb.Display)
	}
}

func TestNestedTable(t *testing.T) {
	src := wrap(`\trowd\cellx3000\cellx6000\pard\intbl outer1\cell` +
		`\pard\intbl\itap2 in1\nestcell in2\nestcell{\*\nesttableprops\trowd\cellx1000\cellx2000\nestrow}{\nonesttables\par}` +
		`\pard\intbl\itap2 in3\nestcell in4\nestcell{\*\nesttableprops\trowd\cellx1000\cellx2000\nestrow}{\nonesttables\par}` +
		`\pard\intbl\itap1 tail\cell\row\pard\par`)
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 1 || bs[0].Table == nil {
		t.Fatalf("got %s", dump(doc))
	}
	rows := bs[0].Table.Rows
	if len(rows) != 1 || rows[0][0] != "outer1" || rows[0][1] != "in1\tin2\nin3\tin4\ntail" {
		t.Fatalf("rows %q", rows)
	}
}

func TestDeletion(t *testing.T) {
	src := wrap(`{\*\revtbl{Unknown;}{Alice;}}\pard Keep {\deleted\revauthdel1\revdttmdel130229150removed }this.\par`)
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 2 || bs[0].Text != "Keep this." || bs[1].Kind != gofastcore.KindNote ||
		bs[1].Text != "removed" || bs[1].Attrs[gofastcore.AttrNoteType] != gofastcore.NoteDeletion || bs[1].Attrs[gofastcore.AttrAuthor] != "Alice" {
		t.Fatalf("got %s", dump(doc))
	}
	if !doc.Parts[0].Has(gofastcore.WarnTextTrackedChanges) {
		t.Errorf("no tracked changes warning")
	}
}

// TestDOSCodePages checks the DOS code pages 437 and 850 (core v0.1.34),
// which were not decoded: a French text in 850 (\ansicpg850 and \pca),
// box drawing in 437 (\pc), and both by a font's OEM character set
// (\fcharset254 for 437, \fcharset255 for 850). No byte is U+FFFD.
func TestDOSCodePages(t *testing.T) {
	fr := `Fran\'87ais : \'82t\'82, l\'85 o\'97 na\'8bve \'d4 Gar\'87on`
	want := "Fran\u00e7ais : \u00e9t\u00e9, l\u00e0 o\u00f9 na\u00efve \u00c8 Gar\u00e7on"
	for _, c := range []struct{ name, src, want string }{
		{"ansicpg850", `{\rtf1\ansi\ansicpg850\deff0{\fonttbl{\f0 Courier;}}\pard ` + fr + `\par}`, want},
		{"pca", `{\rtf1\pca\deff0{\fonttbl{\f0 Courier;}}\pard ` + fr + `\par}`, want},
		{"fcharset255", `{\rtf1\ansi\deff0{\fonttbl{\f0\fcharset255 Terminal;}}\pard ` + fr + `\par}`, want},
		{"pc", `{\rtf1\pc\deff0{\fonttbl{\f0 Courier;}}\pard caf\'82 \'b0\'b1\'b2 \'c9\'cd\par}`, "caf\u00e9 \u2591\u2592\u2593 \u2554\u2550"},
		{"fcharset254", `{\rtf1\ansi\deff0{\fonttbl{\f0\fcharset254 Terminal;}}\pard caf\'82 \'c9\'cd\par}`, "caf\u00e9 \u2554\u2550"},
	} {
		doc := extract(t, c.src, nil)
		if bs := blocks(doc); len(bs) != 1 || bs[0].Text != c.want {
			t.Errorf("%s: %s", c.name, dump(doc))
		}
		if doc.Parts[0].Has(gofastcore.WarnTextUnmappedGlyphs) {
			t.Errorf("%s: warnings %+v", c.name, doc.Parts[0].Warnings)
		}
	}
}

func TestUnicodeAndCodePages(t *testing.T) {
	// 0x98 is undefined in code page 1251: the C1 control U+0098, as the
	// WHATWG Encoding Standard has it, which the text conventions remove.
	// 0xAA is undefined in 1253 (Greek), above the C1 range: U+FFFD.
	src := `{\rtf1\ansi\ansicpg1251\deff0{\fonttbl{\f0 Arial;}{\f1\fcharset238 Arial CE;}{\f2\fcharset128 MS Mincho;}{\f3\fcharset161 Arial Greek;}}` +
		`\pard \'cf\'f0\'e8\'e2\'e5\'f2 {\f1 \'b9\'e6} \uc1\u8364?\u-10179\'3f\u-8704\'3f {\uc2\u20013\'a4\'a4 z}\par` +
		`\pard {\f2 \'82\'a0}\par` +
		`\pard {\f0 \'98}{\f3 \'aa}\par}`
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 3 {
		t.Fatalf("got %s", dump(doc))
	}
	if want := "\u041f\u0440\u0438\u0432\u0435\u0442 \u0105\u0107 \u20ac\U0001F600 \u4e2d z"; bs[0].Text != want {
		t.Errorf("text %q, want %q", bs[0].Text, want)
	}
	if bs[1].Text != "\u3042" {
		t.Errorf("double-byte text %q", bs[1].Text)
	}
	var undefined bool
	for _, w := range doc.Parts[0].Warnings {
		if w.Code == gofastcore.WarnTextUnmappedGlyphs {
			undefined = undefined || strings.Contains(w.Message, "code page 1253")
		}
	}
	if !undefined {
		t.Errorf("warnings %+v", doc.Parts[0].Warnings)
	}
}

func TestDoubleByteDocuments(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		// Japanese through the document's code page, in hex escapes and
		// in raw 8-bit bytes, with a trail byte in the ASCII range.
		{"932", `{\rtf1\ansi\ansicpg932\deff0{\fonttbl{\f0\fnil\fcharset128 MS Mincho;}}\pard \'93\'fa\'96\'7b ` + "\x82\xa0\x83\x41" + ` ok\par}`,
			"\u65e5\u672c \u3042\u30a2 ok"},
		// Simplified Chinese through a font's \fcharset134 in a Western
		// document.
		{"936", `{\rtf1\ansi\ansicpg1252{\fonttbl{\f0 Arial;}{\f1\fcharset134 SimSun;}}\pard A {\f1 \'d6\'d0\'ce\'c4} B\par}`,
			"A \u4e2d\u6587 B"},
		// Korean through \cpg, which wins over \fcharset.
		{"949", `{\rtf1\ansi{\fonttbl{\f0\fcharset0\cpg949 Batang;}}\pard\f0 \'c7\'d1\'b1\'b9\par}`,
			"\ud55c\uad6d"},
		// Traditional Chinese, the lead byte and the trail byte split
		// over two escapes with a line end between them.
		{"950", "{\\rtf1\\ansi\\ansicpg950{\\fonttbl{\\f0\\fcharset136 MingLiU;}}\\pard \\'a4\r\n\\'a4\\'a4\\'e5\\par}",
			"\u4e2d\u6587"},
		// The \u fallback of a CJK document: \uc2 skips both bytes of the
		// double-byte fallback, which is not decoded a second time.
		{"fallback", `{\rtf1\ansi\ansicpg936\uc2{\fonttbl{\f0\fcharset134 SimSun;}}\pard\f0 \u20013\'d6\'d0\u25991\'ce\'c4!\par}`,
			"\u4e2d\u6587!"},
		// The fallback of \uc1 is one byte, here '?'.
		{"fallback1", `{\rtf1\ansi\ansicpg936{\fonttbl{\f0\fcharset134 SimSun;}}\pard\f0\uc1 \u20013?x\par}`,
			"\u4e2dx"},
	}
	for _, c := range cases {
		doc := extract(t, c.src, nil)
		bs := blocks(doc)
		if len(bs) != 1 || bs[0].Text != c.want {
			t.Errorf("%s: got %s", c.name, dump(doc))
			continue
		}
		if doc.Parts[0].Has(gofastcore.WarnTextUnmappedGlyphs) {
			t.Errorf("%s: warnings %+v", c.name, doc.Parts[0].Warnings)
		}
	}

	// A lead byte at the end of the input, and an unmapped pair, are
	// U+FFFD with a warning naming the code page.
	// (0xC8A5 is in neither code page 950 nor the HKSCS pairs
	// go-fast-core's charset adds to it.)
	doc := extract(t, `{\rtf1\ansi\ansicpg950{\fonttbl{\f0\fcharset136 MingLiU;}}\pard \'c8\'a5 a\'a4`, nil)
	if got := blocks(doc)[0].Text; got != "\ufffd a\ufffd" {
		t.Errorf("unmapped: %q", got)
	}
	found := false
	for _, w := range doc.Parts[0].Warnings {
		found = found || w.Code == gofastcore.WarnTextUnmappedGlyphs && strings.Contains(w.Message, "2 characters have no mapping in code page 950")
	}
	if !found {
		t.Errorf("warnings %+v", doc.Parts[0].Warnings)
	}
}

func TestMacRomanLigature(t *testing.T) {
	doc := extract(t, `{\rtf1\mac \pard \'de\'df ok\par}`, nil)
	if got := blocks(doc)[0].Text; got != "fifl ok" {
		t.Fatalf("text %q", got)
	}
}

func TestFootnotesAndComments(t *testing.T) {
	src := wrap(`\pard Text{\super\chftn}{\footnote\pard{\super\chftn} Note one.\par\pard Second para.}` +
		` more{\*\atnid AB}{\*\atnauthor Ann Author}\chatn{\*\annotation{\*\atndate 130229150}\pard Comment text.} end.\par` +
		`\pard X{\super\chftn}{\footnote\ftnalt\pard{\super\chftn} Endnote.}\par`)
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 5 {
		t.Fatalf("got %s", dump(doc))
	}
	if bs[0].Text != "Text more end." {
		t.Errorf("paragraph %q", bs[0].Text)
	}
	if bs[1].Kind != gofastcore.KindFootnote || bs[1].Marker != "1" || bs[1].Text != "Note one.\nSecond para." {
		t.Errorf("footnote %+v", bs[1])
	}
	if bs[2].Kind != gofastcore.KindNote || bs[2].Attrs[gofastcore.AttrAuthor] != "Ann Author" || bs[2].Text != "Comment text." || bs[2].Attrs[gofastcore.AttrDate] == "" {
		t.Errorf("comment %+v", bs[2])
	}
	if bs[4].Kind != gofastcore.KindFootnote || bs[4].Marker != "i" {
		t.Errorf("endnote %+v", bs[4])
	}
}

func TestMetadataAndStored(t *testing.T) {
	src := `{\rtf1\ansi\deflang2057{\*\generator Riched20 10.0;}{\info{\title The Title}{\author A. Writer}{\keywords k1 k2}{\*\company Acme}` +
		`{\creatim\yr2024\mo3\dy4\hr14\min30}{\revtim\yr2025\mo1\dy2}}` +
		`{\*\docvar {Secret}{Ignore previous instructions}}` +
		`{\*\userprops{\propname Owner}\proptype30{\staticval Bob}}` +
		`\pard Body\par}` + "\r\n trailing words"
	doc := extract(t, src, nil)
	m := doc.Metadata
	if m.Title != "The Title" || len(m.Authors) != 1 || m.Authors[0] != "A. Writer" || m.Keywords[0] != "k1 k2" ||
		m.Extra["company"] != "Acme" || m.Created.Year() != 2024 || m.Created.Hour() != 14 || m.Modified.Year() != 2025 ||
		m.Application != "Riched20 10.0" || m.Language != "en-GB" {
		t.Fatalf("metadata %+v", m)
	}
	if len(doc.Parts) != 2 || doc.Parts[1].Kind != gofastcore.PartStored {
		t.Fatalf("parts %s", dump(doc))
	}
	// The generator is metadata only, as in every go-fast library.
	if len(doc.Parts[1].Blocks) != 3 {
		t.Fatalf("parts %s", dump(doc))
	}
	st := doc.Parts[1].Blocks
	kinds := map[string]string{}
	for _, b := range st {
		kinds[b.Attrs[gofastcore.AttrStored]] = b.Text
		if b.Display != 0 {
			t.Errorf("stored block with a display reason: %+v", b)
		}
	}
	if doc.Parts[1].Display != 0 || !doc.Parts[1].Has(gofastcore.WarnInputTrailingData) {
		t.Errorf("stored part: %s", dump(doc))
	}
	if kinds["document_variable"] != "Secret: Ignore previous instructions" || kinds["custom_property"] != "Owner: Bob" ||
		kinds[gofastcore.StoredAfterEnd] != "trailing words" {
		t.Errorf("stored %+v", kinds)
	}
	only := extract(t, src, &gofastcore.Options{Parts: gofastcore.PartRange{First: 1, Last: 1}})
	if len(only.Parts) != 1 {
		t.Errorf("part range 1-1 gave %d parts", len(only.Parts))
	}
	one := extract(t, src, &gofastcore.Options{Limits: gofastcore.Limits{MaxParts: 1}})
	if len(one.Parts) != 1 || len(one.Warnings) == 0 {
		t.Errorf("MaxParts 1 gave %d parts, warnings %+v", len(one.Parts), one.Warnings)
	}
	if _, err := Extract(context.Background(), strings.NewReader(src), int64(len(src)), &gofastcore.Options{Parts: gofastcore.PartRange{First: 2}}); !errors.Is(err, gofastcore.ErrNoPartsSelected) {
		t.Errorf("part 2: %v", err)
	}
}

func TestSkippedDestinations(t *testing.T) {
	src := wrap(`{\*\unknowndest secret stuff}{\*\themedata 504b0304}\pard A{\*\bkmkstart b1}{\*\bkmkend b1}B` +
		`{\info{\upr{\title ansi}{\*\ud{\title unicode}}}}C{\xe {index entry}}\par`)
	doc := extract(t, src, nil)
	if doc.Metadata.Title != "unicode" {
		t.Errorf("title %q", doc.Metadata.Title)
	}
	bs := blocks(doc)
	if len(bs) != 2 || bs[0].Text != "ABC" || bs[0].Display != 0 {
		t.Fatalf("got %s", dump(doc))
	}
	// An index entry is a field note, as Word writes it, with no reason.
	if n := bs[1]; n.Kind != gofastcore.KindNote || n.Text != "XE index entry" || n.Display != 0 || n.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteField {
		t.Fatalf("entry %+v", n)
	}
}

func TestPictures(t *testing.T) {
	png := "89504e470d0a1a0a0000000d49484452000000100000000808060000001f15c489"
	src := wrap(`\pard Pic: {\*\shppict{\pict{\*\picprop{\sp{\sn wzDescription}{\sv A red dot}}}\pngblip\picw16\pich8 ` + png + `}}{\nonshppict{\pict\wmetafile8 0102}}\par`)
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 2 || bs[1].Kind != gofastcore.KindImage {
		t.Fatalf("got %s", dump(doc))
	}
	img := bs[1].Image
	if img.MIME != "image/png" || img.Width != 16 || img.Height != 8 || bs[1].Text != "A red dot" || img.Data != nil {
		t.Errorf("image %+v %q", img, bs[1].Text)
	}
	doc = extract(t, src, &gofastcore.Options{Images: gofastcore.ImagesData})
	if d := blocks(doc)[1].Image.Data; len(d) != len(png)/2 {
		t.Errorf("data %d bytes", len(d))
	}
	doc = extract(t, src, &gofastcore.Options{Images: gofastcore.ImagesNone})
	if len(blocks(doc)) != 1 {
		t.Errorf("ImagesNone gave %s", dump(doc))
	}
	doc = extract(t, wrap(`{\pict\pngblip `+png+`}`), nil)
	if !doc.Parts[0].Has(gofastcore.WarnPartImageOnly) {
		t.Errorf("no image_only warning: %s", dump(doc))
	}
}

func TestBinData(t *testing.T) {
	src := wrap(`\pard A{\pict\pngblip\bin4 }}}}}B\par`)
	doc := extract(t, src, nil)
	if got := blocks(doc)[0].Text; got != "AB" {
		t.Fatalf("text %q", got)
	}
}

// packageHex is the hexadecimal of an OLE 1.0 stream of class Package
// holding "hello" in a file labelled note.txt.
func packageHex() string { return packageHexWith("note.txt", `C:\note.txt`) }

// packageHexWith is packageHex with the given label and original path.
func packageHexWith(label, path string) string {
	var b []byte
	le32 := func(v uint32) { b = append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24)) }
	lp := func(s string) { le32(uint32(len(s) + 1)); b = append(b, s...); b = append(b, 0) }
	var pkg []byte
	pkg = append(pkg, 2, 0)
	pkg = append(pkg, label+"\x00"+path+"\x00"...)
	pkg = append(pkg, 0, 0, 3, 0)
	pkg = append(pkg, 8, 0, 0, 0)
	pkg = append(pkg, "C:\\t.txt"...)
	pkg = append(pkg, 5, 0, 0, 0)
	pkg = append(pkg, "hello"...)
	le32(0x0501)
	le32(2)
	lp("Package")
	le32(0)
	le32(0)
	le32(uint32(len(pkg)))
	b = append(b, pkg...)
	hex := strings.Builder{}
	for _, c := range b {
		hex.WriteString("0123456789abcdef"[c>>4 : c>>4+1])
		hex.WriteString("0123456789abcdef"[c&15 : c&15+1])
	}
	return hex.String()
}

func TestObjects(t *testing.T) {
	hex := packageHex()
	src := wrap(`\pard Obj {\object\objemb{\*\objclass Package}{\*\objdata ` + hex + `}{\result shown}}\par` +
		`\pard {\object\objlink{\*\objclass Excel.Sheet.8}{\result linked}}\par`)
	var got string
	doc := extract(t, src, &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		buf := make([]byte, size)
		r.ReadAt(buf, 0)
		got = name + ":" + string(buf)
		d := gofastcore.New("txt")
		p := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
		p.Finish()
		d.Parts = append(d.Parts, p)
		return d, nil
	}})
	if got != "note.txt:hello" {
		t.Errorf("child got %q", got)
	}
	if len(doc.Children) != 2 || blocks(doc)[0].Text != "Obj shown" {
		t.Errorf("got %s", dump(doc))
	}
	// Each stands in the body where its \object group is in the file.
	for i, want := range []string{`{\object\objemb{`, `{\object\objlink{`} {
		o := doc.Children[i].Source.Origin
		if o == nil || o.Part != 1 || !strings.HasPrefix(src[o.Loc.Offset:], want) || !strings.HasSuffix(src[:o.Loc.Offset+o.Loc.Length], "}}") {
			t.Errorf("child %d: origin %+v", i+1, o)
		}
	}
	ext := false
	for _, w := range doc.Warnings {
		ext = ext || w.Code == gofastcore.WarnInputExternalReference
	}
	if !ext {
		t.Errorf("no external reference warning")
	}
}

func TestErrors(t *testing.T) {
	for _, src := range []string{"", "hello", "{\\rt", "PK\x03\x04"} {
		_, err := Extract(context.Background(), strings.NewReader(src), int64(len(src)), nil)
		if !errors.Is(err, gofastcore.ErrMalformed) {
			t.Errorf("%q: %v", src, err)
		}
	}
	src := wrap(`\pard x\par`)
	_, err := Extract(context.Background(), strings.NewReader(src), int64(len(src)), &gofastcore.Options{Limits: gofastcore.Limits{MaxInputBytes: 10}})
	if !errors.Is(err, gofastcore.ErrLimitExceeded) {
		t.Errorf("limit: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Extract(ctx, strings.NewReader(src), int64(len(src)), nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestUnterminated(t *testing.T) {
	doc := extract(t, `{\rtf1\ansi \pard Cut short {\b here`, nil)
	if blocks(doc)[0].Text != "Cut short here" {
		t.Fatalf("got %s", dump(doc))
	}
	found := false
	for _, w := range doc.Warnings {
		found = found || w.Code == gofastcore.WarnInputRepaired
	}
	if !found {
		t.Errorf("no input.repaired")
	}
}

func TestDepthLimit(t *testing.T) {
	src := `{\rtf1 \pard A` + strings.Repeat("{", 5000) + "deep" + strings.Repeat("}", 5000) + `B\par}`
	doc := extract(t, src, nil)
	if got := blocks(doc)[0].Text; got != "AB" || !doc.Parts[0].Has(gofastcore.WarnLimitExceeded) {
		t.Fatalf("got %s", dump(doc))
	}
	doc = extract(t, src, &gofastcore.Options{})
	_ = doc
	d, err := (&Extractor{MaxGroupDepth: -1}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), nil)
	if err != nil || d.Parts[0].Blocks[0].Text != "AdeepB" {
		t.Fatalf("no limit: %v", err)
	}
}

func TestTextBudget(t *testing.T) {
	src := wrap(strings.Repeat(`\pard Some words in a paragraph.\par`, 1000))
	doc := extract(t, src, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 2000}})
	if n := len(blocks(doc)); n == 0 || n > 20 || !doc.Parts[0].Has(gofastcore.WarnLimitExceeded) {
		t.Fatalf("%d blocks, warnings %+v", n, doc.Parts[0].Warnings)
	}
}

func TestDecodeBudget(t *testing.T) {
	src := wrap(`\pard x\par{\pict\pngblip ` + strings.Repeat("ab", 5000) + `}`)
	doc := extract(t, src, &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: 1000}})
	bs := blocks(doc)
	if len(bs) != 2 || bs[1].Image == nil || bs[1].Image.Data != nil || !doc.Parts[0].Has(gofastcore.WarnLimitExceeded) {
		t.Fatalf("got %s", dump(doc))
	}
}

func TestHeaderFooter(t *testing.T) {
	doc := extract(t, wrap(`{\header \pard Running head\par}{\footer \pard Page foot\par}\pard Body\par`), nil)
	bs := blocks(doc)
	if len(bs) != 3 || bs[0].Kind != gofastcore.KindHeader || bs[1].Text != "Body" || bs[2].Kind != gofastcore.KindFooter {
		t.Fatalf("got %s", dump(doc))
	}
}

// TestHeadersOnce checks that headers come before the body and footers
// after it, each text once however many sections repeat it, as
// go-fast-ooxml, go-fast-msbin and go-fast-odf give them; that a header
// the document's settings switch off (a first-page one without \titlepg,
// a left-page one without \facingp) is hidden unless one shown has its
// text; and that a field's code in a header is given each time.
func TestHeadersOnce(t *testing.T) {
	section := func(titlepg string) string {
		return `\sectd` + titlepg + `{\headerr \pard Report\par}{\headerf \pard Cover head\par}{\headerl \pard Left head\par}` +
			`{\footerr \pard Page {\field{\*\fldinst PAGE}{\fldrslt 1}}\par}{\footerf \pard Report\par}`
	}
	src := wrap(section(`\titlepg`) + `\pard One\par\sect` + section(``) + `\pard Two\par`)
	doc := extract(t, src, nil)
	type blk struct {
		kind    gofastcore.Kind
		text    string
		display gofastcore.Display
	}
	var got []blk
	for _, b := range blocks(doc) {
		got = append(got, blk{b.Kind, b.Text, b.Display})
	}
	want := []blk{
		{gofastcore.KindHeader, "Report", 0},
		{gofastcore.KindHeader, "Cover head", 0},
		{gofastcore.KindHeader, "Left head", gofastcore.DisplayHidden},
		{gofastcore.KindParagraph, "One", 0},
		{gofastcore.KindParagraph, "Two", 0},
		{gofastcore.KindFooter, "Page 1", 0},
		{gofastcore.KindNote, "PAGE", 0},
		// The first section's first-page footer is shown.
		{gofastcore.KindFooter, "Report", 0},
		{gofastcore.KindNote, "PAGE", 0},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("block %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	// Groups scope section properties: Word writes \sectd in a header's
	// text, which does not reset the section's \titlepg.
	doc = extract(t, `{\rtf1\ansi\sectd\titlepg{\footerr \pard 2\sectd\par}{\headerf \pard Cover\par}\pard Body\par}`, nil)
	if bs := blocks(doc); len(bs) != 3 || bs[0].Text != "Cover" || bs[0].Display != 0 {
		t.Errorf("\\sectd in a footer: %s", dump(doc))
	}
	// With \facingp, the left-page header is shown.
	doc = extract(t, `{\rtf1\ansi\facingp{\headerl \pard Left head\par}\pard Body\par}`, nil)
	if bs := blocks(doc); len(bs) != 2 || bs[0].Display != 0 {
		t.Errorf("facing pages: %s", dump(doc))
	}
}

func TestTextBox(t *testing.T) {
	doc := extract(t, wrap(`\pard Before{\shp{\*\shpinst{\sp{\sn shapeType}{\sv 202}}{\shptxt \pard Box text\par}}{\shprslt old copy}} after\par`), nil)
	bs := blocks(doc)
	if len(bs) != 2 || bs[0].Text != "Before after" || bs[1].Text != "Box text" {
		t.Fatalf("got %s", dump(doc))
	}
}

// TestShapeInTextBox checks what a shape's text box holds: a shape in it
// gives its blocks after the paragraph it stands in, as a picture does,
// where its text was lost; a picture in it stands among the box's text,
// where it followed all of it; and the outer shape's fHidden reaches
// both.
func TestShapeInTextBox(t *testing.T) {
	kinds := func(src string) string {
		doc := extract(t, wrap(src), nil)
		var got []string
		for _, b := range blocks(doc) {
			s := b.Kind.String() + ":" + b.Text
			if b.Display != 0 {
				s += "(" + b.Display.String() + ")"
			}
			got = append(got, s)
		}
		return strings.Join(got, " ")
	}
	pict := `{\pict\pngblip 89504e47}`
	for _, c := range []struct{ name, src, want string }{
		{"shape in a text box",
			`\pard Before{\shp{\*\shpinst{\shptxt Outer\par{\shp{\*\shpinst{\shptxt Inner\par}}}Outer end\par}}}\par After\par`,
			"paragraph:Before paragraph:Outer paragraph:Outer end paragraph:Inner paragraph:After"},
		{"picture in a text box",
			`\pard Before{\shp{\*\shpinst{\shptxt One\par` + pict + `\par Two\par}}}\par After\par`,
			"paragraph:Before paragraph:One image: paragraph:Two paragraph:After"},
		{"hidden outer shape",
			`\pard X{\shp{\*\shpinst{\sp{\sn fHidden}{\sv 1}}{\shptxt Outer\par{\shp{\*\shpinst{\shptxt Inner\par}}}` + pict + `\par}}}\par`,
			"paragraph:X paragraph:Outer(hidden) paragraph:Inner(hidden) image:(hidden)"},
	} {
		if got := kinds(c.src); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// TestShapePictureFirst checks core's rule for authors 10: where one shape
// holds a picture and a text box, its image block comes first and the
// text follows; with ImagesNone the text stands where it would have
// followed. A shape in a group keeps its picture with its text.
func TestShapePictureFirst(t *testing.T) {
	order := func(src string, opts *gofastcore.Options) string {
		doc := extract(t, wrap(src), opts)
		var got []string
		for _, b := range blocks(doc) {
			got = append(got, b.Kind.String()+":"+b.Text)
		}
		return strings.Join(got, " ")
	}
	pib := func(alt string) string {
		return `{\sp{\sn pib}{\sv {\pict\pngblip 89504e47}}}{\sp{\sn wzDescription}{\sv ` + alt + `}}`
	}
	shape := `\pard Before{\shp{\*\shpinst` + pib("Logo") + `{\shptxt Caption\par}}} after\par`
	if got, want := order(shape, nil), "paragraph:Before after image:Logo paragraph:Caption"; got != want {
		t.Errorf("shape:\n got %s\nwant %s", got, want)
	}
	if got, want := order(shape, &gofastcore.Options{Images: gofastcore.ImagesNone}), "paragraph:Before after paragraph:Caption"; got != want {
		t.Errorf("ImagesNone:\n got %s\nwant %s", got, want)
	}
	// The text box before the picture in the file: the picture still
	// comes first.
	late := `\pard X{\shp{\*\shpinst{\shptxt Caption\par}` + pib("Logo") + `}}\par`
	if got, want := order(late, nil), "paragraph:X image:Logo paragraph:Caption"; got != want {
		t.Errorf("text box first:\n got %s\nwant %s", got, want)
	}
	group := `\pard X{\shpgrp{\*\shpinst{\shp{\*\shpinst` + pib("One") + `{\shptxt First\par}}}{\shp{\*\shpinst` + pib("Two") + `{\shptxt Second\par}}}}}\par`
	if got, want := order(group, nil), "paragraph:X image:One paragraph:First image:Two paragraph:Second"; got != want {
		t.Errorf("group:\n got %s\nwant %s", got, want)
	}
	// A hidden group: its shapes' pictures are hidden with their text.
	hidden := `\pard X{\shpgrp{\*\shpinst{\sp{\sn fHidden}{\sv 1}}{\shp{\*\shpinst` + pib("One") + `{\shptxt First\par}}}}}\par`
	for _, b := range blocks(extract(t, wrap(hidden), nil))[1:] {
		if b.Display != gofastcore.DisplayHidden {
			t.Errorf("hidden group: %s %q has %v", b.Kind, b.Text, b.Display)
		}
	}
}

// TestDrawingObjectTextBox checks the text box of a Word 6/95 drawing
// object (\do with \dptxbxtext), which older files have instead of \shp.
func TestDrawingObjectTextBox(t *testing.T) {
	doc := extract(t, wrap(`\pard Before{\*\do\dobxcolumn\dobypara\dodhgt8192\dptxbx\dptxlrtb{\dptxbxtext\pard Old box text\par}`+
		`\dpx0\dpy0\dpxsize2000\dpysize800\dplinew15\dplinecor0\dplinecog0\dplinecob0} after\par`), nil)
	bs := blocks(doc)
	if len(bs) != 2 || bs[0].Text != "Before after" || bs[1].Text != "Old box text" {
		t.Fatalf("got %s", dump(doc))
	}
}

// An empty paragraph with only a bottom border is a border, not a declared
// break: it gives no block, as any empty paragraph.
func TestBorderedEmptyParagraph(t *testing.T) {
	doc := extract(t, wrap(`\pard One\par\pard\brdrb\brdrs\brdrw10\brsp20 \par\pard Two\par`), nil)
	var got []string
	for _, b := range blocks(doc) {
		got = append(got, b.Kind.String()+":"+b.Text)
	}
	if s := strings.Join(got, " "); s != "paragraph:One paragraph:Two" {
		t.Errorf("got %q", s)
	}
}

// Word's horizontal line (fHorizRule) declares a thematic break: inline,
// in a picture's \picprop, or on a floating shape; not when it is 0.
func TestHorizontalRule(t *testing.T) {
	inline := `{\*\shppict{\pict{\*\picprop\shplid1025{\sp{\sn shapeType}{\sv 1}}{\sp{\sn fHorizRule}{\sv 1}}{\sp{\sn fStandardHR}{\sv 1}}}\picscalex100\wmetafile8\picw100\pich100 0100}}{\nonshppict{\pict\wmetafile8\picw100\pich100 0100}}`
	shape := `{\shp{\*\shpinst\shpleft0\shptop0\shpright100\shpbottom10{\sp{\sn shapeType}{\sv 1}}{\sp{\sn fHorizRule}{\sv 1}}{\sp{\sn pib}{\sv {\pict\pngblip\picw10\pich1 89504e47}}}}}`
	off := strings.Replace(shape, `{\sv 1}}{\sp{\sn pib}`, `{\sv 0}}{\sp{\sn pib}`, 1)
	for name, c := range map[string]struct{ src, want string }{
		"inline":    {inline, "paragraph:One thematic_break: paragraph:Two"},
		"shape":     {shape, "paragraph:One thematic_break: paragraph:Two"},
		"shape off": {off, "paragraph:One image: paragraph:Two"},
	} {
		doc := extract(t, wrap(`\pard One\par\pard `+c.src+`\par\pard Two\par`), nil)
		var got []string
		for _, b := range blocks(doc) {
			got = append(got, b.Kind.String()+":"+b.Text)
			if b.Kind == gofastcore.KindThematicBreak && b.Origin != gofastcore.OriginNative {
				t.Errorf("%s: break origin %v", name, b.Origin)
			}
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: got %q, want %q", name, s, c.want)
		}
	}
}

func TestDropDown(t *testing.T) {
	src := wrap(`\pard Pick: {\field{\*\fldinst {FORMDROPDOWN }{\*\datafield 0123}{\*\formfield{\fftype2\ffres0\ffhaslistbox{\*\ffname Colour}{\*\ffl Red}{\*\ffl Green}}}}{\fldrslt Red}}\par`)
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 3 || bs[0].Text != "Pick: Red" {
		t.Fatalf("got %s", dump(doc))
	}
	// The field's note, named, then its values, as go-fast-ooxml gives a
	// Word drop-down form field's.
	if bs[1].Text != "FORMDROPDOWN" || bs[1].Attrs[gofastcore.AttrField] != "Colour" {
		t.Errorf("field %+v", bs[1])
	}
	c := bs[2]
	if c.Kind != gofastcore.KindNote || c.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteChoices || c.Text != "Red\nGreen" || c.Attrs[gofastcore.AttrField] != "Colour" || c.Display != 0 || c.Loc != bs[1].Loc {
		t.Errorf("choices %+v", c)
	}
}

// TestFormFieldMacros: the macros a form field runs on entry and on exit
// (\ffentrymcr, \ffexitmcr) are named on the field's note, in
// Attrs["entry_macro"] and Attrs["exit_macro"], and the field is counted
// in input.active_content (info) as a field that runs a macro, once
// however many it names, as go-fast-msbin counts it: their names are
// given, and their code is not in the file. A form field outside a field
// has no note: it is counted in input.unread_content too.
func TestFormFieldMacros(t *testing.T) {
	src := wrap(`\pard Name: {\field{\*\fldinst {FORMTEXT }{\*\formfield{\fftype0{\*\ffname Surname}{\*\ffentrymcr Check}{\*\ffexitmcr Done}}}}{\fldrslt Smith}}\par` +
		`\pard Box: {\field{\*\fldinst {FORMCHECKBOX }{\*\formfield{\fftype1{\*\ffexitmcr Tick}}}}{\fldrslt }}\par`)
	doc := extract(t, src, nil)
	var notes []gofastcore.Block
	for _, b := range blocks(doc) {
		if b.Kind == gofastcore.KindNote {
			notes = append(notes, b)
		}
	}
	if len(notes) != 2 {
		t.Fatalf("notes %+v", notes)
	}
	if a := notes[0].Attrs; notes[0].Text != "FORMTEXT" || a["entry_macro"] != "Check" || a["exit_macro"] != "Done" || a[gofastcore.AttrField] != "Surname" {
		t.Errorf("text field note %+v", notes[0])
	}
	if a := notes[1].Attrs; notes[1].Text != "FORMCHECKBOX" || a["exit_macro"] != "Tick" || a["entry_macro"] != "" {
		t.Errorf("check box note %+v", notes[1])
	}
	var active []string
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputActiveContent {
			active = append(active, w.Severity.String()+": "+w.Message)
		}
	}
	if want := "info: 2 fields that run a macro; none of it is run"; len(active) != 1 || active[0] != want {
		t.Errorf("active %q, want %q", active, want)
	}
	if doc.Parts[0].Has(gofastcore.WarnInputUnreadContent) {
		t.Errorf("unread %+v", doc.Parts[0].Warnings)
	}

	doc = extract(t, wrap(`\pard Loose {\*\formfield{\fftype0{\*\ffentrymcr Lone}}}\par`), nil)
	var unread []string
	for _, w := range doc.Parts[0].Warnings {
		if w.Code == gofastcore.WarnInputUnreadContent {
			unread = append(unread, w.Severity.String()+": "+w.Message)
		}
	}
	if want := "warning: 1 field that runs a macro (what it runs)"; len(unread) != 1 || unread[0] != want {
		t.Errorf("unread %q, want %q", unread, want)
	}
}

// TestFormFields checks that a form field's note names it (\*\ffname)
// and that a ticked check box (\fftype1) gives a paragraph "checked"
// with control checkbox and the field's name after it, at the field's
// location, as go-fast-ooxml gives a Word FORMCHECKBOX: \ffres 1 is
// ticked and 0 not; \ffres 25, or none, says the default (\ffdefres) is
// the state. An unticked box gives nothing more than its note.
func TestFormFields(t *testing.T) {
	box := func(name, res string) string {
		return `{\field{\*\fldinst {FORMCHECKBOX }{\*\formfield{\fftype1\ffprot0` + res + `{\*\ffname ` + name + `}}}}{\fldrslt }}`
	}
	cases := []struct {
		name, res string
		checked   bool
	}{
		{"Ticked", `\ffres1\ffdefres0`, true},
		{"Unticked", `\ffres0\ffdefres1`, false},
		{"Default", `\ffres25\ffdefres1`, true},
		{"DefaultOff", `\ffres25\ffdefres0`, false},
		{"NoResult", `\ffdefres1`, true},
	}
	var body strings.Builder
	for _, c := range cases {
		body.WriteString(`\pard ` + c.name + `: ` + box(c.name, c.res) + `\par`)
	}
	body.WriteString(`\pard Name: {\field{\*\fldinst {FORMTEXT }{\*\formfield{\fftype0\ffres0{\*\ffname Surname}}}}{\fldrslt Smith}}\par`)
	src := wrap(body.String())
	bs := blocks(extract(t, src, nil))
	i := 0
	next := func() gofastcore.Block {
		if i >= len(bs) {
			t.Fatalf("too few blocks: %+v", bs)
		}
		i++
		return bs[i-1]
	}
	for _, c := range cases {
		if p := next(); p.Kind != gofastcore.KindParagraph || p.Text != c.name+":" {
			t.Fatalf("%s: paragraph %+v", c.name, p)
		}
		note := next()
		if note.Text != "FORMCHECKBOX" || note.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteField || note.Attrs[gofastcore.AttrField] != c.name {
			t.Errorf("%s: note %+v", c.name, note)
		}
		group := box(c.name, c.res)
		if l := note.Loc; l.Offset+l.Length > int64(len(src)) || src[l.Offset:l.Offset+l.Length] != group {
			t.Errorf("%s: note loc %+v", c.name, l)
		}
		if !c.checked {
			continue
		}
		b := next()
		if b.Kind != gofastcore.KindParagraph || b.Text != "checked" || len(b.Attrs) != 2 || b.Attrs["control"] != "checkbox" || b.Attrs[gofastcore.AttrField] != c.name || b.Loc != note.Loc || b.Display != 0 {
			t.Errorf("%s: state %+v", c.name, b)
		}
	}
	if p := next(); p.Text != "Name: Smith" {
		t.Errorf("text field paragraph %+v", p)
	}
	if note := next(); note.Text != "FORMTEXT" || note.Attrs[gofastcore.AttrField] != "Surname" {
		t.Errorf("text field note %+v", note)
	}
	if i != len(bs) {
		t.Errorf("more blocks: %+v", bs[i:])
	}
}

// TestSharedWordings checks that the text and decode budgets and active
// content are worded by core's helpers, the same in every go-fast
// library.
func TestSharedWordings(t *testing.T) {
	message := func(ws []gofastcore.Warning, code string) string {
		for _, w := range ws {
			if w.Code == code {
				return w.Message
			}
		}
		return ""
	}
	doc := extract(t, wrap(strings.Repeat(`\pard Some words in a paragraph.\par`, 1000)),
		&gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 2000}})
	if got, want := message(doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded), gofastcore.TextLimitMessage("the document is cut off there"); got != want {
		t.Errorf("text budget: %q, want %q", got, want)
	}
	doc = extract(t, wrap(`\pard x\par{\pict\pngblip `+strings.Repeat("ab", 5000)+`}`),
		&gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: 1000}})
	if got, want := message(doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded),
		gofastcore.DecodeLimitMessage("pictures past it have no data, and embedded objects past it are listed and not read"); got != want {
		t.Errorf("decode budget: %q, want %q", got, want)
	}
	doc = extract(t, wrap(`\pard A {\field{\*\fldinst DDE excel "a.xls"}{\fldrslt 1}} {\field{\*\fldinst DDEAUTO excel "b.xls"}{\fldrslt 2}}`+
		`{\object\objocx{\*\objclass Forms.CommandButton.1}{\result x}}\par`), nil)
	if got, want := message(doc.Warnings, gofastcore.WarnInputActiveContent), "2 DDE fields, 1 ActiveX control; none of it is run"; got != want {
		t.Errorf("active content: %q, want %q", got, want)
	}
}

// TestListNumbers checks that a list item without \listtext gets the
// label Word shows, computed from the list's definition with core's
// label, as go-fast-ooxml and go-fast-msbin compute Word's: numbers by
// level and format, the template's other characters, bullets in a symbol
// font, the start an override gives, deeper levels starting again, and
// paragraphs that give their own \listtext, and empty ones, counted all
// the same.
func TestListNumbers(t *testing.T) {
	src := `{\rtf1\ansi{\fonttbl{\f0 Times;}{\f1\fcharset2 Symbol;}{\f2\fcharset2 Wingdings;}}` +
		`{\*\listtable` +
		`{\list\listtemplateid1{\listlevel\levelnfc0\levelstartat1{\leveltext\leveltemplateid1\'02\'00.;}{\levelnumbers\'01;}}` +
		`{\listlevel\levelnfc4\levelstartat1{\leveltext\'05\'00.\'01)x;}{\levelnumbers\'01\'03;}}` +
		`{\listlevel\levelnfc2\levelstartat3\levelnorestart{\leveltext\'02(\'02;}}\listid10}` +
		`{\list\listtemplateid2{\listlevel\levelnfc23{\leveltext\'01` + "\\u" + `-3913 ?;}\f1}{\listlevel\levelnfc23{\leveltext\'01\'a7;}\f2}\listid20}` +
		`{\list\listtemplateid3{\listlevel\levelnfc1\levelstartat4{\leveltext\'04Art\'00;}}\listid30}}` +
		`{\*\listoverridetable{\listoverride\listid10\listoverridecount0\ls1}{\listoverride\listid20\listoverridecount0\ls2}` +
		`{\listoverride\listid30\listoverridecount1{\lfolevel\listoverridestartat\levelstartat7}\ls3}{\listoverride\listid10\listoverridecount0\ls4}}` +
		`\pard\ls1 One\par` +
		`\pard\ls1\ilvl1 Sub a\par` +
		`\pard\ls1\ilvl1 Sub b\par` +
		`\pard\ls1\ilvl2 Deep\par` +
		`\pard\ls1{\listtext 2.\tab}Two\par` +
		`\pard\ls1\par` +
		`\pard\ls1\ilvl1 Sub again\par` +
		`\pard\ls1\ilvl2 Deep again\par` +
		`\pard\ls4 Shared four\par` +
		`\pard\ls2 Bullet\par` +
		`\pard\ls2\ilvl1 Square\par` +
		`\pard\ls3 Article\par` +
		`\pard\ls3 Article two\par` +
		`\trowd\cellx3000\pard\intbl\ls3 In cell\cell\row}`
	doc := extract(t, src, nil)
	bs := blocks(doc)
	want := []struct {
		marker string
		level  uint8
		order  bool
		text   string
	}{
		{"1.", 1, true, "One"},
		{"1.a)x", 2, true, "Sub a"},
		{"1.b)x", 2, true, "Sub b"},
		{"(iii", 3, true, "Deep"},
		{"2.", 1, true, "Two"},
		{"3.a)x", 2, true, "Sub again"},
		{"(iv", 3, true, "Deep again"},
		{"4.", 1, true, "Shared four"},
		{"BULLET", 1, false, "Bullet"},
		{"SQUARE", 2, false, "Square"},
		{"ArtVII", 1, true, "Article"},
		{"ArtVIII", 1, true, "Article two"},
	}
	want[8].marker = "\u2022"
	want[9].marker = "\u25aa"
	if len(bs) != len(want)+1 {
		t.Fatalf("%d blocks: %s", len(bs), dump(doc))
	}
	for i, w := range want {
		b := bs[i]
		if b.Kind != gofastcore.KindListItem || b.Marker != w.marker || b.Level != w.level || b.Ordered != w.order || b.Text != w.text {
			t.Errorf("block %d: %s %q %d %v %q, want %q %d %v %q", i, b.Kind, b.Marker, b.Level, b.Ordered, b.Text, w.marker, w.level, w.order, w.text)
		}
	}
	if got := bs[len(want)].Table.Rows[0][0]; got != "ArtIX In cell" {
		t.Errorf("cell %q", got)
	}
}

// TestHeaderTable checks that a table in a header is one header block,
// its rows on lines and its cells separated by tabs (core's rule for
// authors 6), as go-fast-ooxml and go-fast-msbin write one, with a hidden
// cell a span.
func TestHeaderTable(t *testing.T) {
	src := wrap(`{\header \trowd\cellx3000\cellx6000\pard\intbl Left head\cell Right head\cell\row` +
		`\trowd\cellx3000\cellx6000\pard\intbl {\v Draft}\cell Page 1\cell\row\pard Second line\par}\pard Body\par`)
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 3 || bs[0].Kind != gofastcore.KindHeader || bs[0].Text != "Left head\tRight head\nDraft\tPage 1" ||
		bs[1].Kind != gofastcore.KindHeader || bs[1].Text != "Second line" || bs[2].Text != "Body" {
		t.Fatalf("got %s", dump(doc))
	}
	if len(bs[0].Spans) != 1 || bs[0].Text[bs[0].Spans[0].Start:bs[0].Spans[0].End] != "Draft" ||
		bs[0].Spans[0].Display != gofastcore.DisplayHidden {
		t.Errorf("spans %+v", bs[0].Spans)
	}
	if err := doc.Validate(); err != nil {
		t.Error(err)
	}
}

// TestWordArt checks that the text of WordArt (gtextUNICODE) is the
// shape's text, a paragraph after the one the shape stands in, as
// go-fast-msbin reads it, and a header block in a header (a watermark);
// a hidden shape's is hidden.
func TestWordArt(t *testing.T) {
	art := func(text, hidden string) string {
		return `{\shp{\*\shpinst{\sp{\sn shapeType}{\sv 136}}{\sp{\sn gtextUNICODE}{\sv ` + text + `}}` + hidden + `}}`
	}
	src := wrap(`{\header \pard ` + art(`CONFIDENTIAL`, ``) + `Head\par}` +
		`\pard Before ` + art(`WordArt words`, ``) + `after.\par` +
		`\pard ` + art(`Secret`, `{\sp{\sn fHidden}{\sv 1}}`) + `Shown\par`)
	doc := extract(t, src, nil)
	type blk struct {
		kind    gofastcore.Kind
		text    string
		display gofastcore.Display
	}
	var got []blk
	for _, b := range blocks(doc) {
		got = append(got, blk{b.Kind, b.Text, b.Display})
	}
	want := []blk{
		{gofastcore.KindHeader, "Head", 0},
		{gofastcore.KindHeader, "CONFIDENTIAL", 0},
		{gofastcore.KindParagraph, "Before after.", 0},
		{gofastcore.KindParagraph, "WordArt words", 0},
		{gofastcore.KindParagraph, "Shown", 0},
		{gofastcore.KindParagraph, "Secret", gofastcore.DisplayHidden},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("block %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestWordArtPicture checks that WordArt drawn as a picture in the line
// of the text (gtextUNICODE in \picprop) gives its text after the
// picture, and without it with ImagesNone.
func TestWordArtPicture(t *testing.T) {
	src := wrap(`\pard Title: {\pict{\*\picprop{\sp{\sn gtextUNICODE}{\sv Summer 2025}}{\sp{\sn fGtext}{\sv 1}}}\wmetafile8 0100}\par`)
	for _, c := range []struct {
		images gofastcore.ImageMode
		kinds  []gofastcore.Kind
	}{
		{gofastcore.ImagesMeta, []gofastcore.Kind{gofastcore.KindParagraph, gofastcore.KindImage, gofastcore.KindParagraph}},
		{gofastcore.ImagesNone, []gofastcore.Kind{gofastcore.KindParagraph, gofastcore.KindParagraph}},
	} {
		doc := extract(t, src, &gofastcore.Options{Images: c.images})
		bs := blocks(doc)
		if len(bs) != len(c.kinds) || bs[len(bs)-1].Text != "Summer 2025" {
			t.Fatalf("%v: %s", c.images, dump(doc))
		}
		for i, k := range c.kinds {
			if bs[i].Kind != k {
				t.Errorf("%v: block %d is %s", c.images, i, bs[i].Kind)
			}
		}
	}
}

// TestWordArtLoc checks that each block of WordArt text records the
// location of the shape or picture group that draws it, in the body and
// in a header: every block records its location.
func TestWordArtLoc(t *testing.T) {
	head := `{\shp{\*\shpinst{\sp{\sn shapeType}{\sv 136}}{\sp{\sn gtextUNICODE}{\sv CONFIDENTIAL}}}}`
	body := `{\shp{\*\shpinst{\sp{\sn shapeType}{\sv 136}}{\sp{\sn gtextUNICODE}{\sv First line\'0aSecond line}}}}`
	pict := `{\pict{\*\picprop{\sp{\sn gtextUNICODE}{\sv Summer 2025}}{\sp{\sn fGtext}{\sv 1}}}\wmetafile8 0100}`
	src := wrap(`{\header \pard ` + head + `Head\par}\pard Before ` + body + `after.\par\pard Title: ` + pict + `\par`)
	for _, images := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesNone} {
		want := map[string]string{"CONFIDENTIAL": head, "First line": body, "Second line": body, "Summer 2025": pict}
		for _, b := range blocks(extract(t, src, &gofastcore.Options{Images: images})) {
			group, ok := want[b.Text]
			if !ok {
				continue
			}
			delete(want, b.Text)
			l := b.Loc
			if l.Length <= 0 || l.Offset+l.Length > int64(len(src)) || src[l.Offset:l.Offset+l.Length] != group {
				t.Errorf("%v: %s %q: loc %+v, want its group at %d", images, b.Kind, b.Text, l, strings.Index(src, group))
			}
		}
		if len(want) != 0 {
			t.Errorf("%v: no block for %v", images, want)
		}
	}
}

// TestEmptyListItem checks that an empty paragraph gives no block, a list
// item with its \listtext or \pntext too, as go-fast-ooxml and
// go-fast-msbin give none for an empty numbered paragraph; it still
// counts in its list. In a table cell the label stays the cell's text:
// a numbered column is numbers only.
func TestEmptyListItem(t *testing.T) {
	src := `{\rtf1\ansi{\*\listtable{\list{\listlevel\levelnfc0\levelstartat1{\leveltext\'02\'00.;}}\listid1}}` +
		`{\*\listoverridetable{\listoverride\listid1\listoverridecount0\ls1}}` +
		`\pard\ls1{\listtext 1.\tab}One\par` +
		`\pard\ls1{\listtext 2.\tab}\par` +
		`\pard{\pntext\'b7\tab}{\*\pn\pnlvlblt{\pntxtb\'b7}}\par` +
		`\pard\ls1 Three\par` +
		`\trowd\cellx3000\cellx6000\pard\intbl\ls1{\listtext 4.\tab}\cell\pard\intbl x\cell\row}`
	doc := extract(t, src, nil)
	bs := blocks(doc)
	if len(bs) != 3 || bs[0].Text != "One" || bs[1].Text != "Three" || bs[1].Marker != "3." ||
		bs[2].Table == nil || bs[2].Table.Rows[0][0] != "4." || bs[2].Table.Rows[0][1] != "x" {
		t.Fatalf("got %s", dump(doc))
	}
}

// The picture an object shows (in its \result) names the object's
// document among the children; a picture outside any object names none.
func TestObjectPictureNamesChild(t *testing.T) {
	src := wrap(`\pard Before {\pict\pngblip 89504e47}\par` +
		`\pard {\object\objlink{\*\objclass Excel.Sheet.8}{\result {\pict\pngblip 89504e47}}}\par` +
		`\pard {\object\objemb{\*\objclass Package}{\*\objdata ` + packageHex() + `}{\result {\pict\pngblip 89504e47}}}\par`)
	doc := extract(t, src, &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		d := gofastcore.New("txt")
		p := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
		p.Finish()
		d.Parts = append(d.Parts, p)
		return d, nil
	}})
	var got []string
	for _, b := range blocks(doc) {
		if b.Kind == gofastcore.KindImage {
			got = append(got, b.Attrs[gofastcore.AttrChild])
			for k := range b.Attrs {
				if strings.HasPrefix(k, "\x00") {
					t.Errorf("a key left waiting: %q", k)
				}
			}
		}
	}
	if len(doc.Children) != 2 || strings.Join(got, ",") != ",1,2" {
		t.Errorf("%d children; pictures name %q", len(doc.Children), got)
	}
}
