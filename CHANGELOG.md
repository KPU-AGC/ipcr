# Changelog

## 6.0.0

`ipcr-thermo` scores are not comparable with those of earlier versions. Rerun any
ranking you want to compare. Use `--salt-model monovalent --iupac-thermo-policy
worst` for the old defaults; the corrections below still apply.

### Changed

- `ipcr-thermo`: the default salt model is `owczarzy08`, so `--mg` and `--dntp`
  now affect scores. The old default ignored them.
- `ipcr-thermo`: degenerate primers are scored by the variant that fits the site
  (`--iupac-thermo-policy matched`) instead of the worst variant.
- `--chunk-size 0` now chooses a window size automatically. Use `-1` to turn
  chunking off. `--hit-cap` applies per window and warns when it is reached.
- Self-primed products are reported once, not as both `forward` and `revcomp`.
- Output follows input order whatever the number of threads.
- Usage errors print a short message on stderr instead of the full help on stdout.
- Input that is not FASTA is an error. Invalid values such as `--mismatches -1`
  and `--na 0mM` are rejected.
- Go API: `Score` in `pkg/api` is now `*float64`, so a score of 0 is not omitted.

### Added

- `ipcr-multiplex --cross-pairs` finds products between primers of different rows.
- RNA references (`U` is read as `T`), gzip on stdin, byte-order marks, unnamed
  records and header rows in primer files.

### Fixed

- Thermo: hairpins were far too stable in the default model, and structures that
  do not form were penalized.
- Thermo: the legacy model misaligned the reverse primer; adjacent mismatches cost
  less than one; the length penalty jumped by 5 °C at 551 bp; options set to 0
  went back to their defaults.
- Thermo: scores were missing from JSON without the `thermo` build tag, which is no
  longer needed.
- Circular templates: primer sites that span the origin were missed.
- Sequence names like `chr1:1000-2000` were renamed and their coordinates shifted.
- One unreadable file could discard results from the others.
- A full disk or an unsupported output format made the program hang.

### Performance

- Faster scanning, above all for large panels with mismatches: 200 pairs with 3
  mismatches on 100 Mb went from 88 s to 4 s, and from 2.7 GB to 0.1 GB of memory.
