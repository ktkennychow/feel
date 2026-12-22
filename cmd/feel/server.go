package main

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"maps"
	"math"
	"net"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ktkennychow/feel/internal/values"
	"github.com/ktkennychow/feel/internal/wire"
)

//go:embed page.html
var page []byte

// change is one tuned value, with what a coworker needs to find it.
type change struct {
	Key   string `json:"key"`
	From  any    `json:"from"` // null for a default the game has not read yet
	To    any    `json:"to"`
	Unit  string `json:"unit,omitempty"`
	Where string `json:"where,omitempty"`
}

type sharedNote struct {
	Clip   string `json:"clip"`
	Screen string `json:"screen"`
	note
}

type share struct {
	Game    string       `json:"game"`
	Values  string       `json:"values_file"`
	Clips   string       `json:"clips_file"`
	Changes []change     `json:"changes"`
	Notes   []sharedNote `json:"notes"`
}

// share sums up what changed since the last commit.
func (l *lab) share() share {
	s := share{Game: l.pkg, Values: rel(l.valuesPath), Clips: rel(l.clipPath), Changes: []change{}, Notes: []sharedNote{}}
	for _, key := range l.changeable() {
		k, _ := l.knob(key)
		if from, to := l.plain(l.before, key), l.plain(l.tuned, key); !reflect.DeepEqual(from, to) {
			s.Changes = append(s.Changes, change{key, from, to, k.Unit, rel(k.Where)})
		}
	}
	for _, c := range l.clips {
		for _, n := range c.Notes {
			s.Notes = append(s.Notes, sharedNote{c.Name, c.Size, n})
		}
	}
	return s
}

// changeable returns every key that is tuned now or was in the last commit.
func (l *lab) changeable() []string {
	return slices.Compact(slices.Sorted(func(yield func(string) bool) {
		for _, m := range []map[string]values.Value{l.before, l.tuned} {
			for key := range m {
				if !yield(key) {
					return
				}
			}
		}
	}))
}

func (l *lab) plain(m map[string]values.Value, key string) any {
	if k, err := l.knob(key); err == nil {
		return valueOr(m, k).Plain()
	}
	if v, ok := m[key]; ok {
		return v.Plain()
	}
	return nil
}

func valueOr(m map[string]values.Value, k wire.Knob) values.Value {
	if v, ok := m[k.Key]; ok && len(v.Nums) == len(k.Def) {
		return v
	}
	return values.Value{Nums: k.Def, Color: k.Kind == "color"}
}

// rel shortens a path for people to read.
func rel(path string) string {
	// A value may be declared in a library, far from the game's own files.
	if _, lib, ok := strings.Cut(filepath.ToSlash(path), "/pkg/mod/"); ok {
		return lib
	}
	if wd, err := filepath.Abs("."); err == nil {
		if r, err := filepath.Rel(wd, path); err == nil {
			return r
		}
	}
	return path
}

// state is everything the page shows.
func (l *lab) state() map[string]any {
	type row struct {
		wire.Knob
		Value  []float64 `json:"value"`
		Before []float64 `json:"before"`
		Part   float64   `json:"part"` // how much of the clip uses it
	}
	rows := make([]row, 0, len(l.knobs))
	for _, k := range l.knobs {
		r := row{Knob: k, Value: valueOr(l.tuned, k).Nums, Before: valueOr(l.before, k).Nums}
		r.Where = rel(k.Where)
		if l.ticks > 0 {
			r.Part = float64(l.used[k.Key]) / float64(l.ticks)
		}
		rows = append(rows, r)
	}
	names := make([]string, 0, len(l.clips))
	for _, c := range l.clips {
		names = append(names, c.Name)
	}
	m := map[string]any{
		"game": l.pkg, "knobs": rows, "clips": names, "cur": l.cur, "sizes": sizes, "size": l.size, "run": l.run, "speed": l.speed,
		"showBefore": l.showBefore, "message": cmp.Or(l.trouble, l.message), "missing": l.missing, "ready": l.active != nil,
		"linked": l.active == nil || l.active.link != nil, "pace": l.pace, "tps": l.tps(), "share": l.share(), "file": rel(l.valuesPath),
	}
	if l.active != nil {
		m["pos"] = l.active.pos
	}
	if c := l.clip(); c != nil {
		marks := slices.Clone(l.marks)
		for _, e := range c.Events {
			if (e.Kind == "down" || e.Kind == "key") && e.Tick >= c.Start {
				marks = append(marks, moment{"Press", e.Tick - c.Start})
			}
		}
		m["len"], m["start"], m["marks"], m["notes"], m["recorded"] = c.End-c.Start, c.Start, marks, c.Notes, c.Size
		if l.active != nil {
			m["pos"] = max(0, l.active.pos-c.Start)
		}
	} else {
		m["moments"] = l.moments
		if l.active != nil {
			m["elements"] = l.active.screen.Elements
		}
	}
	return m
}

// request is one command from the page.
type request struct {
	Op    string    `json:"op"`
	Key   string    `json:"key"`
	Value []float64 `json:"value"`
	N     float64   `json:"n"`
	On    bool      `json:"on"`
	Text  string    `json:"text"`
	Now   bool      `json:"now"` // answer without waiting for the effect
}

var errStarting = errors.New("the game is still starting")

func (l *lab) do(r request) error {
	c, i := l.clip(), int(r.N)
	l.message = ""
	switch r.Op {
	case "play":
		l.open(playing)
	case "open":
		if i < 0 || i >= len(l.clips) {
			return fmt.Errorf("there is no clip %d", i)
		}
		l.open(i)
	case "size":
		if i < 0 || i >= len(sizes) {
			return fmt.Errorf("there is no screen %d", i)
		}
		l.size = i
		l.open(l.cur)
	case "run":
		l.run, l.pace = r.On, pace{}
	case "speed":
		l.speed = min(max(r.N, 0.05), 2)
	case "before":
		l.showBefore = r.On
		l.push()
	case "set":
		k, err := l.knob(r.Key)
		if err != nil {
			return err
		}
		if len(r.Value) != len(k.Def) {
			return fmt.Errorf("%s needs %d numbers", r.Key, len(k.Def))
		}
		l.change(k, fit(k, r.Value))
	case "undo":
		k, err := l.knob(r.Key)
		if err != nil {
			return err
		}
		l.change(k, valueOr(l.before, k).Nums)
	case "undoAll":
		keys := l.changeable()
		l.tuned = maps.Clone(l.before)
		l.edited(keys...)
	case "rebuild":
		l.message = "Building the game…"
		l.builds++
		n := l.builds
		go func() {
			bin, err := build(l.pkg, l.dir)
			l.cmds <- func() {
				if n < l.builds {
					return // a newer build is on its way
				}
				l.built, l.buildErr = n, ""
				if err != nil {
					l.message, l.buildErr = err.Error(), err.Error()
					return
				}
				// Defaults and places in the code may have changed.
				l.bin, l.knobs, l.message = bin, nil, ""
				l.open(l.cur)
			}
		}()
	case "press":
		if l.cur != playing || l.active == nil {
			return errors.New("the game is not open to play")
		}
		// An earlier press may still bring the element up, and a game that has
		// not said what is on its screen may still have it.
		if g := l.active; len(l.typed) == 0 && g.screen.W > 0 || g.link == nil {
			if _, _, ok := g.screen.find(event{On: r.Text}, g.w, g.h); !ok {
				return notOnScreen(r.Text)
			}
		}
		l.press(r.Text)
	case "keep", "moment":
		if l.cur != playing {
			return fmt.Errorf("%s works only while playing", r.Op)
		}
		if l.active == nil {
			return errStarting
		}
		if r.Op == "moment" {
			if i < 0 || i >= len(l.moments) {
				return fmt.Errorf("there is no moment %d", i)
			}
			m, second := l.moments[i], l.tps()
			l.keep(m.Name, m.Tick-second/6, m.Tick+second*3/2)
		} else {
			if r.N <= 0 || l.active.pos == 0 {
				return errors.New("there is nothing to keep: n is how many of the last seconds you want")
			}
			end := l.active.pos
			l.keep("Clip", min(end-1, end-int(r.N*float64(l.tps()))), end)
		}
	default:
		if c == nil {
			return fmt.Errorf("open a clip before %q", r.Op)
		}
		return l.edit(c, r)
	}
	return nil
}

// edit handles the commands that work on the open clip.
func (l *lab) edit(c *clip, r request) error {
	i := int(r.N)
	switch r.Op {
	case "seek":
		l.run = false
		l.seek = min(max(i, 0), c.End-c.Start)
		return nil
	case "start":
		c.Start = min(max(c.Start+i, 0), c.End-1)
		l.open(l.cur)
	case "end":
		c.End = max(c.End+i, c.Start+1)
	case "rename":
		if name := strings.TrimSpace(r.Text); name != "" && name != c.Name {
			c.Name = uniqueName(l.clips, name)
		}
	case "delete":
		l.clips = slices.Delete(l.clips, l.cur, l.cur+1)
		l.open(playing)
	case "note":
		if l.active == nil {
			return errStarting
		}
		if t := strings.TrimSpace(r.Text); t != "" {
			at := float64(max(0, l.active.pos-c.Start)) / float64(l.tps())
			c.Notes = append(c.Notes, note{math.Round(at*100) / 100, t})
		}
	case "unnote":
		if i >= 0 && i < len(c.Notes) {
			c.Notes = slices.Delete(c.Notes, i, i+1)
		}
	default:
		return fmt.Errorf("unknown command %q", r.Op)
	}
	l.saveClips()
	return nil
}

// fit keeps a typed value within what the game can use.
func fit(k wire.Knob, nums []float64) []float64 {
	nums = slices.Clone(nums)
	for i, n := range nums {
		switch {
		case k.Kind == "color":
			nums[i] = min(max(n, 0), 255)
		case k.Kind == "curve" && i%2 == 0:
			nums[i] = min(max(n, 0), 1)
		case len(k.Limits) == 2:
			nums[i] = min(max(n, k.Limits[0]), k.Limits[1])
		}
	}
	return nums
}

func (l *lab) change(k wire.Knob, nums []float64) {
	if slices.Equal(nums, k.Def) {
		delete(l.tuned, k.Key)
	} else {
		l.tuned[k.Key] = values.Value{Nums: nums, Color: k.Kind == "color"}
	}
	l.edited(k.Key)
}

func (l *lab) edited(keys ...string) {
	if l.edits == nil {
		l.edits = map[string]bool{}
	}
	for _, key := range keys {
		l.edits[key] = true
	}
	l.showBefore, l.editedAt = false, time.Now()
	l.push()
}

func picture(img *ebiten.Image) []byte {
	m := image.NewRGBA(img.Bounds())
	img.ReadPixels(m.Pix)
	var buf bytes.Buffer
	_ = png.Encode(&buf, m)
	return buf.Bytes()
}

// serve answers the page. Everything that touches the lab runs in its Update.
func (l *lab) serve(ln net.Listener, addr string) error {
	call := func(f func()) {
		done := make(chan struct{})
		l.cmds <- func() { f(); close(done) }
		<-done
	}
	// A film strip moves the clip about, so it takes turns with whatever else
	// moves it or looks at it. Nothing else may hold this while it waits for the
	// game, or one slow answer would stop every command.
	var turn sync.RWMutex
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		var b []byte
		call(func() { b, _ = json.Marshal(l.state()) })
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("GET /api/frame.png", func(w http.ResponseWriter, r *http.Request) {
		shot := make(chan []byte, 1)
		turn.RLock()
		call(func() { l.shots = append(l.shots, shot) })
		turn.RUnlock()
		select {
		case b, ok := <-shot:
			if !ok {
				http.Error(w, "the game stopped", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(b)
		case <-time.After(waitLimit):
			http.Error(w, "no picture after "+waitLimit.String(), http.StatusGatewayTimeout)
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("POST /api/do", func(w http.ResponseWriter, r *http.Request) {
		// Other sites cannot send this header, so they cannot drive the lab.
		if r.Header.Get("X-Feel") == "" {
			http.Error(w, "missing X-Feel header", http.StatusForbidden)
			return
		}
		var req request
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var err error
		var now string
		var later <-chan result
		turn.RLock()
		call(func() {
			if err = l.do(req); err != nil {
				return
			}
			if done := l.effect(req); done != nil && !req.Now {
				later = l.wait(r.Context(), waiter{done: done, draw: true})
			} else {
				now = l.reply()
			}
		})
		turn.RUnlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res := result{http.StatusOK, now}
		if later != nil {
			select {
			case res = <-later:
			case <-r.Context().Done():
				return
			}
		}
		if res.code != http.StatusOK {
			http.Error(w, res.body, res.code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, res.body)
	})
	mux.HandleFunc("GET /api/strip.png", func(w http.ResponseWriter, r *http.Request) {
		// A strip moves the clip, so another website must not ask for one.
		if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "none" && s != "same-origin" {
			http.Error(w, "open this address yourself", http.StatusForbidden)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), waitLimit)
		defer cancel()
		var out []byte
		var err error
		var later <-chan result
		for {
			// Whoever waits for the clip as it is now goes first.
			busy := false
			turn.Lock()
			call(func() {
				if busy = l.clip() != nil && len(l.waiters)+len(l.shots) > 0; !busy {
					later, err = l.filmStrip(ctx, r.URL.Query(), &out)
				}
			})
			if !busy {
				break
			}
			turn.Unlock()
			select {
			case <-time.After(10 * time.Millisecond):
			case <-ctx.Done():
				http.Error(w, "the lab was busy for "+waitLimit.String(), http.StatusGatewayTimeout)
				return
			}
		}
		defer turn.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		select {
		case res := <-later:
			if res.code != http.StatusOK {
				http.Error(w, res.body, res.code)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(out)
		case <-ctx.Done():
			http.Error(w, "no film strip after "+waitLimit.String(), http.StatusGatewayTimeout)
		}
	})
	return http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr {
			http.Error(w, "open http://"+addr, http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	}))
}
