package timeline

import (
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func sources() []Source {
	return []Source{
		{Name: "Fam. Arndt", Fetch: func() ([]byte, error) { return []byte("a"), nil }},
		{Name: "Eingang", Fetch: func() ([]byte, error) { return []byte("b"), nil }},
		{Name: "Broken", Fetch: func() ([]byte, error) { return nil, errors.New("offline") }},
	}
}

func TestTimeline(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	s, err := open(dir, 24*time.Hour, 20*time.Second, nil, sources(), clock)
	if err != nil {
		t.Fatal(err)
	}
	var changes atomic.Int32
	s.OnChange = func() { changes.Add(1) }

	if !s.Trigger("motion") {
		t.Fatal("first trigger must take pictures")
	}
	now = now.Add(5 * time.Second)
	if s.Trigger("motion") {
		t.Error("trigger within the minimum gap must be ignored")
	}
	// another kind within the gap joins the entry with its own pictures
	if !s.Trigger("door") {
		t.Error("the door must take pictures as well")
	}
	now = now.Add(time.Hour)
	s.Trigger("motion")

	entries := s.Entries()
	if len(entries) != 2 || changes.Load() != 6 {
		t.Fatalf("got %d entries, %d changes", len(entries), changes.Load())
	}
	if entries[0].Time <= entries[1].Time {
		t.Error("newest entry must come first")
	}
	first := entries[1]
	if len(first.Images) != 4 || first.Images[0].Camera != "Fam. Arndt" || first.Images[1].Camera != "Fam. Arndt" || first.Images[2].Camera != "Eingang" {
		t.Errorf("images: %+v", first.Images)
	}
	if first.Images[0].File != "1797069600000_0-fam-arndt.jpg" || first.Images[1].File != "1797069600000_5000-fam-arndt.jpg" {
		t.Errorf("file names: %s, %s", first.Images[0].File, first.Images[1].File)
	}
	if first.Images[1].Time != first.Time+5000 {
		t.Errorf("time of the second picture: %d", first.Images[1].Time)
	}
	if got := strings.Join(first.Triggers, ","); got != "motion,door" {
		t.Errorf("triggers: %s", got)
	}
	if got := strings.Join(entries[0].Triggers, ","); got != "motion" {
		t.Errorf("triggers of the second entry: %s", got)
	}

	// survives a restart
	if err := os.WriteFile(dir+"/1797069500000-eingang.jpg", []byte("old"), 0o644); err != nil { // of a version before the series
		t.Fatal(err)
	}
	s2, _ := open(dir, 24*time.Hour, 0, nil, sources(), clock)
	got := s2.Entries()
	if len(got) != 3 || got[1].Images[0].Camera != "Fam. Arndt" || len(got[1].Images) != 4 || strings.Join(got[1].Triggers, ",") != "motion,door" {
		t.Errorf("after restart: %+v", got)
	}
	if len(got) == 3 && (got[2].Time != 1797069500000 || got[2].Images[0].Time != 1797069500000 || len(got[2].Triggers) != 0) {
		t.Errorf("old picture after restart: %+v", got[2])
	}
	if err := os.Remove(dir + "/1797069500000-eingang.jpg"); err != nil {
		t.Fatal(err)
	}

	// old entries and their files go away
	now = now.Add(23*time.Hour + 30*time.Minute)
	if got := s.Entries(); len(got) != 1 {
		t.Errorf("expected 1 entry after 24 h, got %d", len(got))
	}
	if _, err := os.Stat(s.Path(first.Images[0].File)); !os.IsNotExist(err) {
		t.Error("old picture must be deleted")
	}
	if _, err := os.Stat(dir + "/1797069600000.json"); !os.IsNotExist(err) {
		t.Error("the triggers of the old entry must be deleted")
	}

	for _, bad := range []string{"../config.yaml", "x.jpg", "1797069600000-a/../b.jpg", "1797069600000.json", ""} {
		if s.Path(bad) != "" {
			t.Errorf("%q must not resolve to a file", bad)
		}
	}
}

func TestSeries(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	s, _ := New(t.TempDir(), time.Hour, 20*time.Second, []time.Duration{7 * time.Second, 0, 3 * time.Second},
		[]Source{{Name: "a", Fetch: func() ([]byte, error) { return []byte("x"), nil }}})
	s.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	var slept []time.Duration
	s.sleep = func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		slept = append(slept, d.Round(time.Second))
		now = now.Add(d.Round(time.Second))
	}
	if !s.Trigger("motion") {
		t.Fatal("no pictures")
	}
	if len(slept) != 2 || slept[0] != 3*time.Second || slept[1] != 4*time.Second {
		t.Errorf("waited %v", slept)
	}
	images := s.Entries()[0].Images
	if len(images) != 3 || images[1].File != "1797069600000_3000-a.jpg" || images[2].Time-images[0].Time != 7000 {
		t.Errorf("images: %+v", images)
	}
	for _, img := range images {
		if s.Path(img.File) == "" {
			t.Errorf("%s must resolve to a file", img.File)
		}
	}
}

func TestHandler(t *testing.T) {
	start := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	type step struct {
		after   time.Duration
		payload string
		want    bool
	}
	for name, steps := range map[string][]step{
		"hue": {
			{time.Minute, `{"presence":true,"last-updated":"2026-12-12T10:00:58Z"}`, true},
			{time.Second, `{"presence":true,"last-updated":"2026-12-12T10:00:58Z"}`, false}, // unchanged
			{time.Minute, `{"presence":false,"last-updated":"2026-12-12T10:01:58Z"}`, false},
			{time.Minute, `{"presence":true,"last-updated":"2026-12-12T10:02:58Z"}`, true},
		},
		"retained, old":        {{time.Minute, `{"presence":true,"last-updated":"2026-12-12T08:00:00Z"}`, false}},
		"state right at start": {{time.Second, `{"contact":false}`, false}, {time.Hour, `{"contact":false,"battery":90}`, false}},
		"door": {
			{time.Second, `{"contact":true,"battery":91}`, false},
			{time.Hour, `{"contact":false,"battery":91}`, true},
			{time.Minute, `{"contact":false,"battery":90}`, false},
			{time.Minute, `{"contact":true}`, false},
			{time.Minute, `{"contact":false}`, true},
		},
		"plain events":  {{time.Second, `true`, true}, {time.Second, `ON`, true}, {time.Second, `false`, false}, {time.Second, `"open"`, true}},
		"other payload": {{time.Minute, `not json`, false}, {time.Minute, `{"battery":90}`, false}, {time.Minute, `{"motion":true}`, true}, {time.Minute, `{"occupancy":true}`, false}},
	} {
		var mu sync.Mutex
		now := start
		taken := make(chan string, 1)
		s, _ := New(t.TempDir(), 24*time.Hour, 0, nil, []Source{{Name: "a", Fetch: func() ([]byte, error) { taken <- "x"; return []byte("x"), nil }}})
		s.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
		handle := s.Handler("door")
		for i, st := range steps {
			mu.Lock()
			now = now.Add(st.after)
			mu.Unlock()
			handle("topic", []byte(st.payload))
			got := false
			select {
			case <-taken:
				got = true
			case <-time.After(100 * time.Millisecond):
			}
			if got != st.want {
				t.Errorf("%s, step %d %s: triggered=%v, want %v", name, i, st.payload, got, st.want)
			}
		}
		if n := len(s.Entries()); n > 0 && s.Entries()[0].Triggers[0] != "door" {
			t.Errorf("%s: kind %v (%d entries)", name, s.Entries()[0].Triggers, n)
		}
	}
}
