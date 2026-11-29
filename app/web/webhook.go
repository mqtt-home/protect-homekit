package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/philipparndt/go-logger"
)

const (
	// What is kept of the calls, in memory only: enough to see afterwards
	// what triggered an alarm, small enough for the pod's memory limit.
	webhookKeep    = 30
	webhookMaxBody = 512 << 10
)

// webhookCall is one call of the webhook as Protect's Alarm Manager made it.
type webhookCall struct {
	ID          int       `json:"id"`
	Time        time.Time `json:"time"`
	Camera      string    `json:"camera"`
	Event       string    `json:"event"`
	Method      string    `json:"method"`
	ContentType string    `json:"content_type"`
	Size        int       `json:"size"`
	Truncated   bool      `json:"truncated"`
	HasImage    bool      `json:"has_image"`

	body  []byte
	image []byte
}

type webhookLog struct {
	mu    sync.Mutex
	next  int
	calls []*webhookCall
}

func (l *webhookLog) add(c *webhookCall) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next++
	c.ID = l.next
	l.calls = append(l.calls, c)
	if len(l.calls) > webhookKeep {
		l.calls = l.calls[len(l.calls)-webhookKeep:]
	}
}

// list returns the calls, newest first.
func (l *webhookLog) list() []*webhookCall {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*webhookCall, 0, len(l.calls))
	for i := len(l.calls) - 1; i >= 0; i-- {
		out = append(out, l.calls[i])
	}
	return out
}

func (l *webhookLog) get(id int) *webhookCall {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range l.calls {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// SetWebhook sets what a call of /api/webhook/{camera}/{event} does; it
// reports whether camera and event were valid.
func (ws *WebServer) SetWebhook(f func(camera, event string) bool) {
	ws.webhook = f
}

// handleWebhook turns a call from Protect's Alarm Manager into an MQTT event.
// The URL says which camera and which event; the body (with "Use Thumbnails"
// it carries a picture of what triggered the alarm) is only kept for a look
// at it afterwards, see /api/webhook/recent.
func (ws *WebServer) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if ws.webhook == nil {
		http.Error(w, "MQTT is not configured", http.StatusServiceUnavailable)
		return
	}
	camera, event := chi.URLParam(r, "camera"), chi.URLParam(r, "event")
	if !ws.webhook(camera, event) {
		http.Error(w, "unknown camera or invalid event", http.StatusNotFound)
		return
	}
	// The event is out already; the body is read before answering, because
	// it may no longer be readable afterwards.
	body, _ := io.ReadAll(io.LimitReader(r.Body, webhookMaxBody+1))
	w.WriteHeader(http.StatusNoContent)

	call := &webhookCall{
		Time:        time.Now(),
		Camera:      camera,
		Event:       event,
		Method:      r.Method,
		ContentType: r.Header.Get("Content-Type"),
		Size:        len(body),
	}
	if len(body) > webhookMaxBody {
		body = body[:webhookMaxBody]
		call.Truncated = true
	}
	call.body = body
	call.image = findImage(body)
	call.HasImage = call.image != nil
	ws.webhooks.add(call)
	logger.Debug("Webhook", "camera", camera, "event", event, "bytes", call.Size, "image", call.HasImage)
}

func (ws *WebServer) webhookRecent(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, ws.webhooks.list())
}

func (ws *WebServer) webhookCall(r *http.Request) *webhookCall {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	return ws.webhooks.get(id)
}

// webhookBody returns the body of a call as it was received.
func (ws *WebServer) webhookBody(w http.ResponseWriter, r *http.Request) {
	c := ws.webhookCall(r)
	if c == nil {
		http.NotFound(w, r)
		return
	}
	// Never as HTML: the body is whatever the caller sent.
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(c.body)
}

func (ws *WebServer) webhookImage(w http.ResponseWriter, r *http.Request) {
	c := ws.webhookCall(r)
	if c == nil || c.image == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(c.image))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(c.image)
}

// findImage returns the first picture inside a JSON body: a string value that
// is a JPEG or PNG in base64, with or without a "data:image/...;base64,"
// prefix. Where Protect puts the thumbnail is not documented, so every string
// is looked at.
func findImage(body []byte) []byte {
	var v any
	if json.Unmarshal(body, &v) != nil {
		return nil
	}
	return imageIn(v)
}

func imageIn(v any) []byte {
	switch t := v.(type) {
	case string:
		return decodeImage(t)
	case []any:
		for _, e := range t {
			if img := imageIn(e); img != nil {
				return img
			}
		}
	case map[string]any:
		for _, e := range t {
			if img := imageIn(e); img != nil {
				return img
			}
		}
	}
	return nil
}

func decodeImage(s string) []byte {
	if strings.HasPrefix(s, "data:") {
		i := strings.Index(s, ",")
		if i < 0 {
			return nil
		}
		s = s[i+1:]
	}
	if len(s) < 64 {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		if data, err = base64.RawStdEncoding.DecodeString(s); err != nil {
			return nil
		}
	}
	if bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}) || bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return data
	}
	return nil
}
