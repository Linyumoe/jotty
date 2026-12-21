package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestAdminAIPersonaFormValidationSurfacesErrors pins that invalid persona
// settings never fail silently: create AND edit forms both render the reason.
func TestAdminAIPersonaFormValidationSurfacesErrors(t *testing.T) {
	app, base, _ := aiTestApp(t)
	owner, _ := m4OwnerClient(t, base)
	_, page := getPage(t, owner, base+"/admin/ai")
	csrf := mustCSRF(t, page)

	// Create with an out-of-range temperature → 400 + visible message.
	bad := url.Values{
		"username": {"tempbot"}, "display_name": {"TempBot"}, "temperature": {"2.5"},
		"max_tokens": {"300"}, "daily_limit": {"3"}, "reply_limit": {"10"},
		"prompt": {"you are a test persona"}, "enabled": {"1"}, "_csrf": {csrf},
	}
	resp, body := postForm(t, owner, base+"/admin/ai/personas", bad)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "温度需在 0–1.5 之间") {
		t.Fatalf("invalid create = %d, message missing", resp.StatusCode)
	}
	// The rejected create must not wipe the form: typed values + open panel stay.
	for _, want := range []string{`value="tempbot"`, `value="TempBot"`, "you are a test persona", `class="ai-create" open`} {
		if !strings.Contains(body, want) {
			t.Errorf("rejected create lost %s", want)
		}
	}

	// Valid create.
	good := cloneValues(bad)
	good.Set("temperature", "0.9")
	resp, _ = postForm(t, owner, base+"/admin/ai/personas", good)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("valid create = %d", resp.StatusCode)
	}
	_, page = getPage(t, owner, base+"/admin/ai")
	var personaID string
	for _, line := range strings.Split(page, "\n") {
		if i := strings.Index(line, `data-persona-id="`); i >= 0 {
			rest := line[i+len(`data-persona-id="`):]
			if j := strings.Index(rest, `"`); j > 0 {
				personaID = rest[:j]
				break
			}
		}
	}
	if personaID == "" {
		t.Fatal("persona card not rendered")
	}

	// Edit with max_tokens below the minimum → 400 + banner message (the edit
	// form has no per-field error slot, so the general alert must carry it).
	badEdit := url.Values{
		"prompt": {"updated prompt"}, "temperature": {"0.8"}, "max_tokens": {"10"},
		"daily_limit": {"3"}, "reply_limit": {"10"}, "enabled": {"1"},
		"_csrf": {mustCSRF(t, page)},
	}
	resp, body = postForm(t, owner, base+"/admin/ai/personas/"+personaID, badEdit)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "最大输出 token 需为 64–2000 的整数") {
		t.Fatalf("invalid edit = %d, message missing", resp.StatusCode)
	}
	// The failing persona's editor re-opens so the error is visible in place.
	if !strings.Contains(body, `class="ai-persona__edit" open`) {
		t.Error("rejected edit did not re-open the persona editor")
	}

	// The stored persona must be untouched by the rejected edit.
	var prompt string
	if err := app.DB().QueryRow(`SELECT prompt FROM ai_personas WHERE id = ?`, personaID).Scan(&prompt); err != nil {
		t.Fatal(err)
	}
	if prompt != "you are a test persona" {
		t.Fatalf("rejected edit changed prompt to %q", prompt)
	}
}
