# GTG-bench

A local, cross-platform AES-256-IGE comparison lab for [GTG](https://github.com/i-execute/GTG), GoyGram, TgCrypto, and cryptg. It is an independent MIT-licensed repository. It does not send telemetry, upload results, use credentials, or modify GTG.

## Launch

Linux and macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/i-execute/GTG-bench/main/scripts/run.sh | bash
```

Windows PowerShell:

```powershell
irm https://raw.githubusercontent.com/i-execute/GTG-bench/main/scripts/run.ps1 | iex
```

Both launchers preview every download and ask before downloading. Linux/macOS accepts `-y` with `curl -fsSL https://raw.githubusercontent.com/i-execute/GTG-bench/main/scripts/run.sh | bash -s -- -y`. Cleanup is `curl -fsSL https://raw.githubusercontent.com/i-execute/GTG-bench/main/scripts/run.sh | bash -s -- --clean`; on Windows, save the launcher and run `iwr https://raw.githubusercontent.com/i-execute/GTG-bench/main/scripts/run.ps1 -OutFile run.ps1; .\run.ps1 -clean`. The cache is user-local: `$XDG_CACHE_HOME/gtg-bench` or `~/.cache/gtg-bench` on Linux, `~/Library/Caches/gtg-bench` on macOS, and `%LOCALAPPDATA%\gtg-bench` on Windows.

Launchers obtain `SHA256SUMS`, verify the chosen archive before extracting it, and do not require administrator access. If a verified prebuilt binary cannot be obtained, they try the verified source bundles for this release and build locally with Go. A source fallback requires Go and the source bundles published next to `SHA256SUMS`.

## Local build

The module requires `github.com/i-execute/GTG v0.1.0`, resolved through the public Go module proxy cache (the upstream `v0.1.0` git tag was removed during the 2026-12-08 single-commit baseline cleanup in GTG; the proxy retains previously published versions). There is no local `replace` directive. To benchmark against the GTG v0.0.1 prototype, bump the `require` once `v0.0.1` is tagged upstream, or use `go.work` locally (never committed).

```sh
git clone https://github.com/i-execute/GTG-bench.git GTG-bench
cd GTG-bench
go test ./...
go run ./cmd/gtg-bench --fast
```

Useful invocations:

```sh
go run ./cmd/gtg-bench --fast
go run ./cmd/gtg-bench --full
go run ./cmd/gtg-bench --fast --no-python --plain
go run ./cmd/gtg-bench --env
go run ./cmd/gtg-bench --clean
go run ./cmd/gtg-bench --resume reports/previous/report.json
go run ./cmd/gtg-bench --fast --workers 2 --no-python
go run ./cmd/gtg-bench verify reports/previous
go run ./cmd/gtg-bench suite --out reports-v2
go run ./cmd/gtg-bench kernels --gtg-dir ../GTG --out kernels.json
```

`--fast` is a focused, hot-cache smoke comparison through 1 MiB and adds GTG MTProto Seal/Open samples at the same body sizes. `--full` covers 16 B through 64 MiB with both hot and cold cache conditions for AES-IGE and adds GTG MTProto Seal/Open samples. Every run writes `report.json`, `report.md`, and raw `samples.csv` to a timestamped `reports/` directory unless output paths are supplied. Every sample serializes `pair_target`: controls have an explicitly empty target and `baseline` or `mtproto` order, while both sides of an external comparison carry the comparator name. Each comparator gets an independent ABBA/BAAB series, so raw pair ratios can be reconstructed without cross-target reuse. Press Ctrl-C to stop after the active measurement: a partial JSON report is saved. Resume it in place with `--resume`; completed raw samples are retained and not repeated. Legacy reports without `pair_target` remain readable, are marked pairing-not-guaranteed, cannot be resumed, and are excluded from paired summaries.

`gtg-bench verify <directory-or-archive>` validates v2 format/provenance, planned sample counts, complete target-specific pairs, unique raw identities, manifest hashes, and JSON/CSV reconstruction agreement. A duration violation fails verification and identifies affected cells together with the sub-threshold share. It accepts a raw `samples.csv` with no JSON report for reconstruction checks; CSV alone has no provenance payload, so that limitation is reported as a warning. `gtg-bench suite --out <new-directory>` runs the production protocol in isolated subdirectories: 20 fast reports, one full report, and randomized five-repetition GTG worker levels. It refuses a nonempty new output directory, writes a resumable manifest with SHA-256 file hashes, then verifies the full suite. Worker summaries mark a series unreliable when it exceeds visible CPUs or lacks two times the measured working-set memory estimate. `--reduced` is explicitly a smoke-only protocol and does not support performance conclusions.

`gtg-bench kernels --gtg-dir <GTG-source> --out kernels.json` runs the selected GTG source checkout rather than changing it. It probes the pure-Go, AES-NI reference, and AES-NI folded dispatch paths, then measures available candidates in 20 A/B/A/B rounds by default. The JSON report records raw-count summaries, empirical 95% intervals, CPU metadata, and the fastest kernel per direction, caller-buffer form, and size. Use it on the intended machine to obtain target-local selections; a reduced `--rounds 1 --benchtime 20ms` run is only a smoke check.

## Text screenshot

```text
╭──────────────────────────────────────────────────────────────────────╮
│  GTG-bench  AES-256-IGE local comparison lab                         │
╰──────────────────────────────────────────────────────────────────────╯
  linux/amd64  ·  2 CPUs  ·  AES instructions reported

  1  Fast comparison     AES-256-IGE plus MTProto Seal/Open
  2  Full comparison     16 B to 64 MiB, paired hot and cold AES
  3  Environment         CPU, timer, load, power, virtualization
  q  Quit
```

## Method

Before timing, GTG encrypts a deterministic AES-256-IGE vector with a 32-byte key and 32-byte IV. Each Python comparator must produce ciphertext and reverse-decryption output whose SHA-256 values match GTG's complete expected buffers; this avoids copying huge qualification buffers over the harness pipe. The check is repeated at every scheduled size before the first timed sample. A failing or unavailable comparator is marked non-comparable and is never ranked.

The compared public calls use `bytes` input and the public AES-256-IGE entry points documented in `requirements-manifest.json`:

- GTG: `ige.New`, then `Encrypt` or `Decrypt` into a caller-owned destination buffer.
- GoyGram 0.8.32: `goygram.ext.aes_ige_enc` and `aes_ige_dec`.
- TgCrypto 1.2.5: `tgcrypto.ige256_encrypt` and `ige256_decrypt`.
- cryptg 0.6.0: `cryptg.encrypt_ige` and `decrypt_ige`.

The Python harness is generated from a string embedded in the Go binary into a cache-local virtual environment. First use requires Python 3.9+ and creates an isolated virtual environment before installing the pinned packages. If Python is absent or setup fails, GTG-only measurements remain available and the report says why comparators are absent.

For every comparator, direction, cache mode, and size, paired rounds alternate `GTG, comparator, comparator, GTG` and `comparator, GTG, GTG, comparator`. All durations are preserved. The report forms one ratio per paired round as `GTG time / comparator time`, calculates a deterministic bootstrap 95% interval from the complete paired sample set, and does not discard observations. A row says **faster** only when the entire interval is below `0.97`, **slower** only when it is above `1.03`, and **parity** otherwise. Coefficient-of-variation and first-versus-last drift flags are descriptive; they never remove a sample or change that rule.

The terminal reports CPU, architecture, available CPU-frequency and memory metadata, timer resolution, AES acceleration indication, virtualization, power state, and load. Those properties are recorded with results because they can materially alter local timing. The 16-byte and 64-byte AES and MTProto cases calibrate their iteration count against the observed timer resolution before retained measurements begin, subject to the documented mode-specific iteration ceiling so one runtime cannot turn a suite into an unbounded job.

## Interpretation limits

A result is local to the machine, software versions, process state, and environment stored in that result file. It is not a general performance claim. The end-to-end public call cost intentionally includes each runtime's normal call and output behavior: GTG is timed from Go, while GoyGram, TgCrypto, and cryptg are timed inside CPython. Therefore tiny-message timing includes different Go and CPython call-boundary costs. For bulk analysis, compare the size-regression slope from raw observations rather than converting one short-call result directly into throughput.

GTG MTProto Seal/Open measurements cover the public bounded core primitive and are not compared to Python libraries. They are reported as local GTG operation rows, not cross-library rankings. `--workers N` with `N > 1` measures independent GTG AES-IGE workers as one wall-clock worker group, records total operation count and worker count, and disables Python comparator pairs. MTProto Seal/Open rows currently require the default single-worker mode. The harness does not test protocol integration, networking, Telegram compatibility, memory safety beyond the libraries' public calls, or production readiness. AES-256-IGE is unauthenticated; this is a benchmark, not a recommendation to design new protocols with IGE.

## Cross-language suite (Bot API + MTProto + TL)

In addition to the AES-256-IGE lab (`cmd/gtg-bench`), `benchmarks/` hosts the standalone cross-language loopback benchmark suite comparing GTG against Rust (`teloxide`, `grammers`) and Python (`aiogram`, `kurigram` + `tgcrypto`) across Bot API, binary TL, full MTProto 2.0 pipelines, and rotating multi-`auth_key` split `Seal`/`Open` workloads (`-mode mtproto-rotated`). See [benchmarks/README.md](benchmarks/README.md) for runner instructions and [docs/BENCHMARKS.md](docs/BENCHMARKS.md) for measured results.

## Releasing and removal

See `docs/RELEASE.md` for the exact publication procedure and `docs/BUILD.md` for build-configuration selection. To remove the tool, delete its user cache with the launcher `--clean` or remove the cache directory listed above. Delete generated `reports/` manually if desired. No service-side state exists because the tool has no telemetry.
