package server

import (
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/ops"
	"github.com/Linyumoe/jotty/web"
)

// v3.18: ?date=YYYY-MM-DD filters the home timeline and composes with q/tag;
// ?month=YYYY-MM only changes the displayed sidebar month (no filtering).
func TestHomeDateFilterAndMonthNav(t *testing.T) {
	dir := t.TempDir()
	if _, err := ops.Init(dir, "127.0.0.1:28136", "http://127.0.0.1:28136", "owner", "OwnerPass123", "站长"); err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	// A demo note date is shown in a chip; derive it from the calendar data.
	resp, home := getPage(t, c, base+"/")
	if resp.StatusCode != 200 {
		t.Fatalf("home = %d", resp.StatusCode)
	}
	dayRe := regexp.MustCompile(`data-sidebar-day="(\d{4}-\d{2}-\d{2})"`)
	days := dayRe.FindAllStringSubmatch(home, -1)
	if len(days) == 0 {
		t.Fatal("sidebar calendar has no day links")
	}
	date := days[0][1]

	resp, dated := getPage(t, c, base+"/?date="+date)
	if resp.StatusCode != 200 {
		t.Fatalf("?date= page = %d", resp.StatusCode)
	}
	if !strings.Contains(dated, "日期："+date) {
		t.Error("date filter page must show 日期：<date> in the status capsule")
	}
	if !strings.Contains(dated, "清除筛选") {
		t.Error("date filter page must offer 清除筛选")
	}
	// The selected day is marked and aria-current is set.
	if !strings.Contains(dated, `data-sidebar-day="`+date+`" aria-current="date"`) &&
		!strings.Contains(dated, `aria-current="date"`) {
		t.Error("selected day must carry aria-current=date")
	}

	// q + tag + date all compose without dropping each other.
	tagRe := regexp.MustCompile(`href="/\?[^"]*?tag=([^"&]+)`)
	tm := tagRe.FindStringSubmatch(home)
	if tm != nil {
		tag, _ := url.QueryUnescape(tm[1])
		u := "/?q=Jotty&tag=" + url.QueryEscape(tag) + "&date=" + date
		resp, both := getPage(t, c, base+u)
		if resp.StatusCode != 200 || !strings.Contains(both, "关键词：Jotty") || !strings.Contains(both, "标签："+tag) || !strings.Contains(both, "日期："+date) {
			t.Errorf("combined q/tag/date filter failed at %s (status %d)", u, resp.StatusCode)
		}
	}

	// ?month changes the calendar label but must NOT filter the timeline.
	resp, monthPage := getPage(t, c, base+"/?month=2025-06")
	if resp.StatusCode != 200 {
		t.Fatalf("?month= page = %d", resp.StatusCode)
	}
	if !strings.Contains(monthPage, "2025年6月") {
		t.Error("?month=2025-06 must render the 2025年6月 calendar label")
	}
	if strings.Contains(monthPage, "共找到") {
		t.Error("?month= must not enable a date filter (no 共找到 status)")
	}
}

// v3.21: /discover is fully removed — no route and no 404 shell regression.
func TestDiscoverRouteRemoved(t *testing.T) {
	dir := t.TempDir()
	if _, err := ops.Init(dir, "127.0.0.1:28137", "http://127.0.0.1:28137", "owner", "OwnerPass123", "站长"); err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)
	resp, _ := getPage(t, c, base+"/discover")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("/discover = %d, want 404 (v3.21)", resp.StatusCode)
	}
	if _, err := fs.Stat(web.Templates(), "discover.html"); err == nil {
		t.Error("template discover.html must be removed (v3.21)")
	}
	layout := readTemplate(t, "layout.html")
	if strings.Contains(layout, "/discover") || strings.Contains(layout, "发现") {
		t.Error("layout.html still has a discover nav entry (v3.21)")
	}
}

// v3.21: editor toolbar shows the image button in M1 and #i-image is defined.
func TestEditorImageButtonAndPublishSizing(t *testing.T) {
	ed := readTemplate(t, "partials/editor.html")
	for _, needle := range []string{"data-editor-image", "data-editor-file", `accept="image/*"`, "data-editor-images"} {
		if !strings.Contains(ed, needle) {
			t.Errorf("editor.html is missing %q (v3.21 #52)", needle)
		}
	}
	js := readStatic(t, "js/app.js")
	for _, needle := range []string{"data-editor-image", "MAX_EDITOR_IMAGES", "演示模式，图片将在 M3 真实上传", "URL.createObjectURL"} {
		if !strings.Contains(js, needle) {
			t.Errorf("app.js is missing image-button logic %q (v3.21 #52)", needle)
		}
	}
	// sprite defines i-image
	sizes := readTemplate(t, "partials/icons.html")
	if !strings.Contains(sizes, `id="i-image"`) {
		t.Error("i-image symbol must be defined in the sprite (v3.21 #52)")
	}
}
