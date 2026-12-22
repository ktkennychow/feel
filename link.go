//go:build ebitenginevmguest

package feel

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

const linked = true

var (
	active, looping bool
	edges           [4]float64

	split atomic.Int64 // parts the lab cuts each tick into, for slow motion

	mu       sync.Mutex
	knobs    = map[string]*knob{}
	fresh    []*knob
	actions  []action
	clock    bool
	stepped  bool
	watching bool
	ticks    int   // ticks in which any value was read
	lastTick int64 // the last of them

	elements    []elem
	elementTick int64
)

type knob struct {
	Key    string    `json:"key"`
	Kind   string    `json:"kind"`
	Unit   string    `json:"unit,omitempty"`
	Def    []float64 `json:"def"`
	Limits []float64 `json:"limits,omitempty"`
	Where  string    `json:"where"`

	ticks int   // how many ticks read it since the lab began to watch
	last  int64 // the last of them
}

type action struct {
	Name string `json:"name"`
	Tick int64  `json:"tick"`
}

type elem struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
}

type screen struct {
	W        int    `json:"w"`
	H        int    `json:"h"`
	Elements []elem `json:"elements"`
}

type fromLab struct {
	Set     map[string][]float64 `json:"set"`
	Split   int64                `json:"split"`
	Watch   bool                 `json:"watch"`
	Looping bool                 `json:"looping"`
	Look    bool                 `json:"look"`
	Edges   *[4]float64          `json:"edges"`
}

type toLab struct {
	Knobs   []*knob        `json:"knobs,omitempty"`
	Used    map[string]int `json:"used,omitempty"`
	Ticks   int            `json:"ticks,omitempty"`
	Actions []action       `json:"actions,omitempty"`
	Split   int64          `json:"split,omitempty"`
	Clock   bool           `json:"clock,omitempty"`
	Screen  *screen        `json:"screen,omitempty"`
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
	out := make(chan toLab, 64)
	receive := func() bool {
		var m fromLab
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
			split.Store(m.Split)
			out <- toLab{Split: m.Split}
		}
		if m.Look {
			out <- toLab{Screen: look()}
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
			var m toLab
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

func collect() toLab {
	mu.Lock()
	defer mu.Unlock()
	m := toLab{Knobs: fresh, Actions: actions, Clock: clock}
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
	k := knobs[key]
	if k == nil {
		k = &knob{Key: key, Kind: kind, Unit: unit, Def: append([]float64(nil), def...), Limits: append([]float64(nil), limits...)}
		// Skip note and the exported function that called it.
		if _, file, line, ok := runtime.Caller(2); ok {
			n, _ := json.Marshal(line)
			k.Where = file + ":" + string(n)
		}
		knobs[key] = k
		fresh = append(fresh, k)
	}
	t := ebiten.Tick()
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
func look() *screen {
	mu.Lock()
	defer mu.Unlock()
	s := &screen{}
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
	}
	elements = append(elements, elem{id, label, x, y, w, h})
}

func act(name string) {
	if !active {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	actions = append(actions, action{name, ebiten.Tick()})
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
