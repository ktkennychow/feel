package main

import (
	"encoding/json"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// control takes the person's clicks while a clip is open.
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
}
