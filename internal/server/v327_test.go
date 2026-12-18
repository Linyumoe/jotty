package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/ops"
	"golang.org/x/net/html"
)

// v3.27 #54 — the heatmap horizontal scrollbar follows the same thin, subtle
// recipe as the sidebar (4-6px, translucent, hover darkens, surface track).
func TestV327HeatmapScrollbar(t *testing.T) {
	css := stripCSSComments(readStatic(t, "css/app.css"))
	for _, needle := range []string{
		".heatmap-scroll {", "scrollbar-width: thin", "scrollbar-color:",
		".heatmap-scroll::-webkit-scrollbar {", "height: 5px",
		".heatmap-scroll::-webkit-scrollbar-track", "background: transparent",
		".heatmap-scroll::-webkit-scrollbar-thumb", "border-radius: 99px",
		".heatmap-scroll:hover::-webkit-scrollbar-thumb", "32%",
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("heatmap scrollbar missing %q — #54", needle)
		}
	}
}

// v3.27 #56 — remove control is a small low-key disc with ≥40px hit area.
func TestV327CompactRemoveButton(t *testing.T) {
	css := stripCSSComments(readStatic(t, "css/app.css"))
	js := readStatic(t, "js/app.js")

	block := funcBody(css, ".editor__image-remove {", "}")
	for _, needle := range []string{"width: 40px", "height: 40px", "background: transparent"} {
		if !strings.Contains(block, needle) {
			t.Errorf("remove hit area must stay 40px transparent (missing %q) — #56", needle)
		}
	}
	for _, bad := range []string{"background: var(--md-error)", "box-shadow: 0 2px 8px"} {
		if strings.Contains(block, bad) {
			t.Errorf("solid red disc must be removed (found %q) — #56", bad)
		}
	}
	for _, needle := range []string{
		".editor__image-remove::before", "width: 26px", "height: 26px",
		".editor__image-remove .icon", "width: 22px", "height: 22px",
		".editor__image-remove:hover::before", ".editor__image-remove:focus-visible::before",
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("compact translucent remove chip missing %q — #56", needle)
		}
	}
	for _, needle := range []string{"class: 'editor__image-remove'", "dataset: { editorImageRemove:", "removeEditorImage("} {
		if !strings.Contains(js, needle) {
			t.Errorf("removable image handler missing %q — #56", needle)
		}
	}
}

// v3.27 #17/#57 — two-line card identity, single ⋮ alone on the right.
func TestV327TwoLineCardHead(t *testing.T) {
	card := readTemplate(t, "partials/note_card.html")
	css := stripCSSComments(readStatic(t, "css/app.css"))
	js := readStatic(t, "js/app.js")

	for _, needle := range []string{"note-card__meta-line--name", "note-card__meta-line--sub"} {
		if !strings.Contains(card, needle) {
			t.Errorf("card head missing two-line class %q — #57", needle)
		}
	}
	subOpen := strings.Index(card, `<div class="note-card__meta-line note-card__meta-line--sub">`)
	if subOpen < 0 {
		t.Fatal("sub identity line element not found — #57")
	}
	subBlock := funcBody(card[subOpen:], `<div class="note-card__meta-line note-card__meta-line--sub">`, `</div>`)
	if !strings.Contains(subBlock, `note-card__time`) {
		t.Error("time must be inside the sub (second) identity line — #57")
	}
	aStart := strings.Index(card, `<div class="note-card__actions">`)
	aEnd := strings.Index(card[aStart:], `</header>`)
	if aStart < 0 || aEnd < 0 {
		t.Fatal("card actions cluster or header not found — #57")
	}
	actionsBlock := card[aStart : aStart+aEnd]
	for _, bad := range []string{"note-card__time", "vis-tag", "pin-tag"} {
		if strings.Contains(actionsBlock, bad) {
			t.Errorf("⋮ must be alone on the right (found %q) — #57", bad)
		}
	}
	if strings.Count(card, `data-note-more`) != 1 {
		t.Errorf("card must have exactly one ⋮ trigger, got %d — #17", strings.Count(card, `data-note-more`))
	}
	if !strings.Contains(card, `pin-tag--marker`) {
		t.Error("always-on pin marker must be preserved — #57")
	}

	for _, needle := range []string{
		".note-card__meta {", "flex-direction: column",
		".note-card__meta-line--sub {", "white-space: nowrap",
		".note-card__actions {", "align-self: center",
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("two-line head CSS missing %q — #57", needle)
		}
	}
	for _, needle := range []string{"note-card__meta-line--name", "note-card__meta-line--sub", "nameLine, subLine"} {
		if !strings.Contains(js, needle) {
			t.Errorf("optimistic card head missing %q — #57", needle)
		}
	}
}

// v3.27 hotfix guard — the two-line head must keep the ⋮ wrapper (same shape
// as the optimistic JS card), and the header block must be tag-balanced. A
// stray </div> here makes the browser close <article> early and dump the note
// body outside the card, which visibly breaks the timeline layout.
func TestV327CardHeadTagBalance(t *testing.T) {
	card := readTemplate(t, "partials/note_card.html")
	start := strings.Index(card, `<header class="note-card__head">`)
	if start < 0 {
		t.Fatal("card head not found — #57")
	}
	endRel := strings.Index(card[start:], `</header>`)
	if endRel < 0 {
		t.Fatal("card head closing tag not found — #57")
	}
	head := card[start : start+endRel]
	if !strings.Contains(head, `note-card__more-wrap`) {
		t.Error("⋮ wrapper missing; SSR and optimistic cards must share the same shape — #57")
	}
	opens := strings.Count(head, `<div`)
	closes := strings.Count(head, `</div>`)
	if opens != closes {
		t.Errorf("card head <div> imbalance: %d open vs %d close — #57", opens, closes)
	}
}

func hasClass(n *html.Node, name string) bool {
	if n == nil || n.Type != html.ElementNode {
		return false
	}
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, c := range strings.Fields(a.Val) {
				if c == name {
					return true
				}
			}
		}
	}
	return false
}

func countCardBodies(n *html.Node, inCard bool) (inside, outside int) {
	if n.Type == html.ElementNode {
		if n.Data == "article" && hasClass(n, "note-card") {
			inCard = true
		}
		if n.Data == "div" && hasClass(n, "note-card__body") {
			if inCard {
				inside++
			} else {
				outside++
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		ci, co := countCardBodies(c, inCard)
		inside += ci
		outside += co
	}
	return
}

// v3.27 rendered smoke: real home HTML shows both identity lines, ⋮ and the
// pin marker; profile renders the heatmap scroller.
func TestV327RenderedShell(t *testing.T) {
	dir := t.TempDir()
	owner, err := ops.Init(dir, "127.0.0.1:28143", "http://127.0.0.1:28143", "owner", "OwnerPass123", "站长")
	if err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	m5Memo(t, app, owner.ID, "卡片渲染检查 #测试", "public")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	resp, loginPage := getPage(t, c, base+"/login")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login page = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, loginPage)
	resp, _ = postForm(t, c, base+"/login", url.Values{"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("owner login = %d", resp.StatusCode)
	}
	resp, home := getPage(t, c, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner home = %d", resp.StatusCode)
	}
	if !strings.Contains(home, `note-card__meta-line--name`) || !strings.Contains(home, `note-card__meta-line--sub`) {
		t.Error("rendered home must show both identity lines — #57")
	}
	if strings.Count(home, `data-note-more`) == 0 {
		t.Error("rendered home must show ⋮ triggers — #17")
	}
	sub := strings.Index(home, `note-card__meta-line--sub`)
	more := strings.Index(home, `data-note-more`)
	if sub < 0 || more < 0 || sub > more {
		t.Error("identity lines must precede the right-aligned ⋮ — #57")
	}
	doc, err := html.Parse(strings.NewReader(home))
	if err != nil {
		t.Fatalf("parse rendered home: %v", err)
	}
	inside, outside := countCardBodies(doc, false)
	if inside == 0 {
		t.Error("rendered home has no card body inside a note card — #57")
	}
	if outside > 0 {
		t.Errorf("rendered home has %d card bodies outside <article>; a stray closing tag broke the card — #57", outside)
	}

	resp, profile := getPage(t, c, base+"/u/owner")
	if resp.StatusCode == http.StatusOK {
		if !strings.Contains(profile, `heatmap-scroll`) {
			t.Error("profile must render the heatmap scroller — #54")
		}
	}
}
