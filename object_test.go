package gofastrtf

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"io"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
)

// ole1 is the \objdata of an embedded OLE 1.0 object of a class: its
// header and its native data, in hexadecimal.
func ole1(class string, native []byte) string {
	le := binary.LittleEndian
	b := le.AppendUint32(nil, 0x0501)
	b = le.AppendUint32(b, 2) // embedded
	b = le.AppendUint32(b, uint32(len(class)+1))
	b = append(append(b, class...), 0)
	b = le.AppendUint32(b, 0) // topic
	b = le.AppendUint32(b, 0) // item
	b = le.AppendUint32(b, uint32(len(native)))
	return hex.EncodeToString(append(b, native...))
}

// handed is what a child extractor was given.
type handed struct{ name, mime, data string }

// collect is a child extractor that records what it is given.
func collect(got *[]handed) func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		buf := make([]byte, size)
		r.ReadAt(buf, 0)
		*got = append(*got, handed{name, mime, string(buf)})
		d := gofastcore.New("x")
		p := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
		p.Finish()
		d.Parts = append(d.Parts, p)
		return d, nil
	}
}

// TestObjectsUnwrapped checks that an embedded object's file is taken out
// of the OLE object around it with core's oleobject, as go-fast-msbin and
// go-fast-ooxml take it out, with the media type its class or its
// contents give; and that an equation is counted, not handed on.
func TestObjectsUnwrapped(t *testing.T) {
	le := binary.LittleEndian
	embedded := make([]byte, 20)
	le.PutUint32(embedded, 0x02000001)
	link := make([]byte, 20)
	le.PutUint32(link, 0x02000001)
	le.PutUint32(link[4:], 1)
	native := func(b []byte) []byte { return append(le.AppendUint32(nil, uint32(len(b))), b...) }
	var packaged []byte
	packaged = append(packaged, 2, 0)
	packaged = append(packaged, "notes.txt\x00C:\\notes.txt\x00"...)
	packaged = append(packaged, 0, 0, 3, 0)
	packaged = le.AppendUint32(packaged, 13)
	packaged = append(packaged, "C:\\notes.txt\x00"...)
	packaged = le.AppendUint32(packaged, 5)
	packaged = append(packaged, "hello"...)
	obj := func(class, name string, data []byte) string {
		n := ""
		if name != "" {
			n = `{\*\objname ` + name + `}`
		}
		return `{\object\objemb{\*\objclass ` + class + `}` + n + `{\*\objdata ` + ole1(class, data) + `}{\result shown}}`
	}
	src := wrap(`\pard ` +
		obj("Excel.Sheet.12", "", cfbtest.Compound(map[string][]byte{"Package": []byte("PK\x03\x04 a workbook"), "\x01Ole": embedded})) +
		obj("Word.Document.8", "Report", cfbtest.Compound(map[string][]byte{"WordDocument": []byte("a document"), "\x01Ole": embedded})) +
		obj("AcroExch.Document.DC", "", cfbtest.Compound(map[string][]byte{"CONTENTS": []byte("%PDF-1.7 a document")})) +
		obj("Package", "", packaged) +
		obj("SomePackager", "", cfbtest.Compound(map[string][]byte{"\x01Ole10Native": native(packaged)})) +
		obj("Equation.3", "", cfbtest.Compound(map[string][]byte{"Equation Native": {1, 2, 3}, "\x01Ole": embedded})) +
		obj("Excel.Sheet.8", "", cfbtest.Compound(map[string][]byte{"Workbook": []byte("a book"), "\x01Ole": link})) +
		`\par`)
	var got []handed
	doc := extract(t, src, &gofastcore.Options{Child: collect(&got)})
	want := []handed{
		{"Excel.Sheet.12.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "PK\x03\x04 a workbook"},
		{"Report.doc", "application/msword", ""},
		{"AcroExch.Document.DC.pdf", "application/pdf", "%PDF-1.7 a document"},
		{"notes.txt", "", "hello"},
		{"notes.txt", "", "hello"},
	}
	if len(got) != len(want) {
		t.Fatalf("handed %d: %+v", len(got), got)
	}
	for i, w := range want {
		g := got[i]
		if g.name != w.name || g.mime != w.mime || w.data != "" && g.data != w.data {
			t.Errorf("child %d: %q %q %q, want %q %q %q", i, g.name, g.mime, g.data, w.name, w.mime, w.data)
		}
	}
	// The Word document is the compound file the object holds.
	if len(got[1].data) < 8 || got[1].data[:4] != "\xD0\xCF\x11\xE0" {
		t.Errorf("Word document: %q", got[1].data[:min(len(got[1].data), 8)])
	}
	// The equation is no child; the link is listed, not read.
	if len(doc.Children) != 6 || doc.Children[5].Source.MIME != "application/vnd.ms-excel" || len(doc.Children[5].Parts) != 0 {
		t.Errorf("children %d: %s", len(doc.Children), dump(doc))
	}
	if w, ok := warningOf(doc.Parts[0].Warnings, gofastcore.WarnInputUnreadContent); !ok || w != "1 equation" {
		t.Errorf("equation: %q", w)
	}
	if ext, _ := fieldCounts(t, doc); ext != 1 {
		t.Errorf("external references %d, want the link", ext)
	}
	if bs := blocks(doc); len(bs) != 1 || bs[0].Text != "shownshownshownshownshownshownshown" {
		t.Errorf("blocks %s", dump(doc))
	}
}
