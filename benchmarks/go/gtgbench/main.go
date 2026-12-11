package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/i-execute/GTG/botapi"
	"github.com/i-execute/GTG/core"
	gtgruntime "github.com/i-execute/GTG/runtime"
	"github.com/i-execute/GTG/schema"
	"github.com/i-execute/GTG/tlpack"
)

func percentileMs(sorted []time.Duration, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	return float64(sorted[idx].Nanoseconds()) / 1e6
}

func resetServer(baseURL string) {
	resp, err := http.Post(baseURL+"/reset", "application/json", nil)
	if err == nil {
		_ = resp.Body.Close()
	}
}

func runBotAPI(baseURL string, mode string) map[string]any {
	tr := &http.Transport{
		MaxIdleConns:        128,
		MaxIdleConnsPerHost: 128,
		IdleConnTimeout:     60 * time.Second,
	}
	hc := &http.Client{Transport: tr, Timeout: 15 * time.Second}
	bot, err := botapi.New("123456:BENCHTOKEN", botapi.WithBaseURL(baseURL), botapi.WithHTTPClient(hc), botapi.WithRetry(0, 0))
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

	if mode == "cold" {
		t0 := time.Now()
		if _, err := bot.Call(ctx, "getMe", nil); err != nil {
			panic(err)
		}
		return map[string]any{
			"cold_getme_ms": float64(time.Since(t0).Nanoseconds()) / 1e6,
			"peak_rss_mib":  peakRSSMiB(),
		}
	}

	send := func(ctx context.Context, params botapi.Params) error {
		result, err := bot.Call(ctx, "sendMessage", params)
		if err != nil || mode != "botapi-typed" {
			return err
		}
		var message botapi.Message
		if err := result.Decode(&message); err != nil {
			return err
		}
		if message.MessageID <= 0 {
			return fmt.Errorf("invalid sendMessage result")
		}
		return nil
	}

	// 1. Sequential sendMessage (50 warmup + 500 timed)
	const seqN = 500
	for i := 0; i < 50; i++ {
		if err := send(ctx, botapi.Params{"chat_id": int64(424242), "text": "warmup"}); err != nil {
			panic(err)
		}
	}
	latSeq := make([]time.Duration, seqN)
	tSeqStart := time.Now()
	for i := 0; i < seqN; i++ {
		t0 := time.Now()
		if err := send(ctx, botapi.Params{"chat_id": int64(424242), "text": "hello benchmark message"}); err != nil {
			panic(err)
		}
		latSeq[i] = time.Since(t0)
	}
	seqElapsed := time.Since(tSeqStart)
	sort.Slice(latSeq, func(i, j int) bool { return latSeq[i] < latSeq[j] })

	// 2. Concurrent sendMessage (32 workers, 2000 total)
	const concWorkers = 32
	const concTotal = 2000
	latConc := make([]time.Duration, concTotal)
	var idx atomic.Int64
	var wg sync.WaitGroup
	tConcStart := time.Now()
	for w := 0; w < concWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(idx.Add(1) - 1)
				if i >= concTotal {
					return
				}
				t0 := time.Now()
				if err := send(ctx, botapi.Params{"chat_id": int64(424242), "text": "concurrent benchmark"}); err != nil {
					panic(err)
				}
				latConc[i] = time.Since(t0)
			}
		}()
	}
	wg.Wait()
	concElapsed := time.Since(tConcStart)
	sort.Slice(latConc, func(i, j int) bool { return latConc[i] < latConc[j] })

	// 3. End-to-End getUpdates (1000 updates in batches of 100) -> GTG runtime.Router -> sendMessage reply
	resetServer(baseURL)
	router := gtgruntime.NewRouter()
	dispCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var handled atomic.Int64
	_, err = router.Handle(0, 0, func(ctx context.Context, upd gtgruntime.Update) error {
		msg := upd.PrimaryMessage()
		if msg == nil {
			return nil
		}
		if err := send(ctx, botapi.Params{"chat_id": msg.Chat.ID, "text": msg.Text.String()}); err != nil {
			return err
		}
		if handled.Add(1) >= 1000 {
			cancel()
		}
		return nil
	}, gtgruntime.Type(gtgruntime.KindMessage))
	if err != nil {
		panic(err)
	}
	rc, err := gtgruntime.NewClient(
		gtgruntime.WithTransport(gtgruntime.TransportBotAPI),
		gtgruntime.WithBotAPI(bot),
		gtgruntime.WithRouter(router),
		gtgruntime.WithPolling(0, time.Second),
	)
	if err != nil {
		panic(err)
	}
	tDispStart := time.Now()
	if err := rc.Run(dispCtx); err != nil && !errors.Is(err, context.Canceled) {
		panic(err)
	}
	dispElapsed := time.Since(tDispStart)

	return map[string]any{
		"library":      fmt.Sprintf("GTG (%s %s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH),
		"mode":         mode,
		"seq_n":        seqN,
		"seq_rps":      float64(seqN) / seqElapsed.Seconds(),
		"seq_p50_ms":   percentileMs(latSeq, 0.50),
		"seq_p95_ms":   percentileMs(latSeq, 0.95),
		"seq_p99_ms":   percentileMs(latSeq, 0.99),
		"conc_workers": concWorkers,
		"conc_n":       concTotal,
		"conc_rps":     float64(concTotal) / concElapsed.Seconds(),
		"conc_p50_ms":  percentileMs(latConc, 0.50),
		"conc_p95_ms":  percentileMs(latConc, 0.95),
		"conc_p99_ms":  percentileMs(latConc, 0.99),
		"dispatch_n":   handled.Load(),
		"dispatch_ms":  float64(dispElapsed.Nanoseconds()) / 1e6,
		"dispatch_mps": float64(handled.Load()) / dispElapsed.Seconds(),
		"peak_rss_mib": peakRSSMiB(),
	}
}

func benchMTProtoCrypto(box *core.MTProto, payloadSize int, iters int) map[string]any {
	raw := make([]byte, payloadSize)
	_, _ = rand.Read(raw)
	buf := make([]byte, 0, 24+32+payloadSize+256)

	for i := 0; i < 10; i++ {
		pkt := buf[:24+32+payloadSize]
		copy(pkt[24+32:], raw)
		sealed, err := box.SealInPlace(pkt, core.ClientToServer)
		if err != nil {
			panic(err)
		}
		if _, err := box.OpenInPlace(sealed, core.ClientToServer); err != nil {
			panic(err)
		}
	}

	t0 := time.Now()
	for i := 0; i < iters; i++ {
		pkt := buf[:24+32+payloadSize]
		binary.LittleEndian.PutUint64(pkt[24+16:24+24], uint64(i+1)<<32)
		binary.LittleEndian.PutUint32(pkt[24+24:24+28], uint32(2*i+1))
		binary.LittleEndian.PutUint32(pkt[24+28:24+32], uint32(payloadSize))
		copy(pkt[24+32:], raw)
		sealed, err := box.SealInPlace(pkt, core.ClientToServer)
		if err != nil {
			panic(err)
		}
		if _, err := box.OpenInPlace(sealed, core.ClientToServer); err != nil {
			panic(err)
		}
	}
	elapsed := time.Since(t0)
	return map[string]any{
		"payload_bytes": payloadSize,
		"iters":         iters,
		"ops_per_sec":   float64(iters) / elapsed.Seconds(),
		"us_per_op":     float64(elapsed.Nanoseconds()) / float64(iters) / 1e3,
		"mb_per_sec":    (float64(iters) * float64(payloadSize)) / elapsed.Seconds() / (1024 * 1024),
	}
}

// A nil workspace exercises the allocating API. Both modes perform the same
// constructor check and decode every payload inside the measured interval.
type tlWorkspace struct {
	wire  []byte
	arena tlpack.Arena
}

func (w *tlWorkspace) encode(obj *tlpack.Object) []byte {
	var wire []byte
	var err error
	if w == nil {
		wire, err = tlpack.Encode(obj)
	} else {
		wire, err = tlpack.EncodeTo(w.wire[:0], obj)
		w.wire = wire
	}
	if err != nil {
		panic(err)
	}
	return wire
}

func (w *tlWorkspace) decode(reg *tlpack.Registry, wire []byte, limits tlpack.Limits, want *tlpack.Plan) {
	var arena *tlpack.Arena
	if w != nil {
		arena = &w.arena
	}
	obj, unknown, err := tlpack.DecodeWithArena(reg, wire, limits, arena)
	if err != nil {
		panic(err)
	}
	if unknown != nil || obj.Plan() != want {
		panic("unexpected TL constructor")
	}
	if arena != nil {
		arena.Reset()
	}
}

func runMTProto(reuse bool) map[string]any {
	authKey := make([]byte, 256)
	_, _ = rand.Read(authKey)
	box, err := core.NewMTProto(authKey)
	if err != nil {
		panic(err)
	}
	defer box.Destroy()

	c64 := benchMTProtoCrypto(box, 64, 20000)
	c4k := benchMTProtoCrypto(box, 4096, 10000)
	c512k := benchMTProtoCrypto(box, 512*1024, 200)

	tSchema := time.Now()
	reg := schema.BuiltinRegistry()
	schemaLoadMs := float64(time.Since(tSchema).Nanoseconds()) / 1e6

	peerObj, err := reg.Build("inputPeerUser", map[string]tlpack.Value{
		"user_id":     tlpack.VInt64(123456789),
		"access_hash": tlpack.VInt64(987654321012345),
	})
	if err != nil {
		panic(err)
	}
	sendObj, err := reg.Build("messages.sendMessage", map[string]tlpack.Value{
		"peer":      tlpack.VObject(peerObj),
		"message":   tlpack.VString("Hello Telegram benchmark message!"),
		"random_id": tlpack.VInt64(42424242),
	})
	if err != nil {
		panic(err)
	}
	limits := tlpack.DefaultLimits()
	var workspace *tlWorkspace
	mode := "mtproto"
	if reuse {
		mode = "mtproto-reuse"
		workspace = new(tlWorkspace)
	}
	for i := 0; i < 100; i++ {
		wire := workspace.encode(sendObj)
		workspace.decode(reg, wire, limits, sendObj.Plan())
	}
	const tlSendN = 50000
	var beforeSend, afterSend, beforePart, afterPart runtime.MemStats
	if reuse {
		runtime.ReadMemStats(&beforeSend)
	}
	tTLSend := time.Now()
	for i := 0; i < tlSendN; i++ {
		wire := workspace.encode(sendObj)
		workspace.decode(reg, wire, limits, sendObj.Plan())
	}
	tlSendElapsed := time.Since(tTLSend)
	if reuse {
		runtime.ReadMemStats(&afterSend)
	}

	chunk := make([]byte, 512*1024)
	_, _ = rand.Read(chunk)
	partObj, err := reg.Build("upload.saveBigFilePart", map[string]tlpack.Value{
		"file_id":          tlpack.VInt64(777777777),
		"file_part":        tlpack.VInt32(0),
		"file_total_parts": tlpack.VInt32(10),
		"bytes":            tlpack.VBytes(chunk),
	})
	if err != nil {
		panic(err)
	}
	const tlPartN = 2000
	if reuse {
		// Prime the large destination before measuring steady-state reuse.
		workspace.decode(reg, workspace.encode(partObj), limits, partObj.Plan())
		runtime.ReadMemStats(&beforePart)
	}
	tTLPart := time.Now()
	for i := 0; i < tlPartN; i++ {
		wire := workspace.encode(partObj)
		workspace.decode(reg, wire, limits, partObj.Plan())
	}
	tlPartElapsed := time.Since(tTLPart)
	if reuse {
		runtime.ReadMemStats(&afterPart)
	}

	const pipeN = 20000
	pipeBuf := make([]byte, 0, 1024)
	tPipe := time.Now()
	for i := 0; i < pipeN; i++ {
		wire := workspace.encode(sendObj)
		pkt := pipeBuf[:24+32+len(wire)]
		binary.LittleEndian.PutUint64(pkt[24+16:24+24], uint64(i+1)<<32)
		binary.LittleEndian.PutUint32(pkt[24+24:24+28], uint32(2*i+1))
		binary.LittleEndian.PutUint32(pkt[24+28:24+32], uint32(len(wire)))
		copy(pkt[24+32:], wire)
		sealed, err := box.SealInPlace(pkt, core.ClientToServer)
		if err != nil {
			panic(err)
		}
		plain, err := box.OpenInPlace(sealed, core.ClientToServer)
		if err != nil {
			panic(err)
		}
		bodyLen := binary.LittleEndian.Uint32(plain[28:32])
		workspace.decode(reg, plain[32:32+bodyLen], limits, sendObj.Plan())
	}
	pipeElapsed := time.Since(tPipe)

	result := map[string]any{
		"library":           fmt.Sprintf("GTG (%s %s/%s, core + tlpack)", runtime.Version(), runtime.GOOS, runtime.GOARCH),
		"mode":              mode,
		"schema_compile_ms": schemaLoadMs,
		"crypto_64b":        c64,
		"crypto_4kib":       c4k,
		"crypto_512kib":     c512k,
		"tl_send_ops":       float64(tlSendN) / tlSendElapsed.Seconds(),
		"tl_send_us":        float64(tlSendElapsed.Nanoseconds()) / float64(tlSendN) / 1e3,
		"tl_512kib_ops":     float64(tlPartN) / tlPartElapsed.Seconds(),
		"tl_512kib_mbps":    (float64(tlPartN) * 512.0 / 1024.0) / tlPartElapsed.Seconds(),
		"full_pipeline_ops": float64(pipeN) / pipeElapsed.Seconds(),
		"full_pipeline_us":  float64(pipeElapsed.Nanoseconds()) / float64(pipeN) / 1e3,
		"peak_rss_mib":      peakRSSMiB(),
	}
	if reuse {
		result["tl_send_allocs_per_op"] = float64(afterSend.Mallocs-beforeSend.Mallocs) / tlSendN
		result["tl_512kib_allocs_per_op"] = float64(afterPart.Mallocs-beforePart.Mallocs) / tlPartN
	}
	return result
}

// runMTProtoRotated rotates across 16 distinct auth_keys and measures split
// SealInPlace / OpenInPlace throughput with a fresh msg_id, random padding,
// msg_key, KDF, and AES-256 key schedule on every single packet.
func runMTProtoRotated() map[string]any {
	var boxes [16]*core.MTProto
	for i := range boxes {
		var ak [256]byte
		_, _ = rand.Read(ak[:])
		b, err := core.NewMTProto(ak[:])
		if err != nil {
			panic(err)
		}
		boxes[i] = b
	}
	runSize := func(size, iters int) map[string]any {
		raw := make([]byte, size)
		_, _ = rand.Read(raw)
		buf := make([]byte, 0, 24+32+size+256)
		for i := 0; i < 20; i++ {
			pkt := buf[:24+32+size]
			copy(pkt[24+32:], raw)
			s, err := boxes[i&15].SealInPlace(pkt, core.ClientToServer)
			if err != nil {
				panic(err)
			}
			if _, err := boxes[i&15].OpenInPlace(s, core.ClientToServer); err != nil {
				panic(err)
			}
		}
		var sealDur, openDur time.Duration
		for i := 0; i < iters; i++ {
			box := boxes[i&15]
			pkt := buf[:24+32+size]
			binary.LittleEndian.PutUint64(pkt[24+16:24+24], uint64(i+1)<<32)
			binary.LittleEndian.PutUint32(pkt[24+24:24+28], uint32(2*i+1))
			binary.LittleEndian.PutUint32(pkt[24+28:24+32], uint32(size))
			copy(pkt[24+32:], raw)

			t0 := time.Now()
			sealed, err := box.SealInPlace(pkt, core.ClientToServer)
			sealDur += time.Since(t0)
			if err != nil {
				panic(err)
			}
			t1 := time.Now()
			_, err = box.OpenInPlace(sealed, core.ClientToServer)
			openDur += time.Since(t1)
			if err != nil {
				panic(err)
			}
		}
		mib := float64(size*iters) / (1024 * 1024)
		return map[string]any{
			"payload_bytes":   size,
			"iters":           iters,
			"seal_mib_s":      mib / sealDur.Seconds(),
			"seal_us":         float64(sealDur.Nanoseconds()) / float64(iters) / 1e3,
			"open_mib_s":      mib / openDur.Seconds(),
			"open_us":         float64(openDur.Nanoseconds()) / float64(iters) / 1e3,
			"roundtrip_mib_s": mib / (sealDur + openDur).Seconds(),
			"roundtrip_ops":   float64(iters) / (sealDur + openDur).Seconds(),
		}
	}
	return map[string]any{
		"library":       fmt.Sprintf("GTG (%s %s/%s, core rotated-keys)", runtime.Version(), runtime.GOOS, runtime.GOARCH),
		"mode":          "mtproto-rotated",
		"kernel":        core.Kernel(),
		"auth_keys":     len(boxes),
		"crypto_64b":    runSize(64, 20000),
		"crypto_4kib":   runSize(4096, 10000),
		"crypto_64kib":  runSize(65536, 2000),
		"crypto_512kib": runSize(524288, 200),
		"peak_rss_mib":  peakRSSMiB(),
	}
}

func main() {
	mode := flag.String("mode", "botapi", "botapi | botapi-typed | mtproto | mtproto-reuse | mtproto-rotated | cold")
	baseURL := flag.String("url", "", "mock Bot API base URL")
	flag.Parse()

	var out map[string]any
	switch *mode {
	case "botapi", "botapi-typed", "cold":
		out = runBotAPI(*baseURL, *mode)
	case "mtproto", "mtproto-reuse":
		out = runMTProto(*mode == "mtproto-reuse")
	case "mtproto-rotated":
		out = runMTProtoRotated()
	default:
		fmt.Fprintf(os.Stderr, "unknown mode: %s\n", *mode)
		os.Exit(2)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}
