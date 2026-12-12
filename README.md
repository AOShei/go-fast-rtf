# go-fast-rtf

Extracts RTF documents (Microsoft's Rich Text Format, specification 1.9.1)
into the shared go-fast document model,
[`gofastcore.Document`](https://github.com/go-fast-docs/go-fast-core). Standard
library and go-fast modules only.

**Status: v0.12.0 (2026-12-10), on go-fast-core v0.6.4 (schema 0.4).** See [CHANGELOG.md](CHANGELOG.md). Changes not yet released are in [`changelog.d`](changelog.d), one file for each.

**Speed and memory.** Against the Python and Rust tools in use, on 1,250 RTF files from Common Crawl, see [`bench/`](bench/README.md). Go's garbage collector can be given more memory for less work with `GOGC` in the environment (or `debug.SetGCPercent` in a program); the library and its command keep Go's default, 100. The 1,250 files (241 MB), each read from disk as a pipeline does (wall time, peak memory), measured with v0.10.1 on 2026-12-05; go-fast-rtf is the fastest of the tools measured with one worker and level with the `rtf-parser` crate with 24 (0.17 s against 0.16 s; `rtf-parser` fails on 45 files), with the highest accuracy:

| `GOGC` | One worker | Peak | 24 workers | Peak |
|---|---|---|---|---|
| 100 (default) | 0.89 s | 29 MB | 0.16 s | 130 MB |
| 200 | 0.85 s | 31 MB | 0.15 s | 157 MB |
| 400 | 0.83 s | 52 MB | 0.14 s | 337 MB |

## Using it

```go
import (
	"github.com/go-fast-docs/go-fast-core" // package gofastcore
	"github.com/go-fast-docs/go-fast-rtf"  // package gofastrtf
)

doc, err := gofastrtf.ExtractFile(ctx, "letter.rtf", nil)
if err != nil {
	return err // wraps gofastcore.ErrMalformed, ErrLimitExceeded, ...
}
fmt.Println(doc.Markdown())
```

`gofastrtf.Extract(ctx, r, size, opts)` reads from an `io.ReaderAt`.
`gofastrtf.Extractor` implements `gofastcore.Extractor`; its one field,
`MaxGroupDepth`, bounds how deeply groups may nest. The file is read as a
stream, through a window of 32 KiB that the lexers share from a pool:
only the document being built, and the picture or object being read, are
held in memory. The exception is a document that declares
`\fromhtml1`: its encapsulated HTML is held in memory whole, up to
`Limits.MaxDecodedBytes`, to be handed to `Options.Child`. The input is
read twice: a first pass looks for `\fromhtml1` and de-encapsulates the
HTML (it stops at the first content of a document that does not declare
it), then the RTF is read from the start.

The format is decided from the content: the file must begin, after white
space or a byte order mark, with `{\rtf`. Anything else is `ErrMalformed`.

## How it maps

A document has one part of kind `body`, part 1. When the file stores data it
never shows, a second part of kind `stored` follows it (see below);
`Options.Parts` selects it only with the whole document.

| RTF | Block |
|---|---|
| `\par` | ends a `paragraph`; `\line` is `\n`, `\tab` a tab, both kept in the text |
| `\b`, `\i`, `\ul` (and its kinds), `\strike`, `\super`, `\sub`, on the run or set by a character style (`\csN`), followed through `\sbasedon` | with `Options.Spans`, spans with `Style`. A character style's formatting applies where `\cs` stands, what is written after it wins, and `\plain` ends it, as go-fast-ooxml gives a run's character style. A paragraph style's (`\sN`) is not given as spans: it describes the whole paragraph, as go-fast-ooxml and go-fast-msbin have it; of a paragraph style, only hidden text (`\v`) applies to the text (below) |
| `\outlinelevelN`, a paragraph style named `heading N` or with an outline level (followed through `\sbasedon`) | `heading`, level N+1 for `\outlinelevelN`; levels 7 to 10 are clamped to 6 with `Attrs["level"]` and `structure.heading_level_clamped`. A style's own `\outlinelevel` says more than its name |
| a paragraph style whose name declares a kind (go-fast-core's `KindOfStyle`, the table go-fast-ooxml, go-fast-msbin and go-fast-odf use), its own or that of the style it is based on (`\sbasedon`); the name is what comes before a comma (Word writes aliases after it) | `Title`: `heading` level 1 with `Attrs["style"]` `title`; `Subtitle`: level 2, `subtitle` (both before an outline level, as for .docx and .doc); `Quote`, `Intense Quote`, `Quotations`, `Block Text`: `quote`; `Preformatted Text`, `HTML Preformatted`, `Plain Text`, `Source Code`, `Code`, `Macro Text`: `code`, after a heading's outline level or a list's marker, consecutive paragraphs of code (with no display reason) joined into one block, a line each; `Horizontal Line`: an empty paragraph is a `thematic_break` (`Origin` `native`). Code in the body is kept as written, its indentation and ligatures included, as go-fast-ooxml keeps it; in a table cell, a header or a note it is text like any other |
| `\listtext`, `\pntext` | the `Marker` of a `list_item` (or of a numbered heading); level from `\ilvl`, or `\pnlvlN`; `Ordered` from the list table's `\levelnfc` for `\ls`, from `\pn` settings, or from the marker. A paragraph with no text but its label gives no block, as go-fast-ooxml and go-fast-msbin give none for an empty numbered paragraph; in a table cell the label stays the cell's text (a numbered column) |
| `\ls` without `\listtext` | `list_item` (or numbered heading) whose `Marker` is the label Word shows, computed from the list table and the list overrides (`\levelnfc`, `\levelstartat`, `\leveltext`, `\levelnorestart`, `\levellegal`, the level's font for a bullet, `\lfolevel` with `\listoverridestartat` or `\listoverrideformat`) by go-fast-core's `numbering`, which go-fast-ooxml and go-fast-msbin use for Word's lists too: counters belong to the list, deeper levels start again, every paragraph of a list counts, `\listtext` or not, and an empty one counts and gives no block. `Ordered` is the level's format, an override's included |
| `\trowd`, `\cellx`, `\cell`, `\row` | `table`; `\clmgf`/`\clmrg` and `\clvmgf`/`\clvmrg` become `Merges`; leading `\trhdr` rows are `HeaderRows`; several paragraphs in a cell are joined by `\n` |
| `\itapN`, `\nestcell`, `\nestrow` | a nested table is written into the cell that holds it, a line per row, cells separated by tabs |
| `\footnote` | `footnote` after its paragraph, paragraphs joined by `\n`; `Marker` is its number (`\chftn`) in the document's format (`\ftnnar`, `\aftnnrlc`, ...): arabic for footnotes, lower-case roman for endnotes (`\ftnalt`) unless the document says otherwise |
| `\annotation` with `\atnauthor`/`\atnid`, `\atndate` | `note` of type `comment`, with `author` and `date` |
| `\deleted` | left out of the text and kept as a `note` of type `deletion` with `author` (`\revauthdel` and the revision table) and `date` (`\revdttmdel`); `text.tracked_changes` |
| `\field` | the result (`\fldrslt`) is in the text; the instruction (`\fldinst`) is a `note` of type `field`, with no display reason and `Attrs["stored"] = "field_code"` (Markdown and text leave it out unless `-stored` or `-stored=field_code`, as for .docx); `\xe`, `\tc` and `\tcn` entries are such notes too (`XE entry`, `TC entry`); a field nested in an instruction is written into it as `{ ... }`, and counted in warnings by its own instruction |
| `HYPERLINK` field | with `Options.Spans`, a span with `Href` over the result (`\l` gives `#anchor`); in a table cell, `Table.Cells[].Href`. A picture in the result (`\pict`, `\shppict`, a shape's picture), which is itself the link, carries the address as `Image.Href`, with or without `Options.Spans`; it counts against the text budget as other link targets do. A shape's or a picture's own hyperlink (the property `pihlShape`, `{\*\hl{\hlsrc ...}{\hlloc ...}}`) gives its picture's `Image.Href` where no field does, as go-fast-msbin reads it; `\l "#"`, which Word writes for no place, adds nothing |
| `\pict` | `image` after its paragraph: `Image.ID` `pict-N`, MIME from `\pngblip`, `\jpegblip`, `\emfblip`, `\wmetafile`, `\macpict`, `\dibitmap`, `\wbitmap`; pixel size from the PNG or JPEG header, or `\picw`/`\pich` for bitmaps; alt text from `wzDescription` of `\picprop` or of the shape. `\nonshppict` and `\shprslt` (copies for old readers) are skipped |
| the shape property `gtextUNICODE` (WordArt), of a shape or of an inline picture's `\picprop` | the WordArt's text, a `paragraph` for each of its lines, where a text box's text would be (after the picture, which comes first, and alone with `ImagesNone`); in a header a `header` block (a watermark), as go-fast-msbin reads WordArt in slides and sheets |
| `\shptxt`, `\dptxbxtext` | the text of a text box (of a shape, or of a Word 6/95 drawing object `\do`): its blocks follow the paragraph the shape is in, after the shape's own picture (go-fast-core's rule for authors 10); a picture or a shape in the text box follows the box's paragraph it stands in |
| `\object` | the object's `\result` is read as content. The embedded data (`\objdata`, an OLE 1.0 object) is taken out of its OLE wrapping by go-fast-core's `oleobject`, as go-fast-msbin and go-fast-ooxml take theirs, and handed to `Options.Child`: the file a `Package` object wraps, under its own label; the file in the `Package` (an Office Open XML file), `CONTENTS` (a PDF, for one) or `\x01Ole10Native` stream of an OLE2 object; a Word, Excel or PowerPoint 97-2003 document as the compound file it is, named with its extension. The media type is the one the object's class gives (`Excel.Sheet.12` an .xlsx file, `AcroExch.Document` a PDF), with the format's extension added to the name (`Excel.Sheet.12.xlsx`), or, where the class gives none, the file's first bytes (a PDF, an RTF file, a compound file); otherwise it is empty. An equation (an object of class `Equation.N`, Equation Editor's and MathType's, or one holding an `Equation Native` stream) is counted as an equation in `input.unread_content` and not handed on; its `\result`, the picture of it, is read. Linked objects, and embedded objects that say they are links, are listed, not read, and counted in `input.external_reference` |
| paragraph borders (`\brdrb`, `\box`, ...) | not read. An empty paragraph with only a bottom border gives no block, as any empty paragraph: a border is not a declared break, and no `thematic_break` is inferred from it. A bordered paragraph with text, and a `* * *` paragraph, stay paragraphs. RTF has no paragraph-level horizontal-rule control word; a `thematic_break` is emitted only where the file itself declares one: Word's horizontal line, a shape or inline picture with the property `fHorizRule` (`Origin` `native`, in place of the line's picture) |
| `\fromhtml1` (HTML encapsulated by Outlook, [MS-OXRTFEX]) | the HTML is de-encapsulated (the `\*\htmltag` groups and the text outside `\htmlrtf` runs; `\par` and `\line` as CRLF, `\tab` as a tab, `\'hh` as that byte, `\uN` as UTF-8 under `\ansicpg65001` and as `&#N;` otherwise) and handed to `Options.Child` as `body.html`, `text/html; charset=` the WHATWG label of `\ansicpg` (no charset for a code page with none); it is the first of `Children`. When the child comes back extracted with blocks, the body gives no blocks (the HTML is the message; the RTF only repeats it); otherwise the RTF is read as usual. This library does not read HTML: the caller's `Options.Child` must, as go-fast-email's command does; `gofastrtf` does not, so it shows the RTF reading. `\fromtext` is read as RTF |
| `\header*`, `\footer*` | `header`, `footer` blocks, a block for each paragraph: all the headers before the body's blocks and all the footers after them, each text once however many sections repeat it, as go-fast-ooxml, go-fast-msbin and go-fast-odf give them. A header or footer the document's settings switch off (`\headerl`/`\footerl` without `\facingp`, `\headerf`/`\footerf` without `\titlepg` in its section) is declared hidden, all its blocks, unless one that is shown has the same text, as go-fast-ooxml and go-fast-msbin declare Word's. A table in a header or footer is one `header` or `footer` block, its rows on lines and its cells separated by tabs, a hidden cell a span of it (go-fast-core's rule for authors 6, `blocktext.Lines.AddTable`), as go-fast-ooxml and go-fast-msbin write one. A picture or a note (a field's code) in a header is given each time a header has it |
| `\*\formfield` | after the paragraph, as go-fast-ooxml gives a Word form field: the field's `note` of type `field` carries the field's name (`\*\ffname`) in `Attrs["field"]`; a drop-down list's values (`\*\ffl`) follow as a `note` of type `choices`, one value per line, and a ticked check box (`\fftype1`) as a `paragraph` `checked` with `Attrs["control"]` `checkbox`, each with the name in `Attrs["field"]`. The macros the field runs on entry and on exit (`\*\ffentrymcr`, `\*\ffexitmcr`) are named on its note, in `Attrs["entry_macro"]` and `Attrs["exit_macro"]`, and the field is counted in `input.active_content` as a "field that runs a macro", once however many it names: RTF holds their names, not their code. A form field outside a field has no note: it is counted in `input.unread_content` too, "field that runs a macro (what it runs)". A box is ticked when `\ffres` is 1, or when `\ffres` is 25 or absent and its default, `\ffdefres`, is 1; an unticked box gives nothing more than its note |
| `\*\bkmkstart` at the start of a paragraph | `Loc.Anchor` |
| the bytes of the file a block comes from | `Loc.Offset` and `Loc.Length`: a paragraph (heading, list item, quote, code) from the token that gives it its first character to the end of the one that ends it (`\par`, `\cell`, `\page`...), line ends before a token not counted; a table over its paragraphs, each row in `Table.RowLocs`; a footnote or comment over its paragraphs; a field's instruction note and a picture over their groups (`{\field ...}`, `{\pict ...}`), and so a form field's `choices` note and `checked` paragraph over their field's; the paragraphs of WordArt text over the group of the shape or picture that draws it (`{\shp ...}`, `{\pict ...}`); a thematic break at the `\par` that ends it, or by the group of Word's horizontal-line shape; a cell with no text at the token that ends it. Offsets count from the first byte of the file, a byte-order mark included. Text read from the HTML an RTF file encapsulates (`\fromhtml`) is a child document, placed in the HTML's bytes |
| `\info` | `Metadata`: `title`, `subject`, `author` (one entry), `keywords` (one entry), `creatim`, `revtim`; `operator`, `company`, `manager`, `category`, `comment`, `doccomm`, `hlinkbase`, `printim` (`printed`), `buptim` (`backed_up`) in `Extra`; `\deflang` gives `Language` for common languages |
| `\*\generator` | `Metadata.Application` only: the program that wrote the file is metadata, as in every go-fast library (go-fast-core v0.2.0 removed the stored kind `generator`) |

Text is decoded through `\uN` (with the `\ucN` fallback bytes skipped,
surrogate pairs joined) and `\'hh` through the code page of the current font
(`\cpgN`, else `\fcharsetN`) or of the document (`\ansicpgN`, `\ansi`,
`\mac`, `\pc`, `\pca`), decoded by go-fast-core's `charset`, the series' shared decoder.
Single-byte code pages 874, 1250 to 1258, the DOS code pages 437
(`\pc`, `\fcharset254`) and 850 (`\pca`, `\fcharset255`) and
Mac Roman (10000) are decoded, UTF-8 (65001), and the double-byte code
pages 932 (Japanese), 936 (Simplified Chinese), 949 (Korean) and 950
(Traditional Chinese, with the HKSCS pairs 950 leaves undefined), in `\'hh`
escapes and in raw 8-bit bytes alike; a lead byte and its trail byte may
come in two escapes. Where a code page leaves a byte or a pair undefined,
the decoding is the WHATWG Encoding Standard's: a byte 0x80 to 0x9F a
single-byte code page leaves undefined is the C1 control of the same
value, which the text conventions then remove (`text.control_characters_removed`);
in 932, lead bytes 0xF0 to 0xF9 are U+E000 to U+E757 and byte 0x80 alone
is U+0080; in 936, 0xAAA1 to 0xAFFE, 0xF8A1 to 0xFEFE and 0xA140 to 0xA7A0
are U+E000 to U+E765, and 0x80 is the euro sign. Any other byte or pair the
table does not map, and a lead byte with no trail byte, are one U+FFFD each
(a lead byte followed by an ASCII byte that makes no character with it is
U+FFFD, and the ASCII byte is read again), and `text.unmapped_glyphs`
names the code page. Text in a font named Symbol, Wingdings, Wingdings 2,
Wingdings 3 or Webdings (the font table's names) is translated to the
characters the font draws by go-fast-core's `symbol`, as go-fast-ooxml
and go-fast-msbin translate it: typed bytes, `\'hh` escapes, and `\uN`
of 0x20 to 0xFF or in the private range U+F020 to U+F0FF where Word puts
the fonts' codes; so `{\f3\'b7}` in Symbol is a bullet, `a` in Symbol
is alpha, and a Wingdings `\listtext` bullet or a `SYMBOL` field's result
reads as the character shown. A code the font gives no character for is
U+FFFD with `text.unmapped_glyphs`. Other code pages (Johab 1361, ...) are not
decoded. The ligatures
U+FB00 to U+FB06 (Mac Roman has two) are written as their letters.

Destinations marked `\*` that this library does not know are skipped, as the
specification asks. So are theme data, the colour scheme map, the data
store, latent styles, rsid tables and the like, which hold no text.

## What the file declares

Everything the file contains is extracted. A block, span or table region
carries a display reason (`Block.Display`, JSON `display`) only where the
file states outright that its text is not shown. RTF declares this:

| Reason | Declared by |
|---|---|
| `hidden` | A header or footer the document's settings switch off (see `\header*` above). `\v` (hidden text) on the run, or set by a paragraph style (`\sN`) or a character style (`\csN`) of the `\stylesheet`, followed through `\sbasedon`. The style's `\v` applies where `\s` or `\cs` stands; `\v0` written after it wins, and `\plain` ends it. Also the shape property `fHidden` set to true (`{\sp{\sn fHidden}{\sv 1}}`, wherever it stands in the shape): every block of the shape's text box (`\shptxt`) and its pictures carry `hidden` on the whole block, and so do those of the shapes in a hidden group (`\shpgrp`). `{\sv 0}` gives nothing |
| `no_ink` | none. RTF has no control that draws text with no paint: character colour (`\cf`) is a colour-table entry with no transparency, and outline, emboss and shadow effects still draw the letters |

A hidden passage of a paragraph is a span with `display` set; a paragraph
hidden throughout carries the reason on the block. The span covers what the
group hides, white space included, so that taking it out gives the text
Word shows: `Closing{\v  hidden}.` gives "Closing.", and `Visible {\v
secret} text.` gives "Visible  text.", with the two spaces the file keeps
outside the group (go-fast-core v0.1.26). In a table, a cell that
holds hidden text is a `Table.Display` region. A comment's or footnote's
hidden passages are spans like a paragraph's. `RenderOptions.ExcludeDisplay`
(the command's `-exclude-display`) leaves such text out of Markdown and
plain text.

Not reported, because the file does not declare them: the colour of text
against what is behind it, the size of text (`\fs0` included), where a
shape is placed and what it covers. Colour, size, position and overlap are
not judged. Nor is `\webhidden`, which hides text only in Word's Web Layout
and on web pages, a condition: Word puts it on the page numbers of every
table of contents, which the document shows.

Data the file keeps without showing it has no reason either, and stays
where its provenance puts it: field instructions, and index and
table-of-contents entries (`\xe`, `\tc`, `\tcn`), are `note` blocks of type
`field` after their paragraph, written as Word writes the field
(`XE entry`, `TC entry`), each with `Attrs["stored"] = "field_code"`, so
that Markdown and text leave them out unless stored data of that kind is
asked for, as go-fast-ooxml does for .docx; tracked deletions are `note` blocks of type
`deletion`, the text being given as if the changes were accepted; document
properties are metadata; the rest is in the stored part.

Characters that display as nothing (zero-width characters, Unicode tag
characters, bidirectional controls, variation selectors) are kept in the
text as the file has them.

The library reports what the file declares about its content; it does not
judge whether text is visible or harmful, and the absence of a reason says
nothing about either. Threat detection is outside this library.

### The stored part

What belongs to the file and is shown on no page goes to the `stored` part,
which carries no reason (the renderers leave it out unless
`RenderOptions.Stored` or `RenderOptions.StoredKinds`, the command's
`-stored[=kinds]`), each block with `Attrs["stored"]`. Field notes in the
body carry `Attrs["stored"] = "field_code"` and are left out the same way.
In the stored part:

| `stored` | What |
|---|---|
| `document_variable` | `\*\docvar {name}{value}`, as `name: value`, with `Attrs["name"]` |
| `custom_property` | `\*\userprops`: `\propname` and `\staticval`, as `name: value` |
| `after_end` | text after the closing brace of the document. The part carries `input.trailing_data`, whose message gives the number of bytes after the brace. White space, NUL bytes and `0x1A` (Ctrl-Z, the DOS end-of-file mark) alone there are not data: they give neither a block nor the warning. Any other byte counts, however few |

## Warnings

Besides the shared codes (`limit.exceeded`, `part.no_text`,
`part.image_only`, `child.*`):

| Code | Severity | What happened |
|---|---|---|
| `input.repaired` | info | the file ends inside open groups; it was read as far as it goes |
| `input.external_reference` | warning | a linked object, a picture linked to a file or address (the shape property `pibFlags` with `msoblipflagLinkToFile`, of a shape or of a picture's `\picprop`, as go-fast-msbin reads it; one with the `INCLUDEPICTURE` field that shows it), an `INCLUDEPICTURE`, `INCLUDETEXT`, `INCLUDE`, `LINK` or `IMPORT` field, a `DATABASE` field (the result of a query of a database or another data source), an `RD` field (a file a table of contents or an index takes in), a remote `\*\template`; nothing was fetched. A field's type is the first word of its instruction as go-fast-core's `fieldcode` reads it, as for .doc and .docx; a field nested in another's instruction counts too. A `LINK` field together with the linked object it shows (`\objlink`, `\objautlink` in its result) is one place, as go-fast-core counts places and go-fast-msbin and go-fast-ooxml count them. The message gives the number of places, worded by go-fast-core's `ExternalReferenceMessage`, as in every go-fast library: "2 references to files or addresses outside the document; nothing was fetched" |
| `input.active_content` | info | a `DDE` or `DDEAUTO` field (its instruction is the field's note), a `MACROBUTTON` field, which runs a macro when clicked (its instruction, which names the macro, is the field's note; counted as a "field that runs a macro", as go-fast-msbin and go-fast-ooxml count it and as go-fast-odf counts a `text:execute-macro` field), a `HYPERLINK` field whose address is `javascript:` or `vbscript:`, which runs a script when followed (read by go-fast-core's `fieldcode.ScriptLink`; its instruction is the field's note and its address the link's; counted as an "address that runs a script (javascript:, vbscript:)", as go-fast-html counts such a link), an ActiveX control (`\objocx`; its data is handed to `Options.Child`), a `PRINT` field, which sends its instruction's text to the printer when the document is printed (its instruction is the field's note; "field that sends code to the printer"), a form field that runs a macro on entry or exit (the macros named on the field's note; a "field that runs a macro", as a `MACROBUTTON` field is, once for the field); nothing was run. A `CONTROL` or `HTMLCONTROL` field is not counted by its instruction: the `\objocx` object of its result is the control, counted once. The message, worded by go-fast-core's `ActiveContentMessage` as in every go-fast library, names each kind with its number: "2 DDE fields, 1 ActiveX control; none of it is run" |
| `text.tracked_changes` | info | the document has insertions (`\revised`) or deletions (`\deleted`) |
| `text.unmapped_glyphs` | warning | bytes in a code page that is not decoded, bytes above 0x9F (pairs, in a double-byte code page) their code page leaves undefined, codes a symbol font gives no character for, bytes above 0x7F in another font with `\fcharset2` other than 0xB7, unpaired surrogates. One warning for the body: with more than one code page it gives the total, says what happened in each of the first eight (in the order of their numbers) and counts the rest. The first 64 code pages met are counted one by one; past them the rest are counted together, and the message says "at least" so many more |
| `image.unsupported_encoding` | warning | with `ImagesData`, a picture in a format whose bytes cannot be given as a file (device-dependent bitmap, OS/2 metafile, no format named) |
| `input.trailing_data` | info | data follows the document's closing brace; the message gives how many bytes. Its text is in the stored part as `after_end`. On the document when there is no stored part to carry it |
| `input.unread_content` | warning | content this version does not read: equations (`\mmath`, and equation objects); a form field outside a field, whose macros no note names ("field that runs a macro (what it runs)"); the message, worded by go-fast-core's `UnreadContentMessage` as in every go-fast library, names it with the count: "2 equations" |
| `input.stream_damaged` | warning | an embedded object's compound file could not be read to its end; what was read of its file is handed on. The message gives the number of objects |
| `text.control_characters_removed` | info | control characters with no meaning as text (in `\'xx`, `\uN` or the bytes of the text) were removed, in the body or the metadata; the message gives the count. Raw line breaks in the source are not text and are not counted |

This library has no codes of its own. `rtf.unread_content` and `rtf.control_characters_removed`, before v0.2.0, are the two shared codes above; the Go names `WarnUnreadContent` and `WarnControlCharsRemoved`, deprecated since then, were removed after v0.4.3: use `gofastcore.WarnInputUnreadContent` and `gofastcore.WarnTextControlCharactersRemoved`.

## Limits

| Limit | Default | What it bounds |
|---|---|---|
| `Limits.MaxInputBytes` | 1 GiB | the file; larger is `ErrLimitExceeded` |
| `Limits.MaxTextBytes` | 256 MiB (core) | text of blocks, cells, markers and link targets, with `BlockCost` and `CellCost`, shared with embedded documents; the body is cut off at the limit with `limit.exceeded`, worded by core's `TextLimitMessage`: "the limit on text (Limits.MaxTextBytes) was reached; the document is cut off there" |
| `Limits.MaxDecodedBytes` | 1 GiB | picture bytes kept with `ImagesData`, embedded object data and encapsulated HTML handed to `Options.Child`, shared with embedded documents; past it, pictures have no data and objects are listed, not read, with `limit.exceeded` worded by core's `DecodeLimitMessage`; encapsulated HTML past it is listed and not handed on (the RTF is read), with `limit.exceeded` on the document |
| `Extractor.MaxGroupDepth` | 1024 | nesting of groups; deeper groups are not read, with `limit.exceeded` |
| `Limits.MaxDepth` | 4 (core) | nesting of embedded documents; an object past it is listed with `limit.exceeded` (core's `ExtractChild`) |

Smaller fixed bounds: a field instruction or index entry holds 32 KiB, a
metadata item 64 KiB, the generator (`\*\generator`) 4 KiB, a document
variable's or custom property's name 1 KiB and value 64 KiB, a tracked
deletion 1 MiB, a comment author 1 KiB, a form field's name, choice or macro name
4 KiB, a picture's or shape's description and WordArt's text 64 KiB, a bookmark name and a
list marker 256 bytes, an embedded object's name 1 KiB and class 256
bytes, a packaged file's label (which names the child) 4 KiB, a comment
date (`\atndate`) 32 bytes, a revision author 512 bytes; 16,384 document variables, as many
custom properties and as many revision authors are kept, 65,536 fonts,
paragraph styles, character styles, lists and list overrides each, and
1,024 choices of one form field; fields nest at most 256 deep; the text after
the document's end holds 1 MiB; a table has at most 1,048,576 rows, and a
row definition gives the merges of at most 4,096 cells (`\cellx`; the
text of the cells past them is read). A bound that cuts or leaves out
content gives one `limit.exceeded` warning (severity `error`) for each
bound, saying how many items it cut or left out and, for text, how many
bytes: on the body for what goes to the body, on the stored part for
stored data (on the document when there is no stored part), and on the
document for metadata and the names of embedded objects. Without
`ImagesData`, at most 64 KiB of a picture is decoded, to read its size.

Other bounds apply to data that is only used inside the library, never
given, and say nothing: a style name is read up to 512 bytes, only to
find what it declares (no name core's `KindOfStyle` knows is longer); a shape property's name up to 256 bytes, and the values
of `fHidden` and `fHorizRule`, to match and read them; `\*\template` up to
2 KiB, only to see whether it is remote; the first 64 words of a field
instruction, to find a `HYPERLINK` target, and its first word up to 64
bytes, to find the fields counted in warnings; nine levels of a list
definition, and 64 characters of a level's template (`\leveltext`); a control word's name up to 32 letters and its number up to
10 digits, a longer number being taken
as the largest 32-bit one (the specification bounds both more tightly);
a font's name up to 64 bytes, only to know a symbol font.
Table nesting deeper than 64 is taken as 64.

## What is not read

- Code pages other than those listed above (Johab 1361, ...).
- Symbol fonts other than Symbol, Wingdings, Wingdings 2, Wingdings 3
  and Webdings (a font with `\fcharset2` and another name, such as
  Marlett) are not mapped to the characters they draw: bytes below 0x80
  are given as ASCII, and bytes above 0x7F are U+FFFD with
  `text.unmapped_glyphs`, except 0xB7, a bullet (U+2022).
- Old-style numbering (`\pn`, Word 6 and 95) without `\pntext`: the
  number is not computed.
- Equations (`\mmath`), the default text and help text of form fields,
  drawing objects other than text boxes and pictures, `\pmmetafile` data.

## The command

```
go install github.com/go-fast-docs/go-fast-rtf/cmd/gofastrtf@latest
gofastrtf report.rtf                       # JSON
gofastrtf -format markdown -exclude-display docs/
```

`-format` (`json`, the default, `markdown` or `text`), `-images`,
`-spans`, `-max-group-depth`, `-max-decoded-bytes`, `-max-text-bytes`,
`-quiet`, `-o`, `-version`; `gofastrtf -h` lists them. An object
embedded in a document is read if it is an RTF file; anything else is
listed only (`child.unsupported`): the umbrella command `gofast` of [go-fast](https://github.com/go-fast-docs/go-fast) reads documents with files of other formats in them. The render
flags are the same in every go-fast command and affect Markdown and text
only; JSON always has everything:

| Flag | Effect |
|---|---|
| `-furniture` | in Markdown and text, include running headers and footers |
| `-stored[=kinds]` | in Markdown and text, include stored data (data the file keeps but shows nowhere): all of it (`-stored`, `=true`, `=all`), or with =kinds only those kinds, comma- or `+`-separated (core's `StoredKindNames()`; those RTF writes are `field_code`, `document_variable`, `after_end` and `custom_property`). `=false` or `=` turn it off; an unknown kind is an error listing the kinds, exit status 2 |
| `-part-markers` | in Markdown and text, put a line before each part saying which part it is |
| `-loc-markers` | in Markdown and text, put a line before each block with its place, its part and its location as the JSON gives it (`<!-- loc body 1 offset=1234 length=310 -->` in Markdown, `[loc ...]` in text), so that a chunk keeps its citation |
| `-children` (default true) | in Markdown and text, include embedded documents (here, objects the command reads: embedded RTF files), each after a line naming it (`[child 1: name]` in text, `<!-- child 1: name -->` in Markdown); a child that was not read gives only that line; `-children=false` leaves them out; `-children=separate` writes each embedded document, in every format, as a document of its own after its file, with its `source.origin` (in JSON a line each, also for one input) |
| `-exclude-display[=reasons]` | in Markdown and text, leave out what the file declares not displayed: all of it (alone, `=true` or `=all`), or with `=reasons` only those reasons (`hidden`, `no_ink`, joined by `,` or `+`); `=false` or `=` turns it off, and any other value, `unknown` included, is an error |

Messages go to standard error; the exit status is 1 if a file could not be
read.

## Layout

| Path | What |
|---|---|
| `extract.go` | `Extractor`, `Extract`, `ExtractFile`, the stored kind `StoredCustomProperty`, limits |
| `internal/token` | the tokenizer |
| `internal/htmlrtf` | de-encapsulation of HTML (`\fromhtml1`) |
| `internal/reader` | groups, destinations and the blocks they become |
| `cmd/gofastrtf` | the command |

## Running the tests

```
go test -short ./...
go test -run XXX -fuzz FuzzExtract -fuzztime=20s .
go test -run XXX -fuzz FuzzLexer -fuzztime=20s ./internal/token
go test -run TestCorpus -v .                  # with the public corpus
go test -run XXX -bench BenchmarkExtract .    # with the public corpus
```

Every fuzz target in `.github/fuzz-targets.txt` is fuzzed for 20 seconds on every change, and for 20 minutes on the nights the code changed (twice a week while it changed in the last four weeks, monthly otherwise), each run going on from what the earlier runs found.

Every fixture is written by the tests themselves. `TestCorpus` and
`BenchmarkExtract` read the series' public corpus (`GOFAST_CORPUS`, or
`../.testdata/corpus`) and are skipped without it; no corpus file is in
this repository.

## Licence

MIT. The code pages are decoded by go-fast-core's `charset`, whose tables
and their sources are in go-fast-core's NOTICE; see [`NOTICE`](NOTICE).
