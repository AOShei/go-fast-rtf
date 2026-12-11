# Changelog

## Unreleased

- **Pins go-fast-core v0.7.1 (from v0.7.0); the output is unchanged.** v0.7.1 changes only the XML scanner (`xmlscan`, a new option `DeepNames`), which this library does not use.
  - Over every file of the shared corpus, those this library does not read too (10,313 dev files, 3,414 held-out), the command's JSON against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash).
- **Pins go-fast-core v0.7.0 (from v0.6.6): reading allocates a little less, and the output is unchanged.** v0.7.0 makes `Location.Chars` and `CharsLength` `uint32`, not `int64`, so that a `Block` is 248 bytes again, not 256: an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class, so from 256 bytes every array of a `[]Block` grown by append from 3 blocks up took the next size class (go-fast-core: 10 to 20 percent more bytes for such arrays). This library does not name the two fields; the JSON and schema 0.4 are unchanged. Measured with one worker, the collector held off, each file's least of 15 readings (5 rounds of 3; a round of 3 alone varied by up to a few percent from one run to the next), in MB of 10^6 bytes: over the shared corpus's 70 development RTF files, 3.83 MB allocated where it was 3.86 (0.8% less; 38 files less, none more), and the same number of allocations. Over the shared corpus's RTF files (70 development, 24 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **Pins go-fast-core v0.6.6 (from v0.6.4); the output is unchanged.** v0.6.6 declares the fields of `Block`, `Span` and `Part` in the order that leaves the least padding: a `Block` takes 256 bytes (248 with v0.6.4; v0.6.5's `Location.PageLabel`, a string this library does not fill, made it 264), a `Span` 56 where it took 64, and a `Part` 112 where it took 120. core's `AppendJSON` and `JSONWriter`, which the command writes with, write the keys in the order of the schema as before; `encoding/json` on a document now gives the same keys and values in another order. v0.6.6 also adds the stored kind `master`, which this library does not give. Over the shared corpus's RTF files (70 development, 24 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.

## v0.12.0

- Pins go-fast-core v0.6.4 (from v0.6.1). Its v0.6.2 to v0.6.4 change the XML scanner (`xmlscan`), the package reader (`opc`) and `charset.Reader`, none of which this library uses, and nothing else it uses: over the 94 RTF files of the corpus (70 development, 24 held out), output is byte for byte the same as with v0.6.1: JSON at the default limits and with `-spans -images data`, at four values of `MaxDecodedBytes` from 1,000 to 1,000,000 bytes, Markdown with `-stored -furniture -loc-markers`, and text.
- Pins go-fast-core v0.6.1, which the entries below use.
- **A `MACROBUTTON` field, and a `HYPERLINK` field whose address is `javascript:` or `vbscript:`, are active content.** The first runs a macro when clicked, the second a script when followed; neither was counted. Both are now counted in `input.active_content` (info) with go-fast-core's `fieldcode` (`Macro`, `ScriptLink`), as go-fast-msbin and go-fast-ooxml count them: as a "field that runs a macro" (go-fast-odf's kind for a `text:execute-macro` field) and an "address that runs a script (javascript:, vbscript:)" (go-fast-html's kind for such a link): "1 field that runs a macro, 1 address that runs a script (javascript:, vbscript:); none of it is run". Their instructions were already the fields' notes, and the address the link's. `TestMacroButton`, `TestFieldWarnings`.
- **A `PRINT` field is active content**, a "field that sends code to the printer" in `input.active_content`: it sends its instruction's text (printer escape codes, or PostScript with `\p`, which the printer runs) to the printer when the document is printed; nothing was said. Read by go-fast-core's `fieldcode.Print`; its instruction was already the field's note. Andrew's decision (2026-12-09). `TestFieldWarnings`.
- **A `DATABASE` or `RD` field refers outside the document**, counted in `input.external_reference` with the `INCLUDETEXT` and other such fields, by go-fast-core's `fieldcode`: a `DATABASE` field shows the result of a query of a database or another data source, an `RD` field names a file a table of contents or an index takes in. `TestFieldWarnings`.
- **A form field's entry and exit macros are named and counted.** `\*\ffentrymcr` and `\*\ffexitmcr`, the macros a form field runs when the cursor enters or leaves it, were skipped. Their names are now on the field's note, in `Attrs["entry_macro"]` and `Attrs["exit_macro"]`, and the field is counted in `input.active_content` (info) as a "field that runs a macro", once however many it names, as go-fast-msbin counts it, as a `MACROBUTTON` field is and as go-fast-odf counts a `text:execute-macro` field: "1 field that runs a macro; none of it is run". RTF holds a macro's name, not its code. A form field outside a field's instruction has no note to carry them: it is also counted in `input.unread_content` (warning), "1 field that runs a macro (what it runs)", as go-fast-msbin words an action whose target is not given. `TestFormFieldMacros`.
- **WordArt text records its location.** The paragraphs of WordArt text (`gtextUNICODE`, of a shape or of a picture's `\picprop`), in the body and in a header, had no `Loc`; each now has the offset and length of the group of the shape or picture that draws it (`{\shp ...}`, `{\pict ...}`). `TestWordArtLoc`.
- **A form check box gives its state and every form field its name**, as go-fast-ooxml gives a Word form field's. A ticked check box (`\fftype1` with `\ffres1`, or `\ffres25` or none with `\ffdefres1`) gives a `paragraph` `checked` with `Attrs["control"]` `checkbox` after its field's note; an unticked one gives nothing more. A form field's `field` note now carries its name (`\*\ffname`) in `Attrs["field"]`, a text field's and a check box's too. `\fftype`, `\ffres` and `\ffdefres` were not read. `TestFormFields`.
- **A drop-down form field's `choices` note follows its field's note**, as go-fast-ooxml places it; it came before. It now records its location, the field's group, which it did not. `TestDropDown`.
- The tracked-changes warning puts each count in the singular or plural by its number ("1 insertion, 1 deletion"), as go-fast-ooxml now words it; it said "1 insertions, 1 deletions". `TestTrackedMessage`.
- The README's status line names v0.12.0 on go-fast-core v0.6.4; it named v0.10.2 on v0.4.5.

## v0.11.0

- **The module moved to `github.com/go-fast-docs/go-fast-rtf`**, with the repository, which is now in the go-fast-docs organisation. Import it by its new path. Earlier versions stay available under the old path, `github.com/AOShei/go-fast-rtf`, from the Go module proxy.
- Pins go-fast-core v0.5.0, the same move for core: its types now come from `github.com/go-fast-docs/go-fast-core`, which is why the minor version goes up. The documents the library returns are unchanged.
- The command's note for an embedded file it does not read, which points to the command gofast and appears in the document's warnings, names `github.com/go-fast-docs/go-fast`.

## v0.10.2

- **The picture an object shows names its document also after encapsulated HTML.** In a document that encapsulates HTML (`\fromhtml1`), the HTML's document is the first child; when it gives no blocks (the child extractor refuses HTML, or the decode limit keeps it back), the RTF is read, and the picture in an `\object`'s `\result` named the child before its object's document (`Attrs["child"]` one too low). It now counts the HTML's document. `TestObjectPictureNamesChildAfterHTML`.
- Documentation: the README lists `-loc-markers` and `-children=separate`, and no warning codes in `extract.go`; `DefaultMaxDecodedBytes` and `-max-decoded-bytes` say they bound encapsulated HTML too; the package documentation lists `input.stream_damaged`.

## v0.10.1

- Pins go-fast-core v0.4.5: non-ASCII text is cleaned in whole stretches (French text about a fifth faster to clean, CJK text twice as fast); output unchanged (Markdown and text the same as v0.10.0 over the 70 dev files).

## v0.10.0

- **The picture an embedded object shows names its document** (`Attrs["child"]`, go-fast-core's `AttrChild`: its number among the document's children, from 1): the picture in an `\object` group's `\result`, as go-fast-ooxml and go-fast-odf name a frame's picture. A picture outside any object, or of an object that gives no document, names none. `TestObjectPictureNamesChild`.
- Over the shared corpus's RTF files (dev and held-out, held-out run and counted only): output the same but for 16 pictures that now name their object's document.

## v0.9.1

- **Places in the Markdown and text output** (`-loc-markers`, go-fast-core v0.4.2; the source-traceability audit's fix 4): a line before each block that has a place, its part and its location as the JSON gives it (`<!-- loc body 1 offset=1234 length=310 -->` in Markdown, `[loc ...]` in text), so that a chunk of the rendered text keeps its citation. Off by default. Pins go-fast-core v0.4.2; output otherwise unchanged.

## v0.9.0

- **Every embedded object says where it stands** (`Source.Origin`, go-fast-core v0.4; the source-traceability audit's fix 9): the body, and its `{\object ...}` group's bytes in the file (`Loc.Offset`/`Length`). HTML that the file encapsulates (`\fromhtml`) gives the body only: it is gathered from groups throughout the file. Not yet: the object's `\result` picture naming its document. Pins go-fast-core v0.4.1.
- **The command writes embedded objects as documents of their own with `-children=separate`**, each after its file, with its `source.origin`; in text and Markdown its first line names it and its parent. `TestObjects`, `TestChildrenFlag`.
- Over the shared corpus's RTF files (dev and held-out, held-out run and counted only): output the same but for the origins; 16 of 19 embedded documents have their group's bytes (the others: encapsulated HTML).

## v0.8.0

- **Every block records its location in the file, `Loc.Offset` and `Loc.Length`**, so that a passage can be cited by its bytes and shown where it stands, as go-fast-html and go-fast-email place theirs (the source-traceability audit: RTF blocks had no place but a bookmark, 11%). A paragraph runs from the token that gives it its first character to the end of the one that ends it; a table over its paragraphs, and each row in `Table.RowLocs` (new); a footnote or comment over its paragraphs; a field's instruction note and a picture over their groups; a thematic break at the `\par` that ends it, or by the group of Word's horizontal-line shape; a cell with no text at the token that ends it. The lexer gives where each token begins past the line ends before it (`token.Lexer.Start`). **Changes output**: blocks gain `loc`, tables `row_locs`; nothing else changes.
- Over the shared corpus's RTF files (dev and held-out, held-out run and counted only; with and without spans): the output is the same but for the places in every run. Every block of the body has a place, dev and held-out; only data the file stores and shows nowhere has none (5 of 390 dev blocks, 23 of 86 held-out). Over the dev files, every placed block's words are in its bytes in order, but where markup cuts a word (checked with markup removed), and every picture and field spans its group. `TestOffsets`, `TestOffsetsNestedAndBreak`, `TestOffsetsRuleShapeAndEmptyTable`; `FuzzExtract` checks every place is in the input (12.7 M inputs).
- Cost on the dev RTF files: instructions within noise (−0.8%), bytes +0.5%.

## v0.7.1

- **Pins go-fast-core v0.3.1; embedded objects are handed over with `OwnedBytes`.** The file of an embedded object (`\objdata`, decoded from hexadecimal or taken from `\bin` into a buffer of the object's own, or what core's `oleobject` takes out of it) is given to `Options.Child` as `gofastcore.OwnedBytes(data)` instead of `bytes.NewReader(data)`, so that go-fast-pdf reads an embedded PDF in place, without a second copy. The HTML an RTF file wraps is still handed over with `bytes.NewReader`: go-fast-html does not read in place. The output is unchanged.

## v0.7.0

- **Pins go-fast-core v0.3.0** (schema 0.4: a code block's language is `Block.Language`; go-fast-rtf gives its code blocks no language, so its output changes only in `schema_version`).

- **The lexer reads each token into one its reader holds.** `Next`
  returned a 64-byte `Token` by value, copied from `bin` to
  `controlFast` to `control` to `Next` and on to the reader for every
  token. `Next(t *Token)` now sets the caller's token in place; the
  readers keep one token for the whole document, and `bin` costs any
  word other than `\bin` one test of its name. Measured in the
  library (`Extract`, default options), one thread pinned to one CPU,
  base and head in turns: over the corpus's 94 RTF files (70 dev and
  24 held-out files, the held-out ones run and counted only; the
  1,250 bench documents are no longer on disk), 14.4% less time
  (median of eight rounds, 7.933 to 6.795 ms) and 5.6% fewer
  instructions (median of three, 142.25 to 134.22 million); over the
  63 dev files with no picture or object data, 11.8% less time and
  9.7% fewer instructions. Allocations (18,468) and bytes (4,071,791
  to 4,071,738) are the same. The whole command over the 94 files
  takes 7.8% fewer instructions (158.1 to 145.7 million).

- **Pictures' and objects' hexadecimal data is decoded with a
  table.** Each digit went through a switch, and once the kept bytes
  reached their limit every digit was still decoded to count the
  bytes. Digits are now looked up in a 256-entry table, two at a time
  where they are side by side; past the limit the digits left are only
  counted, and the state of a byte begun at the end of a token is set
  as decoding would set it. Bytes that are not digits are skipped, as
  before. `TestHexData` and `FuzzHexData` compare it with the old
  decoder on data cut anywhere, with odd counts, other bytes between
  digits and the limit reached at any digit. Measured as above, after
  the change before it: over the 94 files, 13.7% less time (6.795 to
  5.864 ms; 26.1% less than before both) and 1.6% fewer instructions
  (134.22 to 132.11 million; 7.1% fewer than before both), the time
  going mostly to branches the table does without; over the 63 files
  without picture or object data, the same (+0.2% time, -0.7%
  instructions). Allocations and bytes are the same. The whole command
  over the 94 files takes 1.6% fewer instructions (145.7 to 143.3
  million; 9.3% fewer than before both). With both changes, over the
  94 files, the 4,696 inputs of the fuzz corpora (the repository's and
  Go's cache of this module's targets) and 240 made-up files with
  pictures and objects (odd digit counts, other bytes between digits,
  data past the limit), as JSON, JSON with pictures' data and Markdown
  with spans, the command gives byte for byte the same standard
  output, standard error and exit status as before.

## v0.6.0

- **Requires Go 1.26** (was 1.25), the oldest Go release still supported, as every module of the series now does (go-fast-core's README, Series conventions: the minimum follows Go's supported releases). CI tests Go 1.26 and the latest stable release.
- **Fixed: a panic at the text limit with a header or footer switched
  off.** A header or footer's text was remembered, to be hidden later if
  only headers the document's settings switch off have it (a left-page
  one without `\facingp`, a first-page one without `\titlepg`), before
  the text budget was asked for it. When the budget was spent, the block
  was left out but still remembered, and placing the headers and footers
  panicked with `index out of range`. It is now remembered only once it
  is kept. Output is otherwise the same: over the corpus's 94 RTF files
  (held-out files run and counted only) and the 1,250 bench documents,
  as JSON with spans and without, Markdown (with and without furniture,
  stored data and children), text, pictures' data, and text limits of 7,
  50, 233, 300, 1,000, 2,000 and 20,000 bytes, the command gives byte
  for byte the same standard output, standard error and exit status as
  before. `FuzzExtract` now also reads each input at a text limit it is
  given, and has this case as a seed.
- **`\'hh` escapes are put a run at a time, with the text around
  them.** The reader gathered printable ASCII within one token of
  text; each character of a `\'hh` escape, and any other character the
  code page gives, still went to the paragraph's text on its own. It
  now gathers every character that is written as it is (not a control
  character, a soft hyphen, a ligature or a line separator) across the
  tokens of text and escapes that follow one another, and puts them
  before any other token is read or any other character is put, so the
  characters keep their order. In a paragraph the first character of a
  run is put on its own, settling the span and the paragraph; the rest
  is one `Append`. A stored string takes the run whole, cut before the
  first character that does not fit, as before. Deleted text is still
  cut a character at a time, and the length of the text is checked as
  it was after each character: before each token while a run is held,
  the run is put first if the text could reach the limit with it.
  Measured with the processor's instruction counter, library only, one
  worker, base and head in turns, best of four rounds: the 1,250 bench
  documents take 12.8% fewer instructions (13.2% with spans), 0.6%
  fewer allocations and 0.8% more bytes; the corpus's 94 RTF files
  (best of five rounds) take the same instructions (-0.1%, +0.0% with
  spans), 1.6% fewer allocations and 0.9% more bytes. By code page,
  over the bench documents (three rounds): Cyrillic (1251, 142
  documents) -23.1%, Central European (1250, 334) -2.1%, Western
  (1252, 321) -0.5%, Chinese, Japanese and Korean (17) -2.2%, the rest
  (436, with no `\ansicpg` in their first 400 bytes, or Mac) -5.4%.
  The bytes are a buffer of 256 bytes in each document's reader, and
  of 4,096 bytes for a document with a longer run. Over the corpus
  (held-out files run and counted only) and the bench documents, as
  JSON with spans and without, as Markdown and text (with furniture,
  stored data and children), with pictures' data, and with text limits
  of 7 to 20,000 bytes, the output is byte for byte the same. The test
  that reads its inputs both ways now has escapes in many code pages,
  stored strings and deletions cut inside a run, and leading spaces,
  read at text limits 23 bytes apart.

- **Text is put a run at a time.** The reader gathered printable ASCII
  from the code-page decoder and gave it to the paragraph's text one
  character at a time; it now gathers each run and gives it in one
  `Append`, settling the span and the paragraph once for the run. Any
  other character (`\'hh`, `\uN`, a tab) puts the run before it, so the
  characters keep their order, and the length of the text is checked as
  it was after each character. Measured with the processor's
  instruction counter, library only, one worker, base and head in turns,
  best of four rounds: the 1,250 bench documents take 5.2% fewer
  instructions (5.7% with spans), 3.3% fewer allocations and 0.2% fewer
  bytes; the corpus's 94 RTF files 5.4% fewer instructions (5.8% with
  spans). Over the corpus (held-out files run and counted only) and the
  bench documents, as JSON with spans and without, as Markdown, with
  pictures' data, and with text limits of 7 to 20,000 bytes, the output
  is byte for byte the same. A test reads its inputs, and the corpus's
  dev files, both ways and compares the documents.

- **Pins go-fast-core v0.2.3.** The command uses core's
  `Document.Remarks` (the line on standard error naming a document's
  warnings of severity error) and `PointToGofast` (the message of an
  embedded file it does not read names `gofast`) in place of its own
  copies; what it writes is the same.
- **The command's message for an embedded file it does not read names
  `gofast`**: such a file is listed with `child.unsupported`, and the
  message now ends "the command gofast of github.com/AOShei/go-fast reads
  embedded files of every go-fast format", as in every go-fast command.
- **The command says where embedded files of other formats are read.**
  They are still listed only; the command's documentation and the README
  now name the umbrella command `gofast` of go-fast, which reads documents
  with files of other formats in them. Library commands hand embedded
  files only to the extractors they already import, one way
  (go-fast-core's README, Dependencies). Documentation only.
- **Runs of ASCII in text are taken as they are.** A token of text gave
  each byte to the code page's decoder (`charset.PageDecoder.Byte`),
  which gave it back. Where go-fast-core v0.2.4's `PageDecoder.ASCII`
  says the decoder would give printable ASCII back as it is (no
  character half read, a code page that reads ASCII as ASCII: all but
  UTF-16 and ISO-2022-JP), a run of such bytes now goes straight to the
  run of text gathered (as much of it at once as there is room for),
  with no call per byte; any other byte goes to the decoder as before.
  `TestRunsAsCharacters` compares the documents with those read by
  giving every byte to the decoder and putting every character on its
  own, with new inputs: bytes of a double-byte code page in text, not
  escaped, with ASCII after a lead byte; code pages that change between
  runs; UTF-16. Library only, with the processor's instruction counter
  in process, one worker, the collector held off (`GOGC=off`,
  `GOMEMLIMIT=3GiB`), before and after in turns, best of 6 (both on
  core v0.2.4): the 1,250 bench documents 21.12 to 20.54 billion
  instructions (-2.73%; -2.65% with the collector); the corpus's 94 RTF
  files -2.16% (its 70 dev files -2.16%; held-out files run and counted
  only).
- **Pins go-fast-core v0.2.4; the command writes JSON with
  `Document.AppendJSON`** (core's README, JSON) in place of a
  `json.Encoder`, with the same options (no HTML escaping; indented by
  two spaces for one input, one line per document for several) and the
  same newline after each document. The JSON is appended to one buffer,
  reused from one document to the next and let go after a document that
  leaves it larger than 64 MiB: between documents the command keeps at
  most that much, as much as the largest JSON written so far (2.5 MiB,
  indented, for the largest of the files below).
- For both changes above, the output is the same byte for byte: over the
  corpus's RTF files, the bench documents and the fixtures (1,344 files,
  held-out files run and counted only), as JSON with one input and with
  several, each with spans and without, and as Markdown with one input
  and with several, standard output, standard error and the exit status
  are those of the command before. Measured with the instruction counter
  over the whole process (every thread), the command over the 1,344
  files as JSON with `GOMAXPROCS=1`, the code before, the code before
  with only core v0.2.4, and both changes in turns, best of 5: 24.92 to
  23.18 billion instructions (-7.0%); core v0.2.4 alone +0.4%, within
  the 0.8% by which the runs of one build differ. Peak resident memory,
  least of 5 runs: 21.0 to 21.8 MiB, where the runs of one build differ
  by up to 4 MiB.

## v0.5.0

Pins go-fast-core v0.2.2 (schema 0.3), after v0.1.34 (v0.2.0 and
v0.2.1 came between).

- **Pins go-fast-core v0.2.2** (was v0.2.1), whose `oleobject.Inspect`
  gives an object's storage whose only stream that could hold the file
  is empty as the storage itself (`application/x-ole-storage`); its
  `xmlscan`, which is stricter, is not used here. Over the corpus (94
  RTF files, the held-out ones run and counted only) and the 1,250 bench
  documents, as JSON with spans, the output is byte for byte the same.
- **List numbers by core's `numbering`** (core v0.2.1): the engine this
  library had copied from go-fast-ooxml and go-fast-msbin is now core's,
  the same for the three; the list table and the overrides are read into
  `numbering.Lists`, and the raw `\leveltext` and its code page stay
  here. Core v0.2.1's `oleobject.Inspect` also takes the stream that
  holds an object where an empty CONTENTS stream stands beside it. Over
  the corpus and the bench documents, with spans and without, the output
  is byte for byte the same.

- **Performance** (P-7), measured in user-space instructions in one
  process over the 1,323 RTF files of the corpus's dev set, the bench
  documents and the .msg bodies (held-out files are not timed), best of
  three rounds, against the commit before; the output of every file,
  held-out ones included, is byte for byte the same, with spans and
  without:
  - In all, against the commit before them: 47.34 to 25.69 thousand
    million instructions (-45.7%), 489 to 236 MB allocated (-51.8%),
    7.95 to 1.67 million allocations (-79.0%); against main before
    this round (1a27c86), 46.38 thousand million instructions, 464 MB
    and 7.77 million allocations: -44.6%, -49.2%, -78.5%.
  - The lexer reads the input into a window of its own, from a pool,
    and scans it by index, where it read byte by byte through a
    `bufio.Reader` of 64 KiB made for each document (twice: the HTML
    pass and the reading). A run of text is a slice of the window.
    47.30 to 33.92 thousand million instructions (-28.3%), 489 to 306 MB
    allocated (-37.6%). The old lexer is kept in the tests, and
    `FuzzSameTokens` checks that the two give the same tokens, through
    windows of three sizes and a reader that gives one byte at a time.
  - The control words that stand for a character (`\emdash`, `\tab`,
    `\line`, ...) are found by a switch where a map was looked up for
    every control word: 33.95 to 32.66 thousand million instructions
    (-3.8%).
  - The code page and symbol font of the current font are kept from one
    run of text to the next until the font, the font table or the
    document's code page changes, where the font table was looked up
    for each run and each escape (twice, since the symbol fonts): 32.65
    to 31.63 thousand million instructions (-3.1%).
  - The lexer reads a control word, its number and an escape from the
    window by index, where it read them byte by byte (as it still does
    where one runs past the window), and finds the end of a run of text
    with a table of the bytes that end one: 31.63 to 28.16 thousand
    million instructions (-11.0%).
  - Every name the readers look for is interned, and a control word
    with another name (`\insrsid`, `\langfe`, ... most of a Word
    file's) is given without its name, where each such name was
    allocated: 28.15 to 27.03 thousand million instructions (-4.0%),
    306 to 248 MB (-18.9%), 7.94 to 1.67 million allocations (-78.9%).
    A test reads the readers' sources and checks that every string in
    them that could name a control word is interned.
  - The names are found in a hash table of the lexer's own, hashed on
    a name's length and three of its bytes (1.35 probes on average),
    where a map hashed every name read: 27.04 to 25.69 thousand million
    instructions (-5.0%).
  - A list override holds a level of its own only where it gives one
    (`\listoverrideformat`), where each held nine, and the headers are
    put before the body's blocks in the body's list where it has room:
    248 to 236 MB allocated (-4.8%), instructions unchanged.

- **Linked pictures are counted, and a shape's hyperlink is its
  picture's `Image.Href`** (audit R3), as go-fast-msbin reads the same
  properties (officeart's `Linked`, `pihlShape`): a picture whose
  `pibFlags` has `msoblipflagLinkToFile`, of a shape or of a picture's
  `\picprop`, is one place in `input.external_reference` (once for a
  shape and its picture, and once with the `INCLUDEPICTURE` field that
  shows it, as msbin counts them); `pihlShape`'s `\hlsrc` and `\hlloc`
  give the picture's `Image.Href` where no `HYPERLINK` field does. A
  `HYPERLINK` field's `\l "#"`, which Word writes for no place, no
  longer adds "#" to the address ("...4009743/##"). Corpus: 2 bench
  files change: one more outside reference in one (a picture linked to
  a `cid:` address), and an address without "##" in the other.
- **WordArt's text is read** (audit R1): the shape property
  `gtextUNICODE`, of a shape or of an inline picture's `\picprop`, gives
  a paragraph for each of its lines where a text box's text would be,
  after the picture that draws it; in a header, a header block (a
  watermark); hidden with a hidden shape. It was dropped with no warning.
  go-fast-msbin reads it in slides and sheets, and msbin and ooxml are
  adding it for Word. Corpus: 5 bench files gain 9 paragraphs and 2
  header blocks; no dev or held-out file has WordArt.
- **A table in a header or footer is one header or footer block**
  (audit R2; core's rule for authors 6): rows on lines, cells separated
  by tabs, a hidden cell a span, by `blocktext.Lines.AddTable`, as
  go-fast-ooxml and go-fast-msbin write one. It stayed a `table` block,
  which the renderers do not leave out with the furniture. Corpus: 1 dev
  and 73 bench files change, 428 tables becoming 149 header and footer
  blocks (a header repeated by sections is given once). No held-out
  file changes.
- **Headers first, footers last, each text once** (audit R7), as
  go-fast-ooxml, go-fast-msbin and go-fast-odf give them: each
  `\header*` and `\footer*` group gave its blocks where it stood, so
  footers came at the top of the body and every section repeated its
  header. A header or footer the document's settings switch off (a
  left-page one without `\facingp`, a first-page one without `\titlepg`
  in its section) is declared hidden unless a header shown has the same
  text, as ooxml and msbin declare Word's; pictures and field codes in a
  header are given each time, hidden with a switched-off one, as msbin
  gives them. Section properties are scoped by groups, so the `\sectd`
  Word writes in a header's text does not switch off the section's
  first-page header. Corpus: 4 dev, 220 bench files and 1 held-out file
  change: the order everywhere; 11 headers and 15 footers repeated by
  sections are given once; 8 headers, 4 footers and 47 `PAGE` field
  codes of left-page or first-page furniture are hidden.
- **List numbers are computed where `\listtext` is absent** (B13): the
  label Word shows, from the list table and the overrides, with core's
  `label` and the numbering go-fast-ooxml and go-fast-msbin use for
  Word's lists (copied from them: counters by list, deeper levels
  starting again, `\levelnorestart`, `\levellegal`, an override's start
  or format, a bullet in its level's symbol font). Every paragraph of a
  list counts, with its own `\listtext` or without; an empty one counts
  and gives no block. Such items had no marker. `Ordered` now follows an
  override's format too. Corpus: no dev or held-out file changes (Word
  always writes `\listtext`); of the bench files, 2 have items that an
  override makes bullets, now unordered, and 1 file written by a Mac
  program, which writes the number as text in table cells beside `\ls`,
  now reads "1. 1." there, as Word shows it.
- **Symbol, Wingdings and Webdings are translated** (audit R4) by
  core's `symbol`, from the font table's names, as go-fast-ooxml and
  go-fast-msbin translate them: `a b p` in Symbol reads "α β
  π", a Wingdings `\'a7` bullet in `\listtext` is the marker
  "▪", and `\uN` in the private range U+F020 to U+F0FF is the font's
  code; so does a `SYMBOL` field's result. Bytes above 0x7F in these fonts
  were U+FFFD with `text.unmapped_glyphs` ("N characters in Symbol fonts
  are U+FFFD"), and bytes below as ASCII. The font's name is read up to 64
  bytes. Corpus: 2 dev and 71 bench files change, 865 characters in all
  (437 minus signs that were hyphens, 90 Wingdings bullets that were
  U+FFFD, 62 bullets that were middle dots, 41 private-range codes);
  `text.unmapped_glyphs` leaves 1 dev and 23 bench files. No held-out
  file changes.
- **An empty list item gives no block**: a paragraph with a
  `\listtext` or `\pntext` and no text of its own gave a list item
  whose text was its label ("13."); it now gives none, as go-fast-ooxml
  and go-fast-msbin give none for an empty numbered paragraph (Andrew,
  2026-12-01). It still counts in its list. In a table cell the label
  stays the cell's text: a column numbered with nothing else in it is
  numbers that Word shows (ooxml and msbin leave such a cell empty).
  Corpus: 3 bench files lose one such block each; no dev or held-out
  file changes.
- **Bold, italic, underline, strikethrough and the vertical position a
  character style sets are spans** (audit R9): a character style
  (`\cs`), followed through `\sbasedon`, as its `\v` was already read,
  and as go-fast-ooxml gives a run's character style. What is written
  after the style wins; `\plain` ends it. A paragraph style's (`\s`)
  formatting is not given as spans: it describes the whole paragraph,
  as go-fast-ooxml and go-fast-msbin have it (Andrew, 2026-12-01); its
  `\v` is hidden text as before. With spans, 1 dev and 24 bench files
  gain 573 spans; no held-out file changes. (The first version, in
  #34, gave a paragraph style's formatting too: 4 more spans in 1 dev
  file, and underline on 2 bench files' spans.)
- **Paragraph styles declare kinds through core's `KindOfStyle`**
  (audit R5), the table go-fast-ooxml, go-fast-msbin and go-fast-odf
  use: Title is a heading of level 1 with `Attrs["style"]` `title`,
  Subtitle one of level 2 with `subtitle` (before an outline level, as
  for .docx and .doc); Quote, Intense Quote, Quotations and Block Text
  are `quote`; Preformatted Text, HTML Preformatted, Plain Text, Source
  Code, Code and Macro Text are `code`, consecutive paragraphs of code
  joined into one block, a line each, as ooxml and msbin join them, and
  kept as written in the body (indentation, ligatures); an empty
  paragraph in Horizontal Line is a `thematic_break`. A style takes the
  kind of the style it is based on; Heading 10 is a heading (clamped to
  6). Word's aliases after a comma (`heading 1,Chapter`) no longer hide
  the name. Only "heading N" was read; these were paragraphs. Corpus:
  1 dev file (9 paragraphs of a code style become 3 code blocks) and 38
  bench files change: 31 titles, 3 subtitles, 41 quotes, 4 thematic
  breaks; 1,225 paragraphs become 15 code blocks, 1,052 of them one
  document set in Plain Text (as its .docx would give it). No held-out
  file changes.

- **Schema 0.3.** Documents say `schema_version` 0.3. Of core v0.2.0's
  changes, these bear on this library: the stored kind `generator` is
  gone (below); `-stored=generator` is now an error listing the kinds;
  an embedded object past `Limits.MaxDepth` is listed with
  `limit.exceeded` (error), no longer `child.not_extracted`; `Validate`
  rejects a `Continued` block that follows one of its kind in its part,
  which this library never writes. `part.no_text` was already info.

- **Embedded objects are unwrapped with core's `oleobject`** (audit
  R6), as go-fast-msbin unwraps them and go-fast-ooxml and go-fast-odf
  are changing to: the file an OLE2 object holds in its `Package` (an
  Office Open XML file), `CONTENTS` (a PDF) or `\x01Ole10Native` stream
  is handed to `Options.Child`, and a Word, Excel or PowerPoint 97-2003
  document as its compound file, named with its extension
  (`Report.doc`). Every object but a `Package` was handed on as the
  compound file around it, which no extractor reads. The media type is
  the one the class gives (`Excel.Sheet.12`, `Word.Document.12`,
  `PowerPoint.Show.12`, `AcroExch.Document`), the name then taking the
  format's extension (`Excel.Sheet.12.xlsx`), or the file's first bytes
  (a PDF, an RTF file, a compound file); it was always empty. **An
  equation object** (`Equation.3`, MathType's `Equation.DSMT4`, or an
  `Equation Native` stream) is counted as an equation in
  `input.unread_content` and is no longer handed on as a child; its
  picture (`\result`) is read as before. An embedded object whose own
  flag says it is a link is counted in `input.external_reference` and
  listed. An object stream that cannot be read to its end gives what was
  read, with `input.stream_damaged`. A `Package` label cut at its 4 KiB
  bound is reported as "embedded file labels (Package) are cut at 4096
  bytes (1)", by count, as core's `Unpackage` gives no length.
- **Breaking: the deprecated warning names are removed** (audit R10):
  `WarnUnreadContent` and `WarnControlCharsRemoved`, deprecated since
  v0.2.0, when the events became the shared codes. Use
  `gofastcore.WarnInputUnreadContent` and
  `gofastcore.WarnTextControlCharactersRemoved`, which have the same
  values. The list of the codes this library raises moves to the package
  documentation.
- **One wording for budgets and active content** (core v0.2.0's
  helpers): `limit.exceeded` for the text budget reads "the limit on
  text (Limits.MaxTextBytes) was reached; the document is cut off there"
  (`TextLimitMessage`; "the stored data is cut off there" for the stored
  part), and for the decode budget "the limit on decoded bytes
  (Limits.MaxDecodedBytes) was reached; pictures past it have no data,
  and embedded objects past it are listed and not read"
  (`DecodeLimitMessage`), where this library wrote "the text limit was
  reached; ..." and "the decoded data limit was reached; ...".
  `input.active_content` is worded by `ActiveContentMessage`, each kind
  with its number: "2 DDE fields, 1 ActiveX control; none of it is run",
  where it wrote "3 fields or controls that run commands or programs;
  nothing was run". The numbers do not change.
- **Encapsulated HTML kept back by the decode budget is reported**: a
  `\fromhtml1` document whose HTML is longer than what is left of
  `Limits.MaxDecodedBytes` listed the HTML child and read the RTF with no
  warning on the document; it now carries `limit.exceeded` (core: a bound
  that cuts or leaves out says so).
- **The generator is metadata only** (core v0.2.0's rule; audit R8):
  `\*\generator` gives `Metadata.Application` and no longer a stored
  block of kind `generator`, which core v0.2.0 removes; no other go-fast
  library wrote one. **Breaking:** `StoredGenerator`, the re-export of
  core's constant, is removed (go-fast-email's command test used it). The
  generator's 4 KiB bound is now reported on the document, with the
  metadata, and the stored part is not made for a generator alone.

Pins go-fast-core v0.1.34 (after v0.1.31, the release's; v0.1.32 and
v0.1.33 came between).

- **`input.unread_content` is worded by core's `UnreadContentMessage`**,
  as in every go-fast library: "2 equations", "1 equation", where this
  library wrote "content this version does not read: equation (2)". The
  number does not change.
- **The DOS code pages 437 and 850 are decoded** (core v0.1.34): a file
  that declares `\ansicpg437` or `\ansicpg850`, `\pc` or `\pca`, or a
  font with `\fcharset254` or `\fcharset255`. Its bytes above 0x7F were
  U+FFFD, with `text.unmapped_glyphs` ("code page 850 was not decoded");
  a French text in 850 now reads "Français : été, là où naïve".
  Johab (1361) stays not decoded.
- Over the corpus with spans on, against main: no file changes (70 dev,
  24 held-out, 1,253 others): none declares code page 437 or 850 or holds
  an equation. Of v0.1.33's changes, `Image.Href`, `ExternalReferenceMessage`
and rule 10 bear on this library (below); a table's header rows could
already be all its rows.

- **A `LINK` field and the linked object it shows count once** in
  `input.external_reference` (core's counting rule: a field together with
  the linked object it shows is one place), as go-fast-msbin and
  go-fast-ooxml count them; they counted twice. An object linked outside
  a `LINK` field, and a `LINK` field without one, count once each, as
  before.
- **`Image.Href`** (core v0.1.33): a picture in a `HYPERLINK` field's
  result (`\pict`, `\shppict`, a shape's picture), which is itself the
  link, carries the field's address (`#anchor` for `\l`), with or
  without `Options.Spans`; through a field nested in the result too (an
  `INCLUDEPICTURE` inside a `HYPERLINK`). `Markdown()` writes a link
  around the image. The address counts against the text budget as other
  link targets do.
- **A shape's picture comes before the text of its text box** (core's
  rule for authors 10, v0.1.33), where it followed it; with `ImagesNone`
  the text stands where it would have followed. In a group of shapes,
  each shape's picture stands with its own text (they came all pictures
  first, then all texts), and a hidden group's `fHidden` now reaches its
  shapes' pictures, as it reached their text.
- **A shape in another shape's text box keeps its text.** Its blocks
  were handed to the outer text box after that box had ended, and were
  lost without a warning; they now follow the paragraph of the box the
  shape stands in, as a picture there does, and the outer shape's
  `fHidden` reaches them. **A picture in a text box** stands after its
  own paragraph of the box, where it followed all of the box's text.
- **`input.external_reference` is worded by core's
  `ExternalReferenceMessage`**, as in every go-fast library: "2
  references to files or addresses outside the document; nothing was
  fetched", where this library wrote "2, not counting hyperlinks; nothing
  was fetched". The number does not change.
- Over the corpus with spans on and off, against main before these
  changes: 69 dev files of 70 and all 24 held-out files give the same
  output; one dev file changes only in the wording of
  `input.external_reference`. Of 1,253 other RTF files (bench documents
  and RTF bodies taken from .msg files), six change in that wording
  alone, with the same numbers, and two of those also give `Image.Href`:
  9 of 13 pictures in one, 1 of 1 in the other. Nothing else changes:
  no file has a `LINK` field showing a linked object, and the order of
  shapes' pictures and text boxes changes in none.
- **Field types are read by core's `fieldcode`** (`Type`, `KindOf`), as
  go-fast-msbin reads them in a .doc file and go-fast-ooxml in a .docx
  file, so the same document raises the same `input.external_reference`
  and `input.active_content` in all three. The type is the first word of
  the instruction and now ends at a quote or a backslash as well as at
  white space: `INCLUDETEXT"a.doc"` and `INCLUDEPICTURE\d "a.png"` count,
  where this library read `INCLUDETEXTa.doc` and `INCLUDEPICTURE\d` and
  counted nothing. Severities and messages do not change.
- **A field nested in another field's instruction is counted**, by its own
  instruction, as go-fast-msbin and go-fast-ooxml count it: in
  `{\field{\*\fldinst IF x = 1 {\field{\*\fldinst INCLUDETEXT "a.doc"}}}}`
  the `INCLUDETEXT` was folded into the `IF` and never counted. Each field
  counts once: the parent's type is its own first word. The field note
  is unchanged.
- Over the corpus with spans on, against main: no dev file (of 70) and no
  held-out file (of 24) changes, nor any of 1,253 other RTF files (bench
  documents and RTF bodies taken from .msg files); none has a nested
  external or active field or a type run into a quote or backslash.
- **`input.active_content` is info**, not warning, as in every other
  go-fast library (go-fast-msbin raises it at info for the same `DDE`
  fields of a .doc file): the field's result is read, and nothing is
  missing from the output.

## v0.4.3

Pins go-fast-core v0.1.31 (after v0.1.28).

- **The pin alone.** v0.1.28 should not be released on: its
  `blocktext.Append` takes time in the square of a run's length when
  cleaning removes a character. This library writes its text one
  character at a time (`AppendRune`), so it was never slow; but a
  program that uses it with a library that requires an earlier core
  would be built on v0.1.28, by this pin. v0.1.29 to v0.1.31 fix that, add `Lines.AddTable`,
  rewrite `clean.Plain` with the same result, and keep `Append`'s text
  off the heap; this library's output does not change.
- Over the corpus with spans on, against v0.4.2: no dev file (of 10,313)
  and no held-out file (of 3,414) changes. User-space instructions over
  the 70 RTF dev files, one command run per file: 466.4 to 466.5 million
  against 466.5 to 467.1 million, the same within the spread of runs.
- The README's status line gives the release.

## v0.4.2

Pins go-fast-core v0.1.28 (after v0.1.26).

- **The paragraphs of a footnote, endnote or comment are joined by
  core's `blocktext.Lines`,** in place of this library's own joining,
  which kept a copy of the old rules of core's `hidden.Settle`. A
  paragraph hidden throughout now covers the line break that sets it
  apart (the one before it, or after it when it is the first), so a
  footnote "Seen", hidden "all unseen", "seen again" shows "Seen\nseen
  again" without hidden text, not with an empty line between.
- **A `\line` inside hidden text keeps the white space shown before it**
  (core v0.1.28), and the line feed is hidden.
- **The README** states the rule for hidden spans, with two examples,
  and gives the release in its status line.
- Over the corpus with spans on, against v0.4.1: no dev file (of 10,313)
  and no held-out file (of 3,414) changes.

## v0.4.1

Pins go-fast-core v0.1.26 (after v0.1.23).

- **Text without hidden content is the text Word shows** (core v0.1.26).
  A hidden passage's span covers what the file hides, white space
  included, and core's `DisplayedText` takes the spans out and nothing
  else: `Visible {\v secret} text.` shows "Visible  text.", with the two
  spaces the file keeps outside the hidden group, where it used to keep
  one; and a hidden group that holds the space before its word,
  `Closing{\v  hidden}.`, shows "Closing.", where it showed "Closing .".
- **Styles and links cover no white space at their ends, no-break spaces
  included** (core v0.1.26).
- **Core v0.1.24 and v0.1.25** (`Cut`, `AppendClean`, `Pos`, a span
  opened before a tab kept as written, `hidden.Settle` taking spans in
  any order) change nothing here.
- Over the corpus with spans on, against v0.4.0: no dev file (of 10,313)
  and no held-out file (of 3,414) changes. Speed over the 70 dev files,
  CPU of the command: the same (0.17 to 0.19 s against 0.18 to 0.19 s).

## v0.4.0

Pins go-fast-core v0.1.23 (after v0.1.13).

- **The text of a paragraph is built by core's `blocktext`,** in place of
  this library's own buffer and runs: RTF's white space kept as written,
  one span open while the characters' display reasons, style and link
  stay the same, ligatures written as letters. The label put into the
  text of headers and footers, and the reasons of a hidden shape, use
  core's `MarkerInText` and `SetDisplayWhole`.
- **What changes in the output,** the builder's rules, the same in every
  library that uses it. Over the corpus with spans on, against v0.3.0, 3
  of 10,313 dev files change (and 1 of 3,414 held-out files): **a span
  covers no white space at its ends**, so a bold "Definitions. " is
  "Definitions.".
- **Speed,** in instructions against v0.3.0, one thread, over the 70 RTF
  dev files: +0.3 %.

## v0.3.0 (2026-11-27)

- **Code pages are decoded by go-fast-core's `charset`** (core v0.1.13,
  was v0.1.4 in the last release), the decoder every go-fast library now
  shares; `internal/codepage` moved there, merged with the other
  libraries' decoders. Where a code page leaves a byte or a pair
  undefined the decoding is now the WHATWG Encoding Standard's:
  - a byte 0x80 to 0x9F a single-byte code page leaves undefined is the
    C1 control of the same value, which the text conventions remove
    (`text.control_characters_removed`); it was U+FFFD with
    `text.unmapped_glyphs`;
  - a lead byte followed by an ASCII byte (0x40 to 0x7F) that makes no
    character with it is U+FFFD and the ASCII byte is read again (the pair
    was one U+FFFD);
  - GBK byte 0x80 is the euro sign; code page 950 has the HKSCS pairs it
    leaves undefined; KOI8 (20866, 21866) and the ISO-8859 code pages
    (28591 to 28605) are decoded when a document names them.
  The corpus (94 RTF files, dev and held-out) gives the same output;
  reading takes 1.6 % more instructions over the dev files.
- `gofastrtf -stored=` also accepts `shape_data` and `linked_data`, the
  stored kinds go-fast-ooxml's Visio drawings use (core v0.1.10).

## v0.2.1 (2026-11-24)

- **go-fast-core v0.1.4** (was v0.1.2): `Document.Text` and `Markdown`
  allocate their result once. The output is unchanged.
- **Benchmark** against the RTF tools in use today (`bench/`), and
  **`GOGC` documented** (README): reading at 100, 200 and 400. The
  library keeps Go's default; trading memory for speed is the caller's
  choice.

## v0.2.0 (2026-11-23)

- **Shared warning codes** (go-fast-core v0.1.2). `rtf.unread_content`
  is now `input.unread_content`, and `rtf.control_characters_removed` is
  `text.control_characters_removed`, as every go-fast library raises
  them. The JSON code strings change; the Go names `WarnUnreadContent`
  and `WarnControlCharsRemoved` are deprecated and have the new values,
  so code that compares with them keeps working. The control-character
  message gives the count in words ("3 control characters with no
  meaning as text were removed from the text"), not the number alone;
  the unread-content message begins "content this version does not
  read:". Requires go-fast-core v0.1.2.

## v0.1.2 (2026-11-22)

- A comment date (`\atndate`) longer than 32 bytes, whose number is then
  cut, gives `limit.exceeded` on the body.
- The label of a packaged file (an OLE `Package`), which names the
  child, is cut at 4 KiB with `limit.exceeded` on the document. In
  v0.1.1 a label or original path longer than 4 KiB stopped the
  unpacking: the child was the whole package, named by `\objname`.
- A PNG's width and height are given up to the largest the PNG
  specification allows; in v0.1.1 sizes above 16,777,216 pixels were
  given as unknown.
- `\ucN` above 16 is read as it is: in v0.1.1 it was taken as 16, and
  the fallback bytes past the 16th of each `\uN` were given as text.
- README: the bounds on data used only inside the library are listed.

## v0.1.1 (2026-11-22)

- Built on go-fast-core v0.1.1: a part or document keeps at most 1,000
  warnings, and the rest are counted in one `warnings.omitted` warning.
- The fixed bounds of this library that cut or leave out content now say
  so, with one `limit.exceeded` warning (severity `error`) for each bound
  on the part that lost the content, giving how many items were cut or
  left out and, for text, how many bytes. In v0.1.0 they cut silently. On
  the body: field instructions and index entries (32 KiB), tracked
  deletions (1 MiB), comment authors (1 KiB), form field names and
  choices (4 KiB) and choices past 1,024 in one field, picture and shape
  descriptions (64 KiB), bookmark names and list markers (256 bytes),
  revision authors (512 bytes) and past 16,384 of them, fonts, styles,
  lists and list overrides past 65,536 each, fields nested deeper than
  256, table rows past 1,048,576 in one table, and cell definitions
  (`\cellx`) past 4,096 in one row (the cells' text was and is read;
  their merges are not). On the stored part, or on the document
  when there is no stored part: the generator (4 KiB), document variable
  and custom property names (1 KiB) and values (64 KiB), document
  variables and custom properties past 16,384, and the text after the
  document's end (1 MiB). On the document: metadata items (64 KiB) and
  embedded object names (1 KiB) and classes (256 bytes).
- `text.unmapped_glyphs` is one warning for the body, however many code
  pages it concerns: with more than one, the message gives the total,
  what happened in each of the first eight code pages and the number of
  the rest. In v0.1.0 there was one warning per code page, without bound.
  With one code page the message is unchanged. The first 64 code pages
  met are counted one by one and the rest together, so the count takes
  bounded memory.
- The text limit reached in the stored data (`limit.exceeded`, "the
  stored data is cut off there") is on the document when the stored part
  is not given; in v0.1.0 it was lost with the part. The body no longer
  says it is cut off when only the stored data reached the limit.
- Text buffers hold exactly their bound: in v0.1.0 they stopped up to 3
  bytes short of it.
- The value of a custom property past the 16,384th is no longer added to
  the value of the last one kept.

## v0.1.0 (2026-11-21)

The first release. Built on go-fast-core v0.1.0, schema 0.2.

- Reads RTF (specification 1.9.1) into one `body` part, and a `stored`
  part for data the file keeps but never shows.
- Decodes `\uN`, and `\'hh` and 8-bit text through code pages 874, 1250 to
  1258, Mac Roman (10000), UTF-8 (65001) and the double-byte 932, 936, 949
  and 950, with the user-defined areas of 932 and 936 as Windows maps
  them.
- Gives headings, lists, tables with merges and header rows, footnotes,
  comments, tracked deletions, field instructions as stored `field_code`
  notes, hyperlinks, pictures, text boxes, headers and footers, form-field
  choices, metadata, and Word's horizontal line as a native
  `thematic_break`.
- Reports only the display the file declares: `hidden` for `\v` (direct
  or through a style) and for a shape's `fHidden`.
- Hands embedded objects (`\objdata`, unpacked from a `Package`) to
  `Options.Child`, and the HTML of a `\fromhtml1` document as `body.html`.
- Stored data, with core's kinds: `field_code`, `document_variable`,
  `after_end`, `generator` and `custom_property` (the last two also as
  `StoredGenerator` and `StoredCustomProperty` here).
- The command `gofastrtf` prints JSON, Markdown or text (`-format`), with
  `-images`, `-spans`, `-max-group-depth`, `-max-decoded-bytes`,
  `-max-text-bytes`, `-quiet`, `-o`, `-version` and the series' render
  flags `-furniture`, `-stored[=kinds]`, `-part-markers`, `-children` and
  `-exclude-display[=reasons]`.

## Before v0.1.0

### Core v0.1.0

- go-fast-core pinned at its v0.1.0 tag. Nothing changes here: since
  `4499357` core changed documentation, and `TextBudget.Take` now takes a
  negative amount as 0, which this library never passes.

### Core 4499357: closed value sets, shared render flags

- go-fast-core pinned at `4499357`. `generator` and `custom_property` are
  now core's stored kinds (`gofastcore.StoredGenerator`,
  `StoredCustomProperty`); `StoredGenerator` and `StoredCustomProperty`
  here are the same values. `StoredKindNames` is removed: core's
  `StoredKindNames()` lists every kind.
- Command: the render flags are core's `AddRenderFlags`; their names,
  values and errors are unchanged, and `-stored`'s help text gives core's
  examples.

Development history, newest first. The core pins named are those of the
time.

### Core d4cd8e2

- go-fast-core pinned at `d4cd8e2`: `Validate` now rejects an inferred
  `thematic_break`; this library emits only declared ones and passes.

### No inferred thematic breaks

- **Removed:** the `thematic_break` (`Origin` `inferred`) given for an
  empty paragraph whose only border is a styled bottom border. A border is
  not a declared break; such a paragraph now gives no block, as any empty
  paragraph. Paragraph border words are no longer tracked.
- **Added:** Word's horizontal line, the shape property `fHorizRule` (on
  a shape, or in an inline picture's `\picprop`), gives a `thematic_break`
  with `Origin` `native` in place of the line's picture, as go-fast-ooxml
  reads Word's `o:hr`.

### Exported stored kinds

- **Added:** `StoredGenerator`, `StoredCustomProperty` and `StoredKindNames`,
  the `Attrs["stored"]` values this library writes beyond core's, for
  commands that take `-stored=kinds` (go-fast-email's renders RTF
  children). `TestStoredKindNamesComplete` checks the list against what
  the library writes.

### Field codes as stored data

Built on go-fast-core `ebecf3c`.

- **Changed:** every field note (`\fldinst` instructions and `\xe`, `\tc`,
  `\tcn` entries) carries `Attrs["stored"] = "field_code"`, as
  go-fast-ooxml does and core's `Validate` now requires. Markdown and text
  have the field results and leave the instructions out unless asked for,
  so a Word document gives the same text from .rtf as from .docx.
- **Command:** `-stored[=kinds]`: alone, `=true` or `=all` for every kind;
  `=false` or `=` off; `=k1,k2` (or `k1+k2`) for those kinds only (core's
  `StoredKindNames` plus `generator` and `custom_property`); anything else
  is an error listing the kinds, exit status 2.

### Encapsulated HTML

- **Added:** a document that declares `\fromhtml1` (HTML mail as Outlook
  stores it, [MS-OXRTFEX]) has its HTML de-encapsulated and handed to
  `Options.Child` as `body.html`, `text/html; charset=<WHATWG label of
  \ansicpg>`, first in `Children`. When the child is extracted, the body
  gives no blocks; otherwise (no `Options.Child`, or it does not read
  HTML) the RTF is read as before. The `\htmlrtf` runs no longer reach
  the output then, nor the `text.unmapped_glyphs` they raised (the
  `\'a0` bytes under `\ansicpg65001` in Outlook's files). The HTML counts
  against `Limits.MaxDecodedBytes`. `gofastrtf` reads no HTML: its
  body is the RTF reading as before, and `body.html` is listed as a child
  that was not read.

### User-defined areas of code pages 932 and 936

- **Fixed:** code page 932 decodes byte 0x80 as U+0080 and its
  user-defined area (lead bytes 0xF0 to 0xF9) as U+E000 to U+E757; code
  page 936 decodes its three user-defined areas (0xAAA1 to 0xAFFE, 0xF8A1
  to 0xFEFE, 0xA140 to 0xA7A0) as U+E000 to U+E765, as Windows does. These
  were U+FFFD with `text.unmapped_glyphs` before. 949 and 950 unchanged.

### Declared, not judged

Built on go-fast-core `787b056`, schema `0.2`.

The library now reports only what an RTF file declares about display, and
no longer judges whether text can be seen.

- **Renamed (core):** `Block.Hidden`, `Span.Hidden`, `Table.Hidden` are
  `Display`; JSON `"hidden"` is `"display"`. The one reason RTF declares is
  `hidden` (formerly `invisible`): `\v`, on the run or through a paragraph
  or character style. Also `hidden`: the text box and pictures of a shape
  whose property `fHidden` is true (`{\sp{\sn fHidden}{\sv 1}}`), and of
  the shapes in such a group.
- **Removed checks:** `tiny` (`\fs` under 2 points); `low_contrast` (the
  text colour against highlight, character and paragraph shading, table
  cell shading, the fill of a text box and the page background), with the
  colour table, shading and fill reading it needed; the invisible-character
  scan; the out-of-proportion rule for field instructions, index entries
  and stored data, with its address exemption.
- **Removed API and output:** `gofastrtf.HiddenChecked` and the document's
  `hidden_checked`; the warnings `text.hidden` and `text.unshown_outlier`.
- **Changed:** text after the document's closing brace is in the stored
  part with `Attrs["stored"] = "after_end"` (formerly `trailing_data`,
  flagged), with no reason, and the stored part carries
  `input.trailing_data` with the number of bytes after the brace. White
  space, NUL bytes and `0x1A` (Ctrl-Z) alone after the brace give neither.
- **Command:** `-exclude-hidden` is now `-exclude-display`; `-stored`
  includes the stored part in Markdown and text. The render flags follow
  the series' `COMMAND_FLAGS.md`: `-part-markers` is new, and
  `-exclude-display=unknown` is an error (there is no such reason to ask
  for); the help text of `-furniture`, `-stored` and `-exclude-display`
  matches the other commands. `-children` (default true) prints embedded
  documents in Markdown and text, each after a line naming it, through
  core's `RenderOptions.Children`; `-children=false` leaves them out.
- **Kept:** every bound on budgets and limits, the custom-property limit,
  the text of Word 6/95 drawing objects; nothing is dropped.
