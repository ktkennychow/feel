// Command stress is a made-up game that is heavy on the lab in the ways a big game is:
// hundreds of values, several places, pictures painted once and reused, and a
// long chain of effects after one press.
//
//	go run ./cmd/feel -values /tmp/v.json -clips /tmp/c.json ./examples/stress
//
// STRESS_ITEMS sets how many items it starts with, and STRESS_READS how often
// Update reads each of its frequent values.
package main

import (
	"fmt"
	"image/color"
	"log"
	"math"
	"os"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/ktkennychow/feel"
)

var places = []string{"meadow", "reef", "dune", "cave", "frost", "keep"}
var corners = []float64{13, 9, 6, 5, 8, 3}

const (
	placeNumbers = 16
	placeColors  = 17
	hudKeys      = 180
)

func env(name string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return n
	}
	return def
}

type game struct {
	place  int
	hit    float64 // seconds since the word was sent, or -1
	clock  float64
	drift  float64 // moved in Update, so only a replay shows what moves it
	scroll float64
	items  int
	reads  int // how many times each frequent value is read per tick

	cache   map[int]*ebiten.Image // item pictures, by item
	scene   *ebiten.Image
	version uint64
	sceneAt int
	paints  int
}

func in(x, y float32, rx, ry, rw, rh float32) bool {
	return x >= rx && x < rx+rw && y >= ry && y < ry+rh
}

func (g *game) Update() error {
	dt := feel.Step(1.0 / 60)
	g.clock += dt
	g.drift += dt * feel.Num("drift.speed", 30)
	if g.hit >= 0 {
		before := g.hit
		g.hit += dt
		at := g.times()
		for i, n := range []string{"gather", "lift", "fly", "freeze", "throw", "fall"} {
			if before < at[i] && g.hit >= at[i] {
				feel.Action(n)
			}
		}
		if g.hit > at[len(at)-1]+feel.Seconds("hit.fallTime", 0.6) {
			g.hit = -1
		}
	}
	x, y := ebiten.CursorPosition()
	if t := ebiten.AppendTouchIDs(nil); len(t) > 0 {
		x, y = ebiten.TouchPosition(t[0])
	}
	pressed := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) || len(inpututil.AppendJustPressedTouchIDs(nil)) > 0
	_, wy := ebiten.Wheel()
	g.scroll = math.Max(0, math.Min(float64(max(0, g.items-8))*57, g.scroll-wy*20))
	if pressed {
		switch {
		case in(float32(x), float32(y), 100, 700, 200, 60):
			g.hit = 0
			feel.Action("word sent")
		case in(float32(x), float32(y), 300, 80, 90, 50):
			g.place = (g.place + 1) % len(places)
			g.hit = -1
		case in(float32(x), float32(y), 200, 80, 90, 50):
			g.items = min(26, g.items+3)
		}
	}
	for range g.reads {
		for i := range hudKeys {
			feel.Num(hudName[i], 1+float64(i%7))
		}
	}
	return nil
}

var hudName = func() (s []string) {
	for i := range hudKeys {
		s = append(s, fmt.Sprintf("hud%d.value%d", i/12, i))
	}
	return
}()

// times returns when each part of the chain begins, each one after the last.
func (g *game) times() (at [6]float64) {
	n := float64(g.items)
	at[1] = feel.Seconds("hit.gatherTime", 0.12)
	each := feel.Seconds("hit.hopTime", 0.22)
	if n > 0 {
		each = min(each, feel.Seconds("hit.hopMost", 1.1)/n)
	}
	at[2] = at[1] + n*each
	at[3] = at[2] + feel.Seconds("hit.flightTime", 0.17)
	at[4] = at[3] + feel.Seconds("hit.freezeTime", 0.1)
	at[5] = at[4] + feel.Seconds("hit.throwTime", 0.5)
	return at
}

// paintScene draws what stays put in a place. Its values are read only here.
func (g *game) paintScene() {
	p := "place." + places[g.place]
	var n [placeNumbers]float32
	for i := range n {
		n[i] = feel.Px(fmt.Sprintf("%s.size%d", p, i), float64(8+i*3), 0, 80)
	}
	var c [placeColors]color.RGBA
	for i := range c {
		c[i] = feel.Color(fmt.Sprintf("%s.color%d", p, i), color.RGBA{uint8(40 + i*11 + g.place*20), uint8(90 + i*7), uint8(200 - g.place*25), 255})
	}
	g.scene.Fill(c[0])
	for i := 1; i < placeColors; i++ {
		s := n[i%placeNumbers]
		for k := range 20 {
			vector.FillRect(g.scene, float32((k*53+i*29)%402), float32(140+i*30+(k*7)%20), s, 6+s/8, c[i], true)
		}
	}
	g.paints++
}

func (g *game) item(i int) *ebiten.Image {
	img := g.cache[i]
	if img != nil {
		return img
	}
	img = ebiten.NewImage(96, 96)
	face := feel.Color("item.face", color.RGBA{240, 230, 200, 255})
	rim := feel.Color("item.rim", color.RGBA{30, 90, 150, 255})
	r := feel.Px("item.corner", 12, 0, 40)
	pad := feel.Px("item.pad", 6, 0, 30)
	vector.FillRect(img, pad, pad+r, 96-2*pad, 96-2*pad-2*r, face, true)
	vector.FillRect(img, pad+r, pad, 96-2*pad-2*r, 96-2*pad, face, true)
	for _, c := range [][2]float32{{pad + r, pad + r}, {96 - pad - r, pad + r}, {pad + r, 96 - pad - r}, {96 - pad - r, 96 - pad - r}} {
		vector.FillCircle(img, c[0], c[1], r, face, true)
	}
	vector.StrokeCircle(img, 48, 48, float32(8+i), 3, rim, true)
	g.cache[i] = img
	g.paints++
	return img
}

func (g *game) Draw(screen *ebiten.Image) {
	if v := feel.Version(); v != g.version || g.sceneAt != g.place {
		g.version, g.sceneAt, g.cache = v, g.place, map[int]*ebiten.Image{}
		g.paintScene()
	}
	screen.DrawImage(g.scene, nil)

	// Slow layers that never stop.
	for i := range 3 {
		sp := feel.Num(fmt.Sprintf("sky.layer%dSpeed", i), float64(4+i*6))
		x := math.Mod(g.clock*sp+float64(i*130), 460) - 60
		vector.FillCircle(screen, float32(x), float32(180+i*40), 18, feel.Color("sky.cloud", color.RGBA{255, 255, 255, 180}), true)
	}

	at := g.times()
	ex, ey, ew := float32(150), float32(300), float32(160)
	fill := feel.Color("foe.body", color.RGBA{150, 60, 70, 255})
	if g.hit >= at[3] {
		if g.hit < at[4] {
			fill = feel.Color("foe.flash", color.RGBA{255, 255, 255, 255})
			ew *= float32(1 + feel.Num("foe.squash", 0.15, 0, 1))
		} else if g.hit < at[5] {
			u := (g.hit - at[4]) / (at[5] - at[4])
			ex += feel.Px("foe.throwBack", 60) * float32(math.Sin(math.Pi*feel.Ease("foe.throwCurve", u, feel.EaseOut)))
		} else {
			u := (g.hit - at[5]) / feel.Seconds("hit.fallTime", 0.6)
			ey += feel.Px("foe.fallDrop", 300) * float32(feel.Ease("foe.fallCurve", u, feel.EaseIn))
		}
	}
	vector.FillRect(screen, ex, ey, ew, 160, fill, true)
	health := float32(1)
	if g.hit >= at[4] {
		health = float32(1 - 0.4*feel.Ease("health.drainCurve", (g.hit-at[4])/feel.Seconds("health.drainTime", 0.45), feel.EaseOut))
	}
	vector.FillRect(screen, 100, 140, 200*health, feel.Px("health.height", 12, 2, 40), feel.Color("health.color", color.RGBA{220, 70, 60, 255}), true)

	vector.FillRect(screen, float32(math.Mod(g.drift, 300))+40, 520, 30, 30, color.RGBA{20, 20, 20, 255}, true)

	// Items, in a column that scrolls.
	for i := range g.items {
		y := 160 + float64(i)*57 - g.scroll
		if y < 120 || y > 620 {
			continue
		}
		var hop float64
		if g.hit >= at[1] && g.hit < at[2] {
			each := (at[2] - at[1]) / float64(g.items)
			if k := int((g.hit - at[1]) / each); k == i {
				hop = float64(feel.Px("item.hop", 14)) * math.Sin(math.Pi*math.Mod(g.hit-at[1], each)/each)
			}
		}
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(0.5, 0.5)
		op.GeoM.Translate(8+hop, y)
		screen.DrawImage(g.item(i), op)
		feel.Element(fmt.Sprintf("item:%d", i), "Item", 8, y, 48, 48)
	}

	// The word, gathered and flying.
	if g.hit >= 0 && g.hit < at[3] {
		x, y, w := float32(100), float32(620), float32(200)
		if g.hit >= at[2] {
			u := float32(feel.Ease("hit.flightCurve", (g.hit-at[2])/(at[3]-at[2]), feel.EaseIn))
			y -= u * 240
			x += u * 60
			w -= u * 60
		}
		vector.FillRect(screen, x, y, w, 44, feel.Color("plank.face", color.RGBA{242, 198, 90, 255}), true)
	}

	corner := feel.Px("tile.cornerRadius", corners[g.place], 0, 30)
	btn := func(id, label string, x, y, w, h float32) {
		c := feel.Color("button.face", color.RGBA{60, 40, 30, 255})
		vector.FillRect(screen, x+corner, y, w-2*corner, h, c, true)
		vector.FillRect(screen, x, y+corner, w, h-2*corner, c, true)
		for _, p := range [][2]float32{{x + corner, y + corner}, {x + w - corner, y + corner}, {x + corner, y + h - corner}, {x + w - corner, y + h - corner}} {
			vector.FillCircle(screen, p[0], p[1], corner, c, true)
		}
		feel.Element(id, label, float64(x), float64(y), float64(w), float64(h))
	}
	btn("word", "Word", 100, 700, 200, 60)
	btn("next", "Next place", 300, 80, 90, 50)
	btn("more", "More items", 200, 80, 90, 50)
	for i := range 10 {
		s := fmt.Sprintf("sounds.sound%d", i)
		if g.hit == 0 {
			feel.Num(s+"_pitch", 1, 0.5, 2)
			feel.Num(s+"_length", 1, 0.05, 1)
		}
	}
}

func (g *game) Layout(w, h int) (int, int) { return 402, 874 }

func main() {
	g := &game{hit: -1, items: env("STRESS_ITEMS", 9), reads: env("STRESS_READS", 10), sceneAt: -1, scene: ebiten.NewImage(402, 874), cache: map[int]*ebiten.Image{}}
	if err := ebiten.RunGame(g); err != nil {
		log.Fatal(err)
	}
}
