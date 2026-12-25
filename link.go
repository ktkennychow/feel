//go:build ebitenginevmguest

package feel

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ktkennychow/feel/internal/wire"
)

const linked = true

var (
	active, looping bool
	edges           [4]float64

	split atomic.Int32 // parts the lab cuts each tick into, for slow motion

	mu       sync.Mutex
	knobs    = map[string]*knob{}
	fresh    []wire.Knob
	actions  []wire.Action
	clock    bool
	stepped  bool
	watching bool
	ticks    int   // ticks in which any value was read
	lastTick int64 // the last of them

	elements    []wire.Element
	elementAt   = map[string]int{} // index in elements, by id
	elementTick int64
)

type knob struct {
	wire.Knob
	ticks int   // how many ticks read it since the lab began to watch
	last  int64 // the last of them
	stale bool  // the lab was told another default
}

// init connects before the game starts, so its first value is already tuned.
func init() {
	path := os.Getenv("FEEL_SOCK")
	if path == "" {
		return
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		return
	}
	in := bufio.NewScanner(conn)
	in.Buffer(nil, 1<<20)
	out := make(chan wire.FromGame, 64)
	receive := func() bool {
		var m wire.FromLab
		if !in.Scan() || json.Unmarshal(in.Bytes(), &m) != nil {
			return false
		}
		if m.Looping {
			looping = true
		}
		if m.Edges != nil {
			edges = *m.Edges
		}
		if m.Set != nil {
			store(m.Set)
		}
		if m.Split > 0 {
			split.Store(int32(m.Split))
			out <- wire.FromGame{Split: m.Split}
		}
		if m.Look {
			out <- wire.FromGame{Screen: look()}
		}
		if m.Watch {
			mu.Lock()
			watching = true
			for _, k := range knobs {
				k.ticks = 0
			}
			ticks = 0
			mu.Unlock()
		}
		return true
	}
	if !receive() {
		return
	}
	active = true
	go func() {
		for receive() {
		}
	}()
	go func() {
		enc := json.NewEncoder(conn)
		every := time.NewTicker(50 * time.Millisecond)
		for {
			var m wire.FromGame
			select {
			case m = <-out:
			case <-every.C:
				m = collect()
				if m.Knobs == nil && m.Used == nil && m.Actions == nil && !m.Clock {
					continue
				}
			}
			if enc.Encode(m) != nil {
				return
			}
		}
	}()
}

func collect() wire.FromGame {
	mu.Lock()
	defer mu.Unlock()
	for _, k := range knobs {
		if k.stale {
			fresh, k.stale = append(fresh, k.Knob), false
		}
	}
	m := wire.FromGame{Knobs: fresh, Actions: actions, Clock: clock}
	fresh, actions, clock = nil, nil, false
	if watching && ticks > 0 {
		m.Used, m.Ticks = map[string]int{}, ticks
		for _, k := range knobs {
			if k.ticks > 0 {
				m.Used[k.Key] = k.ticks
				k.ticks = 0
			}
		}
		ticks = 0
	}
	return m
}

func note(key, kind, unit string, def, limits []float64) {
	if !active {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	t := ebiten.Tick()
	k := knobs[key]
	if k == nil {
		k = &knob{Knob: wire.Knob{Key: key, Kind: kind, Unit: unit, Def: slices.Clone(def), Limits: slices.Clone(limits)}}
		// Skip note and the exported function that called it.
		if _, file, line, ok := runtime.Caller(2); ok {
			k.Where = file + ":" + strconv.Itoa(line)
		}
		knobs[key] = k
		fresh = append(fresh, k.Knob)
	} else if !slices.Equal(k.Def, def) && (!k.Varies || t != k.last) {
		// A game that reads several defaults in one tick would otherwise be
		// reported again and again, so later ticks go by their first read.
		k.Def, k.Varies, k.stale = slices.Clone(def), true, true
	}
	if t != lastTick {
		ticks++
		lastTick = t
	}
	if t != k.last {
		k.ticks++
		k.last = t
	}
}

// look lists the elements the last tick reported.
func look() *wire.Screen {
	mu.Lock()
	defer mu.Unlock()
	s := &wire.Screen{}
	s.W, s.H = ebiten.ScreenSize()
	if ebiten.Tick()-elementTick <= 1 {
		s.Elements = append(s.Elements, elements...)
	}
	return s
}

func element(id, label string, x, y, w, h float64) {
	if !active {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if t := ebiten.Tick(); t != elementTick {
		elements, elementTick = elements[:0], t
		clear(elementAt)
	}
	// A paused game draws the same tick again and again.
	e := wire.Element{ID: id, Label: label, X: x, Y: y, W: w, H: h}
	if i, ok := elementAt[id]; ok {
		elements[i] = e
		return
	}
	elementAt[id] = len(elements)
	elements = append(elements, e)
}

func act(name string) {
	if !active {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	actions = append(actions, wire.Action{Name: name, Tick: int(ebiten.Tick())})
}

func step(dt float64) float64 {
	if !active {
		return dt
	}
	mu.Lock()
	clock = clock || !stepped
	stepped = true
	mu.Unlock()
	tps := ebiten.TPS()
	if tps <= 0 {
		tps = ebiten.DefaultTPS
	}
	return 1 / float64(tps) / float64(max(1, split.Load()))
}
