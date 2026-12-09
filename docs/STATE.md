# Project state

## Verification pass (2026-12-08, GTG next-r11 context)

- Hot-loop allocations (GTG AES-256-IGE caller-buffer form): 0 B/op and
  0 allocs/op across 6 repetitions of BenchmarkIGEEncrypt1MiB and
  BenchmarkIGEDecrypt1MiB (-benchtime=200ms -count=6) on the delivery
  host (Linux amd64, 2 visible threads). The comparator-paired form
  allocates fresh output buffers per iteration by design; the
  caller-buffer form is the zero-allocation path.
- Process-local worker memory accounting: suite worker summaries derive
  the measured working set from the report's own samples (largest GTG
  AES-256-IGE size at that worker level x (workers+2), plus an 8..32 MiB
  bounded eviction allowance) and check it against
  Environment.MemoryBytes (/proc/meminfo MemTotal). A series is marked
  unreliable when visible CPUs are fewer than workers or available memory
  is below two times the estimate. Unit checks TestWorkerMemoryCredibility
  and TestWorkerThroughputUses* pass (count=5); integration with the
  real binary verified via `suite --reduced --no-python` (smoke-only,
  see below).
- Cancellation (context + SIGINT): a run stops at the next retained
  sample; partial JSON/Markdown/CSV are written and the exact
  `--resume` command is printed. Verified with the real binary, twice:
  interrupted a full run at 25s (110 samples retained), resumed,
  interrupted again at 10s (158 samples retained, resume_count=1). Unit
  coverage TestRunResume passes at count=5. Suite tasks are not
  context-aware between tasks; interrupting the binary mid-task loses at
  most the running task and the manifest is rewritten after every
  completed task.
- `suite --reduced --no-python` was launched as a smoke execution of
  the real binary on this host (one fast report, one full report, worker
  levels 1 and 2). Outcome: fast-01 completed and `gtg-bench verify
  /tmp/a4-suite/fast-01` PASSes (reports=1 legacy=0); full-01 did not
  complete within the session (host extremely slow and shared; partial
  report 1.7 MB and growing at stop time); worker tasks were never
  reached. The reduced suite was then stopped by the operator. It is not
  a performance claim; it cannot substitute for the 20-fast/five-repetition
  production protocol and says nothing about Ryzen, Zen 4, native
  Windows, or bare metal.
- `gtg-bench verify` on the interrupted full run directory FAILS the
  sample-count check, as expected: a partial v2 report is resumable but
  not a valid report. Resume works (158 retained samples, resume_count=1).
- `go test ./...` clean; `go vet` clean. This pass changed no code.


## Next client-layer benchmark program

- Active branch: `next`, based on public GTG-bench `main` at `e5f0a294b71086472591d98cd5f81b9c9d70f15a`.
- GTG dependency baseline: public `github.com/i-execute/GTG v0.1.0`, resolved through the module proxy without a local replacement.
- Current execution host: Linux amd64, Intel Xeon Processor at 2.60 GHz, two visible logical CPUs, KVM virtualization, Go 1.27.4 and Python 3.13.18. It is not the requested Windows Ryzen target. No Windows or Zen 4 measurement claim may be made from this host.
- This repository may name public comparison libraries. The GTG repository must not contain comparison-library names or materials.
- Credentials remain environment-only. They must not be written into sources, reports, raw samples, cache markers, commits, release assets, or CI configuration.

## Baseline present before next work

- The terminal application supports GTG and optional Python comparator qualification, paired AES-IGE runs, raw CSV/JSON/Markdown export, local cache setup, verified release launchers, and release packaging scripts.
- The release protocol is versioned for `v0.1.0`; public release assets must be checked separately from source work.
- The current UI is menu-based but lacks the requested arrow-key selection, detailed system screen, resumable full execution, timer-resolution calibration, operation matrix, and explicit multi-process comparator controls.

## Completed on next

- Added observed timer-resolution reporting and calibration. The 16-byte and 64-byte AES-IGE and MTProto cases now increase their retained iteration count until their timing interval is meaningful relative to the clock; no observation is discarded.
- Extended environment reporting with available CPU frequency, total memory, timer resolution, AES indication, virtualization, power, and load. Missing platform data is recorded as zero or unavailable rather than inferred.
- Added GTG-only bounded MTProto Seal/Open operation rows for every benchmark body size. These rows use the public MTProto core API, are local samples only, and are never cross-library rankings.
- Added Markdown operation-row summaries and CSV/JSON operation labels, plus unit coverage for timer calibration and Seal/Open execution.
- Added context cancellation, atomic partial JSON checkpoints, report-schema/mode validation, sample-key de-duplication, and `--resume` in-place continuation. The completion test proves canceled samples resume without duplicate keys.
- Corrected paired sample identity. Report format v2 stores `pair_target` in JSON and CSV, includes it in de-duplication, rebuilds paired ratios only within that target, and rejects legacy reports for resume. Regression anchors require 672 fast and 6,480 full samples when three qualified comparators are present.
- Added `--workers N` for GTG-only AES-IGE wall-clock worker groups. Each worker owns its own cipher state; total operations and worker count are retained in raw and Markdown output. Comparator pairs and MTProto operation rows deliberately remain single-worker-only.
- Linux amd64 KVM smoke runs with Python disabled completed for the normal and two-worker modes and emitted JSON, Markdown, and CSV reports. They are not comparator, Windows, native arm64, or Ryzen results.

## Report v2 and suite protocol

- Reports use `gtg-bench/v2`. Every `Sample` serializes `pair_target`; controls have an empty target with `baseline` or `mtproto` order and both sides of an external pair carry that comparator name.
- The raw identity is `(library, operation, direction, cache, size, round, position, order, workers, pair_target)`. Pair reconstruction and bootstrap intervals are target-local, keyed by size, direction, cache, and round.
- v1 reports and CSV files remain readable and untouched. They are marked pairing-not-guaranteed, excluded from paired Markdown tables, and refused for resume.
- `gtg-bench verify <directory-or-archive>` validates v2 provenance, sample counts, unique keys, pair completeness, raw JSON/CSV agreement, reconstructed ratios, and suite-manifest hashes. A CSV-only report is valid for raw reconstruction but necessarily has no report provenance payload.
- `gtg-bench suite --out <new-directory>` requires 20 or more fast reports, one full report, and five or more randomized repetitions per GTG worker level. It creates isolated directories, records hashes and environment warnings in a manifest, emits worker median/spread/efficiency summaries, and verifies the suite at completion. `--reduced` is explicitly smoke-only.
- Provenance records the benchmark commit/tool version, GTG tag, Go/Python/library versions and package source, compiler/flags, command, mode/environment, OS/kernel/architecture, virtualization/WSL, timing interval, and executable SHA-256. Virtualized or WSL reports carry a not-bare-metal warning.
- Windows timing uses `QueryPerformanceCounter` and `QueryPerformanceFrequency`; Windows-specific metadata is recorded when available, otherwise as `unavailable`. Linux validation cannot substitute for native Windows or Ryzen/Zen 4 evidence.

## Protocol checkpoint A

- Fast retained samples target at least 5 ms and are explicitly labeled approximate. Full retained samples target at least 100 ms and use 30 rounds per cell.
- The iteration calibration no longer imposes a fixed iteration ceiling. A retained measurement is retried with more iterations until it reaches the target or integer capacity is exhausted; below-target samples are marked duration-unqualified and paired verdicts become inconclusive.
- V2 reports now retain `rounds`, the fast approximation flag, per-sample duration target/qualification, output form, and iterations per worker. CSV preserves the same fields.
- Python comparisons use the GTG allocated-output form. Caller-buffer GTG samples are separate, visibly labeled non-comparable API-form data.
- With three qualified comparators, the current planned anchors are 720 fast samples and 26,100 full samples. The full expansion is deliberate: 30-round paired evidence and caller-buffer controls are retained rather than substituted by short runs.
- Worker throughput is `size × iterations_per_worker × workers / wall_clock_seconds`; worker series with fewer visible CPUs than workers or less than two times their estimated working set are marked unreliable.
- Duration verification fails nonzero, lists affected cells, and reports the sub-threshold sample share as a percentage.
- Added `gtg-bench kernels --gtg-dir <GTG-source> --out kernels.json`. It probes GTG dispatch variants and runs available pairs in 20 A/B/A/B rounds by default, then writes a complete interval table and JSON fastest-kernel selection keyed by CPU, direction, caller-buffer mode, and size.

## Delivery validation scope

1. Validate Linux behavior locally without making non-local performance claims.
2. Cross-build Windows amd64 and arm64; retain Windows-native execution as pending unless it is actually performed.
3. Check the PowerShell launcher is UTF-8 without BOM and uses PowerShell 5.1-compatible cmdlets; host-side execution remains pending when no PowerShell runtime is present.
4. Generate and verify the required `reports-v2` suite, then package source and reports without publishing or pushing.

## Resume and cancellation

- `--resume path/to/report.json` resumes a schema- and mode-compatible partial report in place. Existing raw sample keys are retained and skipped; new output is checkpointed after each retained sample.
- Ctrl-C is routed through the Go context. The active operation is allowed to return, after which JSON, Markdown, and CSV partial reports are written and the terminal prints the exact resume command.
- Unit coverage cancels a run after the first retained sample and verifies that a resumed run completes without duplicate sample keys. A local CLI resume of a completed GTG-only report was also exercised; it retained its samples and recorded the resume count.


## Delivery checkpoint F

- A production GTG-only suite completed at the current protocol: 20 fast reports, one 30-round full report, and five worker repetitions at one and two workers. Its verifier passed with `reports=31 legacy=0`. Virtualization, host-load, and worker-spread warnings remain retained rather than suppressed.
- `gtg-bench kernels` completed 20 A/B/A/B rounds per available pair against the current GTG source checkout and wrote a CPU-keyed JSON/table result. It is an Intel KVM result only, not a Zen 4, Windows, or bare-metal claim.
- Final Linux validation with Go 1.27.4 and `GOGC=20` passed package tests, vet, assembly-declaration vet, race, four cross-build targets, shell syntax, PowerShell UTF-8-without-BOM static checks, `git fsck --full`, diff checks, and author/committer verification. Native PowerShell execution remains unavailable on this Linux host.

## Required verification before delivery

```text
go test ./...
go vet ./...
GOGC=20 go test -race -p 1 ./...
bash -n scripts/run.sh scripts/build-release.sh scripts/evaluate-build.sh
```

Cross-build, TUI pseudoterminal, Python harness, launcher, static scan, and release-manifest checks are updated as scope changes.

## next-r11 — Squash to v0.0.1 prototype baseline (2026-12-08)

Owner directive (same as GTG): delete every branch except `main`, squash
everything into one commit, version 0.0.1 as a prototype, code-only repo.

- bench version identifier set to `0.0.1-dev` (cmd/gtg-bench/main.go);
  artifact/VERSION examples in docs use 0.0.1.
- GTG base dependency intentionally stays `github.com/i-execute/GTG
  v0.1.0` resolved via the public Go module proxy cache (the upstream tag
  was removed in GTG's squash; proxy retains previously published
  versions). Docs corrected to state this instead of claiming an immutable
  upstream tag.
- Tree: no binaries/archives tracked; shell scripts, YAML workflows,
  Markdown docs, Go code only.
- Squash: orphan single commit on `main`; all other branches deleted
  (local & origin); reflog expired; `git gc --prune=now`. `main` = 1 commit.
