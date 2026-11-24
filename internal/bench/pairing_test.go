package bench

import (
	"testing"
	"time"
)

func TestPlannedSampleCounts(t *testing.T) {
	if got := plannedSampleCount(Fast, 3, 1); got != 672 {
		t.Fatalf("fast samples = %d, want 672", got)
	}
	if got := plannedSampleCount(Full, 3, 1); got != 6480 {
		t.Fatalf("full samples = %d, want 6480", got)
	}
	if got := plannedSampleCount(Fast, 0, 1); got != 96 {
		t.Fatalf("fast GTG-only samples = %d, want 96", got)
	}
	if got := plannedSampleCount(Fast, 0, 2); got != 48 {
		t.Fatalf("fast parallel GTG-only samples = %d, want 48", got)
	}
}

func TestPairTargetSeparatesAnalysisAndDeduplication(t *testing.T) {
	alpha := pairSamples("alpha", []int64{80, 80, 80, 80}, []int64{100, 100, 100, 100})
	beta := pairSamples("beta", []int64{120, 120, 120, 120}, []int64{100, 100, 100, 100})
	samples := append(alpha, beta...)
	if result := analyzePair(samples, "alpha", Encrypt, Hot, 16, 4); result.GeometricMean != 0.8 || result.Verdict != "faster" {
		t.Fatalf("alpha result = %#v", result)
	}
	if result := analyzePair(samples, "beta", Encrypt, Hot, 16, 4); result.GeometricMean != 1.2 || result.Verdict != "slower" {
		t.Fatalf("beta result = %#v", result)
	}
	left := Sample{Library: "GTG", PairTarget: "alpha", Operation: "AES-256-IGE", Direction: Encrypt, Cache: Hot, Size: 16, Round: 0, Position: 1, Order: "ABBA", Workers: 1}
	right := left
	right.PairTarget = "beta"
	if hasSample([]Sample{left}, right) {
		t.Fatal("target-separated pair sample was suppressed")
	}
}

func TestCSVPairTargetRoundTrip(t *testing.T) {
	directory := t.TempDir()
	report := Report{Schema: "gtg-bench/v2", ReportFormat: "gtg-bench/v2", PairingGuaranteed: true, Mode: Fast, Workers: 1, Samples: pairSamples("alpha", []int64{80, 80, 80, 80}, []int64{100, 100, 100, 100})}
	for index := range report.Samples {
		report.Samples[index].Operation = "AES-256-IGE"
		report.Samples[index].Iterations = 1
		report.Samples[index].Workers = 1
		report.Samples[index].At = time.Unix(int64(index+1), 0).UTC()
	}
	path := directory + "/samples.csv"
	if err := WriteCSV(path, report); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Samples) != len(report.Samples) || loaded.Samples[0].PairTarget != "alpha" {
		t.Fatalf("CSV pair target round trip = %#v", loaded.Samples)
	}
}
