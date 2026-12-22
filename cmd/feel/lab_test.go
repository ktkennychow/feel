package main

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ktkennychow/feel/internal/values"
	"github.com/ktkennychow/feel/internal/wire"
)

func press(tick int, on string) []event {
	return []event{{Tick: tick, Kind: "move", On: on, X: 0.5, Y: 0.5}, {Tick: tick + 1, Kind: "down"}, {Tick: tick + 5, Kind: "up"}}
}

func TestPointerStaysOnItsElementAtAnotherScreenSize(t *testing.T) {
	wide := screen{W: 2560, H: 1440, Elements: []wire.Element{{ID: "panel", W: 2560, H: 1440}, {ID: "shuffle", X: 1600, Y: 1300, W: 80, H: 80}}}
	tall := screen{W: 804, H: 1748, Elements: []wire.Element{{ID: "shuffle", X: 600, Y: 1200, W: 200, H: 100}}}

	e := wide.locate(820, 660, 1280, 720)
	if e.On != "shuffle" {
		t.Fatalf("pointer is on %q, want the element on top", e.On)
	}
	x, y, ok := tall.find(e, 402, 874)
	if !ok || math.Abs(x-350) > 0.01 || math.Abs(y-612.5) > 0.01 {
		t.Fatalf("found at %v, %v (%v), want 350, 612.5", x, y, ok)
	}
	if _, _, ok := tall.find(event{On: "panel"}, 402, 874); ok {
		t.Fatal("found an element that is not on the screen")
	}
}

func TestPointerOffAnyElementKeepsItsPlaceInTheWindow(t *testing.T) {
	e := screen{}.locate(320, 180, 640, 720)
	if e.On != "" || e.X != 0.5 || e.Y != 0.25 {
		t.Fatalf("got %+v", e)
	}
}

func TestClipDropsPointerMovesNothingDependsOn(t *testing.T) {
	rec := []event{{Tick: 1, Kind: "move", X: 0.1}, {Tick: 2, Kind: "move", X: 0.2}}
	rec = append(rec, press(3, "start")...)
	rec = append(rec, event{Tick: 20, Kind: "move", X: 0.3}, event{Tick: 48, Kind: "move", X: 0.4}, event{Tick: 55, Kind: "move", X: 0.5}, event{Tick: 99, Kind: "move"})
	c := newClip("a", "Desktop", rec, 50, 90)
	var ticks []int
	for _, e := range c.Events {
		ticks = append(ticks, e.Tick)
	}
	if want := []int{3, 4, 8, 48, 55}; !reflect.DeepEqual(ticks, want) {
		t.Fatalf("kept events at %v, want %v", ticks, want)
	}
}

func TestClipFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clips.json")
	want := []*clip{
		{Name: "Shuffle", Size: "Desktop", Start: 10, End: 60, Notes: []note{{N: 1, At: 0.5, Text: "too slow"}}, Events: press(12, "btn:shuffle")},
		{Name: "Idle", Size: "Desktop", End: 5},
	}
	if err := os.WriteFile(path, formatClips(want), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadClips(path)
	if err != nil {
		t.Fatal(err)
	}
	want[1].Events = []event{}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

// labWith returns a lab whose file on disk is already in sync.
func labWith(t *testing.T, file string) *lab {
	t.Helper()
	l := &lab{valuesPath: filepath.Join(t.TempDir(), "feel.json"), onDisk: file, before: map[string]values.Value{}}
	var err error
	if l.tuned, err = values.Parse([]byte(file)); err != nil {
		t.Fatal(err)
	}
	write(t, l, file)
	return l
}

func write(t *testing.T, l *lab, file string) {
	t.Helper()
	if err := os.WriteFile(l.valuesPath, []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (l *lab) saveNow() {
	l.editedAt = l.editedAt.Add(-1e9)
	l.sync()
}

func TestSavingKeepsWhatSomeoneElseWroteToTheFile(t *testing.T) {
	l := labWith(t, `{"a": {"x": 1, "y": 1, "z": 1}}`)
	l.change(wire.Knob{Key: "a.x", Def: []float64{0}}, []float64{5})
	l.change(wire.Knob{Key: "a.z", Def: []float64{0}}, []float64{0})
	write(t, l, `{"a": {"x": 1, "y": 7, "z": 1}, "b": {"x": 2}}`)
	l.saveNow()

	b, _ := os.ReadFile(l.valuesPath)
	got, err := values.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]values.Value{"a.x": {Nums: []float64{5}}, "a.y": {Nums: []float64{7}}, "b.x": {Nums: []float64{2}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("saved %v, want %v", got, want)
	}
}

func TestSavingWaitsUntilABrokenFileIsRepaired(t *testing.T) {
	l := labWith(t, `{}`)
	l.change(wire.Knob{Key: "a.x", Def: []float64{0}}, []float64{5})
	write(t, l, `{"b": {`)
	l.saveNow()
	if b, _ := os.ReadFile(l.valuesPath); string(b) != `{"b": {` || l.trouble == "" {
		t.Fatalf("file is %q and trouble is %q, want the file as it was and a message", b, l.trouble)
	}
	write(t, l, `{"b": {"x": 2}}`)
	l.saveNow()
	if len(l.tuned) != 2 || l.trouble != "" || len(l.edits) != 0 {
		t.Fatalf("tuned %v, trouble %q, unsaved %v after the repair", l.tuned, l.trouble, l.edits)
	}
}

func TestShareIncludesChangesTheGameHasNotReadYet(t *testing.T) {
	l := labWith(t, `{"a": {"x": 1}}`)
	want := []change{{Key: "a.x", To: 1.0, By: "file"}}
	if got := l.share().Changes; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestTypedValueIsKeptWithinWhatTheGameCanUse(t *testing.T) {
	for _, c := range []struct {
		k        wire.Knob
		in, want []float64
	}{
		{wire.Knob{Kind: "number", Limits: []float64{0.5, 2}}, []float64{0}, []float64{0.5}},
		{wire.Knob{Kind: "number"}, []float64{-40}, []float64{-40}},
		{wire.Knob{Kind: "color"}, []float64{300, -1, 9, 255}, []float64{255, 0, 9, 255}},
		{wire.Knob{Kind: "curve"}, []float64{-1, -1, 2, 2}, []float64{0, -1, 1, 2}},
	} {
		if got := fit(c.k, c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %v became %v, want %v", c.k.Kind, c.in, got, c.want)
		}
	}
}

func TestPathInsideALibraryStartsWithItsName(t *testing.T) {
	got := rel("/home/me/go/pkg/mod/example.com/lib@v1.0.0/lib.go:12")
	if want := "example.com/lib@v1.0.0/lib.go:12"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCommandsThatCanDoNothingAreRefused(t *testing.T) {
	g := &guest{w: 100, h: 100, screen: screen{W: 100, H: 100, Elements: []wire.Element{{ID: "shuffle", W: 10, H: 10}}}}
	open := &lab{cur: 0, clips: []*clip{{Name: "a"}}, active: g}
	for _, op := range []string{"keep", "moment"} {
		if err := open.do(request{Op: op}); err == nil {
			t.Errorf("%s with a clip open was accepted", op)
		}
	}
	play := &lab{cur: playing, active: g}
	if err := play.do(request{Op: "press", Text: "nothing"}); err == nil {
		t.Error("a press of a missing element was accepted")
	}
	if len(play.typed) != 0 || play.message != "" {
		t.Errorf("the refused press left %d events and the message %q", len(play.typed), play.message)
	}
}

func TestPauseReplaysAfterAValueChangedInTheLoop(t *testing.T) {
	l := &lab{cur: 0, run: true, seek: -1, clips: []*clip{{End: 60}}, active: &guest{pos: 10, changed: true}}
	if err := l.do(request{Op: "run", On: []byte("false")}); err != nil || !l.again || l.seek != 10 {
		t.Errorf("replay %v to tick %d, %v", l.again, l.seek, err)
	}
}
