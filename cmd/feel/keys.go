package main

import (
	"encoding/json"
	"math"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// keyCommand returns the command that a key means while a clip is open.
func (l *lab) keyCommand(key ebiten.Key, command, shift bool) (request, bool) {
	tick := l.seek
	if tick < 0 {
		tick = l.active.pos - l.clip().Start
	}
	switch {
	case command && key == ebiten.KeyZ && shift:
		return request{Op: "forward"}, true
	case command && key == ebiten.KeyZ:
		return request{Op: "back"}, true
	case command:
	case key == ebiten.KeySpace:
		return request{Op: "run", On: json.RawMessage(strconv.FormatBool(!l.run))}, true
	case key == ebiten.KeyArrowLeft:
		return request{Op: "seek", N: float64(tick - 1)}, true
	case key == ebiten.KeyArrowRight:
		return request{Op: "seek", N: float64(tick + 1)}, true
	case key == ebiten.KeyDigit0:
		return request{Op: "before", On: json.RawMessage("true")}, true
	case key == ebiten.KeyDigit1:
		return request{Op: "show", Text: "yours"}, true
	case key >= ebiten.KeyA && key <= ebiten.KeyZ:
		id := string(rune('A' + key - ebiten.KeyA))
		return request{Op: "show", Text: id}, l.version(id) != nil
	case key == ebiten.KeyEnter:
		return request{Op: "take", Text: l.showing}, l.version(l.showing) != nil
	case key == ebiten.KeyEscape:
		return request{Op: "point"}, true
	}
	return request{}, false
}

// control takes the person's clicks and keys while a clip is open.
func (l *lab) control() {
	g := l.active
	if g.screen.W == 0 {
		g.look() // a click needs to know the coordinates the game draws in
	}
	do := func(r request) {
		r.by = person
		if err := l.do(r); err != nil {
			l.message = err.Error()
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		cx, cy := ebiten.CursorPosition()
		k, ox, oy := l.view(ebiten.ScreenSize())
		x, y, b := (float64(cx)-ox)/k, (float64(cy)-oy)/k, g.img.Bounds()
		if x >= 0 && y >= 0 && x < float64(b.Dx()) && y < float64(b.Dy()) {
			k, ox, oy = g.screen.place(float64(b.Dx()), float64(b.Dy()))
			on, _ := json.Marshal([]float64{math.Round((x - ox) / k), math.Round((y - oy) / k)})
			do(request{Op: "point", On: on})
		}
	}
	command := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	for _, key := range inpututil.AppendJustPressedKeys(nil) {
		if r, ok := l.keyCommand(key, command, ebiten.IsKeyPressed(ebiten.KeyShift)); ok && l.clip() != nil {
			do(r)
		}
	}
}
