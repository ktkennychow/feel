// Command feel opens the feel lab for an Ebitengine game. It runs the game,
// loops short clips of it, and serves a page of controls for every value the
// game reads through the feel package.
//
// Add it to the game's module once, then run it from there:
//
//	go get -tool github.com/ktkennychow/feel/cmd/feel
//	go tool feel [flags] ./cmd/mygame
//
// Games that do not use the feel package can still be played, recorded and
// looped, but have nothing to tune.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"maps"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ktkennychow/feel/internal/values"
)

func main() {
	log.SetFlags(0)
	valuesFlag := flag.String("values", "feel.json", "file of tuned values that the game embeds")
	clipsFlag := flag.String("clips", "feel-clips.json", "file of recorded clips")
	addr := flag.String("addr", "127.0.0.1:7788", "address of the page")
	window := flag.String("window", "", "size of the Desktop screen, such as 640x480")
	hidden := flag.Bool("hidden", false, "do not show the window, open the page or play sound")
	flag.Parse()
	if flag.NArg() > 1 {
		log.Fatal("usage: feel [flags] [package]")
	}
	pkg := "."
	if flag.NArg() == 1 {
		pkg = flag.Arg(0)
	}
	if *window != "" {
		if n, err := fmt.Sscanf(*window, "%dx%d", &sizes[0].W, &sizes[0].H); n != 2 || err != nil || sizes[0].W < 1 || sizes[0].H < 1 {
			log.Fatalf("-window %q is not a size like 640x480", *window)
		}
	}
	if err := runLab(pkg, *valuesFlag, *clipsFlag, *addr, *hidden); err != nil {
		log.Fatal(err)
	}
}

func runLab(pkg, valuesFile, clipsFile, addr string, hidden bool) error {
	// Ebitengine cannot start without a screen, not even with a hidden window.
	if ebiten.Monitor() == nil {
		return errors.New("no screen is on: wake or connect one, then start the lab again")
	}
	l := &lab{pkg: pkg, cmds: make(chan func(), 64), spawned: make(chan started, 1), speed: 1, mute: hidden}
	var endGames context.CancelFunc
	l.ctx, endGames = context.WithCancel(context.Background())
	defer endGames()
	l.valuesPath, _ = filepath.Abs(valuesFile)
	l.clipPath, _ = filepath.Abs(clipsFile)
	b, err := os.ReadFile(l.valuesPath)
	if errors.Is(err, os.ErrNotExist) {
		b, err = []byte("{}"), nil
	}
	if err != nil {
		return err
	}
	l.onDisk = string(b)
	if l.tuned, err = values.Parse(b); err != nil {
		return err
	}
	l.before, l.first = maps.Clone(l.tuned), maps.Clone(l.tuned)
	if l.versions, err = loadVersions(versionsPath(l.valuesPath)); err != nil {
		return err
	}
	if n := len(l.versions); n > 0 {
		b, err := os.ReadFile(versionsPath(l.valuesPath))
		if err != nil {
			return err
		}
		l.versionsOnDisk, l.letters = string(b), int(l.versions[n-1].ID[0]-'A')+1
	}
	if l.clips, err = loadClips(l.clipPath); err != nil {
		return err
	}

	if l.dir, err = os.MkdirTemp("", "feel"); err != nil {
		return err
	}
	defer os.RemoveAll(l.dir)
	log.Print("Building the game…")
	if l.bin, err = build(pkg, l.dir); err != nil {
		return err
	}

	url := "http://" + addr
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("is another lab open? %w", err)
	}
	go func() { log.Fatal(l.serve(ln, addr)) }()
	log.Print("Controls: ", url)
	ebiten.SetWindowTitle("Feel lab")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.SetWindowVisible(!hidden)
	if !hidden {
		openPage(url)
	}
	l.open(playing)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		signal.Stop(stop) // a second Ctrl-C ends the lab at once
		l.cmds <- func() { l.closing = true }
	}()

	err = ebiten.RunGame(l)
	l.editedAt, l.versionedAt = time.Time{}, time.Time{}
	l.sync()
	endGames()
	l.games.Wait()
	return err
}

// committed returns the values of the last commit, so that the page can show
// what changed since. It reports false when the file is not in git.
func committed(path string) (map[string]values.Value, bool) {
	cmd := exec.Command("git", "show", "HEAD:./"+filepath.Base(path))
	cmd.Dir = filepath.Dir(path)
	b, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	v, err := values.Parse(b)
	return v, err == nil
}

// build compiles the game so that the lab can drive it.
func build(pkg, dir string) (string, error) {
	f, err := os.CreateTemp(dir, "game*.exe")
	if err != nil {
		return "", err
	}
	_ = f.Close()
	out, err := exec.Command("go", "build", "-tags", "ebitenginevmguest", "-o", f.Name(), pkg).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("the game did not build:\n%s", strings.TrimSpace(string(out)))
	}
	return f.Name(), nil
}

func openPage(url string) {
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("open", url).Start()
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}
