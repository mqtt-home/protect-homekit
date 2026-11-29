package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mqtt-home/protect-homekit/config"
)

func TestWebhook(t *testing.T) {
	ws := NewWebServer(nil, config.WebConfig{})

	call := func(method, path string) int {
		rec := httptest.NewRecorder()
		ws.router.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec.Code
	}

	if got := call("POST", "/api/webhook/fam-arndt/motion"); got != http.StatusServiceUnavailable {
		t.Errorf("without MQTT: got %d, want 503", got)
	}

	var seen [][2]string
	ws.SetWebhook(func(camera, event string) bool {
		seen = append(seen, [2]string{camera, event})
		return camera == "fam-arndt"
	})
	if got := call("POST", "/api/webhook/fam-arndt/motion"); got != http.StatusNoContent {
		t.Errorf("POST: got %d, want 204", got)
	}
	if got := call("GET", "/api/webhook/fam-arndt/motion"); got != http.StatusNoContent {
		t.Errorf("GET: got %d, want 204", got)
	}
	if got := call("POST", "/api/webhook/nobody/motion"); got != http.StatusNotFound {
		t.Errorf("unknown camera: got %d, want 404", got)
	}
	if len(seen) != 3 || seen[0] != [2]string{"fam-arndt", "motion"} {
		t.Errorf("handler saw %v", seen)
	}
}

func TestWebhookKeepsTheCallAndItsPicture(t *testing.T) {
	ws := NewWebServer(nil, config.WebConfig{})
	ws.SetWebhook(func(string, string) bool { return true })

	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 100)...)
	body := `{"alarm":{"name":"x","triggers":[{"key":"motion"}],"thumbnail":"data:image/jpeg;base64,` +
		base64.StdEncoding.EncodeToString(jpeg) + `"}}`

	rec := httptest.NewRecorder()
	ws.router.ServeHTTP(rec, httptest.NewRequest("POST", "/api/webhook/fam-arndt/motion", strings.NewReader(body)))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("got %d", rec.Code)
	}
	// a call without a body is kept as well
	ws.router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/webhook/fam-arndt/motion", nil))

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		ws.router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec
	}

	var calls []webhookCall
	if err := json.Unmarshal(get("/api/webhook/recent").Body.Bytes(), &calls); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0].ID != 2 || calls[0].HasImage || !calls[1].HasImage || calls[1].Size != len(body) {
		t.Fatalf("recent: %+v", calls)
	}
	if got := get("/api/webhook/recent/1/image"); got.Code != 200 || !bytes.Equal(got.Body.Bytes(), jpeg) || got.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("image: %d %s", got.Code, got.Header().Get("Content-Type"))
	}
	if got := get("/api/webhook/recent/1"); got.Body.String() != body || !strings.HasPrefix(got.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("body: %q", got.Header().Get("Content-Type"))
	}
	if got := get("/api/webhook/recent/2/image"); got.Code != http.StatusNotFound {
		t.Errorf("call without picture: got %d", got.Code)
	}
}

func TestWebhookLogIsBounded(t *testing.T) {
	var l webhookLog
	for i := 0; i < webhookKeep+5; i++ {
		l.add(&webhookCall{})
	}
	if got := l.list(); len(got) != webhookKeep || got[0].ID != webhookKeep+5 {
		t.Errorf("kept %d, newest id %d", len(got), got[0].ID)
	}
}
