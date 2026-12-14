// Package timeline keeps pictures of selected cameras for every trigger
// (for example motion at an external sensor, or the door) of the last hours.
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
	"sync/atomic"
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
	// Time the picture was taken, in Unix milliseconds.
	Time int64 `json:"time"`
}

type Entry struct {
	// Time in Unix milliseconds, like the camera API.
	Time int64 `json:"time"`
	// Triggers that led to the entry, in their order: "motion", "door", ...
	Triggers []string `json:"triggers"`
	// Images by camera, then by time: every trigger takes a series, because
	// a person is often only in the picture a few seconds later.
	Images []Image `json:"images"`
}

// meta is what the file names do not carry, kept next to the pictures.
type meta struct {
	Triggers []string `json:"triggers"`
}

type Store struct {
	dir     string
	keep    time.Duration
	minGap  time.Duration
	shots   []time.Duration
	sources []Source
	now     func() time.Time
	sleep   func(time.Duration)

	// OnChange is called after an entry was added.
	OnChange func()

	mu      sync.Mutex
	entries []*Entry // oldest first
	last    map[string]time.Time
}

const maxEntries = 400

// <time of the entry>_<milliseconds after it>-<camera>.jpg; pictures of
// before the series have no offset.
var fileName = regexp.MustCompile(`^(\d{13})(?:_(\d{1,9}))?-([a-z0-9-]+)\.jpg$`)

func metaName(ms int64) string { return fmt.Sprintf("%013d.json", ms) }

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
// shots are the delays after a trigger at which a picture is taken; without
// any there is one picture right away.
func New(dir string, keep, minGap time.Duration, shots []time.Duration, sources []Source) (*Store, error) {
	return open(dir, keep, minGap, shots, sources, time.Now)
}

func open(dir string, keep, minGap time.Duration, shots []time.Duration, sources []Source, now func() time.Time) (*Store, error) {
	if len(shots) == 0 {
		shots = []time.Duration{0}
	}
	shots = append([]time.Duration(nil), shots...)
	sort.Slice(shots, func(i, j int) bool { return shots[i] < shots[j] })
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir: dir, keep: keep, minGap: minGap, shots: shots, sources: sources,
		now: now, sleep: time.Sleep, last: map[string]time.Time{},
	}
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

func (s *Store) order(camera string) int {
	for i, src := range s.sources {
		if src.Name == camera {
			return i
		}
	}
	return len(s.sources)
}

// sortImages orders by camera, then by time.
func (s *Store) sortImages(images []Image) {
	sort.SliceStable(images, func(i, j int) bool {
		if a, b := s.order(images[i].Camera), s.order(images[j].Camera); a != b {
			return a < b
		}
		return images[i].Time < images[j].Time
	})
}

func (s *Store) load() error {
	files, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	byTime := map[int64]*Entry{}
	var metas []string
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".json") {
			metas = append(metas, f.Name())
			continue
		}
		m := fileName.FindStringSubmatch(f.Name())
		if m == nil {
			continue
		}
		ms, _ := strconv.ParseInt(m[1], 10, 64)
		offset, _ := strconv.ParseInt(m[2], 10, 64)
		e := byTime[ms]
		if e == nil {
			e = &Entry{Time: ms}
			byTime[ms] = e
		}
		e.Images = append(e.Images, Image{Camera: s.label(m[3]), File: f.Name(), Time: ms + offset})
	}
	for _, name := range metas {
		ms, err := strconv.ParseInt(strings.TrimSuffix(name, ".json"), 10, 64)
		if err != nil || name != metaName(ms) {
			continue
		}
		e := byTime[ms]
		if e == nil {
			// no picture was taken for it
			_ = os.Remove(filepath.Join(s.dir, name))
			continue
		}
		var m meta
		if data, err := os.ReadFile(filepath.Join(s.dir, name)); err == nil && json.Unmarshal(data, &m) == nil {
			e.Triggers = m.Triggers
		}
	}
	for _, e := range byTime {
		s.sortImages(e.Images)
		s.entries = append(s.entries, e)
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
		_ = os.Remove(filepath.Join(s.dir, metaName(s.entries[drop].Time)))
		drop++
	}
	if drop > 0 {
		s.entries = append([]*Entry(nil), s.entries[drop:]...)
	}
}

// saveMeta must be called with s.mu held.
func (s *Store) saveMeta(e *Entry) {
	data, _ := json.Marshal(meta{Triggers: e.Triggers})
	if err := os.WriteFile(filepath.Join(s.dir, metaName(e.Time)), data, 0o644); err != nil {
		logger.Error("Timeline: failed to store the trigger", "error", err)
	}
}

// Trigger takes a series of pictures of every camera and returns when it is
// done, reporting whether there is any picture. A trigger of the same kind
// within the minimum gap is ignored; one of another kind (the door after the
// motion) joins the entry of the first and adds its own series.
func (s *Store) Trigger(kind string) bool {
	at := s.now()
	s.mu.Lock()
	if last, ok := s.last[kind]; ok && at.Sub(last) < s.minGap {
		s.mu.Unlock()
		return false
	}
	s.last[kind] = at

	var e *Entry
	if n := len(s.entries); n > 0 {
		if latest := s.entries[n-1]; at.Sub(time.UnixMilli(latest.Time)) < s.minGap {
			e = latest
			e.Triggers = append(e.Triggers, kind)
		}
	}
	if e == nil {
		ms := at.UnixMilli()
		if n := len(s.entries); n > 0 && s.entries[n-1].Time >= ms {
			ms = s.entries[n-1].Time + 1
		}
		e = &Entry{Time: ms, Triggers: []string{kind}}
		s.entries = append(s.entries, e)
	}
	s.saveMeta(e)
	s.mu.Unlock()

	var taken atomic.Int32
	var wg sync.WaitGroup
	for _, src := range s.sources {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := s.now()
			for _, delay := range s.shots {
				if wait := delay - s.now().Sub(start); wait > 0 {
					s.sleep(wait)
				}
				if s.shoot(e, src) {
					taken.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	return taken.Load() > 0
}

// shoot adds one picture of the camera to the entry.
func (s *Store) shoot(e *Entry, src Source) bool {
	data, err := src.Fetch()
	if err != nil {
		logger.Warn("Timeline: no picture", "camera", src.Name, "error", err)
		return false
	}
	at := s.now().UnixMilli()
	if at < e.Time {
		at = e.Time
	}

	s.mu.Lock()
	// two pictures of a camera never share a name
	for _, img := range e.Images {
		if img.Camera == src.Name && img.Time >= at {
			at = img.Time + 1
		}
	}
	name := fmt.Sprintf("%013d_%d-%s.jpg", e.Time, at-e.Time, slug(src.Name))
	if err = os.WriteFile(filepath.Join(s.dir, name), data, 0o644); err != nil {
		s.mu.Unlock()
		logger.Error("Timeline: failed to store picture", "camera", src.Name, "error", err)
		return false
	}
	e.Images = append(e.Images, Image{Camera: src.Name, File: name, Time: at})
	s.sortImages(e.Images)
	s.prune()
	s.mu.Unlock()

	if s.OnChange != nil {
		s.OnChange()
	}
	return true
}

// Entries returns the entries of the kept period, newest first. An entry
// shows up with its first picture.
func (s *Store) Entries() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	out := make([]Entry, 0, len(s.entries))
	for i := len(s.entries) - 1; i >= 0; i-- {
		e := s.entries[i]
		if len(e.Images) == 0 {
			continue
		}
		out = append(out, Entry{
			Time:     e.Time,
			Triggers: append([]string{}, e.Triggers...),
			Images:   append([]Image(nil), e.Images...),
		})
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

// settle is how long after subscribing a state only counts as the state of
// before (a retained message), not as a change.
const settle = 10 * time.Second

// Handler returns the MQTT listener of one trigger of the given kind
// ("motion", "door", ...).
//
// A plain "true"/"ON"/"open" is an event and triggers every time. JSON is a
// state and triggers when it becomes active: "presence", "motion" or
// "occupancy" true (motion sensors), "contact" false or "open" true (door
// contacts, which also report unchanged every now and then). A retained
// message from before the start is recognised by its "last-updated" time
// (Hue) or by arriving right after subscribing, and ignored.
func (s *Store) Handler(kind string) func(topic string, payload []byte) {
	var mu sync.Mutex
	var state *bool
	subscribed := s.now()

	return func(_ string, payload []byte) {
		switch strings.ToLower(strings.Trim(strings.TrimSpace(string(payload)), `"`)) {
		case "true", "on", "open":
			go s.Trigger(kind)
			return
		}

		var msg struct {
			Presence    *bool      `json:"presence"`
			Motion      *bool      `json:"motion"`
			Occupancy   *bool      `json:"occupancy"`
			Contact     *bool      `json:"contact"`
			Open        *bool      `json:"open"`
			LastUpdated *time.Time `json:"last-updated"`
		}
		if json.Unmarshal(payload, &msg) != nil {
			return
		}
		known, active := false, false
		for _, v := range []*bool{msg.Presence, msg.Motion, msg.Occupancy, msg.Open} {
			if v != nil {
				known, active = true, active || *v
			}
		}
		if msg.Contact != nil {
			known, active = true, active || !*msg.Contact
		}
		now := s.now()
		if !known || (msg.LastUpdated != nil && now.Sub(*msg.LastUpdated) > time.Minute) {
			return
		}

		mu.Lock()
		before := state
		state = &active
		mu.Unlock()
		if !active || (before != nil && *before) {
			return
		}
		if before == nil && now.Sub(subscribed) < settle {
			return
		}
		go s.Trigger(kind)
	}
}
