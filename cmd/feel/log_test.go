package main

import (
	"errors"
	"maps"
	"reflect"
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
	must(t, l, "codex", set("a.x", 2))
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
