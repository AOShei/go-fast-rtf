package reader

import (
	"strconv"
	"strings"

	"github.com/AOShei/go-fast-core/label"
)

// The numbering of lists: the definitions, and the counting of labels.
// This is go-fast-ooxml's (internal/wml/numbering.go), as go-fast-msbin
// has it (internal/doc/numbering.go), so that a document saved as .docx,
// .doc or .rtf numbers its lists the same; the definitions are read from
// the list table and the list overrides (lists.go). Word writes each
// label in \listtext; the label is computed where it is absent.

const maxLevels = 9

// level is the definition of one level of a list.
type level struct {
	start   int
	format  string // numFmt: decimal, lowerLetter, bullet, ...
	text    string // lvlText: "%1.%2." or a bullet character
	restart int    // lvlRestart: -1 default, 0 never, n: after level n
	legal   bool   // isLgl: show every level in decimal
	font    string // the font of the label, which decides what a bullet is
	set     bool
	// raw is \leveltext as read, until template writes text from it; cp
	// is the code page of the level's font, 0 for the document's.
	raw []ltUnit
	cp  int
}

type abstractNum struct {
	levels [maxLevels]level
}

// num is an instance of a list: a definition plus overrides.
type num struct {
	abstract int
	override [maxLevels]struct {
		start    int
		hasStart bool
		// level replaces the definition's, where the override gives one
		// (\listoverrideformat): most give none, and a document may have
		// hundreds of overrides.
		level *level
	}
}

type numbering struct {
	abstracts map[int]*abstractNum
	nums      map[int]*num
}

// counter is the running state of one list definition.
type counter struct {
	value   [maxLevels]int
	started [maxLevels]bool
}

// numState is the numbering state of a document while it is read.
type numState struct {
	counters map[int]*counter         // by abstract definition
	applied  map[int]*[maxLevels]bool // by instance: start overrides already used
}

// levelFor returns the definition of a level of a list instance, and the
// definition's id, or nil if the instance or level is not defined.
func (n *numbering) levelFor(numID, ilvl int) (*level, *num, int) {
	if n == nil || ilvl < 0 || ilvl >= maxLevels {
		return nil, nil, 0
	}
	inst := n.nums[numID]
	if inst == nil {
		return nil, nil, 0
	}
	if lv := inst.override[ilvl].level; lv != nil && lv.set {
		return lv, inst, inst.abstract
	}
	a := n.abstracts[inst.abstract]
	if a == nil || !a.levels[ilvl].set {
		return nil, nil, 0
	}
	return &a.levels[ilvl], inst, inst.abstract
}

// next advances the list for a paragraph at the given level and returns
// its label and whether the list is an ordered one.
//
// Counters belong to the definition, not to the instance: two instances of
// one definition continue each other's numbering unless the second
// overrides the start, which is how Word behaves.
func (st *numState) next(n *numbering, numID, ilvl int) (marker string, ordered, ok bool) {
	lv, inst, abstractID := n.levelFor(numID, ilvl)
	if lv == nil {
		return "", false, false
	}
	if st.counters == nil {
		st.counters = map[int]*counter{}
		st.applied = map[int]*[maxLevels]bool{}
	}
	c := st.counters[abstractID]
	if c == nil {
		c = &counter{}
		st.counters[abstractID] = c
	}
	used := st.applied[numID]
	if used == nil {
		used = &[maxLevels]bool{}
		st.applied[numID] = used
	}
	start := lv.start
	if o := &inst.override[ilvl]; o.hasStart && !used[ilvl] {
		start, c.started[ilvl] = o.start, false
	}
	used[ilvl] = true
	if c.started[ilvl] {
		c.value[ilvl]++
	} else {
		c.value[ilvl], c.started[ilvl] = start, true
	}
	// Deeper levels start again, unless their definition says otherwise.
	for k := ilvl + 1; k < maxLevels; k++ {
		deeper, _, _ := n.levelFor(numID, k)
		restart := -1
		if deeper != nil {
			restart = deeper.restart
		}
		if restart == 0 || (restart > 0 && ilvl > restart-1) {
			continue
		}
		c.started[k] = false
	}

	ordered = lv.format != "bullet" && lv.format != "none"
	if lv.format == "none" && lv.text == "" {
		return "", false, true
	}
	if lv.format == "bullet" {
		return label.Bullet(lv.text, lv.font), false, true
	}
	var sb strings.Builder
	for i := 0; i < len(lv.text); i++ {
		ch := lv.text[i]
		if ch != '%' || i+1 == len(lv.text) || lv.text[i+1] < '1' || lv.text[i+1] > '9' {
			sb.WriteByte(ch)
			continue
		}
		i++
		k := int(lv.text[i] - '1')
		ref, _, _ := n.levelFor(numID, k)
		if ref == nil {
			continue
		}
		v := c.value[k]
		if !c.started[k] {
			v = ref.start // a level not yet used shows its first value
		}
		format := ref.format
		if lv.legal && k != ilvl {
			format = "decimal"
		}
		sb.WriteString(formatLabel(v, format))
	}
	return strings.TrimSpace(sb.String()), ordered, true
}

// formatLabel writes a counter value in one of Word's number formats.
// A format this function does not know is written in decimal, which keeps
// the value even if not its look.
func formatLabel(v int, format string) string {
	switch format {
	case "none", "bullet":
		return ""
	case "decimalZero":
		if v >= 0 && v < 10 {
			return "0" + strconv.Itoa(v)
		}
	case "upperRoman":
		if r := label.Roman(v); r != "" {
			return r
		}
	case "lowerRoman":
		if r := label.Roman(v); r != "" {
			return strings.ToLower(r)
		}
	case "upperLetter":
		if l := label.Letters(v); l != "" {
			return l
		}
	case "lowerLetter":
		if l := label.Letters(v); l != "" {
			return strings.ToLower(l)
		}
	case "ordinal":
		if v > 0 {
			return strconv.Itoa(v) + ordinalSuffix(v)
		}
	case "cardinalText":
		if w := cardinal(v); w != "" {
			return strings.ToUpper(w[:1]) + w[1:]
		}
	case "ordinalText":
		if w := ordinalWord(v); w != "" {
			return strings.ToUpper(w[:1]) + w[1:]
		}
	case "decimalEnclosedCircle":
		if v >= 1 && v <= 20 {
			return string(rune(0x2460 + v - 1))
		}
	case "chicago":
		if v >= 1 && v <= 40 {
			marks := []string{"*", "\u2020", "\u2021", "\u00a7"}
			return strings.Repeat(marks[(v-1)%4], (v-1)/4+1)
		}
	}
	return strconv.Itoa(v)
}

func ordinalSuffix(v int) string {
	if v%100 >= 11 && v%100 <= 13 {
		return "th"
	}
	switch v % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	}
	return "th"
}

var (
	ones    = []string{"", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"}
	tens    = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}
	ordOnes = []string{"", "first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth", "eleventh", "twelfth", "thirteenth", "fourteenth", "fifteenth", "sixteenth", "seventeenth", "eighteenth", "nineteenth"}
	ordTens = []string{"", "", "twentieth", "thirtieth", "fortieth", "fiftieth", "sixtieth", "seventieth", "eightieth", "ninetieth"}
)

// cardinal and ordinalWord spell 1 to 99 in English, the only language
// they know; larger values fall back to digits.
func cardinal(v int) string {
	switch {
	case v < 1 || v > 99:
		return ""
	case v < 20:
		return ones[v]
	case v%10 == 0:
		return tens[v/10]
	}
	return tens[v/10] + "-" + ones[v%10]
}

func ordinalWord(v int) string {
	switch {
	case v < 1 || v > 99:
		return ""
	case v < 20:
		return ordOnes[v]
	case v%10 == 0:
		return ordTens[v/10]
	}
	return tens[v/10] + "-" + ordOnes[v%10]
}
