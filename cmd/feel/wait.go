package main

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"
)

// waitLimit is how long a request may wait for its effect.
const waitLimit = time.Minute

// result is what a waiting request is answered with.
type result struct {
	code int
	body string
}

// waiter is a request that is answered once its effect can be seen.
type waiter struct {
	ctx   context.Context // ends when the client hangs up
	until time.Time
	// done is asked after every tick of the lab. It returns 0 to go on waiting,
	// or the status and, for a failure, the message to answer with.
	done  func() (int, string)
	draw  bool   // draw the new state before answering
	end   func() // undoes what the waiter changed, however it ends; may be nil
	reply chan result

	version string // goes into the answer
}

// wait adds a waiter. It must be called from the lab's Update.
func (l *lab) wait(ctx context.Context, w waiter) <-chan result {
	w.ctx, w.until, w.reply = ctx, time.Now().Add(waitLimit), make(chan result, 1)
	l.waiters = append(l.waiters, &w)
	return w.reply
}

func (w *waiter) finish(code int, body string) {
	if w.end != nil {
		w.end()
	}
	w.reply <- result{code, body}
}

// answer replies to every waiter whose wait is over.
func (l *lab) answer() {
	drawn := false
	l.waiters = slices.DeleteFunc(l.waiters, func(w *waiter) bool {
		code, msg := w.done()
		switch {
		case w.ctx.Err() != nil:
			code = http.StatusRequestTimeout // nobody reads this
		case code == 0 && time.Now().After(w.until):
			code, msg = http.StatusGatewayTimeout, "not done after "+waitLimit.String()
		case code == 0:
			return false
		}
		if code == http.StatusOK && w.draw {
			// The picture on screen may be from before the effect.
			if !drawn && l.active != nil {
				l.active.draw()
				l.active.fresh, drawn = false, true
			}
			msg = l.reply(w.version)
		}
		w.finish(code, msg)
		return true
	})
}

// fail ends every wait, because the game that would end it is gone.
func (l *lab) fail(msg string) {
	for _, w := range l.waiters {
		w.finish(http.StatusInternalServerError, msg)
	}
	l.waiters = nil
	for _, c := range l.shots {
		close(c)
	}
	l.shots = nil
}

// reply says where the lab stands after a command.
func (l *lab) reply(version string) string {
	pos := 0
	if l.active != nil {
		pos = l.active.pos
		if c := l.clip(); c != nil {
			pos = max(0, pos-c.Start)
		}
	}
	m := map[string]any{"cur": l.cur, "pos": pos, "message": cmp.Or(l.trouble, l.versionTrouble, l.message), "last": l.settled()}
	if version != "" {
		m["version"] = version
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// synced returns a check that becomes true once the game on screen has handled
// everything it was told before the first check. The values and the pictures
// travel over different connections, so a picture asked for right after a
// change could still show the old values. The game handles its messages in
// order, so an answer to a later question proves the change arrived.
func (l *lab) synced() func() bool {
	var g *guest
	var mark int
	return func() bool {
		switch {
		case l.active == nil:
			return false
		case l.active.link == nil:
			return true
		case g != l.active: // a new game took over, so ask that one
			g = l.active
			mark = g.ask()
			return false
		}
		return g.answers >= mark
	}
}

// effect returns how to tell that the command l.do just accepted can be seen.
// It returns nil for a command that needs no wait.
func (l *lab) effect(r request) func() (int, string) {
	synced := l.synced()
	seen := func(ready func() bool) func() (int, string) {
		return func() (int, string) {
			if ready() && synced() {
				return http.StatusOK, ""
			}
			return 0, ""
		}
	}
	switch r.Op {
	case "open", "size", "play", "keep", "moment", "start", "delete", "set", "undo", "undoAll", "before",
		"show", "take", "drop", "back", "forward", "restore":
		return seen(func() bool { return true })
	case "seek":
		// A later seek or another clip replaces this one and ends the wait too.
		return seen(func() bool { return l.seek < 0 })
	case "rebuild":
		n, built := l.builds, seen(func() bool { return true })
		return func() (int, string) {
			switch {
			case l.built < n:
				return 0, ""
			case l.buildErr != "":
				return http.StatusInternalServerError, l.buildErr
			}
			return built()
		}
	case "press":
		gen, up := l.gen, l.typed[len(l.typed)-1].Tick
		released := seen(func() bool { return len(l.typed) == 0 || l.typed[0].Tick > up })
		return func() (int, string) {
			if l.pressErr != "" {
				// The answer says it, so the lab need not.
				if l.message == l.pressErr {
					l.message = ""
				}
				return http.StatusBadRequest, l.pressErr
			}
			if l.gen != gen {
				return http.StatusInternalServerError, "the game was started again before the press"
			}
			return released()
		}
	}
	return nil
}
