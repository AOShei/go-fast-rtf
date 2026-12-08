package gofastrtf

import (
	"runtime"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestTableCutAtBudget checks that a table larger than the text budget is
// cut at the limit, keeping the rows that fit, rather than left out whole.
func TestTableCutAtBudget(t *testing.T) {
	row := `\trowd\cellx3000\cellx6000\pard\intbl ` + strings.Repeat("x", 100) + `\cell ` + strings.Repeat("y", 100) + `\cell\row`
	src := wrap(`\pard Before\par` + strings.Repeat(row, 200) + `\pard After\par`)
	doc := extract(t, src, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 8192}})
	body := doc.Parts[0]
	if !body.Has(gofastcore.WarnLimitExceeded) {
		t.Fatalf("no limit.exceeded: %+v", body.Warnings)
	}
	var tb *gofastcore.Table
	for _, b := range body.Blocks {
		if b.Kind == gofastcore.KindTable {
			tb = b.Table
		}
	}
	if tb == nil || len(tb.Rows) == 0 || len(tb.Rows) >= 200 {
		t.Fatalf("table cut at the limit should keep the rows that fit: %s", dump(doc))
	}
}

// TestCustomPropertiesBounded checks that a run of empty \propname words
// does not allocate a property for each.
func TestCustomPropertiesBounded(t *testing.T) {
	if testing.Short() {
		t.Skip("allocates a few megabytes of input")
	}
	src := wrap(`{\*\userprops` + strings.Repeat(`\propname`, 1_000_000) + `}\pard Body\par`)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	extract(t, src, nil)
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > 48<<20 {
		t.Errorf("allocated %d MB for %d KB of input", got>>20, len(src)>>10)
	}
}

// TestHeldBlocksBounded checks that blocks held back until their
// paragraph ends (field notes, here) are bounded by the text budget while
// they are read, not only when the paragraph is finished: a paragraph of
// many small fields costs far more in blocks than in input.
func TestHeldBlocksBounded(t *testing.T) {
	if testing.Short() {
		t.Skip("allocates a few megabytes of input")
	}
	field := `{\field{\*\fldinst PAGE}{\fldrslt 1}}`
	src := wrap(`\pard ` + strings.Repeat(field, 200_000) + `\par`)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	doc := extract(t, src, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 64 << 10}})
	runtime.ReadMemStats(&after)
	if !doc.Parts[0].Has(gofastcore.WarnLimitExceeded) {
		t.Errorf("no limit.exceeded: %+v", doc.Parts[0].Warnings)
	}
	if got := after.TotalAlloc - before.TotalAlloc; got > 48<<20 {
		t.Errorf("allocated %d MB for %d KB of input under a 64 KB text budget", got>>20, len(src)>>10)
	}
}

// TestFurnitureCutAtBudget checks that a header the document's settings
// switch off (a left-page one without \facingp) that does not fit in the
// text budget is left out, not remembered where it would have been: that
// panicked with an index out of range when the headers and footers were
// placed.
func TestFurnitureCutAtBudget(t *testing.T) {
	src := furnitureCutInput
	full := extract(t, src, nil)
	if bs := full.Parts[0].Blocks; len(bs) != 3 || bs[0].Kind != gofastcore.KindHeader || bs[0].Display != gofastcore.DisplayHidden {
		t.Fatalf("without a limit: %s", dump(full))
	}
	// Each budget from none to the whole text: at some of them the footer
	// fits and the left-page header after it does not.
	cut := false
	for n := 1; n <= 400; n++ {
		doc := extract(t, src, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: int64(n)}})
		var header, footer bool
		for _, b := range doc.Parts[0].Blocks {
			header = header || b.Kind == gofastcore.KindHeader
			footer = footer || b.Kind == gofastcore.KindFooter
		}
		cut = cut || footer && !header
	}
	if !cut {
		t.Error("no budget held the footer but not the header")
	}
}

// furnitureCutInput is a footer and then a left-page header without
// \facingp, which is hidden: at a text budget that holds the footer but
// not the header, the header is cut.
var furnitureCutInput = `{\rtf1\ansi{\footer \pard Page foot\par}{\headerl \pard Left page head\par}\pard Body text\par}`
