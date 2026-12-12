package web

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/philipparndt/go-logger"
)

// eveProxy forwards /eve/... to an eve-cam-to-mqtt bridge, so that its cams
// (flood light, night vision, settings, video) show up in this web UI.
// Only the bridge's API and its video paths are forwarded, not its own page.
func eveProxy(target string) (http.Handler, error) {
	base, err := url.Parse(target)
	if err != nil {
		return nil, err
	}

	proxy := httputil.NewSingleHostReverseProxy(base)
	proxy.FlushInterval = -1 // server-sent events
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		logger.Debug("Eve bridge not reachable", "path", r.URL.Path, "error", err)
		http.Error(w, "eve bridge not reachable", http.StatusBadGateway)
	}

	return http.StripPrefix("/eve", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/go2rtc/") {
			http.NotFound(w, r)
			return
		}
		// The Host header stays as the browser sent it: the video websocket
		// of go2rtc only accepts requests whose Origin matches the Host.
		proxy.ServeHTTP(w, r)
	})), nil
}
