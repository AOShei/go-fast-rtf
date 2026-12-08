package gofastrtf

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
)

// TestOwnedObjects checks that the file of every embedded object is
// handed over as bytes the child may keep (go-fast-core's OwnedBytes):
// the \objdata decoded from hexadecimal or taken from \bin, the native
// data in it, and what oleobject takes out of that.
func TestOwnedObjects(t *testing.T) {
	le := binary.LittleEndian
	var packaged []byte
	packaged = append(packaged, 2, 0)
	packaged = append(packaged, "notes.txt\x00C:\\notes.txt\x00"...)
	packaged = append(packaged, 0, 0, 3, 0)
	packaged = le.AppendUint32(packaged, 13)
	packaged = append(packaged, "C:\\notes.txt\x00"...)
	packaged = le.AppendUint32(packaged, 5)
	packaged = append(packaged, "hello"...)
	obj := func(class, name, data string) string {
		return `{\object\objemb{\*\objclass ` + class + `}{\*\objname ` + name + `}{\*\objdata ` + data + `}{\result shown}}`
	}
	src := wrap(`\pard ` +
		obj("Excel.Sheet.12", "Book", ole1("Excel.Sheet.12", cfbtest.Compound(map[string][]byte{"Package": []byte("PK\x03\x04 a workbook")}))) +
		obj("Word.Document.8", "Report", ole1("Word.Document.8", cfbtest.Compound(map[string][]byte{"WordDocument": []byte("a document")}))) +
		obj("Package", "", ole1("Package", packaged)) +
		obj("Other", "Native", ole1("Other", []byte("not a compound file"))) +
		obj("Raw", "Hex", "48656c6c6f") +
		obj("Raw", "Bin", `\bin5 Hello`) +
		`\par`)
	var got []string
	child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		b, ok := gofastcore.BytesOf(r, size)
		if ok {
			read := make([]byte, size)
			if n, _ := r.ReadAt(read, 0); int64(n) != size || !bytes.Equal(read, b) {
				t.Errorf("%s: the bytes handed over are not what is read", name)
			}
		} else {
			name += " not owned"
		}
		got = append(got, name)
		return nil, gofastcore.ErrUnsupported
	}
	extract(t, src, &gofastcore.Options{Child: child})
	want := []string{"Book.xlsx", "Report.doc", "notes.txt", "Native", "Hex", "Bin"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("children\n%q\nwant\n%q", got, want)
	}
}
