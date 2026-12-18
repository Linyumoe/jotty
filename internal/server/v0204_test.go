package server

import (
	"os"
	"strings"
	"testing"
)

// v0.20.4 — batch 3 (test & CI guardrails). Static guards that the shared pure
// JS core stays wired before the app module and that the CI gate keeps the
// formatting / staticcheck / JS test / coverage checks in place.
func TestV0204CoreAssetAndAppChunksLoadedInOrder(t *testing.T) {
	layout := readTemplate(t, "layout.html")
	coreTag := `<script src="{{asset "js/core.js"}}"></script>`
	if !strings.Contains(layout, coreTag) {
		t.Fatal("layout.html must load js/core.js")
	}
	prev := strings.Index(layout, coreTag)
	for _, part := range appJSParts {
		tag := `<script defer src="{{asset "` + part + `"}}"></script>`
		idx := strings.Index(layout, tag)
		if idx < 0 {
			t.Fatalf("layout.html missing deferred app chunk %s", part)
		}
		if idx <= prev {
			t.Fatalf("layout.html must load %s after the previous script (order matters: shared global scope)", part)
		}
		prev = idx
	}

	core := readStatic(t, "js/core.js")
	for _, want := range []string{"function extractTags", "function isRealNoteCard", "function reconcileReactionResponse", "module.exports"} {
		if !strings.Contains(core, want) {
			t.Errorf("core.js missing %q", want)
		}
	}
	app := readStatic(t, "js/app.js")
	for _, want := range []string{
		"JottyCore.extractTags(text)",
		"JottyCore.isRealNoteCard(card)",
		"JottyCore.reconcileReactionResponse(active, pill.dataset.count, data)",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js missing delegation to core.js: %q", want)
		}
	}
}

func TestV0204CIContainsQualityGates(t *testing.T) {
	raw, err := os.ReadFile("../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	ci := string(raw)
	for _, want := range []string{
		"gofmt -l .",
		"honnef.co/go/tools/cmd/staticcheck@v0.8.2",
		"node --check",
		"node --test tests/js/core.test.js",
		"scripts/check-coverage.py",
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml missing quality gate %q", want)
		}
	}
	for _, path := range []string{
		"../../scripts/check-coverage.py",
		"../../scripts/e2e/smoke.py",
		"../../tests/js/core.test.js",
	} {
		if st, err := os.Stat(path); err != nil || st.IsDir() {
			t.Errorf("expected batch-3 asset %s: %v", path, err)
		}
	}
}
