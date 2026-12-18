package server

import "testing"

// v0.23.2 — mobile edit overlap fix, 修改 button label, public visibility chip
// consistency and chronological restore after unpin.
func TestV0232EditorLabelsPublicChipAndUnpinOrder(t *testing.T) {
	css := readStatic(t, "css/app.css")
	m5Want(t, "app.css", css,
		"body:has(.note-card.is-editing) .fab--top",
		"body:has(#editor .editor:not(.is-collapsed)) .fab--top",
		"pointer-events: none;",
	)

	ed := readStatic(t, "js/app-editor.js")
	m5Want(t, "js/app-editor.js", ed,
		"dataset.mode === 'inline'",
		"loading: '修改中', success: '已修改', idle: '修改'",
		"loading: '发布中', success: '已发布', idle: '发布'",
		"setPublishState($('[data-publish]', editor), 'idle')",
		"visibility !== 'public' ? el('span'",
		"created: timeISO",
		"if (visibility === 'public')",
		"if (tag) tag.remove()",
		"chip = el('span', { class: `vis-tag vis-tag--${visibility}` })",
	)

	notes := readStatic(t, "js/app-notes.js")
	m5Want(t, "js/app-notes.js", notes,
		"function placeCardChronologically(list, card)",
		"cCreated < created || (cCreated === created && cId < mineId)",
		"c.dataset.pinned !== '1'",
		"placeCardChronologically(list, card)",
	)

	home := readStatic(t, "js/app-editor.js")
	m5Want(t, "js/app-editor.js", home, "data-publish")
}
