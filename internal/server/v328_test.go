package server

import (
	"strings"
	"testing"
)

// v3.28 #58 — the card ⋮ menu must be PORTALed to <body>. A card carries
// `contain: layout style` and a hover `transform`; either makes a descendant
// `position:fixed` resolve against the card (menu lands in the card body) and
// traps z-index in the card's stacking context (later cards paint over it).
// The fix moves the panel out to <body> and keeps trigger/panel linkage via
// aria-controls — this test guards all three real-device bugs from v3.28.
func TestV328MenuPortaledToBody(t *testing.T) {
	js := readStatic(t, "js/app.js")

	// The portal helper must append panels to <body> (not leave them in cards).
	for _, needle := range []string{
		"function portalNoteMenus(", "document.body.appendChild(panel)",
		"panel.parentElement === document.body",
		`body > [data-note-menu][id="${panel.id}"]`, // dedupe stale pjax-morph panels
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("app.js missing portal-to-body logic %q — #58", needle)
		}
	}

	// All three menu sources must trigger the portal: initial SSR, pjax swaps,
	// and fresh optimistic cards from the editor.
	init := funcBody(js, "function initNoteMenus()", "document.addEventListener('click'")
	if !strings.Contains(init, "portalNoteMenus()") {
		t.Error("initNoteMenus must portal SSR menus on first paint — #58")
	}
	pjaxAfter := funcBody(js, "document.addEventListener('jotty:pjax-after'", "});")
	if !strings.Contains(pjaxAfter, "portalNoteMenus()") {
		t.Error("pjax-after must re-portal menus from swapped-in DOM — #58")
	}
	if !strings.Contains(js, "portalNoteMenus(card)") {
		t.Error("fresh optimistic cards must portal their ⋮ menu — #58")
	}
	// Close menus before a swap so no open panel points at a removed trigger.
	pjaxBefore := funcBody(js, "document.addEventListener('jotty:pjax-before-swap'", "});")
	if !strings.Contains(pjaxBefore, "closeNoteMenus()") {
		t.Error("pjax-before-swap must close ⋮ menus — #58")
	}

	// CRITICAL: once the panel is under <body>, a menu item's closest('.note-card')
	// is null. Edit/pin/delete resolve the card via the id captured at portal
	// time; without this they silently no-op (new regression v3.28 must avoid).
	for _, needle := range []string{
		"panel.dataset.cardId = card.dataset.noteId",
		"function cardForActionEl(", `[data-note-id="${id}"]`,
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("portaled menu items must still resolve their card %q — #58", needle)
		}
	}
	actionsBlock := funcBody(js, "const action = actionEl.dataset.action;", "if (action === 'fold')")
	if !strings.Contains(actionsBlock, "cardForActionEl(actionEl)") {
		t.Error("[data-action] handler must use cardForActionEl, not closest('.note-card') — #58")
	}

	// After the move the DOM parent link is gone, so trigger lookup must use
	// aria-controls, not the old parentElement query.
	for _, needle := range []string{
		"const noteTriggerForPanel", `[data-note-more][aria-controls="${panel.id}"]`,
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("trigger linkage must use aria-controls %q — #58", needle)
		}
	}
	for _, bad := range []string{
		"const trigger = $('[data-note-more]', m.parentElement);",
		"const t = $('[data-note-more]', openNoteMenu.parentElement);",
	} {
		if strings.Contains(js, bad) {
			t.Errorf("stale parentElement trigger lookup still present %q — #58", bad)
		}
	}
}

// v3.28 #58 — viewport-clamped fixed placement: right-align to the ⋮ trigger,
// ≥12px margins, down by default, flip up only when below cannot fit and above
// has more room. Menu must follow the trigger on scroll (it is viewport-fixed).
func TestV328MenuViewportPlacement(t *testing.T) {
	js := readStatic(t, "js/app.js")
	place := funcBody(js, "function placeNoteMenu(", "function openNoteMenuFrom")

	for _, needle := range []string{
		"trigger.getBoundingClientRect()",  // anchor = real trigger rect
		"const gap = 6, M = 12",            // 12px viewport margin
		"let dir = 'down'",                 // default DOWN (card top-right anchor)
		"if (ph > below && above > below)", // flip UP only when below can't fit
		"panel.dataset.dir = dir",
		"panel.style.top", "panel.style.left",
		"a.right - pw", // right-align panel to trigger
	} {
		if !strings.Contains(place, needle) {
			t.Errorf("placeNoteMenu missing %q — #58", needle)
		}
	}

	// Panel must re-place on scroll, otherwise a fixed menu drifts away from
	// its trigger when the timeline scrolls under it.
	if !strings.Contains(js, "window.addEventListener('scroll'") ||
		!strings.Contains(js, "placeNoteMenu(openNoteMenu, t)") {
		t.Error("open menu must be re-placed on scroll — #58")
	}
}

// v3.28 #58 — CSS: panel is viewport-fixed, sits above cards/sidebar/FAB but
// below lightbox/dialog/toast, and keeps the scale-in from the anchor with a
// reduced-motion fallback. No absolute positioning inside the card.
func TestV328MenuCSSLayerAndAnchor(t *testing.T) {
	css := stripCSSComments(readStatic(t, "css/app.css"))
	block := funcBody(css, ".note-card__menu {", "}")

	for _, needle := range []string{
		"position: fixed", "z-index: 70", "top: 0", "left: 0",
		"transform-origin: top right",
	} {
		if !strings.Contains(block, needle) {
			t.Errorf(".note-card__menu CSS missing %q — #58", needle)
		}
	}
	for _, bad := range []string{"position: absolute"} {
		if strings.Contains(block, bad) {
			t.Errorf("menu must not be card-absolute (found %q) — #58", bad)
		}
	}
	// Flip-up variant keeps transform-origin at the bottom-right anchor.
	if !strings.Contains(css, `.note-card__menu[data-dir="up"] { transform-origin: bottom right`) {
		t.Error("flip-up menu origin must be bottom right — #58")
	}
	// reduced-motion disables the scale/translate animation.
	if !strings.Contains(css, ".note-card__menu .menu__item { animation: none !important") {
		t.Error("reduced-motion fallback must disable menu animation — #58")
	}
}

// v3.28 #58 — desktop click + keyboard: the trigger is a real <button> (native
// Enter/Space activation), carries aria-haspopup/expanded, and a document-level
// delegated click handler opens it on every breakpoint (no touch-only binding).
func TestV328MenuTriggerAccessibility(t *testing.T) {
	card := readTemplate(t, "partials/note_card.html")
	js := readStatic(t, "js/app.js")

	for _, needle := range []string{
		`<button type="button" class="icon-btn icon-btn--sm note-card__more"`,
		`data-note-more`, `aria-haspopup="menu"`, `aria-expanded="false"`,
		`aria-controls="note-menu-{{.ID}}"`, `aria-label="更多操作"`,
	} {
		if !strings.Contains(card, needle) {
			t.Errorf("⋮ trigger markup missing %q — #58", needle)
		}
	}

	// Delegated document click works on desktop mouse AND touch/keyboard; there
	// must be no touchstart-only handler for the ⋮ menu.
	clickBlock := funcBody(js, "function initNoteMenus()", "document.addEventListener('keydown'")
	if !strings.Contains(clickBlock, "document.addEventListener('click'") {
		t.Error("menu open must use delegated document click for desktop — #58")
	}
	if !strings.Contains(clickBlock, "e.target.closest('[data-note-more]')") {
		t.Error("delegated click must match the ⋮ trigger — #58")
	}
	for _, bad := range []string{"touchstart", "touchend"} {
		if strings.Contains(clickBlock, bad) {
			t.Errorf("menu must not be touch-only (found %s) — #58", bad)
		}
	}
	// openNoteMenuFrom is the single open path shared by click and keyboard.
	if !strings.Contains(js, "function openNoteMenuFrom(trigger)") {
		t.Error("shared open path missing — #58")
	}
}
