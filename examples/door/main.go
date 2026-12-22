// Command door is a small game to try the feel lab on. Press the door to open
// or close it. From the root of this repository, run
//
//	go run ./cmd/feel -window 640x480 -values examples/door/feel.json -clips examples/door/feel-clips.json ./examples/door
package main

import (
	_ "embed"
	"image/color"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/ktkennychow/feel"
)

//go:embed feel.json
var tuned []byte

type game struct {
	open    bool
	elapsed float64 // seconds since the door began to move
}

func (g *game) Update() error {
	g.elapsed += feel.Step(1.0 / 60)
	if x, y, ok := pressed(); ok && x >= doorX && x < doorX+doorW && y >= doorY && y < doorY+doorH {
		g.open, g.elapsed = !g.open, 0
	}
	feel.Element("door", "Door", doorX, doorY, doorW, doorH)
	return nil
}

const doorX, doorY, doorW, doorH = 120, 60, 80, 120

func pressed() (x, y int, ok bool) {
	for _, id := range inpututil.AppendJustPressedTouchIDs(nil) {
		x, y = ebiten.TouchPosition(id)
		return x, y, true
	}
	x, y = ebiten.CursorPosition()
	return x, y, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
}

func (g *game) Draw(screen *ebiten.Image) {
	screen.Fill(feel.Color("room.wall", color.RGBA{58, 52, 60, 255}))
	vector.FillRect(screen, doorX, doorY, doorW, doorH, feel.Color("room.behindDoor", color.RGBA{24, 20, 26, 255}), true)

	shift := feel.Ease("door.slideCurve", g.elapsed/feel.Seconds("door.slideTime", 0.5), feel.EaseInOut)
	if !g.open {
		shift = 1 - shift
	}
	x := doorX + float32(shift)*feel.Px("door.slideDistance", 70, 0, 80)
	vector.FillRect(screen, x, doorY, doorW, doorH, feel.Color("door.color", color.RGBA{214, 150, 84, 255}), true)
	vector.FillCircle(screen, x+doorW-14, doorY+doorH/2, feel.Px("door.knobSize", 5, 1, 12), feel.Color("door.knobColor", color.RGBA{250, 226, 170, 255}), true)
}

func (g *game) Layout(int, int) (int, int) { return 320, 240 }

func main() {
	if err := feel.Load(tuned); err != nil {
		log.Fatal(err)
	}
	ebiten.SetWindowSize(640, 480)
	ebiten.SetWindowTitle("Door")
	// The door starts closed and at rest.
	if err := ebiten.RunGame(&game{elapsed: 60}); err != nil {
		log.Fatal(err)
	}
}
