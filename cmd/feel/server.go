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
	"math"
	"net"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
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
	By    string `json:"by,omitempty"`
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
	owners := l.owners(nil)
	for _, key := range l.changeable() {
		k, _ := l.knob(key)
		if from, to := l.plain(l.before, key), l.plain(l.tuned, key); !reflect.DeepEqual(from, to) {
			s.Changes = append(s.Changes, change{key, from, to, l.owner(owners, key), k.Unit, rel(k.Where)})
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
	nums := l.nums(m, key)
	if nums == nil {
		return nil
	}
	k, _ := l.knob(key)
	return values.Value{Nums: nums, Color: k.Kind == "color" || m[key].Color}.Plain()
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

// versionState is a version with what it changes in the person's values.
type versionState struct {
	*version
	Changes []delta `json:"changes"`
}

// state is everything the page shows. Only values whose key contains find are
// listed.
func (l *lab) state(find string) map[string]any {
	type row struct {
		wire.Knob
		Value  []float64 `json:"value"`
		Before []float64 `json:"before"`
		Part   float64   `json:"part"` // how much of the clip uses it
		By     string    `json:"by,omitempty"`
	}
	rows := make([]row, 0, len(l.knobs))
	owners, on := l.owners(nil), l.version(l.showing)
	var onOwners map[string]string
	if on != nil {
		onOwners = l.owners(on)
	}
	for _, k := range l.knobs {
		if !strings.Contains(k.Key, find) {
			continue
		}
		r := row{Knob: k, Value: valueOr(l.tuned, k).Nums, Before: valueOr(l.before, k).Nums}
		by := l.owner(owners, k.Key)
		if l.showing == "before" {
			r.Value = r.Before
		} else if on != nil {
			if v, ok := on.Values[k.Key]; ok && len(v.Nums) == len(k.Def) {
				r.Value, by = v.Nums, cmp.Or(onOwners[k.Key], on.By)
			}
		}
		if !same(r.Value, r.Before, k.Kind == "color") {
			r.By = by
		}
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
	versions := []versionState{}
	for _, v := range l.versions {
		changes := v.contents()
		for i := range changes {
			changes[i].From = l.nums(l.tuned, changes[i].Key)
		}
		versions = append(versions, versionState{v, changes})
	}
	history := slices.DeleteFunc(append([]*entry{}, l.log...), func(e *entry) bool { return !step(e.Do) && e.Do != "back" && e.Do != "forward" })
	m := map[string]any{
		"showing": cmp.Or(l.showing, "yours"), "versions": versions, "last": l.settled(), "history": history[max(0, len(history)-40):],
		"game": l.pkg, "knobs": rows, "clips": names, "cur": l.cur, "sizes": sizes, "size": l.size, "run": l.run, "speed": l.speed,
		"showBefore": l.showing == "before", "message": cmp.Or(l.trouble, l.versionTrouble, l.message), "missing": l.missing, "ready": l.active != nil, "point": l.point,
		"linked": l.active == nil || l.active.link != nil, "pace": l.pace, "tps": l.tps(), "share": l.share(), "file": rel(l.valuesPath),
	}
	if l.active != nil {
		m["pos"] = l.active.pos
		m["screen"] = []int{l.active.screen.W, l.active.screen.H}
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

// request is one command.
type request struct {
	Op      string               `json:"op"`
	Key     string               `json:"key"`
	Value   []float64            `json:"value"`
	N       float64              `json:"n"`
	On      json.RawMessage      `json:"on"` // true or false, or the place of a note
	Text    string               `json:"text"`
	Now     bool                 `json:"now"` // answer without waiting for the effect
	Version string               `json:"version"`
	Why     string               `json:"why"`
	Values  map[string][]float64 `json:"values"`
	From    []float64            `json:"from"` // the value the sender means to replace
	Turn    string               `json:"turn"` // the same for all sets of one turn of a knob
	Clip    *int                 `json:"clip"`
	At      *int                 `json:"at"` // tick in the clip
	Keys    []string             `json:"keys"`

	by string
}

var errStarting = errors.New("the game is still starting")

const commands = "play, open, size, rebuild, press, keep, moment, set, undo, undoAll, before, show, try, take, drop, name, " +
	"back, forward, restore, run, speed, seek, start, end, rename, delete, note, answer, unnote, point, glow"

func (l *lab) do(r request) error {
	c, i := l.clip(), int(r.N)
	l.message, l.made = "", ""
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
		l.abandon()
		if l.pace = (pace{}); string(r.On) == "true" {
			l.run = true
			l.unpoint()
		} else {
			l.pause()
		}
	case "speed":
		l.speed = min(max(r.N, 0.05), 2)
	case "before":
		l.showing = ""
		if string(r.On) == "true" {
			l.showing = "before"
		}
		l.push()
	case "show":
		l.shownBy = r.by
		return l.show(r.Text)
	case "set", "undo":
		return l.setValue(r)
	case "undoAll":
		return l.undoAll(r.by, r.Version)
	case "try":
		return l.try(r)
	case "take", "drop":
		return l.finish(r)
	case "name":
		v := l.version(r.Version)
		if v == nil {
			return fmt.Errorf("there is no version %q", r.Version)
		}
		if err := l.protectVersion(r.by, v); err != nil {
			return err
		}
		v.Name, v.Why = cmp.Or(strings.TrimSpace(r.Text), v.Name), cmp.Or(strings.TrimSpace(r.Why), v.Why)
		l.made = v.ID
		l.logged(entry{By: r.by, Do: "name", ver: v, Text: v.Name})
		l.versionsChanged()
	case "back", "forward":
		return l.travel(r.by, r.Op == "back")
	case "restore":
		return l.restore(r.by, i)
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
				l.bin, l.knobs, l.learned, l.message = bin, nil, false, ""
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
				return g.screen.missing(r.Text)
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
			l.keep(r.by, m.Name, m.Tick-second/6, m.Tick+second*3/2)
		} else {
			if r.N <= 0 || l.active.pos == 0 {
				return errors.New("there is nothing to keep: n is how many of the last seconds you want")
			}
			end := l.active.pos
			l.keep(r.by, "Clip", min(end-1, end-int(r.N*float64(l.tps()))), end)
		}
	case "note", "answer", "unnote":
		return l.annotate(r)
	case "point":
		var on []float64
		if r.On != nil {
			if err := json.Unmarshal(r.On, &on); err != nil || len(on) != 2 {
				return errors.New("on is a place: [x, y]")
			}
		}
		switch {
		case on == nil && r.Text == "":
			l.unpoint()
		case c == nil:
			return fmt.Errorf("open a clip before %q", r.Op)
		case l.active == nil:
			return errStarting
		default:
			l.pointAt(r.by, on, r.Text)
		}
	case "glow":
		return l.glow(r.Key)
	case "seek", "start", "end", "rename", "delete":
		if c == nil {
			return fmt.Errorf("open a clip before %q", r.Op)
		}
		return l.edit(c, r)
	default:
		return fmt.Errorf("unknown command %q. The commands are %s", r.Op, commands)
	}
	return nil
}

// edit handles the commands that work on the open clip.
func (l *lab) edit(c *clip, r request) error {
	i := int(r.N)
	e := entry{By: r.by, Do: r.Op, Clip: c.Name}
	switch r.Op {
	case "seek":
		l.abandon()
		l.seek = min(max(i, 0), c.End-c.Start)
		l.pause()
		return nil
	case "start":
		c.Start = min(max(c.Start+i, 0), c.End-1)
		l.open(l.cur)
	case "end":
		c.End = max(c.End+i, c.Start+1)
	case "rename":
		if name := strings.TrimSpace(r.Text); name != "" && name != c.Name {
			c.Name = uniqueName(l.clips, name)
			e.Text = c.Name
		}
	case "delete":
		if by := cmp.Or(c.By, person); r.by != person && r.by != by {
			return held(called(by) + " made this clip.")
		}
		l.clips = slices.Delete(l.clips, l.cur, l.cur+1)
		l.open(playing)
	}
	l.logged(e)
	l.saveClips()
	return nil
}

// annotate handles notes. They work on any clip, without moving the picture.
func (l *lab) annotate(r request) error {
	n := l.cur
	if r.Clip != nil {
		n = *r.Clip
	}
	if r.Clip == nil && n == playing {
		return fmt.Errorf("open a clip before %q, or say which with clip", r.Op)
	}
	if n < 0 || n >= len(l.clips) {
		return fmt.Errorf("there is no clip %d", n)
	}
	c, t := l.clips[n], strings.TrimSpace(r.Text)
	i := slices.IndexFunc(c.Notes, func(n note) bool { return n.N == int(r.N) })
	e := entry{By: r.by, Do: r.Op, Clip: c.Name}
	var tick int
	switch r.Op {
	case "note":
		switch {
		case r.At != nil:
			tick = min(max(*r.At, 0), c.End-c.Start)
		case n == l.cur:
			if l.active == nil {
				return errStarting
			}
			tick = max(0, l.active.pos-c.Start)
		}
		var on []float64
		if r.On != nil {
			if err := json.Unmarshal(r.On, &on); err != nil || len(on) != 2 {
				return errors.New("on is a place: [x, y]")
			}
		}
		for _, key := range r.Keys {
			if _, err := l.named(key); err != nil {
				return err
			}
		}
		if t == "" {
			return nil
		}
		at := math.Round(float64(tick)/float64(l.tps())*100) / 100
		c.Notes = append(c.Notes, note{N: c.nextNote(), At: at, Text: t, By: r.by, On: on, Keys: r.Keys})
		i = len(c.Notes) - 1
		e.On, e.Keys, e.Note = on, r.Keys, c.Notes[i].N
	case "answer":
		if i < 0 || t == "" {
			return errors.New("an answer needs n, the number of a note, and text")
		}
		c.Notes[i].Reply, c.Notes[i].ReplyBy, c.Notes[i].Done = t, r.by, true
		e.Note = c.Notes[i].N
		tick = int(math.Round(c.Notes[i].At * float64(l.tps())))
	case "unnote":
		if i < 0 {
			return fmt.Errorf("there is no note %d in this clip", int(r.N))
		}
		if by := cmp.Or(c.Notes[i].By, person); r.by != person && r.by != by {
			return held(called(by) + " wrote this note. Answer it instead.")
		}
		t, tick = c.Notes[i].Text, int(math.Round(c.Notes[i].At*float64(l.tps())))
		c.Notes = slices.Delete(c.Notes, i, i+1)
	}
	e.Text, e.Tick = t, &tick
	l.logged(e)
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
	l.editedAt = time.Now()
	l.push()
}

func pixels(img *ebiten.Image) *image.RGBA {
	m := image.NewRGBA(img.Bounds())
	img.ReadPixels(m.Pix)
	return m
}

func picture(img *ebiten.Image) []byte { return encode(pixels(img)) }

func encode(m image.Image) []byte {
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
	// unseen answers with a job that changes nothing on screen. prepare runs in
	// Update and returns the job. write runs once the job succeeded.
	unseen := func(w http.ResponseWriter, r *http.Request, prepare func() (func(*job) error, error), write func()) {
		// Another website must not make the lab start games.
		if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "none" && s != "same-origin" {
			http.Error(w, "open this address yourself", http.StatusForbidden)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), waitLimit)
		defer cancel()
		reply := make(chan error, 1)
		var err error
		call(func() {
			var work func(*job) error
			if work, err = prepare(); err == nil {
				l.jobs = append(l.jobs, l.start(ctx, work, func(err error) { reply <- err }))
			}
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		select {
		case err = <-reply:
		case <-ctx.Done():
			err = ctx.Err()
		}
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			http.Error(w, "not done after "+waitLimit.String(), http.StatusGatewayTimeout)
		case errors.As(err, new(badRequest)):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case err != nil:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		default:
			write()
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		call(func() { b, _ = json.Marshal(l.state(r.URL.Query().Get("find"))) })
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("GET /api/wait", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		num := func(name string, def int) (int, error) {
			if !q.Has(name) {
				return def, nil
			}
			return strconv.Atoi(q.Get(name))
		}
		after, err := num("after", 0)
		seconds, err2 := num("for", 50)
		if err := errors.Join(err, err2); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		who := sender(r.Header.Get("X-Feel"))
		until := time.Now().Add(time.Duration(min(max(seconds, 0), 600)) * time.Second)
		// It looks again and again, and holds nothing that others wait for.
		for {
			var b []byte
			done := false
			call(func() {
				last, events := l.news(after, who)
				if !q.Has("after") {
					events = events[:0]
				}
				// A number from before a restart will not come up again soon.
				done = !q.Has("after") || after > l.seq || len(events) > 0 || time.Now().After(until)
				b, _ = json.Marshal(map[string]any{"last": last, "events": events})
			})
			if done {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(b)
				return
			}
			select {
			case <-time.After(50 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("GET /api/frame.png", func(w http.ResponseWriter, r *http.Request) {
		shot := make(chan []byte, 1)
		call(func() { l.shots = append(l.shots, shot) })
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
		req.by = sender(r.Header.Get("X-Feel"))
		var err error
		var now string
		var later <-chan result
		call(func() {
			if err = l.do(req); err != nil {
				return
			}
			if done := l.effect(req); done != nil && !req.Now {
				later = l.wait(r.Context(), waiter{done: done, draw: true, version: l.made})
			} else {
				now = l.reply(l.made)
			}
		})
		if err != nil {
			code := http.StatusBadRequest
			if errors.As(err, new(held)) {
				code = http.StatusConflict
			}
			http.Error(w, err.Error(), code)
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
		var out *image.RGBA
		unseen(w, r, func() (func(*job) error, error) { return l.filmStrip(r.URL.Query(), &out) }, func() {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(encode(out))
		})
	})
	mux.HandleFunc("GET /api/at", func(w http.ResponseWriter, r *http.Request) {
		p := &pointing{}
		unseen(w, r, func() (func(*job) error, error) { return l.at(r.URL.Query(), p) }, func() {
			p.Done = true
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(p)
		})
	})
	return http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr {
			http.Error(w, "open http://"+addr, http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	}))
}
