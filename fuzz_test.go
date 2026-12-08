package gofastrtf

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
)

// FuzzExtract checks that no input makes the extractor panic, run away or
// break the contract of the shared model, also at a small text budget
// (limit, when not 0), where reading is cut.
func FuzzExtract(f *testing.F) {
	for _, s := range []string{
		wrap(`\pard Hello {\b world}\par`),
		wrap(`\trowd\clmgf\cellx100\clmrg\cellx200\pard\intbl a\cell b\cell\row\pard\intbl\itap2 x\nestcell{\*\nesttableprops\trowd\cellx50\nestrow}\pard\par`),
		wrap(`{\field{\*\fldinst HYPERLINK "x"{\field{\*\fldinst PAGE}{\fldrslt 1}}}{\fldrslt y}}\par`),
		wrap(`{\footnote\pard{\super\chftn} n}{\*\annotation c}{\header h}\par`),
		wrap(`{\pict\pngblip\bin8 12345678}{\object\objemb{\*\objdata 0105000002000000}}`),
		wrap(`{\v hidden}{\cf2 white}{\fs1 tiny}{\deleted gone}\u-10179\'3f\u-8704\'3f`),
		`{\rtf1\ansicpg932{\fonttbl{\f0\fcharset128 M;}}\'82\'a0\'82`,
		`{\rtf1{\*\docvar {a}{b}}{\*\userprops{\propname p}{\staticval v}}{\*\generator g;}}tail`,
		`{\rtf1\ansicpg936{\fonttbl{\f0\fcharset134 S;}{\f1\fcharset136 M;}{\f2\fcharset129 B;}}\'d6\'d0{\f1\'a4\'40}{\f2\'b0\'a1}` + "\xd6\xd0" + `\uc2` + "\\" + "u" + `20013\'d6\'d0\'d6}`,
		wrap(`\pard A\par\pard\brdrb\brdrs\brdrw10 \par\pard\box\brdrs B\par\pard\brdrb\brdrs\page\par`),
		`{\rtf1{\stylesheet{\s1\v\sbasedon2 a;}{\s2\cf1\sbasedon1 b;}{\*\cs3\fs1\sbasedon3 c;}}\pard\s1\cs3 x\par}`,
		wrap(`\trowd\clcbpat1\cellx100\clcbpat2\cellx200\pard\intbl\cf2 a\cell\cf1 b\cell\row{\shp{\*\shpinst{\sp{\sn fillColor}{\sv 0}}{\sp{\sn fFilled}{\sv 1}}{\shptxt\cf2 t\par}}}{\*\do\dptxbx{\dptxbxtext x\par}}\par`),
		wrap(`\pard a{\shpgrp{\*\shpinst{\sp{\sn fHidden}{\sv 1}}{\shp{\*\shpinst{\shptxt\trowd\cellx100\pard\intbl {\v b}c\cell\row d\par}{\sp{\sn fHidden}{\sv 0}}}}}}\par`) + "\r\n\x1a",
		encapsulated,
		// OLE2 objects, unwrapped by core's oleobject: an Office Open XML
		// package, a Word document, an equation.
		wrap(`{\object\objemb{\*\objclass Excel.Sheet.12}{\*\objdata ` + ole1("Excel.Sheet.12", cfbtest.Compound(map[string][]byte{"Package": []byte("PK\x03\x04")})) + `}{\result r}}` +
			`{\object\objemb{\*\objdata ` + ole1("Word.Document.8", cfbtest.Compound(map[string][]byte{"WordDocument": []byte("d")})) + `}}` +
			`{\object\objemb{\*\objdata ` + ole1("Equation.3", cfbtest.Compound(map[string][]byte{"Equation Native": {1}})) + `}}\par`),
		// Styles that declare kinds and formatting, symbol fonts, list
		// numbers computed from the list table, furniture with a table
		// and WordArt, linked pictures and a shape's hyperlink.
		`{\rtf1{\fonttbl{\f1\fcharset2 Symbol;}{\f2 Wingdings;}}{\stylesheet{\s1\b Title;}{\s2\sbasedon1 Plain Text;}{\*\cs3\i\sbasedon3 c;}{\s4 Horizontal Line;}}` +
			`{\*\listtable{\list{\listlevel\levelnfc4\levelstartat2{\leveltext\'03\'00.\'01;}\f1}{\listlevel\levelnfc23{\leveltext\'01\u-3913 ?;}\f2}\listid7}}` +
			`{\*\listoverridetable{\listoverride\listid7\listoverridecount1{\lfolevel\listoverridestartat\levelstartat5}\ls1}}` +
			`\pard\s1 T\par\pard\s2  a\par\pard\s2 b\par\pard\s4\par\pard\ls1 x{\f1 a\'b7}\par\pard\ls1\ilvl1 y\par}`,
		wrap(`\facingp\sectd\titlepg{\headerl\trowd\cellx9\pard\intbl a\cell\row}{\headerf{\shp{\*\shpinst{\sp{\sn gtextUNICODE}{\sv W}}{\sp{\sn pibFlags}{\sv 10}}` +
			`{\sp{\sn pihlShape}{\sv {\*\hl{\hlsrc http://x/}{\hlloc #y}}}}}}\sectd}{\footer f\par}\pard b{\pict{\*\picprop{\sp{\sn gtextUNICODE}{\sv V}}}\wmetafile8 01}\par`),
	} {
		f.Add([]byte(s), uint16(0))
	}
	// A left-page header without \facingp cut at the text budget.
	f.Add([]byte(furnitureCutInput), uint16(233))
	f.Fuzz(func(t *testing.T, b []byte, limit uint16) {
		// An input that takes this long is a bug: crash, so that the
		// fuzzer keeps it.
		timer := time.AfterFunc(5*time.Second, func() { panic(fmt.Sprintf("slow input: %q", b)) })
		defer timer.Stop()
		all := []*gofastcore.Options{
			{Spans: true, Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxTextBytes: 1 << 20, MaxDecodedBytes: 1 << 20}},
			{Images: gofastcore.ImagesNone, Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
				return nil, gofastcore.ErrUnsupported
			}},
			{Child: (&capture{}).child, Limits: gofastcore.Limits{MaxDecodedBytes: 1 << 16}},
		}
		if limit != 0 {
			all = append(all, &gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: int64(limit)}})
		}
		for _, opts := range all {
			doc, err := (&Extractor{MaxGroupDepth: 64}).Extract(context.Background(), bytes.NewReader(b), int64(len(b)), opts)
			if err != nil {
				continue
			}
			if err := doc.Validate(); err != nil {
				t.Fatalf("Validate: %v", err)
			}
			// Every place is in the file.
			inFile := func(l gofastcore.Location) {
				if l.Offset < 0 || l.Length < 0 || l.Offset+l.Length > int64(len(b)) || l.Offset != 0 && l.Length == 0 {
					t.Fatalf("place %+v outside the input of %d bytes", l, len(b))
				}
			}
			for _, p := range doc.Parts {
				for _, bl := range p.Blocks {
					inFile(bl.Loc)
					if bl.Table != nil {
						for _, l := range bl.Table.RowLocs {
							inFile(l)
						}
					}
				}
			}
		}
	})
}
