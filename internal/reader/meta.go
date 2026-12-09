package reader

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/fieldcode"
)

// displayOf returns what the file declares about the display of text with
// character properties c: DisplayHidden for hidden text (\v), set on the
// run or by a style. The other declaration in RTF, a shape's fHidden, is
// applied to the shape's blocks when it ends (openShape). \webhidden hides text
// only in Web Layout and on web pages, a condition, so it is not reported.
func displayOf(c *chr) gofastcore.Display {
	if c.hidden {
		return gofastcore.DisplayHidden
	}
	return 0
}

// revAuthor names the author of a revision from the revision table.
func (r *reader) revAuthor(i int32) string {
	if i < 0 || int(i) >= len(r.revs) {
		return ""
	}
	return r.revs[i]
}

// dttm turns a date in the packed DTTM form RTF uses for revisions and
// comments into ISO 8601.
func dttm(v int32) string {
	if v == 0 {
		return ""
	}
	u := uint32(v)
	minute, hour, day := u&0x3F, (u>>6)&0x1F, (u>>11)&0x1F
	month, year := (u>>16)&0xF, 1900+(u>>20)&0x1FF
	if month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59 {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:00", year, month, day, hour, minute)
}

func parseInt(s string) int32 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return int32(n)
}

// formatNumber writes a note number in the document's numbering format.
func formatNumber(n int, format string) string {
	switch format {
	case "roman", "ROMAN":
		s := roman(n)
		if format == "ROMAN" {
			return strings.ToUpper(s)
		}
		return s
	case "alpha", "ALPHA":
		s := ""
		for m := n; m > 0; m = (m - 1) / 26 {
			s = string(rune('a'+(m-1)%26)) + s
		}
		if format == "ALPHA" {
			return strings.ToUpper(s)
		}
		return s
	}
	return strconv.Itoa(n)
}

func roman(n int) string {
	if n <= 0 || n >= 4000 {
		return strconv.Itoa(n)
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}
	var b strings.Builder
	for i, v := range vals {
		for n >= v {
			b.WriteString(syms[i])
			n -= v
		}
	}
	return b.String()
}

// Metadata.

type dateBuf struct{ yr, mo, dy, hr, min, sec int32 }

func (d *dateBuf) set(name string, v int32) {
	switch name {
	case "yr":
		d.yr = v
	case "mo":
		d.mo = v
	case "dy":
		d.dy = v
	case "hr":
		d.hr = v
	case "min":
		d.min = v
	case "sec":
		d.sec = v
	}
}

func (d *dateBuf) time() (time.Time, bool) {
	if d == nil || d.yr < 1 || d.yr > 9999 || d.mo < 1 || d.mo > 12 || d.dy < 1 || d.dy > 31 ||
		d.hr < 0 || d.hr > 23 || d.min < 0 || d.min > 59 || d.sec < 0 || d.sec > 59 {
		return time.Time{}, false
	}
	return time.Date(int(d.yr), time.Month(d.mo), int(d.dy), int(d.hr), int(d.min), int(d.sec), 0, time.UTC), true
}

func (r *reader) infoBuf(name string) *strbuf {
	b, ok := r.info[name]
	if !ok {
		b = newBuf(64 << 10)
		r.info[name] = b
	}
	return b
}

// languages maps the Windows language identifiers met most often to BCP 47.
var languages = map[int32]string{
	1025: "ar-SA", 1026: "bg-BG", 1027: "ca-ES", 1028: "zh-TW", 1029: "cs-CZ", 1030: "da-DK",
	1031: "de-DE", 1032: "el-GR", 1033: "en-US", 1034: "es-ES", 1035: "fi-FI", 1036: "fr-FR",
	1037: "he-IL", 1038: "hu-HU", 1039: "is-IS", 1040: "it-IT", 1041: "ja-JP", 1042: "ko-KR",
	1043: "nl-NL", 1044: "nb-NO", 1045: "pl-PL", 1046: "pt-BR", 1048: "ro-RO", 1049: "ru-RU",
	1050: "hr-HR", 1051: "sk-SK", 1053: "sv-SE", 1054: "th-TH", 1055: "tr-TR", 1057: "id-ID",
	1058: "uk-UA", 1060: "sl-SI", 1061: "et-EE", 1062: "lv-LV", 1063: "lt-LT", 1066: "vi-VN",
	2052: "zh-CN", 2057: "en-GB", 2058: "es-MX", 2067: "nl-BE", 2070: "pt-PT", 3079: "de-AT",
	3081: "en-AU", 3082: "es-ES", 3084: "fr-CA", 4105: "en-CA", 2055: "de-CH", 4108: "fr-CH",
}

// metadata fills in the document's metadata from what \info held.
func (r *reader) metadata() {
	m := &r.doc.Metadata
	get := func(name string) string {
		if b, ok := r.info[name]; ok {
			r.cutBuf(atDoc, "metadata items (\\info) are cut at", b)
			return cleanText(strings.ReplaceAll(b.String(), "\n", " "))
		}
		return ""
	}
	m.Title, m.Subject = get("title"), get("subject")
	if a := get("author"); a != "" {
		m.Authors = []string{a}
	}
	if k := get("keywords"); k != "" {
		m.Keywords = []string{k}
	}
	if t, ok := r.dates["creatim"].time(); ok {
		m.Created = t
	}
	if t, ok := r.dates["revtim"].time(); ok {
		m.Modified = t
	}
	if lang, ok := languages[r.lang]; ok {
		m.Language = lang
	}
	extra := map[string]string{}
	for _, k := range []string{"operator", "company", "manager", "category", "comment", "doccomm", "hlinkbase"} {
		if v := get(k); v != "" {
			extra[k] = v
		}
	}
	for k, name := range map[string]string{"printim": "printed", "buptim": "backed_up"} {
		if t, ok := r.dates[k].time(); ok {
			extra[name] = t.Format("2006-01-02T15:04:05")
		}
	}
	if r.generator != nil {
		gen := strings.TrimSpace(strings.TrimSuffix(cleanText(r.generator.String()), ";"))
		// The program that wrote the file is metadata only (core's
		// README, the stored kinds), as every go-fast library gives it.
		m.Application = gen
		r.cutBuf(atDoc, "the generator (\\*\\generator) is cut at", r.generator)
	}
	for _, dv := range r.docvars {
		r.addStored(dv[0], gofastcore.StoredDocumentVariable, dv[1])
	}
	for _, p := range r.userprops {
		r.addStored(p[0], gofastcore.StoredCustomProperty, p[1])
	}
	if len(extra) > 0 {
		m.Extra = extra
	}
}

// Fields.

type field struct {
	instr    *strbuf
	href     string
	inInstr  bool // the field is inside another field's instruction
	inResult bool // its result (\fldrslt) is being read
	linked   bool // its result holds a linked object (\objlink, \objautlink)
	pictured bool // its result holds a picture linked to a file (pibFlags)
	parent   *field
	form     *formField // the form field its instruction holds (\*\formfield)
}

// linkHref is where what is being read links to when it is in the result
// of a HYPERLINK field: the innermost field whose result is being read
// that has an address. A field whose instruction is being read is not a
// link there.
func (r *reader) linkHref() string {
	for i := len(r.fields) - 1; i >= 0; i-- {
		f := r.fields[i]
		if !f.inResult {
			return ""
		}
		if f.href != "" {
			return f.href
		}
	}
	return ""
}

// maxFieldCode bounds the instruction of one field.
const maxFieldCode = 32 << 10

// maxFieldDepth bounds how deeply fields may nest.
const maxFieldDepth = 256

func (r *reader) openField(g *group) {
	f := &field{instr: newBuf(maxFieldCode)}
	for i := len(r.fields) - 1; i >= 0; i-- {
		if r.fields[i].instr == g.buf && g.buf != nil {
			f.inInstr, f.parent = true, r.fields[i]
			break
		}
	}
	if len(r.fields) >= maxFieldDepth {
		r.skipGroup()
		r.cutItems(atBody, "fields nested deeper than %d were not read", maxFieldDepth)
		return
	}
	r.fields = append(r.fields, f)
	at := g.at
	g.onClose = func() {
		r.fields = r.fields[:len(r.fields)-1]
		code := cleanText(strings.ReplaceAll(f.instr.String(), "\n", " "))
		r.cutBuf(atBody, "field instructions are cut at", f.instr)
		nested := f.inInstr && f.parent != nil
		if nested && f.form != nil && f.parent.form == nil {
			f.parent.form, f.form = f.form, nil // given with the field it is written into
		}
		top := r.top()
		noted := false
		if code != "" {
			// Every field is counted by its own instruction, a field
			// nested in another's instruction too, as go-fast-msbin and
			// go-fast-ooxml count it. The parent's type is its own first
			// word, so the nested field written into it is not counted
			// again.
			r.fieldWarnings(code, f.linked, f.pictured)
			if nested {
				for _, c := range "{ " + code + " }" {
					f.parent.instr.addRune(c)
				}
			} else if top.flow != nil {
				b := r.fieldNote(code, r.groupLoc(at))
				if f.form != nil && f.form.name != "" {
					// A form field's note names it (\*\ffname), as
					// go-fast-ooxml names a Word form field's.
					b.Attrs[gofastcore.AttrField] = f.form.name
				}
				if f.form != nil {
					// And the macros it runs on entry and on exit.
					f.form.nameMacros(b.Attrs)
				}
				top.flow.after = append(top.flow.after, b)
				noted = true
			}
		}
		if f.form != nil && !noted {
			r.macrosNotGiven(f.form)
		}
		if f.form != nil {
			for _, b := range r.formBlocks(f.form, r.groupLoc(at)) {
				r.deliver(top.flow, b)
			}
		}
	}
}

// fieldNote makes the note of a field instruction or an index or
// table-of-contents entry. It carries no display reason: the file keeps
// such text without showing it, and says nothing more about it. It is
// stored data of kind field_code, so Markdown and text leave it out unless
// asked for, as for a Word document read from .docx.
func (r *reader) fieldNote(text string, loc gofastcore.Location) gofastcore.Block {
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Loc: loc,
		Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteField,
			gofastcore.AttrStored: gofastcore.StoredFieldCode}}
	r.holdBlock(&b) // it waits for its paragraph to end
	return b
}

// entryWords are the destinations of index and table-of-contents entries,
// with the name of the Word field each stands for.
var entryWords = map[string]string{"xe": "XE", "tc": "TC", "tcn": "TC"}

// openEntry reads an index or table-of-contents entry, which is not shown
// where it stands. Its text becomes a field note after the paragraph, as
// Word writes it, "XE entry".
func (r *reader) openEntry(g *group, name string) {
	if g.buf != nil {
		return // an entry inside another destination's text
	}
	b := newBuf(maxFieldCode)
	f := g.flow
	g.buf = b
	at := g.at
	g.onClose = func() {
		if f == nil {
			return
		}
		r.cutBuf(atBody, "index and table-of-contents entries are cut at", b)
		text := cleanText(strings.ReplaceAll(b.String(), "\n", " "))
		if text == "" {
			return
		}
		f.after = append(f.after, r.fieldNote(entryWords[name]+" "+text, r.groupLoc(at)))
	}
}

// fieldWarnings counts a field that refers outside the file, asks
// another program for data, runs a macro when clicked (MACROBUTTON),
// sends code to the printer (PRINT) or
// is a link whose address runs a script (a HYPERLINK field to a
// javascript: or vbscript: address, fieldcode.ScriptLink), by its type
// and instruction as core's fieldcode reads them, the same in .doc,
// .docx and .rtf. A LINK field whose result is a linked
// object (linked), or an INCLUDEPICTURE field whose result is a picture
// linked to a file (pictured), is one place with what it shows, which is
// counted (core's README, input.external_reference), as go-fast-msbin and
// go-fast-ooxml count them.
func (r *reader) fieldWarnings(code string, linked, pictured bool) {
	typ := fieldcode.Type(code)
	switch fieldcode.KindOf(typ) {
	case fieldcode.External:
		if typ == "LINK" && linked || typ == "INCLUDEPICTURE" && pictured {
			return
		}
		r.external++
	case fieldcode.Active:
		r.dde++
	case fieldcode.Macro:
		r.macroButtons++
	case fieldcode.Print:
		r.printFields++
	}
	if fieldcode.ScriptLink(code) {
		r.scriptLinks++
	}
}

// fieldWords splits a field instruction into its words; a quoted string
// is one word, without its quotes, and a doubled backslash in it is one.
func fieldWords(code string) []string {
	var out []string
	var cur strings.Builder
	in, any := false, false
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case c == '"':
			in, any = !in, true
		case c == '\\' && in && i+1 < len(code) && code[i+1] == '\\':
			cur.WriteByte('\\')
			i++
		case (c == ' ' || c == '\t' || c == '\n') && !in:
			if any {
				out = append(out, cur.String())
				cur.Reset()
				any = false
			}
		default:
			cur.WriteByte(c)
			any = true
		}
		if len(out) > 64 {
			break
		}
	}
	if any {
		out = append(out, cur.String())
	}
	return out
}

// fieldHref is where a HYPERLINK field links to.
func fieldHref(code string) string {
	words := fieldWords(code)
	if len(words) == 0 || !strings.EqualFold(words[0], "HYPERLINK") {
		return ""
	}
	url, anchor := "", ""
	for i := 1; i < len(words); i++ {
		w := words[i]
		switch {
		case w == `\l`:
			if i+1 < len(words) {
				anchor = words[i+1]
				i++
			}
		case w == `\o` || w == `\t`:
			i++
		case strings.HasPrefix(w, `\`) && len(w) == 2:
		case url == "":
			url = w
		}
	}
	// Word writes \l "#" for no place at all.
	if anchor = strings.TrimPrefix(anchor, "#"); anchor != "" {
		url += "#" + anchor
	}
	return cleanText(url)
}
