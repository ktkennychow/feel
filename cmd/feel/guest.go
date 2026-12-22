package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/exp/vmhost"

	"github.com/ktkennychow/feel/internal/wire"
)

// screen is what the game said is on its screen.
type screen wire.Screen

// place returns how the game's screen sits in a window: its scale and offset.
func (s screen) place(w, h float64) (k, ox, oy float64) {
	if s.W == 0 || s.H == 0 {
		return 1, 0, 0
	}
	k = min(w/float64(s.W), h/float64(s.H))
	return k, (w - float64(s.W)*k) / 2, (h - float64(s.H)*k) / 2
}

// find returns where in a window of the given size the pointer of e belongs.
func (s screen) find(e event, w, h float64) (x, y float64, ok bool) {
	for _, el := range s.Elements {
		if el.ID == e.On {
			k, ox, oy := s.place(w, h)
			return ox + (el.X+e.X*el.W)*k, oy + (el.Y+e.Y*el.H)*k, true
		}
	}
	return 0, 0, false
}

// locate turns a place in the window into one inside the element there, so it
// stays on the element at every screen size.
func (s screen) locate(x, y, w, h float64) event {
	k, ox, oy := s.place(w, h)
	px, py := (x-ox)/k, (y-oy)/k
	for i := len(s.Elements) - 1; i >= 0; i-- {
		el := s.Elements[i]
		if el.W > 0 && el.H > 0 && px >= el.X && px < el.X+el.W && py >= el.Y && py < el.Y+el.H {
			return event{Kind: "move", On: el.ID, X: (px - el.X) / el.W, Y: (py - el.Y) / el.H}
		}
	}
	return event{Kind: "move", X: x / w, Y: y / h}
}

func (s screen) label(id string) string {
	for _, el := range s.Elements {
		if el.ID == id && el.Label != "" {
			return el.Label
		}
	}
	return id
}

// guest is one run of the game, driven tick by tick.
type guest struct {
	gen   int
	cmd   *exec.Cmd
	gone  chan struct{} // closed when the process has ended
	sess  *vmhost.GuestSession
	link  net.Conn // nil when the game does not use the feel package
	img   *ebiten.Image
	w, h  float64
	touch bool // the pointer is a finger

	streams []*vmhost.GuestAudioStream
	players map[*vmhost.GuestAudioStream]*audio.Player

	pos     int         // ticks run
	next    int         // index of the next event to send
	split   int         // parts each tick is cut into
	asked   int         // parts the game was last asked to use
	sub     int         // parts of the current tick already run
	slowed  bool        // some tick was cut, so the game's own tick count is off
	clock   bool        // the game takes its time from feel.Step, so ticks can be cut
	drawn   int         // the tick last drawn while getting ready
	fresh   bool        // draw ran in this Update
	drawing bool        // a frame of the part before the clip is on its way
	looking bool        // the game was asked where its elements are
	looks   int         // questions about the screen sent
	answers int         // and answered
	stale   int         // questions sent before the last tick
	looked  bool        // screen is up to date for this tick
	lost    bool        // the pointer's element is not on this screen
	changed bool        // a value changed after its first tick
	unseen  bool        // a scout
	knobs   []wire.Knob // the values it has read
	held    bool
	x, y    float64
	screen  screen

	mu    sync.Mutex
	inbox []wire.FromGame
}

func (g *guest) tell(m wire.FromLab) {
	if g.link != nil {
		_ = json.NewEncoder(g.link).Encode(m)
	}
}

func (g *guest) receive() []wire.FromGame {
	g.mu.Lock()
	defer g.mu.Unlock()
	in := g.inbox
	g.inbox = nil
	return in
}

// startGuest runs the game in a new process. It gets an empty home folder, so
// every run starts the same and none touches the player's real save.
func startGuest(ctx context.Context, bin, dir string, first wire.FromLab) (_ *guest, err error) {
	dir, err = os.MkdirTemp(dir, "")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	listen := func(name string) (*net.UnixListener, error) {
		return net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, name), Net: "unix"})
	}
	vm, err := listen("v")
	if err != nil {
		return nil, err
	}
	defer vm.Close()
	feel, err := listen("f")
	if err != nil {
		return nil, err
	}
	defer feel.Close()
	endpoint, err := vmhost.EndpointURLFromAddr(vm.Addr())
	if err != nil {
		return nil, err
	}

	g := &guest{gone: make(chan struct{}), split: 1, asked: 1, players: map[*vmhost.GuestAudioStream]*audio.Player{}}
	g.cmd = exec.CommandContext(ctx, bin)
	g.cmd.Env = append(os.Environ(), "HOME="+dir, "XDG_CONFIG_HOME="+dir, "AppData="+dir,
		"EBITENGINE_VM_ENDPOINT="+endpoint, "FEEL_SOCK="+filepath.Join(dir, "f"))
	g.cmd.Stderr = os.Stderr
	if err := g.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		_ = g.cmd.Wait()
		_ = vm.Close() // stops waiting for a game that ended at once
		_ = os.RemoveAll(dir)
		close(g.gone)
	}()
	defer func() {
		if err != nil {
			_ = g.cmd.Process.Kill()
			<-g.gone
		}
	}()

	// The feel package connects before the game starts, so a link is already
	// waiting when the game itself connects. Answer it as soon as it comes.
	linked := make(chan net.Conn, 1)
	go func() {
		conn, err := feel.Accept()
		if err != nil {
			linked <- nil
			return
		}
		_ = json.NewEncoder(conn).Encode(first)
		linked <- conn
	}()
	_ = vm.SetDeadline(time.Now().Add(20 * time.Second))
	conn, err := vm.Accept()
	if err != nil {
		return nil, errors.New("the game did not start: it must call ebiten.RunGame")
	}
	_ = feel.SetDeadline(time.Now())
	if g.link = <-linked; g.link != nil {
		go g.listen()
	}
	g.sess, err = vmhost.NewGuestSession(conn, &vmhost.NewGuestSessionOptions{
		IdleTimeout:   10 * time.Second,
		OnAudioStream: func(s *vmhost.GuestAudioStream) { g.streams = append(g.streams, s) },
	})
	if err != nil {
		return nil, fmt.Errorf("the game and the lab must use the same Ebitengine version: %w", err)
	}
	return g, nil
}

func (g *guest) listen() {
	in := bufio.NewScanner(g.link)
	in.Buffer(nil, 1<<24)
	for in.Scan() {
		var m wire.FromGame
		if json.Unmarshal(in.Bytes(), &m) == nil {
			g.mu.Lock()
			g.inbox = append(g.inbox, m)
			g.mu.Unlock()
		}
	}
}

// outfit gives the game a screen of the given size to draw on.
func (g *guest) outfit(sz size) error {
	k := ebiten.Monitor().DeviceScaleFactor()
	g.w, g.h, g.touch = float64(sz.W), float64(sz.H), sz.Touch
	g.img = ebiten.NewImage(int(g.w*k), int(g.h*k))
	return g.sess.SetOutsideScreen(g.img)
}

// send passes one event to the game. x and y are the place of a move.
func (g *guest) send(e event, x, y float64) {
	left := e.Button == ebiten.MouseButtonLeft
	switch e.Kind {
	case "move":
		g.x, g.y = x, y
		if !g.touch {
			g.sess.MoveCursor(x, y)
		} else if g.held {
			g.sess.MoveTouch(0, x, y)
		}
	case "down":
		if g.held = g.held || left; !g.touch {
			g.sess.PressMouseButton(e.Button)
		} else if left {
			g.sess.PressTouch(0, g.x, g.y)
		}
	case "up":
		if g.held = g.held && !left; !g.touch {
			g.sess.ReleaseMouseButton(e.Button)
		} else if left {
			g.sess.ReleaseTouch(0)
		}
	case "wheel":
		g.sess.ScrollWheel(e.X, e.Y)
	case "key":
		g.sess.PressKey(ebiten.Key(e.Code))
	case "keyup":
		g.sess.ReleaseKey(ebiten.Key(e.Code))
	case "rune":
		g.sess.TypeRune(rune(e.Code))
	}
}

// feed sends the input due before the next tick. It reports false while it
// waits for the game to say where its elements are.
func (g *guest) feed(events []event, missing func(id string)) bool {
	if g.sub > 0 {
		return true
	}
	for g.next < len(events) && events[g.next].Tick <= g.pos {
		e := events[g.next]
		x, y := e.X*g.w, e.Y*g.h
		if e.Kind == "move" {
			if e.On != "" && !g.looked {
				g.look()
				return false
			}
			g.lost = false
			if e.On != "" {
				var ok bool
				if x, y, ok = g.screen.find(e, g.w, g.h); !ok {
					g.lost = true
					missing(e.On)
				}
			}
		}
		if !g.lost || (e.Kind != "move" && e.Kind != "down") {
			g.send(e, x, y)
		}
		g.next++
	}
	return true
}

// look asks the game where its elements are. The answer arrives in receive.
func (g *guest) look() {
	if g.link != nil && !g.looking {
		g.looking = true
		g.ask()
	}
	g.looked = g.looked || g.link == nil
}

// ask asks for the screen and returns which question this is. The game
// answers them in order.
func (g *guest) ask() int {
	g.looks++
	g.tell(wire.FromLab{Look: true})
	return g.looks
}

// tick runs one tick, or one part of a tick in slow motion.
func (g *guest) tick() {
	g.looked, g.stale = false, g.looks
	g.slowed = g.slowed || g.split > 1
	g.sess.AdvanceTicks(1)
	if g.sub++; g.sub >= g.split {
		g.sub = 0
		g.pos++
	}
}

// draw renders the current tick and waits for it.
func (g *guest) draw() {
	g.sess.AdvanceFrame()
	if g.sess.WaitFrame() {
		g.sess.CompositeFrame()
	}
	g.fresh = true
}

// stop ends the run. It must be called from the lab's Update.
func (g *guest) stop() {
	for _, p := range g.players {
		_ = p.Close()
	}
	_ = g.sess.Close()
	if g.link != nil {
		_ = g.link.Close()
	}
	time.AfterFunc(2*time.Second, func() { _ = g.cmd.Process.Kill() })
}
