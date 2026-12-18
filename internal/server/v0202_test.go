package server

import (
	"strings"
	"testing"
)

// v0.20.2 — reacting to a real note must not claim it is "演示模式". The
// reactionToastOnce() helper used to fire unconditionally, even though
// persistReaction() already writes to POST /memo/{id}/react for real cards
// (M2+). The demo toast is now only for uninstalled preview / local cards.
func TestV0202ReactionDemoToastOnlyForDemoCards(t *testing.T) {
	js := readStatic(t, "js/app.js")

	if !strings.Contains(js, "function reactionToastOnce(card) {") {
		t.Fatal("app.js: reactionToastOnce must take the card so it can tell real notes from demo cards")
	}
	if !strings.Contains(js, "if (isRealNote(card) || demoReactionToastShown) return;") {
		t.Fatal("app.js: reactionToastOnce must bail out for real notes (isRealNote)")
	}

	// Every call site must pass the card; no bare reactionToastOnce() may remain.
	rest := js
	decl := "function reactionToastOnce(card) {"
	if i := strings.Index(rest, decl); i >= 0 {
		rest = rest[:i] + rest[i+len(decl):]
	}
	if strings.Contains(rest, "reactionToastOnce();") {
		t.Error("app.js: bare reactionToastOnce() still called without a card")
	}
	if n := strings.Count(rest, "reactionToastOnce(pill.closest('.note-card'))"); n < 3 {
		t.Errorf("app.js: expected >=3 reactionToastOnce(pill.closest('.note-card')) call sites, got %d", n)
	}

	// Removing the last pill must still call the API before the early return
	// (previously the count===0 branch removed the pill and returned without
	// persisting, so the reaction reappeared after a reload).
	if !strings.Contains(js, "persistReaction(pill, false);\n    if (count === 0) {") {
		t.Error("app.js: toggleReactionPill must call persistReaction(pill, false) before the count===0 early return")
	}
	if strings.Contains(js, "setPillState(pill, false, count);\n    persistReaction(pill, false);") {
		t.Error("app.js: persistReaction(pill, false) must not be left only after the count===0 branch")
	}

	// The real-note write path stays wired to the JSON endpoint.
	for _, want := range []string{
		"function persistReaction(pill, active) {",
		"if (!isRealNote(card)) return;",
		"memoPOST('/memo/' + encodeURIComponent(noteId) + '/react', { emoji: pill.dataset.emoji })",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
}
