package server

import (
	"strings"
	"testing"
)

// v0.20.3 — batch 1 quality cleanup. Static guards for the app.js dead code
// removal, the single real-vs-demo predicate, and reaction failure rollback.
func TestV0203DeadCodeRemoved(t *testing.T) {
	js := readStatic(t, "js/app.js")
	for _, dead := range []string{
		"pendingReactions",
		"triggerPillInCard",
		"void active",
		"showFlashForDemo",
		"demoFlashShown",
	} {
		if strings.Contains(js, dead) {
			t.Errorf("app.js still contains dead code: %q", dead)
		}
	}
	if strings.Contains(js, "keep optimistic UI") {
		t.Error("app.js: persistReaction must no longer silently swallow errors")
	}
}

func TestV0203PublishUsesIsRealNote(t *testing.T) {
	js := readStatic(t, "js/app.js")
	body := funcBody(js, "async function publishEditor(editor) {", "\nlet editorsMqBound")
	if body == "" {
		t.Fatal("app.js: publishEditor not found")
	}
	// Both edit and publish toasts must key off card realness (isRealNote),
	// never off whether a response object happens to be truthy.
	if strings.Contains(body, "saved ?") {
		t.Error("publishEditor must not branch on `saved ?` for demo/real toasts")
	}
	for _, want := range []string{
		"const isReal = isRealNote(st.editingCard);",
		"toast(isReal ? '已保存' : '演示模式：编辑已在页面预览，刷新后不会保存'",
		"const real = isRealNote(card);",
		"toast(real ? '笔记已发布' : '演示模式：已在新卡片中预览，刷新后不会保存'",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("publishEditor missing %q", want)
		}
	}
}

func TestV0203ReactionFailureRollback(t *testing.T) {
	js := readStatic(t, "js/app.js")
	body := funcBody(js, "function persistReaction(pill, active) {", "function setPillState(")
	if body == "" {
		t.Fatal("app.js: persistReaction not found")
	}
	for _, want := range []string{
		"const prev = pill._reactionPrev || null;",
		"pill.dataset.pending = '1';",
		"delete pill.dataset.pending;",
		"const nextActive = data && typeof data.active === 'boolean' ? data.active : active;",
		"if (nextCount <= 0) { pill.remove(); return; }",
		".catch((err) => {",
		"restoreReactionPill(pill, prev);",
		"'当前离线：表情反应未保存，请稍后重试'",
		"'error');",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("persistReaction missing %q", want)
		}
	}
	if strings.Contains(body, ".catch(() =>") {
		t.Error("persistReaction must not use an empty catch")
	}
}

func TestV0203ReactionConcurrencyAndLeaving(t *testing.T) {
	js := readStatic(t, "js/app.js")

	// Rapid clicks on a pill with a request in flight are ignored instead of
	// racing the toggle endpoint.
	toggle := funcBody(js, "function toggleReactionPill(pill) {", "let openReactionPicker")
	if toggle == "" {
		t.Fatal("app.js: toggleReactionPill not found")
	}
	if !strings.Contains(toggle, "if (pill.dataset.pending === '1' || pill.dataset.leaving === '1') return;") {
		t.Error("toggleReactionPill must ignore clicks while a reaction request is pending")
	}
	if !strings.Contains(toggle, "pill._reactionPrev = { active, count };") {
		t.Error("toggleReactionPill must snapshot the pre-toggle state for rollback")
	}
	if !strings.Contains(toggle, "leaveReactionPill(pill, !isRealNote(card));") {
		t.Error("real-note pill removal must wait for server confirmation; demo cards may remove immediately")
	}

	// A failed request for a newly created pill removes that pill again.
	pick := funcBody(js, "function handlePickReaction(reactions, emoji) {", "function initReactions()")
	if !strings.Contains(pick, "pill._reactionPrev = { active: false, count: 0, created: true };") {
		t.Error("handlePickReaction must mark newly created pills so a failed request removes them")
	}
	if !strings.Contains(js, "if (prev && prev.created) { pill.remove(); return; }") {
		t.Error("restoreReactionPill must remove newly created pills on rollback")
	}

	// Removing the last reaction keeps the node invisible until the server
	// confirms, so rollback can restore it in place.
	leave := funcBody(js, "function leaveReactionPill(pill, removeNow) {", "function restoreReactionPill(")
	if leave == "" {
		t.Fatal("app.js: leaveReactionPill not found")
	}
	if !strings.Contains(leave, "pill.dataset.leaving = '1';") {
		t.Error("leaveReactionPill must flag the pill as leaving")
	}
	if strings.Contains(leave, "pill.remove();") && !strings.Contains(leave, "if (removeNow)") {
		t.Error("leaveReactionPill must only remove immediately when removeNow is requested")
	}
}
