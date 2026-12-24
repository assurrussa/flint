# Development check timings

Use `make check-fast` during development, `make check` at completion and
`make verify-release` before release. A warm run means the inputs have not
changed since the last pass. Changing a widely imported Go type or upgrading
a compiler can still require a large rebuild.

## Measurements for RC.3

These observations used macOS arm64, Go 1.27.5 and Node 24.22.1. The comparison
used the previous runner at `ffabac7d` and the new runners in this series.
Each sample used an exported tree, installed dependencies and a disposable
Go build cache. Cold runs started with no compiler cache, TypeScript build
info or UI success stamp. The previous runner required prebuilt archives.
The new tree contained no client bundles, SDKs or Starter web build.
Concurrent load varied, so measure again on the machine you use.

| Work | Previous | Current |
| --- | ---: | ---: |
| First Go half, including compilation | 392.67 s | 198.19 s |
| First UI half | 7.35 s | 6.94 s |
| Warm Go half | 11.83 s | 2.62 s |
| Warm UI half | 2.52 s | 0.41 s |
| Three unchanged runs of the combined command | 13.67, 16.43, 21.75 s | 2.44, 2.50, 2.49 s |

The previous fast command ran release regressions and sequential Go processes
for a fixed list of 79 cases. The fast Go run covered 445 top-level tests
in 11 modules. The original count of 456 included 11 groups with every
leaf skipped. For example, both clients in `TestSiteAccess` need an HTTP
server and run in the full suite. The fast UI run covered 541 tests from
70 files. It ran the Node tests in
one process alongside incremental type checking. A warm UI rerun hashed its
inputs and reused only a successful result. Full checks still rebuild the
SDK and exercise the four packaged suites.

In a separate experiment the compiler spent over 160 seconds on
`internal/laravelmodel_test` alone. Starting an already built test binary
with no selected cases took about 40 ms after warmup. Across 20 small
in-process fixtures the median Laravel and Flint setup took 2.43 ms, SQLite
ping 0.30 ms, the minimal migration command 0.27 ms, table setup and seed
0.04 ms, and HTTP plus assertions 0.85 ms. Full application migrations,
real sockets, separate databases and worker restarts have different costs.

## Repeating the measurements

Measure each half with `time make check-fast-go` and `time make check-fast-ui`.
Repeat `time make check-fast` three times without changes. Use a disposable
export and private build cache for an intentional cold comparison. Leave the
shared caches intact. For fixture timings run the focused
`go test -v -count=10 -run '^TestInProcessApplicationsAreIsolated$' .` command.

The development matrix writes `check-common-timings.json` when given an
external `FLINT_REPORT_DIR`. The release matrix records its stages in
`check-all.json` and overall time in `verify.json`. Compare elapsed time and
stage overlap. Adding durations of concurrent stages overstates wall time.
