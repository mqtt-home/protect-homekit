package timeline

import (
	"errors"
	"os"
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
	s, err := New(dir, 24*time.Hour, 20*time.Second, sources())
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return now }
	changes := 0
	s.OnChange = func() { changes++ }

	if !s.Trigger() {
		t.Fatal("first trigger must take pictures")
	}
	now = now.Add(5 * time.Second)
	if s.Trigger() {
		t.Error("trigger within the minimum gap must be ignored")
	}
	now = now.Add(time.Hour)
	s.Trigger()

	entries := s.Entries()
	if len(entries) != 2 || changes != 2 {
		t.Fatalf("got %d entries, %d changes", len(entries), changes)
	}
	if entries[0].Time <= entries[1].Time {
		t.Error("newest entry must come first")
	}
	first := entries[1]
	if len(first.Images) != 2 || first.Images[0].Camera != "Fam. Arndt" || first.Images[1].Camera != "Eingang" {
		t.Errorf("images: %+v", first.Images)
	}
	if first.Images[0].File != "1797069600000-fam-arndt.jpg" {
		t.Errorf("file name: %s", first.Images[0].File)
	}

	// survives a restart
	s2, _ := New(dir, 24*time.Hour, 0, sources())
	s2.now = s.now
	if got := s2.Entries(); len(got) != 2 || got[1].Images[0].Camera != "Fam. Arndt" {
		t.Errorf("after restart: %+v", got)
	}

	// old entries and their files go away
	now = now.Add(23*time.Hour + 30*time.Minute)
	if got := s.Entries(); len(got) != 1 {
		t.Errorf("expected 1 entry after 24 h, got %d", len(got))
	}
	if _, err := os.Stat(s.Path(first.Images[0].File)); !os.IsNotExist(err) {
		t.Error("old picture must be deleted")
	}

	for _, bad := range []string{"../config.yaml", "x.jpg", "1797069600000-a/../b.jpg", ""} {
		if s.Path(bad) != "" {
			t.Errorf("%q must not resolve to a file", bad)
		}
	}
}

func TestOnMessage(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	for payload, want := range map[string]bool{
		`{"presence":true,"last-updated":"2026-12-12T09:59:58Z"}`:  true,
		`{"presence":true,"last-updated":"2026-12-12T08:00:00Z"}`:  false, // retained, old
		`{"presence":false,"last-updated":"2026-12-12T09:59:58Z"}`: false,
		`true`:            true,
		`false`:           false,
		`not json`:        false,
		`{"motion":true}`: true,
	} {
		taken := make(chan bool, 1)
		s, _ := New(t.TempDir(), time.Hour, 0, []Source{{Name: "a", Fetch: func() ([]byte, error) { taken <- true; return []byte("x"), nil }}})
		s.now = func() time.Time { return now }
		s.OnMessage("topic", []byte(payload))
		got := false
		select {
		case got = <-taken:
		case <-time.After(100 * time.Millisecond):
		}
		if got != want {
			t.Errorf("%s: triggered=%v, want %v", payload, got, want)
		}
	}
}
