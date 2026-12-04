# Developing yaegi v2

How the repository is organized, how to build and test it, what CI runs,
and how yaegi v2 follows new Go releases.

## Layout

The root module (`github.com/traefik/yaegi/v2`) holds the library, its
command, its generators and its tests. The comparison and study tools,
which need yaegi v0, are a separate module in `compare/`: they are not part
of what `go get` downloads.

| Path | Content |
|---|---|
| `host/` | the entry point of a host that loads plugins it does not trust: the safe options (`Options`), their check (`Check`) and `Load`; it imports the AOT copies |
| `vm/` | the VM library: loader, compiler, executor, native boundary, VM reflect, reflect twin, AOT runtime, plugin API (`plugin.go`), guard rails |
| `cmd/yaegi/` | the command: run a Go main package, `-e`, `-i` |
| `stdtypes/`, `cmd/stdexport/` | standard library types (gc export data) and the sources of a few standard packages, embedded per platform so that code loads without a toolchain; their generator (`go generate ./stdtypes`) |
| `stdsyms/`, `cmd/stdsyms/` | native symbol table of the standard library for the Go release of the host; its generator (`go generate ./stdsyms`) and the extractor it uses (`internal/extract`, derived from yaegi v0). `stdsyms/sideeffect`: the tables of expvar, net/http/pprof and testing/quick, whose init changes the host |
| `vreflect/` | facade of the reflect twin: the API of `reflect`, imported by AOT copies in its place |
| `cmd/aotgen/`, `aot/`, `natsyms/` | AOT generator; the generated copies (standard library and third-party, each with its license) and the native symbol tables of non-standard packages; one tree per Go release, `aot/go1_NN/` with its `REPORT.txt`, and `aot/all` |
| `cmd/aotcheck/`, `testdata/aot/` | AOT test programs, run in native, interpreted and AOT modes against `go run` |
| `cmd/aotgosrc/`, `internal/gosources/` | the manifest of the Go sources of the AOT copies, per Go patch release |
| `cmd/hostgraph/`, `testdata/hostgraph/` | checks that the AOT copies fit the module graph of Traefik |
| `cmd/boundaryscan/`, `internal/boundary/`, `testdata/boundary/` | the inventory of the native boundary of the standard library ([BOUNDARY.md](BOUNDARY.md)) and its probes |
| `cmd/stdtests/` | the external tests of standard library packages, run natively, in VM mode and in AOT mode |
| `cmd/runtests/` | the conformance runner over the yaegi v0 test programs, and the Go tests that compare `testdata/` with `go run` |
| `cmd/loadtime/`, `cmd/loadmem/` | plugin load times; heap, RSS and request times of one plugin |
| `cmd/progen/`, `internal/progen/` | random programs compared with Go |
| `cmd/stdscan/`, `cmd/reflscan/` | what interpreting the standard library from source requires; reflect API used by packages |
| `testdata/` | programs compared byte for byte with `go run`; `testdata/modes/` is the reflect battery |
| `tests/yaegi/` | the conformance programs and API tests of yaegi v0, with provenance (`MANIFEST.tsv`) |
| `plugins/` | small Traefik-like plugins used by tests and benchmarks |
| `compare/` | separate module: the Traefik plugin catalog harness (`catalog/`), the GOROOT test suite (`gotestdir/`), benchmarks against native and yaegi v0 (`bench/`), the study of programs under yaegi v0 and v2 (`yaegi/`), larger plugins (`complex/`) |
| `docs/` | architecture and reference documents, measured results |
| `scripts/` | setup, AOT generation driver, test importer |

## Build, run, test

The tools run offline (`cmd/runtests` and `cmd/aotcheck` force
`GOPROXY=off`). Fill the module cache once with `scripts/setup.sh` (it needs
the network), then work with `GOFLAGS=-mod=readonly GOPROXY=off
GOSUMDB=off`. `go.mod` and `go.sum` (root and `compare/`) are tidy, so
`-mod=readonly` (the CI setting) works offline.

```bash
sh scripts/setup.sh                                           # once: modules, build, vet
go build ./... && go vet ./...
go run ./cmd/yaegi testdata/fib.go                            # VM mode
go run ./cmd/yaegi -aot testdata/aot/json.go                  # AOT mode
go run ./cmd/yaegi -mode encoding/json=aot testdata/aot/json.go # one package in AOT mode
go run ./cmd/yaegi -src slices,maps,iter testdata/g3.go       # interpret these std packages from source
go run ./cmd/yaegi -stats -budget 1000000 testdata/loop.go    # timings; execution budget
go run ./cmd/yaegi -restricted testdata/fib.go                # Traefik plugin restrictions
sh scripts/aotgen.sh                                          # regenerate aot/ and natsyms/
go run ./cmd/aotcheck -v                                      # AOT programs in every mode against go run
go run ./cmd/boundaryscan                                     # inventory of the native boundary
testdata/modes/check.sh                                       # reflect battery: no new silent difference

go test ./...                                     # testdata vs go run, conformance sample, AOT checks
YAEGI_CONFORMANCE=1 go test ./cmd/runtests        # whole conformance suite, regressions vs docs/conformance
go run ./cmd/runtests                             # full conformance run
go run ./cmd/stdtests                             # standard library tests: native, VM, AOT
go test -run 'TestGoCompare/collections/' ./cmd/runtests        # one area of testdata/gocompare, every mode
YAEGI_PROGEN_N=2000 go test -run TestGeneratedPrograms ./cmd/runtests # 2000 random programs vs go
go run ./cmd/progen -seed 42                      # the random program of a seed

cd compare && go test ./...                       # the comparison module
cd compare && go run ./catalog/run -j 4           # Traefik plugin catalog (compare/catalog/README.md)
compare/bench/run.sh final                        # benchmarks against native and yaegi v0
```

Environment variables of the VM: `VM_OPT=none` (or `-pool,-tuple,...`)
turns off optimizations, `VM_TRACE=1` prints the Go stacks of VM panics,
`VM_PROFILE=1` turns on the instruction profile.

**Tests that compare with Go.** Most tests run a program with `go` and
with yaegi v2 and compare the outputs: a change that makes the VM differ
from Go fails them.

- `testdata/*.go` (`TestTestdata`): the regression tests of past fixes;
- `testdata/gocompare/<area>/*.go` (`TestGoCompare`): programs by area of
  the language and of the standard library, each run in every mode
  (default, `-aot`, `-opaque`, `-restricted`); a new file is a new test
  (rules in `testdata/gocompare/README.md`);
- random programs (`TestGeneratedPrograms`, `internal/progen`): arithmetic,
  conversions, shifts, panics, strings, and the value model (copies,
  pointers, aliasing, methods, interfaces). Pull requests run 40 fixed
  seeds; the nightly job "differential" runs 2000 new seeds;
- `testdata/aot/` (`cmd/aotcheck`), the reflect battery
  (`testdata/modes/check.sh`), the GOROOT test suite (`compare/gotestdir`)
  and the conformance suite (`cmd/runtests`).

**Options for tests and studies.** `Options.Src` (`yaegi -src`) interprets
standard library packages from source (needs the Go toolchain; correct but
slow). `Options.OpaqueAny` (`yaegi -opaque`, implied by `-aot`) passes
interpreted values to native `any` parameters as opaque handles.
`Options.GoList` loads with `go list` instead of the embedded data.

**32-bit.** The VM runs code for the platform it was built for. To try a
32-bit VM on an amd64 Linux machine:
`GOARCH=386 go build -o yaegi386 ./cmd/yaegi && ./yaegi386 testdata/intsize.go`.

## CI

`.github/workflows/ci.yml` runs on each pull request and every night. Each
pull request runs the gate: linux/amd64 with Go N and N-1 (`go mod
verify`, `go mod tidy -diff`, gofmt, vet and all tests but `cmd/runtests`,
for the root module and `compare/`), the tests on linux/386 when the pull
request changes code that runs on 32-bit (two shards, one of them
`cmd/runtests`), the generated data, build and vet of the 32-bit
platforms, govulncheck and staticcheck. The nightly run also runs:

- linux/arm64, macOS arm64, Windows amd64, and linux/arm and linux/s390x
  under qemu-user;
- `go build` and `go vet` for every platform of `gorelease.Platforms`;
- `go test -race` in five shards (`scripts/race-shards.sh`): `vm`,
  `vreflect`, and the hosts (`host`, `internal/pluginhost` and
  `compare/catalog/vmhost`);
- the GOROOT test suite (`compare/gotestdir/gate.sh`): no test of the
  frozen pass list may stop passing;
- the standard library tests (`cmd/stdtests -check`) and the reflect
  battery (`testdata/modes/check.sh`);
- "next Go": the newest release candidate, the latest Go release and Go
  tip regenerate the generated data and run the checks of a port;
- "Go patch releases": the manifest of the Go sources of the AOT copies
  must be up to date.

The label `ci:full` on a pull request, or a run by hand, runs every job.
GitHub runs scheduled workflows on the default branch only. Actions are
pinned by commit SHA.

## Following a new Go release

Yaegi v2 supports two Go releases, N-1 and N. To follow a new release N+1:

1. Add it to `Window` in `internal/gorelease` and drop the oldest release.
   Set the `go` line of `go.mod` to the new oldest release (and update
   `golang.org/x/tools` if needed).
2. With the toolchain of N+1: `go generate ./stdtypes ./stdsyms ./vm`.
   Each run writes the files of its release and removes those of the
   releases outside the window.
3. With the same toolchain: `sh scripts/aotgen.sh` (AOT copies in
   `aot/go1_NN/` and `aot/all/go1_NN.go`).
4. Handle new SSA instructions in the VM, if any (`vm/compile.go`):
   `TestSSAInstructionsHandled` and `TestCompileCorpus` find them, and
   `TestRuntimeCouplings` fails when a start-up probe of a runtime internal
   fails. Behaviors of the standard
   library that changed go in `vm/release_go1NN.go`.
5. `go test ./...` with both toolchains, and `go run ./cmd/runtests`: no
   conformance regression.
6. Set `GO_VERSION` and `GO_VERSION_PREV` in `.github/workflows/ci.yml`.

The generated data has the build constraint of its release, so a build
only takes the data of its own release. `stdtypes`, `stdsyms` and `aot/all`
each have a `release_guard.go` that only builds with a release outside the
window and does not compile, with a message that says what to regenerate.
`TestSupportWindow` checks that `go.mod`, the build guards, the generated
data and the CI workflow agree on the window.

## Go patch releases

The AOT copies are copies of the sources of one Go patch release. A host
built with a newer patch release gets the security fixes in its native
standard library, not in the copies. In AOT mode, `vm.Load` compares the
version of the copies (`vm.AOTGoVersions()`) with the version of the host:

- **Same or older patch release than the copies**: AOT mode.
- **Newer patch release, same sources**: AOT mode. The manifest
  `aot/all/gosources.txt` has the hash of the sources of each copied
  package for each patch release; when none changed, no regeneration is
  needed.
- **Newer patch release, changed sources, or unknown version**: `vm.Load`
  refuses AOT mode, unless the host sets `Options.StaleAOTFallback` (the
  load goes on in VM mode, and `Plugin.Notes` says so) or
  `Options.AllowStaleAOT` (the old copies run; for an urgent release only).

`sh scripts/aotgen.sh` writes the manifest entry of the Go version it runs
with, and `go run ./cmd/aotgosrc -update` adds the newer patch releases
from the Go module proxy. When a patch release changed a copied package,
regenerate the copies with it.

A host such as Traefik should pin the full Go patch release it builds
with, move it together with yaegi v2, call `vm.CheckAOT(false)` in a test
of its release CI, and load with `StaleAOTFallback`.

Each Go release is supported with its default `GOEXPERIMENT`: a build that
flips `jsonv2` stops, since the generated data is for the default.

## AOT copies

`cmd/aotgen` copies a library and rewrites its use of `reflect` against the
reflect twin (`vreflect`). `scripts/aotgen.sh` builds it and runs it on the
targets of yaegi v2 (the list is in the script), offline, with the `go`
command in use:

```bash
sh scripts/aotgen.sh                  # aot/go1_NN/, aot/go1_NN/REPORT.txt and natsyms/ for the release of the go command
go build -o bin/aotgen ./cmd/aotgen
bin/aotgen [flags] importpath...      # other targets
```

Run the script once with the toolchain of each Go release of the window.
To add a library: have it in `go.mod` and in the module cache, add its
target to the script, write `testdata/aot/<name>.go` (a `package main` with
`//aot:lib <import path>`), and read its block in `aot/go1_NN/REPORT.txt`.

| Flag | Default | Role |
|---|---|---|
| `-o` | `aot` | directory of the AOT copies |
| `-native-out` | `natsyms` | directory of the native symbol tables of the non-standard targets |
| `-native` | `true` | also generate these native tables |
| `-report` | `<o>/REPORT.txt` | report per package |
| `-keep` | | packages kept native even if they use reflect |
| `-allow-fail` | | targets allowed not to build (aotgen fails when another one does not) |
| `-nobuild` | `false` | do not build the copies |
| `-clean` | `true` | empty the output directories first |

**Build variants.** A copy has the files that the build of the generation
selects (`GOOS`, `GOARCH`, `GOEXPERIMENT`). When the source package has
files for other builds that aotgen cannot copy, it writes
`aotgen_guard.go`: it has the constraint of these builds and does not
compile there, with a message that names the missing files. To fix it, run
`scripts/aotgen.sh` with the `GOOS`, `GOARCH` and `GOEXPERIMENT` of the
build that failed. The copies of `encoding/json` have such a guard for the
non-default value of `jsonv2`.

**Version check of the non-standard copies.** A copy of a third-party
library comes from one version: the one in the `go.mod` of yaegi v2. A
plugin may vendor another version or a fork. aotgen records in each
registration the module, its version and a hash of the sources the copy
stands for. At load, a package keeps its copy only when the plugin has the
same module at exactly the same version, not replaced, with the same
sources (`vm/aotsource.go`). Otherwise the package is interpreted from the
sources of the plugin, and `Machine.AOTFallback` gives the reason.
`TestAOTFallback` (`cmd/aotcheck`) runs the programs of `testdata/aot/`
this way.

**Copies in the module graph of a host.** A copy often keeps packages of
its own module native. When a host requires a newer version of that module,
Go builds these native packages at the version of the host, and the copy
can stop compiling. `cmd/hostgraph` checks this against a snapshot of the
`go.mod` of Traefik (`testdata/hostgraph/`):

```bash
go run ./cmd/hostgraph                # offline, also run by go test
go run ./cmd/hostgraph -build         # network: builds aot/all with the requirements of the snapshot
go run ./cmd/hostgraph -update        # network: refreshes the snapshot from traefik/traefik
go run ./cmd/hostgraph -hostversions  # offline: the module@version that the snapshot requires higher
```

To fix a failure: `go get module@version` in yaegi v2, then
`sh scripts/aotgen.sh` with each Go release of the window.
