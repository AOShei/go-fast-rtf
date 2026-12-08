# Benchmarks against the tools in use today

go-fast-rtf is measured against the RTF text extractors that data and AI pipelines use:
- from Python, striprtf and Kreuzberg (a Rust core);
- pandoc, run once per file as pypandoc runs it;
- from Rust, the `rtf-parser` crate.

The tables are in [`comparison.md`](comparison.md). This file says what they show and how to make them again.

## What the comparison shows

The input is 1,250 RTF files, 241 MB, found in Common Crawl and kept as served. Every tool measured again on 2026-12-05, go-fast-rtf at v0.10.1 (go-fast-core v0.4.5; v0.10.2 changes only how an object's picture names its embedded document). `godoc` now builds v0.11.0, the first release at github.com/go-fast-docs; the figures here are those of v0.10.1.

- **Speed.** With one worker, go-fast-rtf reads them all in 0.92 s, the fastest of all tools.
  - The Rust `rtf-parser` crate takes 0.96 s, fails on 45 files and its text scores far lower (F1 0.670).
  - Every other tool is slower: Kreuzberg 7.1 times, striprtf 20 times, pandoc (one process per file) about 150 times.
  - With 24 workers, go-fast-rtf takes 0.17 s, `rtf-parser` 0.16 s (2% less; on 2026-12-04 it took 0.18 s), Kreuzberg 0.96 s, striprtf 2.3 s and pandoc 21 s.
- **The slowest file.** go-fast-rtf's slowest file took 25 ms with one worker and `rtf-parser`'s 34 ms. Kreuzberg and striprtf each had a file taking 439 to 450 ms, and pandoc one taking 2.0 s.
- **Memory.** With one worker, go-fast-rtf peaks at 28 MB, the least of all. With 24 workers it peaks at 155 MB. The others peak at:
  - `rtf-parser`: 362 MB;
  - striprtf: 526 MB;
  - Kreuzberg: 1.7 GB;
  - pandoc: 6.2 GB.
- **Accuracy.** The reference is LibreOffice's text export of 283 files chosen at random. go-fast-rtf has the highest F1 of all tools:

  | Tool | F1 |
  |---|---|
  | go-fast-rtf | 0.986 |
  | striprtf | 0.969 |
  | Kreuzberg | 0.940 |
  | pandoc | 0.778 |
  | `rtf-parser` | 0.670 |

- **Failures.** go-fast-rtf refused 4 files. None of them is RTF: one is plain UTF-8 text and three are PHP warning pages, served as RTF. It refuses them as not RTF, while the other tools give their bytes as text. pandoc failed on 15 files and `rtf-parser` on 45.
- **Since v0.2.1** (2.02 s and 0.30 s): the lexer reads its input in a window from a pool, finds control words in a hash table of its own and gives each token in place, and the text is built without copies (the CHANGELOG has each step and its measure). Since then every block also has its bytes in the file (v0.8.0), and every embedded object its place.

## `GOGC`

Go's garbage collector can be given more memory for less work, with `GOGC` in the environment or `debug.SetGCPercent` in a program. The library keeps Go's default, 100. go-fast-rtf allocates little, so it gains little from more memory:

| `GOGC` | One worker | Peak | 24 workers | Peak |
|---|---|---|---|---|
| 100 (default) | 0.89 s | 29 MB | 0.16 s | 130 MB |
| 200 | 0.85 s | 31 MB | 0.15 s | 157 MB |
| 400 | 0.83 s | 52 MB | 0.14 s | 337 MB |

## How it is measured

- Each tool reads every file in one long-lived process, as a pipeline does, first with one worker and then with 24.
  - The time of a file is the call alone, timed after its bytes are read.
  - Wall time, CPU time and peak memory are those of the whole process tree.
- The machine is shared, so `measure.py` waits for it to be quiet before each run.
  - A run is repeated if other processes used it meanwhile.
  - The tables mark a run that stayed disturbed after five attempts.
- Accuracy is scored by words, compared as multisets (`score_text.py`, the same as for go-fast-html).
  - Precision is the share of a tool's words that are in the reference. Recall is the share of the reference's words that the tool gives.
  - Scores are averaged over files. A file a tool failed on scores 0.

## Reproducing

The Python tools are pinned in `requirements-text.txt` (the same environment as go-fast-html's benchmark), and pandoc must be on the `PATH`. Set `DATA` to a directory outside the repository and `SCRATCH` to a directory for LibreOffice's profile:

```sh
# Files: RTF found in 61 of the 300 files of the crawl's columnar index,
# then at most 2,500 a type, at most 25 from one host, kept once by SHA-256.
curl -O https://data.commoncrawl.org/crawl-data/CC-MAIN-2025-43/cc-index-table.paths.gz
python -I bench/cc_find.py cc-index-table.paths.gz $DATA/found \
  $( (seq 0 14; seq 30 35; seq 60 64; seq 90 95; seq 120 136; seq 240 251) | xargs printf 'part-%05d ')
python -I bench/cc_fetch.py $DATA/found $DATA 2500 25     # $DATA/rtf/, manifest.tsv
ls $DATA/rtf/*.rtf > $DATA/rtf.list

# Tools.
(cd bench/godoc && go build -o godoc .)
(cd bench/rsdoc && CARGO_TARGET_DIR=../../../bench-env/rust-target cargo build --release)
BENCH_ENV=../bench-env bench/run_all_doc.sh rtf $DATA/rtf.list $DATA/results-rtf \
  go-fast striprtf pandoc kreuzberg rs-rtf-parser > $DATA/run.log
for g in 100 200 400; do for w in 1 24; do
  GOGC=$g python -I bench/measure.py $DATA/gogc/rtf/gogc$g-$w/measure.json -- \
    bench/godoc/godoc rtf $DATA/rtf.list $DATA/gogc/rtf/gogc$g-$w $w
done; done

# Accuracy, and the report.
python -I bench/reference_doc.py $DATA/rtf.list $DATA/reference-rtf 300 $SCRATCH
python -I bench/score_text.py $DATA/reference-rtf $DATA/results-rtf/*-1 > $DATA/scores-rtf.json
python -I bench/report_doc.py rtf $DATA $DATA/gogc > bench/comparison.md
```

`reference_doc.py` runs LibreOffice inside limits:
- its own session and process group, killed as a group;
- a file-size limit of 256 MB;
- a private profile under `$SCRATCH`, removed at the end.

`run_doc.py`, `run_all_doc.sh`, `report_doc.py` and `rsdoc` also serve the go-fast-email and go-fast-odf benchmarks; `godoc` here runs go-fast-rtf alone.
