# Working on limu

limu reads Mermaid diagrams and lays them out in Go, and backends draw what it lays out.
Read docs/design.md first. It says what each stage owns and why style is kept out of
layout.

## Rules

- The core packages import the standard library only. They are `text`, `scene`, `style`,
  `layout`, `svg`, the diagrams, and what the diagrams share under `diagram/internal`
  (`graphs`, `draw`, `css` and `common`). A backend that needs another module, as the one
  for MyGo does, is a module of its own with its own go.mod.
- Layout never decides a color, and style never moves anything. A setting that changes the
  size of anything belongs in `layout.Options`.
- `./scripts/verify.sh` passes before a change is done.

## Porting from Pele

- Port function for function, keeping Pele's names where Go allows, so the two can be read
  side by side. A Go function ported from Pele names its source in its comment ("as Pele's
  layoutLabel does").
- Keep JavaScript's meaning wherever it affects what is measured or placed. That means
  strings counted in UTF-16 code units, `\s` and `trim` with Unicode's spaces
  (`internal/chars`), `Math.round` rounding halves up, the order floating-point sums are
  taken in, V8's `Math.hypot`, stable sorts, and Map and Set iterating in insertion order.
  Write regular expressions out by hand, with the backtracking they would do.
- Go may fuse `x*y + z` into one multiply-add with a single rounding, and does on arm64 and
  on amd64 at `GOAMD64=v3`. JavaScript never does. Where a product is added or subtracted
  and the result must match Pele to the bit, write the product as `float64(x*y)`, which Go
  rounds on its own. Go also fuses across a call it inlines. A small function that adds to
  or subtracts from a parameter converts the parameter there, as `jsmath.Round` does, so a
  product passed in stays apart.
- Every ported stage is checked against Pele, with the fixtures of the release of
  [pele-oracle](https://github.com/firede/pele-oracle) that `fixtures.toml` pins.
  - A suite of pele-oracle writes what Pele makes of its cases, and a suite `x` writes the
    fixture `x.json.gz`. limu-rs compares with the same fixtures, so a fixture holds nothing
    of limu's.
  - `./scripts/fixtures.sh` downloads the fixtures into `testdata/pele/<tag>`, which git
    ignores, and `verify.sh` runs it. A test reads one by its suite's name, with
    `fixture.Load(t, "x", &v)`, and is skipped where the fixtures aren't downloaded.
  - A new suite, or a change to one, is made in pele-oracle, by its rules. To test fixtures
    that aren't released yet, set `LIMU_FIXTURES` to a local pele-oracle's `out/`. When
    pele-oracle has released them, pin the new tag and its SHA-256 in `fixtures.toml`.
  - Compare numbers exactly. A difference in the last bit is a difference in the port.
- The fixture of a suite `x-render` holds the lines of its first `fixture.FullCases` cases
  and a digest of the lines of each case after them. Tests compare with
  `fixture.LoadDrawings` and `Drawings.Diff`. A test that reads Pele's lines through limu's code before comparing
  needs its suite to keep in full (`keep`) every line that reading changes, and the reading
  must change no other line. A reading may drop a kept line by reading it as "", where limu
  writes nothing in its place. To see which line differs from a digest, run
  `./scripts/oracle.sh --full <pele> <suite>` in pele-oracle, which writes the full lines
  into its `out/`, and run the test with `LIMU_FIXTURES` set to that folder.
- Matching Pele to the last bit is how the port is checked, not what limu is for. Go as far
  as porting the function JavaScript calls, as `internal/jsmath` ports V8's sine. Don't
  write code whose only use is to match a platform's library to the last bit, as copying
  the C library's `pow` would be. Where such a difference can't be avoided, note it as a
  difference of the platform and leave the cases it affects out of the comparison.
- The port follows Pele 1.13.0, commit 3a2f075. To follow a newer Pele, pin a release of
  pele-oracle written from it, set `fixture.Pinned` to it, and port what its diff changed.

## Releasing

- limu is released as a tag `v…` with a release on GitHub, and limumygo as a tag
  `limumygo/v…`, whose go.mod requires the release of limu it is built with.
- The website, [firede/limu-website](https://github.com/firede/limu-website), shows releases
  of limu and limumygo, not this repository's main branch. After a release, follow it there:
  require it in that repository's go.mod, as its README says, and change its documents for
  what the release changed. Its daily check fails until the site follows the latest release.
- A release's notes list what changed that the site describes, such as the API, the
  options, the types limu reads and the Pele it follows, so that following it misses none.

## Writing

Comments and documents are plain and exact. Say what a thing does and why, in full
sentences, without selling it. In documents, write short, natural sentences, and avoid
semicolons and lists led by a colon in running prose. Commit messages say what changed, in
the imperative.
