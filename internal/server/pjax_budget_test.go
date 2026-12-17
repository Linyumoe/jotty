package server

import (
	"bytes"
	"compress/gzip"
	"testing"
)

// TestPjaxGzipBudget enforces SPEC §288 / clause 28: the self-written pjax
// script must stay at or below 8KB after gzip. This is a hard budget — it
// regressed to ~8.3KB when the sidebar sync was added in v0.9.0-m1 and went
// unnoticed because no CI guard existed. Keep this test so it never regresses.
func TestPjaxGzipBudget(t *testing.T) {
	src := []byte(readStatic(t, "js/pjax.js"))

	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		t.Fatalf("gzip writer: %v", err)
	}
	if _, err := zw.Write(src); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}

	const budget = 8 * 1024 // 8192 bytes
	got := buf.Len()
	if got > budget {
		t.Fatalf("pjax.js gzip size = %d B, exceeds SPEC budget of %d B by %d B", got, budget, got-budget)
	}
	t.Logf("pjax.js gzip size = %d B (budget %d B, headroom %d B)", got, budget, budget-got)
}
