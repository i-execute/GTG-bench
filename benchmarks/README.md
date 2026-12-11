# GTG Cross-Language Benchmarks

Reproducible loopback benchmark suite comparing **GTG (Go)** against **Rust (`teloxide`, `grammers`)** and **Python (`aiogram`, `kurigram` + `tgcrypto`)** across both Telegram protocols:

- **Track A — Bot API (HTTP/JSON)**: shared local HTTP/1.1 Keep-Alive loopback server (`benchmarks/go/mockserver`) measuring cold start (`getMe`), sequential `sendMessage`, 32-worker concurrent `sendMessage`, end-to-end `getUpdates → Router/Dispatcher → sendMessage` (1,000 updates), and process memory.
- **Track B — MTProto 2.0 + TL**: MTProto 2.0 AES-256-IGE + SHA-256 `msg_key` encrypt+decrypt round-trip (64 B, 4 KiB, 512 KiB), binary TL encode+decode (`messages.sendMessage`, `upload.saveBigFilePart`), full wire pipeline, and process memory.

## Prerequisites

- Go 1.27+ (builds as an isolated module via `benchmarks/go/go.mod`, zero dependencies added to root `go.mod`)
- Rust + Cargo (`--release`)
- Python 3.12 + `uv` (or `venv`/`pip`)

## Run

Windows (PowerShell):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File benchmarks/run_all.ps1
```

Linux / macOS:

```sh
bash benchmarks/run_all.sh
```

The Go driver prints two Bot API workloads. `botapi` keeps the raw JSON result and `botapi-typed` also decodes each successful send into a `botapi.Message`. Teloxide decodes a typed response. The Go MTProto modes cover fresh output and objects (`mtproto`), reusable buffer and arena (`mtproto-reuse`), and rotating 16 distinct `auth_key`s with split `Seal`/`Open` timing across 64 B, 4 KiB, 64 KiB, and 512 KiB payloads (`mtproto-rotated`). Both TL modes borrow decoded byte and string fields from the wire input. The Rust TL decoder produces owned values.

On Windows the Go driver records peak working set and the Rust driver samples current resident memory at the end of each run. See the [benchmark report](../docs/BENCHMARKS.md) for the workloads, hardware and measured results.
