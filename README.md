# ipcr — fast in-silico PCR toolkit (primers, probes, nested & multiplex)

[![CI](https://img.shields.io/github/actions/workflow/status/KPU-AGC/ipcr/ci.yml?branch=main&label=ci)](https://github.com/KPU-AGC/ipcr/actions/workflows/ci.yml)
[![DOI](http://zenodo.org/badge/DOI/10.5281/zenodo.20232918.svg)](https://doi.org/10.5281/zenodo.20232918)
[![Anaconda-Server Badge](https://anaconda.org/bioconda/ipcr/badges/downloads.svg)](https://anaconda.org/bioconda/ipcr)
[![install with bioconda](https://img.shields.io/badge/install%20with-bioconda-brightgreen.svg?style=flat)](http://bioconda.github.io/recipes/ipcr/README.html)
[![Go](https://img.shields.io/badge/go-%3E=%201.22-blue)](https://golang.org)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)

**ipcr** is a fast, streaming, IUPAC-aware in-silico PCR toolkit for large (including .gzipped) references.
It finds amplicons from primer pairs under a mismatch model with a **3′ terminal window**, supports **internal probes**, **nested PCR**, **multiplex panels**, circular templates, and emits **TSV**, **FASTA**, **JSON**, or **JSONL**.

`ipcr-thermo` provides nearest-neighbor-informed ranking with explicit approximation metadata. It is a thermodynamically informed in-silico PCR ranker, not a complete PCR kinetics simulator. See [Thermodynamic models, score profiles, and release claims](./docs/THERMO_MODELS.md).

---

- **Fast & parallel**: multi-threaded seeded scanner with per-hit verification.
- **Streaming**: rolling chunked FASTA with safe overlap.
- **IUPAC-aware**: primer ambiguity codes; genome `N` is a **hard mismatch** to avoid spurious hits.
- **Pretty mode**: readable ASCII alignment blocks.
- **Deterministic**: output follows input order whatever the number of threads, and `--sort` orders by coordinate; JSON/JSONL use versioned, stable wire schemas.
- **Good UX**: cancelable I/O (Ctrl-C → exit 130), consistent warnings (gated by `--quiet`), clear validation errors.
- **Transparent thermo modes**: NN models, score profiles, salt/DNTp conditions, IUPAC expansion, structure, and probe terms are exposed as output metadata when enabled.

---

## Binaries (CLIs)

| Binary           | Description                                      | Common use                 |
| ---------------- | ------------------------------------------------ | -------------------------- |
| `ipcr`           | Standard in-silico PCR                           | general PCR                |
| `ipcr-probe`     | ipcr + **internal probe** annotation & filtering | qPCR/TaqMan-style assays   |
| `ipcr-nested`    | **Nested PCR**: outer amplicon + inner scan      | Two-round/nested assays    |
| `ipcr-multiplex` | Panels from TSV or **pooled inline** primers     | Screens / large panels     |
| `ipcr-thermo`    | Thermodynamically informed scoring & ranking     | Ranking / assay robustness |

---

## Quick start

### Standard PCR

```shell
# PCR with standard 27F and 1492R primers.
ipcr \
  --forward AGAGTTTGATCMTGGCTCAG --reverse TACGGYTACCTTGTTAYGACTT \
  --circular \
  --pretty \
  Escherichia-coli.fna.gz
```

```
source_file     sequence_id     experiment_id   start   end     length  type    fwd_mm  rev_mm  fwd_mm_i        rev_mm_i
Escherichia-coli.fna.gz   NC_000913.3     manual  223777  225283  1506    forward 0       0
# 5'-AGAGTTTGATCMTGGCTCAG-3'
#    |||||||||||¦||||||||-->
# 5'-AGAGTTTGATCATGGCTCAG.................................................................................................-3' # (+)
# 3'-...............................................................................................ATGCCAATGGAACAATGCTGAA-5' # (-)
#				                                                                                         <--|||||¦||||||||||¦|||||
#				                                                                                         3'-TTCAGYATTGTTCCATYGGCAT-5'
#
...
```

### Probe (with JSON):

```bash
# With primers + probe described by Parker et al. (2017); DOI: 10.1371/journal.pone.0173422
ipcr-probe \
  -f TCTAATTTTTTCATCATCGCTAATGC -r TCAGGCCTTTGCTACAATGAAC -P AACTGCATCATATCACATACT \
  --circular \
  --output json \
  Mycoplasmopsis-bovis.fna.gz
```

```json
[
  {
    "experiment_id": "manual",
    "sequence_id": "NC_014760.1",
    "start": 353221,
    "end": 353333,
    "length": 112,
    "type": "revcomp",
    "seq": "TCAGGCCTTTGCTACAATGAACTTATTTTTAACTAACGCAAATAAAACATATAGTATGTGATATGATGCAGTTTTAAATAATAAGAGCATTAGCGATGATGAAAAAATTAGA",
    "source_file": "Mycoplasmopsis-bovis.fna.gz",
    "probe_name": "probe",
    "probe_seq": "AACTGCATCATATCACATACT",
    "probe_found": true,
    "probe_strand": "-",
    "probe_pos": 52,
    "probe_site": "AGTATGTGATATGATGCAGTT"
  }
]
```

### Nested PCR (outer TSV, inner TSV):

```bash
# With external and internal primers described by Figuero et al. (2011); DOI: 10.1902/jop.2011.100719
ipcr-nested \
  --outer-primers 27F-1492R.tsv \
  --inner-primers Fn_nested-primers.tsv \
  --output text \
  --mismatches 1 \
  --sort \
  Fusobacterium-nucleatum.fna.gz
```

```
source_file	sequence_id	outer_experiment_id	outer_start	outer_end	outer_length	outer_type	inner_experiment_id	inner_found	inner_start	inner_end	inner_length	inner_type	inner_fwd_mm	inner_rev_mm
Fusobacterium-nucleatum.fna.gz	NZ_CP028101.1	outer	534786	536270	1484	forward	Fn-F517-R1214	true	541	1237	696	forward	0	0
Fusobacterium-nucleatum.fna.gz	NZ_CP028101.1	outer	613679	615163	1484	forward	Fn-F517-R1214	true	541	1237	696	forward	0	0
Fusobacterium-nucleatum.fna.gz	NZ_CP028101.1	outer	1079673	1081157	1484	forward	Fn-F517-R1214	true	541	1237	696	forward	0	0
Fusobacterium-nucleatum.fna.gz	NZ_CP028101.1	outer	335297	336781	1484	revcomp	Fn-F517-R1214	true	247	943	696	revcomp	0	0
Fusobacterium-nucleatum.fna.gz	NZ_CP028101.1	outer	2054505	2055989	1484	revcomp	Fn-F517-R1214	true	247	943	696	revcomp	0	0
```

### Multiplex panel (TSV of many pairs):

```bash
# With multiplex primer pool described by Park and Ricke (2015); DOI: 10.1111/jam.12678
ipcr-multiplex \
  --primers multiplex-pcr-assay.tsv \
  --output jsonl \
  --products \
  --sort \
  Salmonella-Typhimurium.fna.gz
```

Add `--cross-pairs` to also test primers from different rows against each other.
Off-target products are labeled by the two primers that make them, such as
`ST.F+SE.R`. `--max-length` sets their maximum length; per-row limits do not apply.

```json
{
  "experiment_id": "ST",
  "sequence_id": "NC_003197.2",
  "start": 4750875,
  "end": 4751186,
  "length": 311,
  "type": "revcomp",
  "seq": "ATGACAAACTCTTGATTCTGAAGATCGACTTTTTTTGCTATGTAATCCGCGATCTTTTTCTGATTCAATAAGCCAACGAGTTGTTTTTTCAGCGCTTCGGTACCGACTTTCACTTCCTGCTGACAGACGCGGTCAAATAACCCACGTTCAGTGAGCATGTCGACGATGATCTGAAAGATGTTGAGGTGCGCGAACTTGTGGTCCTTTTCCAGATTACGCAACAGATACTTCAGGTGTTCACGCACCTGCAGCTCATTCTGAGCAGGATAATCAAAAATCCAGAACCCAATCTCATTACCGGAGCCGTTGTT",
  "source_file": "S-typhimurium.fna.gz"
}
```

### Thermodynamically informed ranking:

```bash
# With multiplex primer pool described by Xiong et al. (2017); DOI: 10.3389/fmicb.2017.00420
# Genome: Salmonella Enteritidis strain PIR00532 chromosome (NZ_CP025559.1)
ipcr-thermo \
  --oligo ATGTCTATAAGCACCACAATG         --oligo TCATTTCAATAATGATTCAAGC \
  --oligo CATTCTGACCTTTAAGCCGGTCAATGAG  --oligo CCAAAAAGCGAGACCTCAAACTTACTCAG \
  --oligo GCGGACGTCATTGTCACTAACCCGACG   --oligo TCTAAAGTGGGAACCCGATGTTCAGCG \
  --mismatches 3 --circular \
  Salmonella-Enteritidis.fna.gz
```

```text
source_file	sequence_id	experiment_id	start	end	length	type	fwd_mm	rev_mm	fwd_mm_i	rev_mm_i	score
Salmonella-Enteritidis.fna.gz	NZ_CP025559.1	O5+O6	2734882	2735037	155	revcomp	0	0			10.933398228466096
Salmonella-Enteritidis.fna.gz	NZ_CP025559.1	O3+O4	2446500	2446839	339	revcomp	0	0			7.411128784629319
Salmonella-Enteritidis.fna.gz	NZ_CP025559.1	O1+O2	1853303	1854185	882	revcomp	0	0			-5.049252787666158
```

The three products are the paper's *flhB* (155 bp), *lygD* (339 bp) and *tcpS*
(882 bp) targets. The default `binding` score ranks primer binding, not band
brightness; use `--score-profile gel` to rank by expected band strength.

---

## Thermodynamic scoring scope

By default, Mg²⁺ is included (`--salt-model owczarzy08`, `--mg 3mM`) and a
degenerate primer is scored by the variant that fits each site
(`--iupac-thermo-policy matched`). Set `--na`, `--mg`, `--dntp` and `--primer-conc`
to your own reaction mix.

`ipcr-thermo` has multiple thermodynamic implementation modes and empirical score profiles. Use the mode/profile labels in output metadata rather than treating all scores as one universal scale.

Common modes and profiles:

| Setting            | Meaning                                                                        |
| ------------------ | ------------------------------------------------------------------------------ |
| `legacy-heuristic` | Historical compatibility path; not the default for new releases.               |
| `nn-duplex-v1`     | Nearest-neighbor primer-template duplex scoring.                               |
| `nn-structure-v1`  | NN duplex scoring plus primer hairpin/dimer competition. Default thermo model. |
| `binding`          | Primer-template binding rank.                                                  |
| `pcr`              | Binding plus extension and length proxy.                                       |
| `gel`              | PCR proxy plus band-mass proxy.                                                |

The `pcr` and `gel` profiles are useful empirical rankers, but they are not full polymerase kinetics or quantitative gel-intensity models. Modified probes such as MGB probes are not fully calibrated; use `--probe-score-mode annotate` or `--probe-thermo=false` unless a calibrated modifier model is available.

See [docs/THERMO_MODELS.md](./docs/THERMO_MODELS.md) for the model matrix and fallback labels, and [docs/THERMO_RELEASE_CHECKLIST.md](./docs/THERMO_RELEASE_CHECKLIST.md) for release/smoke-test guidance.

## Inputs

- **Inline primers**: `-f/--forward`, `-r/--reverse` (5′→3′; IUPAC allowed).
- **TSV primers** (panel file):

  ```
  id  FORWARD_PRIMER  REVERSE_PRIMER  [min_len]  [max_len]
  ```

  Optional per-pair `min_len`/`max_len` override global bounds.

- **FASTA**: Positional paths/globs. Use `-` for **stdin**. gzip is auto-detected, on stdin too. RNA references are read as DNA (`U` → `T`). (Also accepts `--sequences FILE[.gz]` (repeatable), soon to be deprecated)

---

## Performance & streaming

- **Threads**: `--threads N` (0 = all CPUs).
- **Chunking**: records are split automatically so that one large chromosome uses every thread and is never held in memory whole. `--chunk-size N` sets the window size and `-1` turns chunking off. It splits records into rolling windows; **overlap** is chosen safely from `max(effective_max_product_len, primer_len-1)` so boundary hits survive. TSV per-pair `max_len` overrides are included in the effective maximum.
  - Chunked mode streams each FASTA record as it is read; unchunked mode emits whole records and therefore buffers each record until the next header/EOF.
  - Chunking is always off with `--circular`; a positive `--chunk-size` then gives a warning.
  - If the effective max product length is unbounded or `--chunk-size <= effective_max_product_len`, chunking is off, with a warning if you set `--chunk-size`.

- **Seeding**: primer panels are compiled once per run into a fixed-size bitmap index of A/C/G/T seed words (12 bp or shorter), so scan speed barely depends on panel size. Exact scans use concrete seed patterns; mismatch-tolerant scans use approximate seed neighborhoods and then re-check every candidate with the full primer/IUPAC/terminal-window verifier. Primers shared between pairs, including `--self` pairs, are searched once. Genome `N` and other non-ACGT bytes interrupt seed words; with mismatches enabled, local non-ACGT halos are verified directly so reference `N` remains a hard mismatch without creating seed false negatives. Highly degenerate seed neighborhoods that exceed the expansion cap fall back per orientation. See [Performance validation](./docs/PERFORMANCE.md) for local benchmark commands.
- **Cancelable I/O**: FASTA scanners honor context; Ctrl-C exits with **130**.

---

## Flags you’ll actually use

- `--mismatches N` — max mismatches per primer (default 0)
- `--terminal-window N` — no mismatches allowed in the last _N_ bases (default 3; 0 allows mismatches anywhere)
- `--min-length / --max-length` — product length bounds
- `--circular` — permit wrap-around amplicons
- `--output text|json|jsonl|fasta` — choose format; `--sort` for stable order; `--products` to emit sequences in text/json
- `--fasta-ids experiment|source` — FASTA record IDs. `experiment` (default) keeps `>manual_1`; `source` names each amplicon after the input record it came from, numbered per record (`--sort` makes numbering follow position):
  `>NC_000913.3_amp2 experiment=manual sequence_id=NC_000913.3 start=… end=… len=… type=forward source_file=…`
- `--pretty` — ASCII alignment blocks (text)
- `--self=true|false` — include **single-oligo amplification** (A×rc(A), B×rc(B)) (default **true**)

---

## Citation

If you use `ipcr`, please cite the archived software release:

[https://doi.org/10.5281/zenodo.20232919](https://doi.org/10.5281/zenodo.20232919)

```

```
