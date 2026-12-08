package gofastrtf

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// TestAmplification checks that an RTF file that declares far more than
// it holds, or whose structure stands for far more than its bytes, costs
// memory by the limit it is read under, not by what it declares. RTF is
// not compressed: what amplifies is a size the file states (\binN, the
// sizes in an OLE 1.0 object) and its structure (objects that hold
// documents that hold objects, styles based on styles).
func TestAmplification(t *testing.T) {
	if testing.Short() {
		t.Skip("inputs of tens of megabytes")
	}
	const declared = 1<<31 - 1 // the largest \binN: N is a 32-bit signed number

	// A picture whose \binN declares 2 GiB of data, of which the file
	// holds 24 MiB before it ends: more than either limit, so the
	// picture's data is not kept whole.
	binPict := []byte(`{\rtf1\ansi \pard Before\par{\pict\pngblip\picw10\pich10\bin` + fmt.Sprint(declared) + " ")
	binPict = append(binPict, bytes.Repeat([]byte{0x89, 'P', 'N', 'G'}, 6<<20)...)
	// The same in an embedded object's \objdata.
	binObj := []byte(`{\rtf1\ansi \pard Before\par{\object\objemb{\*\objclass Package}{\*\objdata\bin` + fmt.Sprint(declared) + " ")
	binObj = append(binObj, bytes.Repeat([]byte("data"), 6<<20)...)

	// OLE 1.0 objects, in hexadecimal as Word writes them, whose headers
	// declare 4 GiB where the file holds 1 MiB: the native data's size;
	// the size of the file a Package wraps; the size of the stream of a
	// compound file that holds the native data.
	const huge = 0xFFFFFFF0
	payload := bytes.Repeat([]byte("ole1"), 1<<18)
	olePkg := append([]byte{2, 0}, "big.txt\x00C:\\big.txt\x00"...)
	olePkg = append(olePkg, 0, 0, 3, 0)
	olePkg = binary.LittleEndian.AppendUint32(olePkg, 8)
	olePkg = append(olePkg, `C:\t.txt`...)
	olePkg = binary.LittleEndian.AppendUint32(olePkg, huge)
	olePkg = append(olePkg, payload...)
	compound := compoundDeclaring(payload, huge)
	oleCases := []struct {
		name, class string
		data        []byte
	}{
		{"native size", "Word.Document.8", ole1Declaring("Word.Document.8", huge, payload)},
		{"Package file size", "Package", ole1Declaring("Package", uint32(len(olePkg)), olePkg)},
		{"compound file stream size", "Paint.Picture", ole1Declaring("Paint.Picture", uint32(len(compound)), compound)},
	}

	cases := []limittest.Case{
		{Name: `\bin of 2 GiB in a picture, cut short`, Stands: declared, Run: func(limit int64) error {
			doc, err := readLimited(binPict, gofastcore.Limits{MaxDecodedBytes: limit}, gofastcore.ImagesData, nil)
			if err != nil {
				return err
			}
			for _, b := range doc.Parts[0].Blocks {
				if b.Image != nil && int64(len(b.Image.Data)) > limit {
					return fmt.Errorf("%d bytes of picture kept under a limit of %d", len(b.Image.Data), limit)
				}
			}
			return wantLimit(doc)
		}},
		{Name: `\bin of 2 GiB in \objdata, cut short`, Stands: declared, Run: func(limit int64) error {
			var got int64
			doc, err := readLimited(binObj, gofastcore.Limits{MaxDecodedBytes: limit}, 0, sizes(&got))
			if err != nil {
				return err
			}
			if got > 0 {
				return fmt.Errorf("an object of %d bytes was handed on past the limit of %d", got, limit)
			}
			return wantLimit(doc)
		}},
	}
	for _, c := range oleCases {
		src := []byte(`{\rtf1\ansi \pard Obj {\object\objemb{\*\objclass ` + c.class + `}{\*\objdata ` + hexOf(c.data) + `}}\par}`)
		cases = append(cases, limittest.Case{Name: "OLE 1.0 object declaring 4 GiB: " + c.name, Stands: huge, Run: func(limit int64) error {
			var got int64
			doc, err := readLimited(src, gofastcore.Limits{MaxDecodedBytes: limit}, 0, sizes(&got))
			if err != nil {
				return err
			}
			// What the object holds is read by its bytes, not its
			// header: at most the object's data is handed on.
			if got > int64(len(c.data)) {
				return fmt.Errorf("%d bytes handed on from an object of %d", got, len(c.data))
			}
			return doc.Validate()
		}})
	}

	// Documents in objects in documents, ten deep: each level is 256 KiB
	// of paragraphs and an object whose \binN declares 2 GiB and holds
	// the next level, to the end of the level's bytes. Each level is
	// handed on as an RTF document, read by this library again. Under
	// the 4 MiB limit the decode budget, which the levels share, stops
	// them; under 16 MiB the depth limit (Limits.MaxDepth, 4) does.
	const levels = 10
	nested := nestedObjects(levels, 256<<10, declared)
	cases = append(cases, limittest.Case{Name: "RTF objects in RTF objects, 10 deep, each declaring 2 GiB", Stands: levels * declared, Run: func(limit int64) error {
		child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
			if mime != "application/rtf" {
				return nil, fmt.Errorf("%s: %w", mime, gofastcore.ErrUnsupported)
			}
			return Extract(ctx, r, size, o)
		}
		doc, err := Extract(context.Background(), bytes.NewReader(nested), int64(len(nested)),
			&gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: limit}, Child: child})
		if err != nil {
			return err
		}
		return wantLimit(doc)
	}})

	// Styles based on styles: the most paragraph and character styles
	// kept (65,536 each), each based on the one before and the first on
	// the last, a cycle; and 300,000 paragraphs that each use the last
	// paragraph style and the last character style. Each use stands for
	// the whole chain of definitions, and for ever around the cycle,
	// were it followed in full; the chain is followed 16 styles deep.
	// The blocks the paragraphs make pass the text limit. As for every
	// case about the text limit, the decode limit is set to the same.
	styles, chain := styleChains(maxStyles)
	cases = append(cases, limittest.Case{Name: `\sbasedon chains and cycles of 65,536 styles, used 300,000 times`, Stands: 300_000 * int64(chain), Run: func(limit int64) error {
		doc, err := readLimited(styles, gofastcore.Limits{MaxTextBytes: limit, MaxDecodedBytes: limit}, 0, nil)
		if err != nil {
			return err
		}
		if n := len(doc.Parts[0].Blocks); n == 0 {
			return errors.New("no blocks")
		}
		return wantLimit(doc)
	}})

	for _, c := range cases {
		limittest.Check(t, c)
	}

	// The time to read a document grows with the document: one four
	// times as large, in every part (styles based on styles, and
	// paragraphs with tables, fields, notes, pictures and nested
	// groups), takes about four times as long, not sixteen.
	small, large := mixed(1), mixed(4)
	took := func(src []byte) time.Duration {
		best := time.Duration(1 << 62)
		for range 3 {
			u := limittest.Measure(func() {
				if _, err := readLimited(src, gofastcore.Limits{}, 0, nil); err != nil {
					t.Error(err)
				}
			})
			best = min(best, u.Took)
		}
		return best
	}
	ts, tl := took(small), took(large)
	t.Logf("input of %d KiB: %v; of %d KiB: %v (%.1f times)", len(small)>>10, ts, len(large)>>10, tl, float64(tl)/float64(ts))
	if tl > 8*ts {
		t.Errorf("an input four times as large took %.1f times as long", float64(tl)/float64(ts))
	}
}

// maxStyles is how many styles of each kind the reader keeps.
const maxStyles = 1 << 16

// readLimited reads src under the limits, with images and a child
// extractor as given, and checks the document.
func readLimited(src []byte, l gofastcore.Limits, images gofastcore.ImageMode, child gofastcore.ChildFunc) (*gofastcore.Document, error) {
	doc, err := Extract(context.Background(), bytes.NewReader(src), int64(len(src)), &gofastcore.Options{Limits: l, Images: images, Child: child})
	if err != nil {
		return nil, err
	}
	return doc, doc.Validate()
}

// wantLimit returns an error unless the document, or one it holds,
// carries limit.exceeded; and if the document is not valid.
func wantLimit(doc *gofastcore.Document) error {
	if err := doc.Validate(); err != nil {
		return err
	}
	var walk func(d *gofastcore.Document) bool
	walk = func(d *gofastcore.Document) bool {
		for _, w := range d.AllWarnings() {
			if w.Code == gofastcore.WarnLimitExceeded {
				return true
			}
		}
		for _, c := range d.Children {
			if c != nil && walk(c) {
				return true
			}
		}
		return false
	}
	if !walk(doc) {
		return errors.New("no limit.exceeded")
	}
	return nil
}

// sizes is a child extractor that adds up the bytes it is handed.
func sizes(got *int64) gofastcore.ChildFunc {
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		*got += size
		d := gofastcore.New("x")
		p := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
		p.Finish()
		d.Parts = append(d.Parts, p)
		return d, nil
	}
}

// ole1Declaring is an embedded OLE 1.0 object of a class whose header
// declares native data of size bytes, followed by native.
func ole1Declaring(class string, size uint32, native []byte) []byte {
	le := binary.LittleEndian
	b := le.AppendUint32(nil, 0x0501)
	b = le.AppendUint32(b, 2) // embedded
	b = le.AppendUint32(b, uint32(len(class)+1))
	b = append(append(b, class...), 0)
	b = le.AppendUint32(b, 0) // topic
	b = le.AppendUint32(b, 0) // item
	b = le.AppendUint32(b, size)
	return append(b, native...)
}

// compoundDeclaring is a compound file whose \x01Ole10Native stream, the
// native data of an object the packager wrapped, holds data and declares
// size bytes in its directory entry.
func compoundDeclaring(data []byte, size uint32) []byte {
	cf := cfbtest.Compound(map[string][]byte{"\x01Ole10Native": append(binary.LittleEndian.AppendUint32(nil, uint32(len(data))), data...)})
	name := utf16le("\x01Ole10Native")
	at := bytes.Index(cf, name)
	if at < 0 || at%128 != 0 {
		panic("no directory entry")
	}
	binary.LittleEndian.PutUint32(cf[at+120:], size)
	return cf
}

func utf16le(s string) []byte {
	var b []byte
	for _, c := range s {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}

// hexOf is b in hexadecimal, as \objdata holds it.
func hexOf(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, 2*len(b))
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&15])
	}
	return string(out)
}

// nestedObjects is an RTF document of levels levels: each is pad bytes
// of paragraphs and then an object whose \binN declares declared bytes
// and holds the next level to the end of its own bytes; the last level
// is paragraphs only.
func nestedObjects(levels, pad int, declared int64) []byte {
	para := `\pard Lorem ipsum dolor sit amet, consectetur adipiscing elit.\par` + "\n"
	body := strings.Repeat(para, pad/len(para))
	inner := []byte(`{\rtf1\ansi ` + body + `}`)
	for range levels - 1 {
		head := `{\rtf1\ansi ` + body + `{\object\objemb{\*\objclass Word.Document.8}{\*\objdata\bin` + fmt.Sprint(declared) + " "
		inner = append([]byte(head), inner...)
	}
	return inner
}

// styleChains is styleChainsUses with 300,000 uses.
func styleChains(n int) (src []byte, chain int) { return styleChainsUses(n, 300_000) }

// styleChainsUses is an RTF document whose style sheet has n paragraph
// styles and n character styles, each based on the one before and the
// first on the last, then uses paragraphs that each use the last
// paragraph style and the last character style. chain is the bytes of
// the style sheet's definitions.
func styleChainsUses(n, uses int) (src []byte, chain int) {
	var b bytes.Buffer
	b.WriteString(`{\rtf1\ansi\deff0{\fonttbl{\f0 Times;}}{\stylesheet`)
	start := b.Len()
	for i := range n {
		fmt.Fprintf(&b, `{\s%d\sbasedon%d\b Style %d;}`, i, (i+n-1)%n, i)
		fmt.Fprintf(&b, `{\*\cs%d\sbasedon%d\i Char %d;}`, i+n, (i+n-1)%n+n, i)
	}
	chain = b.Len() - start
	b.WriteString("}\n")
	for range uses {
		fmt.Fprintf(&b, `\pard\s%d {\cs%d x}\par`+"\n", n-1, 2*n-1)
	}
	b.WriteString("}")
	return b.Bytes(), chain
}

// mixed is an RTF document of k times 16,384 styles of each kind in
// chains, as styleChainsUses makes them, and k times 10,000 paragraphs
// that use them, with a table row, a field, a footnote, a picture and
// nested groups each.
func mixed(k int) []byte {
	src, _ := styleChainsUses(k*16384, 0)
	n := k * 16384
	var b bytes.Buffer
	b.Write(src[:len(src)-1])
	for i := range k * 10_000 {
		fmt.Fprintf(&b, `\pard\s%d {\cs%d Lorem {\b ipsum {\i dolor}}} sit \u233? amet{\footnote \pard Note %d.\par}`+
			`{\field{\*\fldinst PAGE}{\fldrslt %d}}{\pict\pngblip 89504e470d0a1a0a}\par`+"\n"+
			`\trowd\cellx3000\cellx6000\pard\intbl one\cell two\cell\row`+"\n", i%n, n+i%n, i, i)
	}
	b.WriteString("}")
	return b.Bytes()
}
