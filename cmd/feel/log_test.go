package main

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ktkennychow/feel/internal/wire"
)

// tunedLab has two values a game has read, both at their place in the file.
func tunedLab(t *testing.T) *lab {
	l := labWith(t, `{"a": {"x": 1, "y": 1}}`)
	l.cur = playing
	l.first, l.before = maps.Clone(l.tuned), maps.Clone(l.tuned)
	l.knobs = []wire.Knob{{Key: "a.x", Kind: "number", Def: []float64{0}}, {Key: "a.y", Kind: "number", Def: []float64{0}}}
	return l
}

func must(t *testing.T, l *lab, by string, r request) {
	t.Helper()
	r.by = by
	if err := l.do(r); err != nil {
		t.Fatalf("%s %s by %s: %v", r.Op, r.Key, by, err)
	}
}

func set(key string, v float64) request {
	return request{Op: "set", Key: key, Value: []float64{v}}
}

// settle makes every step so far look old.
func settle(l *lab) {
	for _, e := range l.log {
		e.updated = e.updated.Add(-time.Minute)
	}
}

func x(l *lab) float64 { return l.current(nil, "a.x")[0] }

func TestVersionChangesNothingUntilItIsTaken(t *testing.T) {
	l := tunedLab(t)
	must(t, l, "agent", request{Op: "try", Values: map[string][]float64{"a.x": {5}}})
	if x(l) != 1 || l.showing != "" || l.numbers(l.showing)["a.x"][0] != 1 {
		t.Fatalf("try moved something: %v, showing %q", x(l), l.showing)
	}
	must(t, l, person, request{Op: "show", Text: "A"})
	must(t, l, person, set("a.y", 7))
	if got := l.numbers(l.showing); got["a.x"][0] != 5 || got["a.y"][0] != 7 || l.current(nil, "a.y")[0] != 1 {
		t.Fatalf("the game has %v on version A", got)
	}
	must(t, l, person, request{Op: "take", Text: "A"})
	if x(l) != 5 || l.current(nil, "a.y")[0] != 7 || len(l.versions) != 0 || l.showing != "" {
		t.Fatalf("after take: %v, versions %v, showing %q", l.numbers(l.showing), l.versions, l.showing)
	}
	must(t, l, person, request{Op: "back"})
	if x(l) != 1 || l.version("A") == nil || l.showing != "" {
		t.Fatalf("after back: %v, versions %v", x(l), l.versions)
	}
}

func TestBackTakesBackOnlyYourOwnSteps(t *testing.T) {
	l := tunedLab(t)
	first := set("a.x", 2)
	first.From = []float64{1}
	must(t, l, "codex", first)
	must(t, l, person, set("a.x", 3))
	must(t, l, "codex", request{Op: "back"})
	if x(l) != 3 || !strings.Contains(l.message, "a.x") {
		t.Fatalf("x is %v with the message %q, want the person's 3 to stay", x(l), l.message)
	}
	must(t, l, person, request{Op: "back"})
	if x(l) != 2 {
		t.Fatalf("x is %v after the person's back", x(l))
	}
	must(t, l, person, request{Op: "forward"})
	if x(l) != 3 {
		t.Fatalf("x is %v after forward", x(l))
	}
	must(t, l, person, set("a.y", 2))
	if err := l.do(request{Op: "forward", by: person}); err == nil {
		t.Fatal("forward worked after a new step")
	}
}

func TestOneTurnOfAKnobIsOneStep(t *testing.T) {
	l := tunedLab(t)
	for _, v := range []float64{2, 3} {
		r := set("a.x", v)
		r.Turn = "t"
		must(t, l, person, r)
		settle(l)
	}
	if len(l.log) != 1 || !reflect.DeepEqual(l.log[0].Changes, []delta{{Key: "a.x", From: []float64{1}, To: []float64{3}}}) {
		t.Fatalf("got %d steps, %+v", len(l.log), l.log[0].Changes)
	}
	must(t, l, person, set("a.y", 2))
	must(t, l, person, set("a.y", 1))
	if len(l.log) != 1 {
		t.Fatalf("a knob turned back left %d steps", len(l.log))
	}
}

func TestAnotherChoiceIsOnlyChangedByWhoeverNamesIt(t *testing.T) {
	l := tunedLab(t)
	must(t, l, person, set("a.x", 3))
	r := set("a.x", 4)
	r.by = "agent"
	err := l.do(r)
	if !errors.As(err, new(held)) || !strings.HasPrefix(err.Error(), `the person set a.x to 3. Send "from":[3]`) {
		t.Fatalf("got %v", err)
	}
	if err := l.do(request{Op: "restore", by: "agent"}); !errors.As(err, new(held)) || x(l) != 3 {
		t.Fatalf("restore got %v and left %v", err, x(l))
	}
	r.From = []float64{3}
	must(t, l, "agent", r)
	if x(l) != 4 {
		t.Fatalf("x is %v", x(l))
	}
}

func TestRestoreIsAStepOfItsOwn(t *testing.T) {
	l := tunedLab(t)
	must(t, l, person, set("a.x", 3))
	n := l.seq
	must(t, l, person, set("a.y", 4))
	must(t, l, person, request{Op: "restore", N: float64(n)})
	if x(l) != 3 || l.current(nil, "a.y")[0] != 1 {
		t.Fatalf("after restore %d: %v", n, l.numbers(l.showing))
	}
	must(t, l, person, request{Op: "restore"})
	must(t, l, person, request{Op: "back"})
	if x(l) != 3 {
		t.Fatalf("x is %v after taking the restore back", x(l))
	}
}

func TestWaitDoesNotSkipAStepThatIsStillMoving(t *testing.T) {
	l := tunedLab(t)
	must(t, l, person, set("a.x", 3))
	must(t, l, person, request{Op: "try"})
	if last, events := l.news(0, "agent"); last != 0 || len(events) != 0 {
		t.Fatalf("got %d and %d events while the knob may still move", last, len(events))
	}
	settle(l)
	if last, events := l.news(0, "agent"); last != 2 || len(events) != 2 {
		t.Fatalf("got %d and %d events", last, len(events))
	}
	if _, events := l.news(0, person); len(events) != 0 {
		t.Fatal("the person was told their own steps")
	}
}

func TestVersionsFileRoundTrip(t *testing.T) {
	l := tunedLab(t)
	must(t, l, "agent", request{Op: "try", Text: "Faster", Why: "too slow", Values: map[string][]float64{"a.x": {5}}})
	l.versionedAt = time.Time{}
	l.sync()
	path := versionsPath(l.valuesPath)
	got, err := loadVersions(path)
	if err != nil || !reflect.DeepEqual(got, l.versions) {
		t.Fatalf("loaded %v (%v)", got, err)
	}
	must(t, l, "agent", request{Op: "drop", Text: "A"})
	l.versionedAt = time.Time{}
	l.sync()
	if got, err := loadVersions(path); got != nil || err != nil {
		t.Fatalf("after the last drop: %v (%v)", got, err)
	}
}

// refused fails the test unless the command is held back to protect somebody.
func refused(t *testing.T, l *lab, by string, r request) {
	t.Helper()
	r.by = by
	if err := l.do(r); !errors.As(err, new(held)) {
		t.Errorf("%s %s by %s was not refused: %v", r.Op, r.Key, by, err)
	}
}

func TestVersionThatThePersonTunedIsTheirs(t *testing.T) {
	l := tunedLab(t)
	must(t, l, "claude", request{Op: "try", Values: map[string][]float64{"a.x": {5}}})
	on := set("a.x", 9)
	on.Version = "A"
	must(t, l, person, on)
	refused(t, l, "claude", request{Op: "drop", Text: "A"})
	must(t, l, "claude", request{Op: "back"}) // leaves it, and says so
	if l.version("A") == nil || l.message == "" {
		t.Fatal("back removed the version")
	}
	refused(t, l, "claude", request{Op: "name", Version: "A", Text: "Mine"})
	refused(t, l, "claude", request{Op: "undoAll", Version: "A"})
	on.Value = []float64{2}
	refused(t, l, "claude", on)
	if v := l.version("A"); v == nil || v.Values["a.x"].Nums[0] != 9 {
		t.Fatalf("the person's turn is gone: %v", v)
	}
}

func TestValuesInTheFileAreProtectedAfterARestart(t *testing.T) {
	l := tunedLab(t) // a.x is in the file, and nobody has changed anything yet
	refused(t, l, "claude", set("a.x", 3))
	ok := set("a.x", 3)
	ok.From = []float64{1}
	must(t, l, "claude", ok)
}

func TestOnlyThePersonMovesTheScreen(t *testing.T) {
	l := tunedLab(t)
	l.knobs = append(l.knobs, wire.Knob{Key: "a.z", Kind: "number", Def: []float64{0}})
	for _, name := range []string{"one", "two", "three"} {
		must(t, l, "claude", request{Op: "try", Text: name, Values: map[string][]float64{"a.z": {5}}})
	}
	must(t, l, person, request{Op: "show", Text: "B"})
	must(t, l, "claude", request{Op: "back"})
	must(t, l, "claude", request{Op: "undoAll", Version: "A"})
	must(t, l, "claude", request{Op: "take", Text: "A"})
	yours := set("a.z", 2)
	yours.Version = "yours"
	must(t, l, "claude", yours)
	if l.showing != "B" || len(l.version("B").Values) != 1 {
		t.Fatalf("showing %q with %v", l.showing, l.version("B"))
	}
}

func TestVersionComesBackOnce(t *testing.T) {
	l := tunedLab(t)
	must(t, l, "claude", request{Op: "try", Values: map[string][]float64{"a.x": {5}}})
	must(t, l, person, request{Op: "take", Text: "A"})
	must(t, l, "claude", request{Op: "back"})
	must(t, l, person, request{Op: "back"})
	if err := l.add(l.version("A")); err != nil || len(l.versions) != 1 {
		t.Fatalf("%d versions", len(l.versions))
	}
	must(t, l, person, request{Op: "drop", Text: "A"})
	must(t, l, "claude", request{Op: "try"})
	if l.made != "B" {
		t.Errorf("letter %s was used again", l.made)
	}
}

func TestWaiterHearsThatATurnWentBack(t *testing.T) {
	l := tunedLab(t)
	turn := set("a.x", 3)
	turn.Turn = "t"
	must(t, l, person, turn)
	settle(l)
	last, _ := l.news(0, "claude")
	turn.Value = []float64{1}
	must(t, l, person, turn)
	settle(l)
	if _, events := l.news(last, "claude"); len(events) != 1 || events[0].Changes[0].To[0] != 1 {
		t.Fatalf("events %v", events)
	}
}

func TestNotesKeepTheirNumber(t *testing.T) {
	l := tunedLab(t)
	l.clips = []*clip{{Name: "c", End: 60}}
	n, at := 0, 10
	for _, text := range []string{"first", "second"} {
		must(t, l, person, request{Op: "note", Text: text, Clip: &n, At: &at, Keys: []string{"a.x"}})
	}
	if e := l.log[len(l.log)-1]; e.Note != 2 || len(e.Keys) != 1 {
		t.Errorf("the event says note %d with %v", e.Note, e.Keys)
	}
	refused(t, l, "claude", request{Op: "unnote", Clip: &n, N: 1})
	must(t, l, person, request{Op: "unnote", Clip: &n, N: 1})
	must(t, l, "claude", request{Op: "answer", Clip: &n, N: 2, Text: "done"})
	if got := l.clips[0].Notes; len(got) != 1 || got[0].Text != "second" || !got[0].Done {
		t.Fatalf("notes %+v", got)
	}
}

func TestNobodyElseIsCalledThePerson(t *testing.T) {
	for _, name := range []string{"person", "file"} {
		if got := sender(name); got != "agent" {
			t.Errorf("sender(%q) = %q", name, got)
		}
	}
}

func TestEveryoneWhoWorkedOnAVersionCounts(t *testing.T) {
	l := tunedLab(t)
	must(t, l, person, request{Op: "try", Values: map[string][]float64{"a.x": {5}}})
	on := set("a.x", 6)
	on.Version, on.From = "A", []float64{5}
	must(t, l, "claude", on)
	refused(t, l, "claude", request{Op: "drop", Text: "A"})

	must(t, l, "claude", request{Op: "try", Values: map[string][]float64{"a.x": {5}}})
	must(t, l, person, request{Op: "name", Version: "B", Text: "Nice"})
	on.Version = "B"
	on.From = []float64{5}
	must(t, l, "codex", on)
	refused(t, l, "codex", request{Op: "drop", Text: "B"})
	refused(t, l, "claude", request{Op: "drop", Text: "B"})
	must(t, l, person, request{Op: "drop", Text: "B"})
}

func TestClipOfThePersonStays(t *testing.T) {
	l := tunedLab(t)
	l.clips, l.cur = []*clip{{Name: "c", End: 60}}, 0
	refused(t, l, "claude", request{Op: "delete"})
	n, at := 0, 0
	note := request{Op: "note", Text: "one", Clip: &n, At: &at}
	must(t, l, person, note)
	must(t, l, person, request{Op: "unnote", Clip: &n, N: 1})
	must(t, l, person, note)
	if got := l.clips[0].Notes[0].N; got != 2 {
		t.Errorf("the new note has the number of the old one: %d", got)
	}
}

func TestVersionOnScreenIsNotTakenAway(t *testing.T) {
	l := tunedLab(t)
	try := request{Op: "try", Values: map[string][]float64{"a.x": {5}}}
	must(t, l, "claude", try)
	must(t, l, person, request{Op: "show", Text: "A"})
	refused(t, l, "claude", request{Op: "drop", Text: "A"})
	must(t, l, "claude", request{Op: "back"})
	if l.showing != "A" {
		t.Fatalf("showing %q", l.showing)
	}
	must(t, l, "claude", request{Op: "show", Text: "A"})
	must(t, l, "claude", request{Op: "drop", Text: "A"})
}

func TestDroppedVersionComesBackBesideTheScreen(t *testing.T) {
	l := tunedLab(t)
	must(t, l, person, request{Op: "try", Values: map[string][]float64{"a.x": {5}}})
	must(t, l, person, request{Op: "drop", Text: "A"})
	must(t, l, person, request{Op: "back"})
	if l.version("A") == nil || l.showing != "" || l.message != "Version A is back." {
		t.Fatalf("showing %q, message %q", l.showing, l.message)
	}
}

func TestValueWithSeveralDefaultsKeepsTheOneChosen(t *testing.T) {
	l := tunedLab(t)
	scout, screen := &guest{}, &guest{}
	l.active = screen
	read := func(g *guest, def float64) {
		g.inbox = []wire.FromGame{{Knobs: []wire.Knob{{Key: "tile.radius", Kind: "number", Def: []float64{def}}}}}
		l.hear(g)
	}
	read(scout, 13) // a replay of another level
	read(screen, 8) // the level on screen
	if k, _ := l.knob("tile.radius"); k.Def[0] != 8 {
		t.Errorf("the lab shows %v while the screen uses 8", k.Def[0])
	}
	// 13 is one level's default, but not the one on screen.
	must(t, l, person, set("tile.radius", 13))
	if got := l.tuned["tile.radius"].Nums; !slices.Equal(got, []float64{13}) {
		t.Errorf("set to 13 kept %v", got)
	}
	// 8 is this level's default, and still has to reach the other levels.
	must(t, l, person, set("tile.radius", 8))
	if got := l.tuned["tile.radius"].Nums; !slices.Equal(got, []float64{8}) {
		t.Errorf("set to 8 kept %v", got)
	}
	if c := l.share().Changes; len(c) != 1 || c[0].From != nil {
		t.Errorf("changes since the commit: %+v", c)
	}
	must(t, l, person, request{Op: "undo", Key: "tile.radius"})
	if v, ok := l.tuned["tile.radius"]; ok {
		t.Errorf("undo left %v in the file instead of each level's default", v.Nums)
	}
}

// reads makes l hear its game on screen read tile.radius with the default def.
func reads(l *lab, def float64) {
	if l.active == nil {
		l.active = &guest{}
	}
	l.active.inbox = []wire.FromGame{{Knobs: []wire.Knob{{Key: "tile.radius", Kind: "number", Def: []float64{def}}}}}
	l.hear(l.active)
}

func radius(l *lab) []float64 { return l.tuned["tile.radius"].Nums }

// A step remembers that a value was not in the file, so that a default the lab
// learns later does not change what taking it back means.
func TestStepsStillGoBackAndForthAfterAnotherDefaultIsRead(t *testing.T) {
	l := tunedLab(t)
	reads(l, 13)
	must(t, l, person, set("tile.radius", 20))
	reads(l, 8)
	must(t, l, person, request{Op: "back"})
	if got := radius(l); got != nil {
		t.Errorf("taking back the first set left %v in the file", got)
	}
	must(t, l, person, request{Op: "forward"})
	if got := radius(l); !slices.Equal(got, []float64{20}) {
		t.Errorf("doing it again gave %v", got)
	}

	l = tunedLab(t)
	reads(l, 13)
	must(t, l, person, set("tile.radius", 20))
	settle(l)
	must(t, l, person, request{Op: "undo", Key: "tile.radius"})
	reads(l, 8)
	must(t, l, person, request{Op: "back"})
	if got := radius(l); !slices.Equal(got, []float64{20}) {
		t.Errorf("taking back the undo gave %v, %q", got, l.message)
	}
}

func TestAnotherCanSetAValueThatIsLeftToTheGameAgain(t *testing.T) {
	l := tunedLab(t)
	reads(l, 13)
	reads(l, 8)
	must(t, l, person, set("tile.radius", 12))
	settle(l)
	must(t, l, person, request{Op: "undo", Key: "tile.radius"})
	// An agent says which value it saw, which is the default on screen.
	must(t, l, "agent", request{Op: "set", Key: "tile.radius", Value: []float64{7}, From: []float64{8}})
}

// What a step taken back says goes to the history, so it names the number.
func TestTakingBackATakeSaysWhichNumberIsBack(t *testing.T) {
	l := tunedLab(t)
	reads(l, 13)
	must(t, l, "agent", request{Op: "try", Values: map[string][]float64{"tile.radius": {20}}})
	must(t, l, person, request{Op: "take", Text: "A"})
	must(t, l, person, request{Op: "back"})
	if got := l.log[len(l.log)-1].Changes[0].To; radius(l) != nil || !slices.Equal(got, []float64{13}) {
		t.Fatalf("file holds %v and the history says %v", radius(l), got)
	}
}

func TestATurnKeepsItsStepWhenADefaultArrivesDuringIt(t *testing.T) {
	l := tunedLab(t)
	reads(l, 13)
	turn := func(v float64) request {
		r := set("tile.radius", v)
		r.Turn = "drag"
		return r
	}
	must(t, l, person, turn(20))
	reads(l, 8)
	must(t, l, person, turn(13)) // where it began, but now in the file
	must(t, l, person, request{Op: "back"})
	if got := radius(l); got != nil {
		t.Fatalf("taking the turn back left %v", got)
	}
}
