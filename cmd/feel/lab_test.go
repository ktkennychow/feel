package main

import (
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"os"
)

func press(tick int, on string) []event {
	return []event{{Tick: tick, Kind: "move", On: on, X: 0.5, Y: 0.5}, {Tick: tick + 1, Kind: "down"}, {Tick: tick + 5, Kind: "up"}}
}

func TestPointerStaysOnItsElementAtAnotherScreenSize(t *testing.T) {
	wide := screen{W: 2560, H: 1440, Elements: []element{{ID: "panel", W: 2560, H: 1440}, {ID: "shuffle", X: 1600, Y: 1300, W: 80, H: 80}}}
	tall := screen{W: 804, H: 1748, Elements: []element{{ID: "shuffle", X: 600, Y: 1200, W: 200, H: 100}}}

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
		{Name: "Shuffle", Size: "Desktop", Start: 10, End: 60, Notes: []note{{0.5, "too slow"}}, Events: press(12, "btn:shuffle")},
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
