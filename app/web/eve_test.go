package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mqtt-home/protect-homekit/config"
)

func TestEveProxy(t *testing.T) {
	var got []string
	eve := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		if r.Host != "example.com" {
			t.Errorf("host %q forwarded, want the host of the request (websocket origin check)", r.Host)
		}
		_, _ = io.WriteString(w, `[{"name":"eingang"}]`)
	}))
	defer eve.Close()

	ws := NewWebServer(nil, config.WebConfig{EveURL: eve.URL})

	cases := []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/eve/api/cameras", "", 200},
		{"POST", "/eve/api/cameras/eingang/light", `{"state":"ON"}`, 200},
		{"GET", "/eve/go2rtc/api/ws?src=eingang", "", 200},
		{"GET", "/eve/", "", 404},
		{"GET", "/eve/index.html", "", 404},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		ws.router.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, strings.NewReader(c.body)))
		if rec.Code != c.code {
			t.Errorf("%s %s: got %d, want %d", c.method, c.path, rec.Code, c.code)
		}
	}

	want := []string{
		"GET /api/cameras ",
		`POST /api/cameras/eingang/light {"state":"ON"}`,
		"GET /go2rtc/api/ws?src=eingang ",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("forwarded %q, want %q", got, want)
	}
}

func TestEveProxyDisabled(t *testing.T) {
	ws := NewWebServer(nil, config.WebConfig{})
	rec := httptest.NewRecorder()
	ws.router.ServeHTTP(rec, httptest.NewRequest("POST", "/eve/api/cameras/eingang/light", nil))
	if rec.Code == 200 {
		t.Errorf("expected no eve route without eve_url, got %d", rec.Code)
	}
}
