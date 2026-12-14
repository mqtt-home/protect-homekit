package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	"io"
	"net/http"
	_ "net/http/pprof"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mqtt-home/protect-homekit/bridge"
	"github.com/mqtt-home/protect-homekit/config"
	"github.com/mqtt-home/protect-homekit/mqttpub"
	"github.com/mqtt-home/protect-homekit/timeline"
	"github.com/mqtt-home/protect-homekit/version"
	"github.com/mqtt-home/protect-homekit/web"
	"github.com/philipparndt/go-logger"
	gwconfig "github.com/philipparndt/mqtt-gateway/config"
	"github.com/philipparndt/mqtt-gateway/mqtt"
)

func main() {
	logger.Init("info", logger.Logger())
	logger.Info("protect-homekit", "version", version.Info())

	if len(os.Args) < 2 {
		logger.Error("No configuration file specified")
		os.Exit(1)
	}

	configFile := os.Args[1]
	logger.Info("Configuration file", "path", configFile)

	cfg, err := config.LoadConfig(configFile)
	if err != nil {
		logger.Error("Failed to load configuration", "error", err)
		os.Exit(1)
	}
	logger.SetLevel(cfg.LogLevel)

	// Persisted pairing state lives next to the config file unless overridden.
	if cfg.HomeKit.StorageDir == "" {
		cfg.HomeKit.StorageDir = filepath.Join(filepath.Dir(configFile), "hap")
	}

	initPprof(cfg.Pprof)

	b := bridge.New(cfg)

	var listeners []func(bridge.CameraInfo)

	var webServer *web.WebServer
	if cfg.Web.Enabled {
		webServer = web.NewWebServer(b, cfg.Web)
		listeners = append(listeners, webServer.BroadcastCamera)
	}

	var publisher *mqttpub.Publisher
	if cfg.MQTT.Enabled() {
		mqtt.Start(gwconfig.MQTTConfig{
			URL:      cfg.MQTT.URL,
			Username: cfg.MQTT.Username,
			Password: cfg.MQTT.Password,
			Topic:    cfg.MQTT.Topic,
			QoS:      cfg.MQTT.QoS,
			Retain:   true,
		}, "protect_homekit")
		publisher = mqttpub.New(cfg.MQTT.Topic, mqtt.PublishAbsolute)
		listeners = append(listeners, publisher.OnCamera)
		if webServer != nil {
			webServer.SetWebhook(func(camera, event string) bool {
				return publisher.Webhook(b.CameraInfos(), camera, event)
			})
		}
		logger.Info("Publishing camera state to MQTT", "topic", cfg.MQTT.Topic)
	}

	if cfg.Timeline.Enabled() {
		if webServer == nil || !cfg.MQTT.Enabled() {
			logger.Warn("Timeline needs web.enabled and mqtt.url, it stays off")
		} else if store, err := newTimeline(cfg, b); err != nil {
			logger.Error("Failed to set up the timeline", "error", err)
		} else {
			webServer.SetTimeline(store, cfg.Timeline.Title)
			for _, trigger := range cfg.Timeline.AllTriggers() {
				mqtt.Subscribe(trigger.Topic, store.Handler(trigger.Kind))
				logger.Info("Timeline trigger", "topic", trigger.Topic, "kind", trigger.Kind)
			}
			logger.Info("Timeline enabled", "cameras", cfg.Timeline.Cameras)
		}
	}

	b.SetUpdateListener(func(info bridge.CameraInfo) {
		for _, l := range listeners {
			l(info)
		}
	})

	if err := b.Start(); err != nil {
		logger.Error("Failed to start bridge", "error", err)
		os.Exit(1)
	}

	if webServer != nil {
		go func() {
			port := cfg.Web.Port
			logger.Info("Web interface available", "url", "http://localhost:"+strconv.Itoa(port))
			if err := webServer.Start(port); err != nil {
				logger.Error("Failed to start web server", "error", err)
			}
		}()
	}

	// Retained state for every camera, also for the ones that stay quiet.
	if publisher != nil {
		for _, info := range b.CameraInfos() {
			publisher.OnCamera(info)
		}
	}

	logger.Info("Application ready")

	quitChannel := make(chan os.Signal, 1)
	signal.Notify(quitChannel, syscall.SIGINT, syscall.SIGTERM)
	<-quitChannel

	b.Stop()
	if publisher != nil {
		publisher.Close()
		mqtt.Stop()
	}
	logger.Info("Shutdown complete")
}

// initPprof serves the Go pprof endpoint when enabled in the config. The
// net/http/pprof import registers its handlers on the default mux, which only
// this listener serves.
func initPprof(cfg config.PprofConfig) {
	if !cfg.Enabled {
		return
	}
	addr := cfg.Bind + ":" + strconv.Itoa(cfg.Port)
	logger.Info("pprof profiling enabled", "address", addr)
	go func() {
		if err := http.ListenAndServe(addr, nil); err != nil {
			logger.Error("pprof server stopped", "error", err)
		}
	}()
}

// newTimeline wires the cameras of the timeline: Protect cameras by their
// name, cams of the eve-cam-to-mqtt bridge as "eve:<name>".
func newTimeline(cfg config.Config, b *bridge.Bridge) (*timeline.Store, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	var sources []timeline.Source
	for _, name := range cfg.Timeline.Cameras {
		if eve, ok := strings.CutPrefix(name, "eve:"); ok {
			if cfg.Web.EveURL == "" {
				return nil, fmt.Errorf("timeline camera %q needs web.eve_url", name)
			}
			snapshotURL := strings.TrimRight(cfg.Web.EveURL, "/") + "/api/cameras/" + url.PathEscape(eve) + "/snapshot.jpg"
			sources = append(sources, timeline.Source{Name: strings.ToUpper(eve[:1]) + eve[1:], Fetch: func() ([]byte, error) {
				res, err := client.Get(snapshotURL)
				if err != nil {
					return nil, err
				}
				defer res.Body.Close()
				if res.StatusCode != http.StatusOK {
					return nil, fmt.Errorf("eve bridge: %s", res.Status)
				}
				return io.ReadAll(io.LimitReader(res.Body, 8<<20))
			}})
			continue
		}
		sources = append(sources, timeline.Source{Name: name, Fetch: func() ([]byte, error) {
			for _, info := range b.CameraInfos() {
				if info.Name == name {
					return protectPicture(b, info.ID)
				}
			}
			return nil, fmt.Errorf("no Protect camera named %q", name)
		}})
	}

	hours := cfg.Timeline.Hours
	if hours <= 0 {
		hours = 24
	}
	gap := cfg.Timeline.MinGapSeconds
	if gap <= 0 {
		gap = 20
	}
	dir := cfg.Timeline.Dir
	if dir == "" {
		dir = filepath.Join(filepath.Dir(cfg.HomeKit.StorageDir), "timeline")
	}
	seconds := cfg.Timeline.ShotsSeconds
	if len(seconds) == 0 {
		seconds = []float64{0, 3, 7}
	}
	shots := make([]time.Duration, len(seconds))
	for i, sec := range seconds {
		shots[i] = time.Duration(sec * float64(time.Second))
	}
	return timeline.New(dir, time.Duration(hours)*time.Hour, time.Duration(gap)*time.Second, shots, sources)
}

// minPictureWidth is what a timeline picture should at least have.
const minPictureWidth = 640

// protectPicture takes the NVR snapshot; when that is too small (UniFi Access
// intercoms only deliver 270x360) it grabs a frame from the video stream.
func protectPicture(b *bridge.Bridge, id string) ([]byte, error) {
	snapshot, err := b.FreshSnapshot(id, 1280, 0)
	if err == nil {
		if cfg, _, decodeErr := image.DecodeConfig(bytes.NewReader(snapshot)); decodeErr == nil && cfg.Width >= minPictureWidth {
			return snapshot, nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	frame, frameErr := b.StreamFrame(ctx, id)
	if frameErr == nil {
		return frame, nil
	}
	if err == nil {
		logger.Debug("Timeline: no stream frame, keeping the small snapshot", "error", frameErr)
		return snapshot, nil
	}
	return nil, err
}
