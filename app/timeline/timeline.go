// Package timeline keeps a picture of selected cameras for every trigger
// (for example motion at an external sensor) of the last hours.
package timeline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/philipparndt/go-logger"
)

// Source is one camera of the timeline.
type Source struct {
	Name  string
	Fetch func() ([]byte, error)
}

type Image struct {
	Camera string `json:"camera"`
	File   string `json:"file"`
}

type Entry struct {
	// Time in Unix milliseconds, like the camera API.
	Time   int64   `json:"time"`
	Images []Image `json:"images"`
}

type Store struct {
	dir     string
	keep    time.Duration
	minGap  time.Duration
	sources []Source
	now     func() time.Time

	// OnChange is called after an entry was added.
	OnChange func()

	mu      sync.Mutex
	entries []Entry // oldest first
	last    time.Time
}

const maxEntries = 1000

var fileName = regexp.MustCompile(`^(\d{13})-([a-z0-9-]+)\.jpg$`)

func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// New loads what is left from before a restart and removes what is too old.
func New(dir string, keep, minGap time.Duration, sources []Source) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, keep: keep, minGap: minGap, sources: sources, now: time.Now}
	if err := s.load(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.prune()
	s.mu.Unlock()
	return s, nil
}

func (s *Store) label(slugName string) string {
	for _, src := range s.sources {
		if slug(src.Name) == slugName {
			return src.Name
		}
	}
	return slugName
}

func (s *Store) load() error {
	files, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	byTime := map[int64]*Entry{}
	for _, f := range files {
		m := fileName.FindStringSubmatch(f.Name())
		if m == nil {
			continue
		}
		ms, _ := strconv.ParseInt(m[1], 10, 64)
		e := byTime[ms]
		if e == nil {
			e = &Entry{Time: ms}
			byTime[ms] = e
		}
		e.Images = append(e.Images, Image{Camera: s.label(m[2]), File: f.Name()})
	}
	order := func(camera string) int {
		for i, src := range s.sources {
			if src.Name == camera {
				return i
			}
		}
		return len(s.sources)
	}
	for _, e := range byTime {
		sort.SliceStable(e.Images, func(i, j int) bool { return order(e.Images[i].Camera) < order(e.Images[j].Camera) })
		s.entries = append(s.entries, *e)
	}
	sort.Slice(s.entries, func(i, j int) bool { return s.entries[i].Time < s.entries[j].Time })
	return nil
}

// prune must be called with s.mu held.
func (s *Store) prune() {
	limit := s.now().Add(-s.keep).UnixMilli()
	drop := 0
	for drop < len(s.entries) && (s.entries[drop].Time < limit || len(s.entries)-drop > maxEntries) {
		for _, img := range s.entries[drop].Images {
			_ = os.Remove(filepath.Join(s.dir, img.File))
		}
		drop++
	}
	s.entries = append([]Entry(nil), s.entries[drop:]...)
}

// Trigger takes a picture of every camera, unless the last trigger was less
// than the minimum gap ago. It reports whether pictures were taken.
func (s *Store) Trigger() bool {
	at := s.now()
	s.mu.Lock()
	if !s.last.IsZero() && at.Sub(s.last) < s.minGap {
		s.mu.Unlock()
		return false
	}
	s.last = at
	s.mu.Unlock()

	ms := at.UnixMilli()
	images := make([]*Image, len(s.sources))
	var wg sync.WaitGroup
	for i, src := range s.sources {
		wg.Add(1)
		go func() {
			defer wg.Done()
			data, err := src.Fetch()
			if err != nil {
				logger.Warn("Timeline: no picture", "camera", src.Name, "error", err)
				return
			}
			name := fmt.Sprintf("%013d-%s.jpg", ms, slug(src.Name))
			if err = os.WriteFile(filepath.Join(s.dir, name), data, 0o644); err != nil {
				logger.Error("Timeline: failed to store picture", "camera", src.Name, "error", err)
				return
			}
			images[i] = &Image{Camera: src.Name, File: name}
		}()
	}
	wg.Wait()

	entry := Entry{Time: ms}
	for _, img := range images {
		if img != nil {
			entry.Images = append(entry.Images, *img)
		}
	}
	if len(entry.Images) == 0 {
		return false
	}

	s.mu.Lock()
	s.entries = append(s.entries, entry)
	s.prune()
	s.mu.Unlock()

	if s.OnChange != nil {
		s.OnChange()
	}
	return true
}

// Entries returns the entries of the kept period, newest first.
func (s *Store) Entries() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	out := make([]Entry, 0, len(s.entries))
	for i := len(s.entries) - 1; i >= 0; i-- {
		out = append(out, s.entries[i])
	}
	return out
}

// Path returns the file of a picture, or "" for anything that is not one.
func (s *Store) Path(file string) string {
	if !fileName.MatchString(file) {
		return ""
	}
	return filepath.Join(s.dir, file)
}

// OnMessage handles the MQTT trigger: JSON with "presence": true (Hue motion
// sensor) or a plain "true"/"ON". A retained message from before the start is
// recognised by its "last-updated" time and ignored.
func (s *Store) OnMessage(_ string, payload []byte) {
	var msg struct {
		Presence    *bool      `json:"presence"`
		Motion      *bool      `json:"motion"`
		LastUpdated *time.Time `json:"last-updated"`
	}
	text := strings.ToLower(strings.TrimSpace(string(payload)))
	active := text == "true" || text == "on"
	if !active && json.Unmarshal(payload, &msg) == nil {
		active = (msg.Presence != nil && *msg.Presence) || (msg.Motion != nil && *msg.Motion)
		if msg.LastUpdated != nil && s.now().Sub(*msg.LastUpdated) > time.Minute {
			return
		}
	}
	if active {
		go s.Trigger()
	}
}
