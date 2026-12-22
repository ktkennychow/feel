package main

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"time"

	"github.com/ktkennychow/feel/internal/wire"
)

// job is work on scouts: games nobody sees or hears. It runs a little in every
// Update, and reads like straight code that pauses where it has to wait.
type job struct {
	l      *lab
	ctx    context.Context // its end also ends the job's games
	cancel context.CancelFunc
	until  time.Time // end of its part of this Update
	yield  func(struct{}) bool
	next   func() (struct{}, bool)
	stop   func()
}

// badRequest is a job's failure that the sender can correct.
type badRequest struct{ error }

// start makes a job. done gets its outcome, during Update.
func (l *lab) start(parent context.Context, work func(*job) error, done func(error)) *job {
	j := &job{l: l}
	j.ctx, j.cancel = context.WithTimeout(parent, waitLimit)
	j.next, j.stop = iter.Pull(func(yield func(struct{}) bool) {
		j.yield = yield
		defer j.cancel()
		done(work(j))
	})
	return j
}

// work gives the first job its part of this Update.
func (l *lab) work() {
	if len(l.jobs) == 0 {
		return
	}
	j, part := l.jobs[0], 3*time.Millisecond
	if l.cur != playing && !l.run {
		part = 10 * time.Millisecond // a paused clip leaves time to spare
	}
	j.until = time.Now().Add(part)
	if _, more := j.next(); !more {
		l.jobs = slices.DeleteFunc(l.jobs, func(o *job) bool { return o == j })
	}
}

// pause gives Update back once the job's part is used up. It fails when the job
// has to end.
func (j *job) pause() error {
	if time.Now().After(j.until) && !j.yield(struct{}{}) {
		return context.Canceled
	}
	return j.ctx.Err()
}

// rest gives up what is left of this Update.
func (j *job) rest() error {
	j.until = time.Time{}
	return j.pause()
}

// wait goes on once ok is true.
func (j *job) wait(g *guest, ok func() bool) error {
	for {
		if err := j.pause(); err != nil {
			return err
		}
		if ok() {
			return nil
		}
		if err := g.sess.Err(); err != nil {
			return fmt.Errorf("The game stopped: %w", err)
		}
		time.Sleep(100 * time.Microsecond)
	}
}

// scout starts a game of the job's own. The caller retires it.
func (j *job) scout(sz size, values map[string][]float64) (*guest, error) {
	first := wire.FromLab{Set: values, Looping: true, Edges: &sz.Edges}
	ch, bin, dir := make(chan started), j.l.bin, j.l.dir
	j.l.games.Go(func() {
		g, err := startGuest(j.ctx, bin, dir, first)
		select {
		case ch <- started{g: g, err: err}:
		case <-j.ctx.Done():
			if err == nil {
				_ = g.sess.Close()
			}
		}
		if err == nil {
			<-g.gone
		}
	})
	for {
		select {
		case s := <-ch:
			if s.err != nil {
				return nil, s.err
			}
			return s.g, s.g.outfit(sz)
		default:
		}
		// There is nothing to do until the game is there.
		if err := j.rest(); err != nil {
			return nil, err
		}
	}
}

// toward replays c on g up to tick goal of the game.
func (j *job) toward(g *guest, c *clip, goal int) error {
	goal = max(goal, 1) // there is no picture and no element before the first tick
	return j.wait(g, func() bool { return j.l.toward(g, c, goal, func(string) {}, j.until) })
}

// draw renders the tick g is at.
func (j *job) draw(g *guest) error {
	g.sess.AdvanceFrame()
	return j.wait(g, g.sess.CompositeFrame)
}

// look waits until g has handled all it was told and said what is on its
// screen.
func (j *job) look(g *guest) error {
	if g.link == nil {
		return nil
	}
	mark := g.ask()
	return j.wait(g, func() bool {
		j.l.hear(g)
		return g.answers >= mark
	})
}

// learn replays clips one by one, so that all their values are known before
// anyone opens them. Other jobs get their turn in between.
func (l *lab) learn(clips []*clip) {
	if len(clips) == 0 {
		return
	}
	c, sz, values := *clips[0], sizes[l.size], l.numbers("yours")
	l.jobs = append(l.jobs, l.start(l.ctx, func(j *job) error {
		g, err := j.scout(sz, values)
		if err != nil {
			return err
		}
		defer l.retire(&g)
		// The last ticks before a goal are drawn, and some values are only read
		// in Draw.
		for t := c.Start; t < c.End; {
			t = min(t+drawnBefore, c.End)
			if err := j.toward(g, &c, t); err != nil {
				return err
			}
		}
		// The game reports new values a little after it reads them.
		read := time.Now()
		if err := j.wait(g, func() bool { return time.Since(read) > 60*time.Millisecond }); err != nil {
			return err
		}
		return j.look(g)
	}, func(error) {
		// A clip that does not run says so when it is opened.
		l.learn(clips[1:])
	}))
}
