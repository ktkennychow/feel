package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"maps"
	"math"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ktkennychow/feel/internal/values"
)

//go:embed page.html
var page []byte

// change is one tuned value, with what a coworker needs to find it.
type change struct {
	Key   string `json:"key"`
	From  any    `json:"from"`
	To    any    `json:"to"`
	Unit  string `json:"unit,omitempty"`
	Where string `json:"where"`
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
	for _, k := range l.knobs {
		from, to := valueOr(l.before, k), valueOr(l.tuned, k)
		if !slices.Equal(from.Nums, to.Nums) {
			s.Changes = append(s.Changes, change{k.Key, from.Plain(), to.Plain(), k.Unit, rel(k.Where)})
		}
	}
	slices.SortFunc(s.Changes, func(a, b change) int { return strings.Compare(a.Key, b.Key) })
	for _, c := range l.clips {
		for _, n := range c.Notes {
			s.Notes = append(s.Notes, sharedNote{c.Name, c.Size, n})
		}
	}
	return s
}

func valueOr(m map[string]values.Value, k knob) values.Value {
	if v, ok := m[k.Key]; ok && len(v.Nums) == len(k.Def) {
		return v
	}
	return values.Value{Nums: k.Def, Color: k.Kind == "color"}
}

func rel(path string) string {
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
		knob
		Value  []float64 `json:"value"`
		Before []float64 `json:"before"`
		Part   float64   `json:"part"` // how much of the clip uses it
	}
	rows := make([]row, 0, len(l.knobs))
	for _, k := range l.knobs {
		r := row{knob: k, Value: valueOr(l.tuned, k).Nums, Before: valueOr(l.before, k).Nums}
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
		"showBefore": l.showBefore, "message": l.message, "missing": l.missing, "ready": l.active != nil,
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
}

func (l *lab) do(r request) error {
	c, i := l.clip(), int(r.N)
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
		l.change(k, r.Value)
	case "undo":
		k, err := l.knob(r.Key)
		if err != nil {
			return err
		}
		l.change(k, valueOr(l.before, k).Nums)
	case "undoAll":
		l.tuned = maps.Clone(l.before)
		l.edited()
	case "rebuild":
		l.message = "Building the game…"
		go func() {
			bin, err := build(l.pkg, l.dir)
			l.cmds <- func() {
				if err != nil {
					l.message = err.Error()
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
		l.press(r.Text)
	case "keep":
		if l.active != nil {
			end := l.active.pos
			l.keep("Clip", end-int(r.N*float64(l.tps())), end)
		}
	case "moment":
		if i < 0 || i >= len(l.moments) {
			return fmt.Errorf("there is no moment %d", i)
		}
		m, second := l.moments[i], l.tps()
		l.keep(m.Name, m.Tick-second/6, m.Tick+second*3/2)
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
		if t := strings.TrimSpace(r.Text); t != "" && l.active != nil {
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

func (l *lab) change(k knob, nums []float64) {
	if slices.Equal(nums, k.Def) {
		delete(l.tuned, k.Key)
	} else {
		l.tuned[k.Key] = values.Value{Nums: nums, Color: k.Kind == "color"}
	}
	l.edited()
}

func (l *lab) edited() {
	l.showBefore, l.dirtyAt = false, time.Now()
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
	mux.HandleFunc("GET /api/frame.png", func(w http.ResponseWriter, _ *http.Request) {
		call(func() { l.want = true })
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(<-l.shot)
	})
	mux.HandleFunc("POST /api/do", func(w http.ResponseWriter, r *http.Request) {
		// Other sites cannot send this header, so they cannot drive the lab.
		if r.Header.Get("X-Feel") == "" {
			http.Error(w, "missing X-Feel header", http.StatusForbidden)
			return
		}
		var req request
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)
		if err == nil {
			call(func() { err = l.do(req) })
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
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
