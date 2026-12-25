// Package feel lets people tune how an Ebitengine game feels: its motion, look
// and sound.
//
// Wrap a value where the game uses it, the way you would add a log line:
//
//	radius := feel.Px("tile.radius", 8)
//	slide := feel.Seconds("shuffle.slideTime", 0.4)
//	x := from + (to-from)*feel.Ease("shuffle.slideCurve", elapsed/slide, feel.EaseInOut)
//
// The first part of a key is the action or element, the rest names the value.
// Each call returns its default until feel.json holds a tuned value for the key.
//
// Tell the feel lab what is on screen from the one place that knows, such as the
// code that draws every button. Whatever the player presses then becomes a clip
// to loop, at any screen size, and new buttons need no extra work:
//
//	feel.Element(button.ID, button.Label, x, y, w, h)
//
// Name moments that no press starts with Action:
//
//	feel.Action("round won")
//
// Run the lab from the game's module with
//
//	go tool feel ./cmd/mygame
//
// Nothing of the lab is compiled into a normal build of the game.
package feel

import (
	"image/color"
	"sync/atomic"

	"github.com/ktkennychow/feel/internal/values"
)

var (
	tuned   atomic.Pointer[map[string][]float64]
	version atomic.Uint64
)

// Load reads tuned values from the contents of feel.json, usually embedded in
// the game. Call it before the game reads any value. While the lab runs the
// game, the lab's values win and Load only checks the file.
func Load(data []byte) error {
	vals, err := values.Parse(data)
	if err != nil {
		return err
	}
	if linked && active {
		return nil
	}
	m := make(map[string][]float64, len(vals))
	for k, v := range vals {
		m[k] = v.Nums
	}
	store(m)
	return nil
}

func store(m map[string][]float64) {
	tuned.Store(&m)
	version.Add(1)
}

func lookup(key string, size int) []float64 {
	if m := tuned.Load(); m != nil {
		if v := (*m)[key]; len(v) == size {
			return v
		}
	}
	return nil
}

// Num returns the number tuned for key, or def. Two limits set the lowest and
// highest value a tuned number can have. Without them the lab offers a range
// around def, and any number can be typed.
func Num(key string, def float64, limits ...float64) float64 {
	if linked {
		note(key, "number", "", []float64{def}, limits)
	}
	return number(key, def, limits)
}

func number(key string, def float64, limits []float64) float64 {
	v := lookup(key, 1)
	if v == nil {
		return def
	}
	if len(limits) == 2 {
		return min(max(v[0], limits[0]), limits[1])
	}
	return v[0]
}

// Px is Num for a distance or size. It returns the float32 that Ebitengine's
// drawing functions take.
func Px(key string, def float64, limits ...float64) float32 {
	if linked {
		note(key, "number", "px", []float64{def}, limits)
	}
	return float32(number(key, def, limits))
}

// Seconds is Num for the length of an animation or a pause. All of them also
// follow one shared value, "allMotion.time", which stretches every animation at once.
// The result is above 0 whenever def is, so it is safe to divide by.
func Seconds(key string, def float64, limits ...float64) float64 {
	if linked {
		note(key, "number", "s", []float64{def}, limits)
	}
	s := number(key, def, limits)
	if def > 0 {
		s = max(s, 0.001)
	}
	return s * Num("allMotion.time", 1, 0.25, 4)
}

// Color returns the color tuned for key, or def.
func Color(key string, def color.RGBA) color.RGBA {
	if linked {
		note(key, "color", "", []float64{float64(def.R), float64(def.G), float64(def.B), float64(def.A)}, nil)
	}
	if v := lookup(key, 4); v != nil {
		return color.RGBA{R: uint8(v[0]), G: uint8(v[1]), B: uint8(v[2]), A: uint8(v[3])}
	}
	return def
}

// Curve is an easing curve: a cubic bezier from (0, 0) to (1, 1) with the
// control points (c[0], c[1]) and (c[2], c[3]), as in CSS.
type Curve [4]float64

// Common curves to start from.
var (
	Linear    = Curve{0, 0, 1, 1}
	EaseIn    = Curve{0.5, 0, 0.75, 0}
	EaseOut   = Curve{0.25, 1, 0.5, 1}
	EaseInOut = Curve{0.37, 0, 0.63, 1}
	Overshoot = Curve{0.34, 1.56, 0.64, 1}
)

// Ease returns how far along the curve for key is at t. It is 0 at the start
// and 1 at the end, and t outside that range counts as the nearest end.
func Ease(key string, t float64, def Curve) float64 {
	if linked {
		note(key, "curve", "", def[:], nil)
	}
	if v := lookup(key, 4); v != nil {
		def = Curve(v)
	}
	return def.At(t)
}

// At returns the height of the curve at t.
func (c Curve) At(t float64) float64 {
	if !(t > 0) {
		return 0
	}
	if t >= 1 {
		return 1
	}
	lo, hi := 0.0, 1.0
	for range 24 {
		mid := (lo + hi) / 2
		if bezier(c[0], c[2], mid) < t {
			lo = mid
		} else {
			hi = mid
		}
	}
	return bezier(c[1], c[3], (lo+hi)/2)
}

func bezier(a, b, s float64) float64 {
	u := 1 - s
	return 3*u*u*s*a + 3*u*s*s*b + s*s*s
}

// Version changes whenever a tuned value changes. Compare it to rebuild
// anything made from tuned values ahead of time, such as cached images or
// generated sounds.
//
// The lab only counts a value as on screen in the ticks that read it. To have
// it show up for a cached picture, read the values where the picture is drawn
// and key the cache by them instead.
func Version() uint64 { return version.Load() }

// Element reports where something the player can press is on this tick, in the
// coordinates the game draws in. Clips press elements by id, so every element
// needs its own, and it must stay the same when the element moves. Call it every
// tick, from Update or Draw. Guard it with InLab if finding the elements takes
// work.
func Element(id, label string, x, y, w, h float64) {
	if linked {
		element(id, label, x, y, w, h)
	}
}

// InLab reports whether the lab is running the game.
func InLab() bool { return linked && active }

// Action reports that something the player can feel just began without a press,
// such as "round won". The lab offers it as a clip to loop. Call it from Update.
func Action(name string) {
	if linked {
		act(name)
	}
}

// Step returns the time to advance the game by this Update. It is dt, except
// in the lab, where every tick has a fixed length so that replays match and
// slow motion stays smooth. Call it once per Update.
func Step(dt float64) float64 {
	if linked {
		return step(dt)
	}
	return dt
}

// Seed returns the random seed to start the game with. It is seed, except in
// the lab, where it is always the same so that replays match.
func Seed(seed int64) int64 {
	if linked && active {
		return 1
	}
	return seed
}

// SafeArea returns the edges of the window that the phone or tablet the lab
// imitates would cover, such as the notch. They have the same unit as the window
// size, and are all 0 outside the lab.
func SafeArea() (top, bottom, left, right float64) {
	if linked {
		return edges[0], edges[1], edges[2], edges[3]
	}
	return 0, 0, 0, 0
}

// Looping reports whether the lab is looping a clip. Skip things then that
// should not restart with every loop, such as background music.
func Looping() bool { return linked && looping }
