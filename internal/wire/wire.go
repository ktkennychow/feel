// Package wire holds the messages that a game and the lab send each other, one
// JSON object per line.
package wire

// Knob is one value the game reads through the feel package.
type Knob struct {
	Key    string    `json:"key"`
	Kind   string    `json:"kind"` // number, color or curve
	Unit   string    `json:"unit,omitempty"`
	Def    []float64 `json:"def"`
	Limits []float64 `json:"limits,omitempty"`
	Where  string    `json:"where"`
	// Varies says that the game reads the value with more than one default,
	// such as one per level. Def is then the one it read last.
	Varies bool `json:"varies,omitempty"`
}

// Element is something the player can press, in the coordinates the game
// draws in.
type Element struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
}

// Screen is the size of the image the game draws to, and what is on it.
type Screen struct {
	W        int       `json:"w"`
	H        int       `json:"h"`
	Elements []Element `json:"elements"`
}

// Action is a named moment in the game.
type Action struct {
	Name string `json:"name"`
	Tick int    `json:"tick"`
}

// FromLab is a message to the game.
type FromLab struct {
	Set     map[string][]float64 `json:"set"`             // all tuned values, or null for no change
	Split   int                  `json:"split,omitempty"` // parts to cut each tick into
	Watch   bool                 `json:"watch,omitempty"` // report which values are used
	Look    bool                 `json:"look,omitempty"`  // report the screen once
	Looping bool                 `json:"looping,omitempty"`
	Edges   *[4]float64          `json:"edges,omitempty"` // safe area: top, bottom, left, right
}

// FromGame is a message to the lab.
type FromGame struct {
	Knobs   []Knob         `json:"knobs,omitempty"` // values read for the first time, or with a new default
	Used    map[string]int `json:"used,omitempty"`  // in how many ticks each value was read
	Ticks   int            `json:"ticks,omitempty"` // ticks that Used covers
	Actions []Action       `json:"actions,omitempty"`
	Split   int            `json:"split,omitempty"` // confirms FromLab.Split
	Clock   bool           `json:"clock,omitempty"` // the game uses feel.Step
	Screen  *Screen        `json:"screen,omitempty"`
}
