package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

// event is one piece of recorded input.
type event struct {
	Tick int    `json:"tick"`
	Kind string `json:"do"` // move, down, up, wheel, key, keyup or rune

	// X and Y are a place in the window, from 0 to 1, or the wheel's movement.
	X float64 `json:"x,omitempty"`
	Y float64 `json:"y,omitempty"`

	// On is the element the pointer was over. X and Y are then a place inside
	// it, so the clip still hits it when the element or the window changes.
	On string `json:"on,omitempty"`

	Button ebiten.MouseButton `json:"button,omitempty"`
	Code   int                `json:"code,omitempty"` // key or rune
}

type note struct {
	N       int       `json:"n,omitempty"` // its number in the clip
	At      float64   `json:"at_seconds"`
	Text    string    `json:"text"`
	By      string    `json:"by,omitempty"`
	Done    bool      `json:"done,omitempty"`
	Reply   string    `json:"reply,omitempty"`
	ReplyBy string    `json:"reply_by,omitempty"`
	On      []float64 `json:"on,omitempty"` // a place, as the game draws
	Keys    []string  `json:"keys,omitempty"`
}

// clip is a moment of play: everything the player did since the game started,
// and the ticks to loop.
type clip struct {
	Name   string  `json:"name"`
	Size   string  `json:"size"`
	By     string  `json:"by,omitempty"` // empty for the person
	Start  int     `json:"start"`
	End    int     `json:"end"`
	Notes  []note  `json:"notes,omitempty"`
	Events []event `json:"events"`

	numbered int // the highest number a note got
}

func (c *clip) nextNote() int {
	for _, o := range c.Notes {
		c.numbered = max(c.numbered, o.N)
	}
	c.numbered++
	return c.numbered
}

func loadClips(path string) ([]*clip, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var clips []*clip
	if err := json.Unmarshal(b, &clips); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, c := range clips {
		if c == nil || c.Start < 0 || c.End <= c.Start {
			return nil, fmt.Errorf("%s: a clip must end after it starts", path)
		}
		for i := range c.Notes {
			if c.Notes[i].N == 0 { // from a file of an older lab
				c.Notes[i].N = c.nextNote()
			}
		}
	}
	return clips, nil
}

// formatClips puts each event on its own line, so changes are easy to review.
func formatClips(clips []*clip) []byte {
	var sb strings.Builder
	sb.WriteString("[")
	for i, c := range clips {
		if i > 0 {
			sb.WriteString(",")
		}
		head := *c
		head.Events = nil
		b, _ := json.Marshal(head)
		sb.WriteString("\n  " + strings.TrimSuffix(string(b), "null}") + "[")
		for j, e := range c.Events {
			if j > 0 {
				sb.WriteString(",")
			}
			b, _ := json.Marshal(e)
			sb.WriteString("\n    " + string(b))
		}
		sb.WriteString("\n  ]}")
	}
	sb.WriteString("\n]\n")
	return []byte(sb.String())
}

// newClip cuts a clip out of recorded input. Pointer moves from before the clip
// that no press depends on are dropped, which keeps the file short.
func newClip(name, size string, rec []event, start, end int) *clip {
	c := &clip{Name: name, Size: size, Start: max(0, start), End: end}
	held := false
	for i, e := range rec {
		if e.Tick >= end {
			break
		}
		switch e.Kind {
		case "down":
			held = true
		case "up":
			held = false
		case "move":
			next := i + 1
			if e.Tick < c.Start && !held && next < len(rec) && rec[next].Kind == "move" && rec[next].Tick <= c.Start {
				continue
			}
		}
		e.X, e.Y = round4(e.X), round4(e.Y)
		c.Events = append(c.Events, e)
	}
	return c
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

func uniqueName(clips []*clip, name string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(clips, func(c *clip) bool { return c.Name == n })
	}
	if !taken(name) {
		return name
	}
	for i := 2; ; i++ {
		if n := fmt.Sprintf("%s %d", name, i); !taken(n) {
			return n
		}
	}
}
