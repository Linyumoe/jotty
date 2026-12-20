package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readDoc(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", rel))
	if err != nil {
		t.Fatalf("%s missing: %v", rel, err)
	}
	return string(b)
}

// TestVisibilityCopySimplified guards the v3.35 copy pass:
//   - the visibility picker offers exactly 公开 / 登录可见 / 仅自己可见;
//   - menu items carry only a label (no secondary description line);
//   - the sidebar search placeholder and the docs use the same plain wording.
func TestVisibilityCopySimplified(t *testing.T) {
	want := []struct{ value, label, icon string }{
		{"public", "公开", "public"},
		{"login", "登录可见", "group"},
		{"private", "仅自己可见", "lock"},
	}
	if len(VisibilityOptions) != len(want) {
		t.Fatalf("VisibilityOptions has %d entries, want %d", len(VisibilityOptions), len(want))
	}
	for i, w := range want {
		got := VisibilityOptions[i]
		if got.Value != w.value || got.Label != w.label || got.Icon != w.icon {
			t.Errorf("VisibilityOptions[%d] = %+v, want value=%s label=%s icon=%s", i, got, w.value, w.label, w.icon)
		}
	}

	editor := readTemplate(t, "partials/editor.html")
	m5Want(t, "partials/editor.html", editor, `class="menu__title"`)
	for _, banned := range []string{"menu__desc", "仅登录", "所有人可见，会出现在", "站长也不能查看"} {
		if strings.Contains(editor, banned) {
			t.Errorf("partials/editor.html still contains %q", banned)
		}
	}

	// The menu item renders only the title span inside .menu__text — no second line.
	if !strings.Contains(editor, `<span class="menu__text"><span class="menu__title">{{.Label}}</span></span>`) {
		t.Error("partials/editor.html: visibility option must render label only")
	}

	css := readStatic(t, "css/app.css")
	if strings.Contains(css, ".menu__desc") {
		t.Error("app.css: unused .menu__desc rule should be removed")
	}

	ed := readStatic(t, "js/app-editor.js")
	m5Want(t, "js/app-editor.js", ed,
		"login: { label: '登录可见', icon: 'group' }",
		"private: { label: '仅自己可见', icon: 'lock' }",
	)
	if strings.Contains(ed, "仅登录") {
		t.Error("app-editor.js still uses the old 仅登录 label")
	}

	sidebar := readTemplate(t, "partials/sidebar.html")
	m5Want(t, "partials/sidebar.html", sidebar, `placeholder="搜索笔记、标签或作者"`)

	for _, rel := range []string{"README.md", "SPEC.md", "docs/API.md"} {
		body := readDoc(t, rel)
		m5Want(t, rel, body, "登录可见", "仅自己可见")
	}
	if spec := readDoc(t, "SPEC.md"); strings.Contains(spec, "仅登录") || strings.Contains(spec, "附副标题") {
		t.Error("SPEC.md still carries the old visibility labels or the subtitle description")
	}
	if readme := readDoc(t, "README.md"); strings.Contains(readme, "仅登录") {
		t.Error("README.md still carries the old 仅登录 label")
	}
	if demo := readDoc(t, "internal/demo/notes/notes.md"); strings.Contains(demo, "仅登录") {
		t.Error("demo notes still carry the old 仅登录 wording")
	}
}
