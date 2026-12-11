#!/usr/bin/env bash
set -euo pipefail

BASE="$(cd "$(dirname "$0")" && pwd)"
GO_DIR="$BASE/go"
BIN_DIR="$BASE/bin"
RS_DIR="$BASE/rs"
PY_DIR="$BASE/py"

echo "=== Building Go benchmarks ==="
mkdir -p "$BIN_DIR"
(cd "$GO_DIR" && CGO_ENABLED=0 go build -o "$BIN_DIR/mockserver" ./mockserver && CGO_ENABLED=0 go build -o "$BIN_DIR/gtgbench" ./gtgbench)

echo "=== Building Rust benchmarks (--release) ==="
(cd "$RS_DIR" && cargo build --release)

PY_BIN="$PY_DIR/.venv/bin/python"
if [ ! -x "$PY_BIN" ]; then
  echo "=== Preparing Python venv ==="
  if command -v uv >/dev/null 2>&1; then
    uv venv "$PY_DIR/.venv" --python 3.12
    uv pip install --python "$PY_BIN" -r "$PY_DIR/requirements.txt"
  else
    python3 -m venv "$PY_DIR/.venv"
    "$PY_BIN" -m pip install -r "$PY_DIR/requirements.txt"
  fi
fi

MOCK_LOG=$(mktemp)
"$BIN_DIR/mockserver" -addr 127.0.0.1:0 >"$MOCK_LOG" &
MOCK_PID=$!
cleanup() {
  kill "$MOCK_PID" 2>/dev/null || true
  rm -f "$MOCK_LOG"
}
trap cleanup EXIT

URL=""
for _ in $(seq 1 50); do
  if grep -q '^READY ' "$MOCK_LOG" 2>/dev/null; then
    URL=$(sed -n 's/^READY //p' "$MOCK_LOG" | head -n 1)
    break
  fi
  sleep 0.1
done
if [ -z "$URL" ]; then
  echo "mockserver failed to start" >&2
  exit 1
fi
echo "MOCK SERVER: $URL"

echo "=== TRACK A: BOT API (GTG) ==="
"$BIN_DIR/gtgbench" -mode botapi -url "$URL"
"$BIN_DIR/gtgbench" -mode botapi-typed -url "$URL"

echo "=== TRACK A: BOT API (Rust teloxide) ==="
"$RS_DIR/target/release/rsbench" --mode botapi --url "$URL"

echo "=== TRACK A: BOT API (Python aiogram) ==="
"$PY_BIN" "$PY_DIR/bench_aiogram.py" --mode botapi --url "$URL"

kill "$MOCK_PID" 2>/dev/null || true

echo "=== TRACK B: MTPROTO 2.0 + TL (GTG) ==="
"$BIN_DIR/gtgbench" -mode mtproto
"$BIN_DIR/gtgbench" -mode mtproto-reuse
"$BIN_DIR/gtgbench" -mode mtproto-rotated

echo "=== TRACK B: MTPROTO 2.0 + TL (Rust grammers) ==="
"$RS_DIR/target/release/rsbench" --mode mtproto

echo "=== TRACK B: MTPROTO 2.0 + TL (Python kurigram + tgcrypto) ==="
"$PY_BIN" "$PY_DIR/bench_kurigram.py"
