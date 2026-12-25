package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/ktkennychow/feel/internal/values"
	"github.com/ktkennychow/feel/internal/wire"
)

const (
	person = "person" // who the page speaks for
	quiet  = time.Second
	// logSize is how many steps the lab remembers.
	logSize = 500
)

// delta is how one value changed. A nil list means the key was not there.
type delta struct {
	Key   string    `json:"key"`
	From  []float64 `json:"from"`
	To    []float64 `json:"to"`
	color bool

	// The person's values did not hold the key, before or after. The default
	// that From or To then shows may change later, so it is not to be written.
	unsetFrom, unsetTo bool
}

// entry is one line of the log.
type entry struct {
	N       int     `json:"n"`
	At      string  `json:"at"`
	By      string  `json:"by"`
	Do      string  `json:"do"`
	Version string  `json:"version,omitempty"`
	Changes []delta `json:"changes"`
	Text    string  `json:"text,omitempty"`
	Clip    string  `json:"clip,omitempty"`
	Tick    *int    `json:"tick,omitempty"`

	// What somebody pointed at, and the values behind it.
	On      []float64 `json:"on,omitempty"`
	Element string    `json:"element,omitempty"`
	Note    int       `json:"note,omitempty"` // number of the note
	Keys    []string  `json:"keys,omitempty"`

	ver     *version // ids are used again, so the version itself is kept
	turn    string
	updated time.Time
	after   map[string]values.Value // the person's values after it
	taken   bool                    // taken back
	redo    bool                    // can be done again
	told    bool                    // a waiter may have heard of it
}

// yours reports whether the entry changed the person's values, not a version.
func (e *entry) yours() bool { return e.ver == nil || e.Do == "take" }

// step reports whether an entry of this kind can be taken back.
func step(do string) bool {
	return slices.Contains([]string{"set", "undo", "undoAll", "try", "take", "drop", "restore"}, do)
}

// sender returns who a request is from, by its X-Feel header.
func sender(header string) string {
	switch name := []rune(strings.TrimSpace(header)); string(name) {
	case "page":
		return person
	case "", "1", person, "file":
		return "agent"
	default:
		return string(name[:min(len(name), 40)])
	}
}

// same compares two values as the file would write them.
func same(a, b []float64, color bool) bool {
	return reflect.DeepEqual(values.Value{Nums: a, Color: color}.Plain(), values.Value{Nums: b, Color: color}.Plain())
}

// nums returns what m gives the game for key, or nil if nobody knows. It is
// also nil for a value with several defaults that m leaves to the game.
func (l *lab) nums(m map[string]values.Value, key string) []float64 {
	k, err := l.knob(key)
	if _, ok := m[key]; err != nil || (!ok && k.Varies) {
		return m[key].Nums
	}
	return valueOr(m, k).Nums
}

// current returns what a version holds for key, or the person's value.
func (l *lab) current(v *version, key string) []float64 {
	if v != nil {
		return v.Values[key].Nums
	}
	return l.nums(l.tuned, key)
}

func (l *lab) diff(from, to map[string]values.Value) []delta {
	keys := slices.Concat(slices.Collect(maps.Keys(from)), slices.Collect(maps.Keys(to)))
	slices.Sort(keys)
	var out []delta
	for _, key := range slices.Compact(keys) {
		k, _ := l.knob(key)
		d := delta{Key: key, From: l.nums(from, key), To: l.nums(to, key), color: k.Kind == "color" || from[key].Color || to[key].Color}
		_, inFrom := from[key]
		_, inTo := to[key]
		d.unsetFrom, d.unsetTo = !inFrom, !inTo
		if !same(d.From, d.To, d.color) {
			out = append(out, d)
		}
	}
	return out
}

// write puts the new values into a version, or into the person's values, and
// notes in changes what the person's values held.
func (l *lab) write(v *version, changes []delta) {
	for i, d := range changes {
		into := l.tuned
		if v != nil {
			into = v.Values
		}
		_, had := into[d.Key]
		k, err := l.knob(d.Key)
		if d.To == nil || (v == nil && err == nil && !k.Varies && slices.Equal(d.To, k.Def)) {
			delete(into, d.Key)
		} else {
			into[d.Key] = values.Value{Nums: d.To, Color: d.color}
		}
		if v == nil {
			_, has := into[d.Key]
			changes[i].unsetFrom, changes[i].unsetTo = !had, !has
			l.edited(d.Key)
		}
	}
	if v != nil {
		l.versionsChanged()
	}
}

func (l *lab) logged(e entry) {
	l.seq++
	now := time.Now()
	e.N, e.At, e.updated, e.after = l.seq, now.Format(time.RFC3339), now, maps.Clone(l.tuned)
	if v := e.ver; v != nil {
		e.Version = v.ID
		if e.By != v.By && !slices.Contains(v.Hands, e.By) {
			v.Hands = append(v.Hands, e.By)
		}
	}
	if e.Changes == nil {
		e.Changes = []delta{}
	}
	if step(e.Do) {
		for _, o := range l.log {
			o.redo = o.redo && o.By != e.By
		}
	}
	l.log = append(l.log, &e)
	l.log = l.log[max(0, len(l.log)-logSize):]
}

// turned logs a set. The sets of one turn of a knob are one step.
func (l *lab) turned(by string, v *version, turn string, d delta) {
	if n := len(l.log); n > 0 {
		e := l.log[n-1]
		if e.Do == "set" && e.By == by && e.ver == v && !e.taken && e.Changes[0].Key == d.Key &&
			(turn != "" && turn == e.turn || time.Since(e.updated) < quiet) {
			if time.Since(e.updated) >= quiet {
				// Whoever waits may have seen the old end of this step.
				l.seq++
				e.N, e.told = l.seq, true
			}
			e.Changes[0].To, e.Changes[0].unsetTo = d.To, d.unsetTo
			e.updated, e.after = time.Now(), maps.Clone(l.tuned)
			if !e.told && same(e.Changes[0].From, d.To, d.color) && e.Changes[0].unsetFrom == d.unsetTo {
				l.log = l.log[:n-1]
			}
			return
		}
	}
	l.logged(entry{By: by, Do: "set", ver: v, turn: turn, Changes: []delta{d}})
}

// owners returns who last chose each value, of a version or of the person's.
func (l *lab) owners(v *version) map[string]string {
	m := map[string]string{}
	for _, e := range l.log {
		if e.taken || !step(e.Do) || e.yours() != (v == nil) || (v != nil && e.ver != v) {
			continue
		}
		for _, d := range e.Changes {
			m[d.Key] = e.By
		}
	}
	return m
}

// owner is who chose the person's value of key, as far as anyone knows.
func (l *lab) owner(owners map[string]string, key string) string {
	if who := owners[key]; who != "" {
		return who
	}
	k, _ := l.knob(key)
	// Somebody tuned what is in the file, even when it is committed.
	if _, ok := l.tuned[key]; ok || !same(l.nums(l.tuned, key), l.nums(l.before, key), k.Kind == "color") {
		return "file"
	}
	return ""
}

// held is the refusal to change what somebody else chose.
type held string

func (h held) Error() string { return string(h) }

func called(who string) string {
	if who == person || who == "file" {
		return "the " + who
	}
	return who
}

// protect refuses one value, unless the sender says which value it replaces.
func (l *lab) protect(by string, v *version, d delta, from []float64) error {
	var who string
	switch {
	case by == person:
		return nil
	case v != nil:
		who = cmp.Or(l.owners(v)[d.Key], v.other(by), v.By)
	default:
		who = l.owner(l.owners(nil), d.Key)
	}
	if who == "" || who == by {
		return nil
	}
	shown := l.current(v, d.Key)
	if shown == nil {
		shown = l.current(nil, d.Key)
	}
	if shown == nil {
		k, _ := l.knob(d.Key)
		shown = k.Def // left to the game, so the sender saw its default
	}
	if from != nil && same(from, shown, d.color) {
		return nil
	}
	b, _ := json.Marshal(shown)
	return held(fmt.Sprintf(`%s set %s to %v. Send "from":%s to change it anyway, or offer a version with "try".`,
		called(who), d.Key, values.Value{Nums: shown, Color: d.color}.Plain(), b))
}

// protectAll refuses a command that changes many of another's values at once.
func (l *lab) protectAll(by string, changes []delta) error {
	if by == person {
		return nil
	}
	owners := l.owners(nil)
	var who string
	var keys []string
	for _, d := range changes {
		if w := l.owner(owners, d.Key); w != "" && w != by {
			who, keys = w, append(keys, d.Key)
		}
	}
	if keys == nil {
		return nil
	}
	return held(fmt.Sprintf(`%s set %s. This command cannot change that. Offer a version with "try".`,
		called(who), strings.Join(keys[:min(len(keys), 3)], ", ")))
}

// watched returns an error if somebody else has the version on screen.
func (l *lab) watched(by string, v *version) error {
	if by == person || v.ID != l.showing || l.shownBy == by {
		return nil
	}
	return held(fmt.Sprintf("version %s is on the screen of %s now. Try again later.", v.ID, called(cmp.Or(l.shownBy, person))))
}

// other names somebody else than by who worked on the version, the person first.
func (v *version) other(by string) string {
	who := ""
	for _, h := range append([]string{v.By}, v.Hands...) {
		if h == person && by != person {
			return h
		}
		if h != by {
			who = h
		}
	}
	return who
}

func (l *lab) protectVersion(by string, v *version) error {
	who := v.other(by)
	if by == person || who == "" {
		return nil
	}
	return held(fmt.Sprintf(`version %s holds work of %s. Make your own with "try".`, v.ID, called(who)))
}

// setValue runs set and undo, on the version or values that r names.
func (l *lab) setValue(r request) error {
	k, err := l.named(r.Key)
	if err != nil {
		return err
	}
	v := l.version(l.showing)
	if r.Version != "" {
		if v = l.version(r.Version); v == nil && r.Version != "yours" {
			return fmt.Errorf("there is no version %q", r.Version)
		}
	}
	d := delta{Key: k.Key, From: l.current(v, k.Key), color: k.Kind == "color"}
	switch {
	case r.Op == "set":
		if len(r.Value) != len(k.Def) {
			return fmt.Errorf("%s needs %d numbers", r.Key, len(k.Def))
		}
		d.To = fit(k, r.Value)
	case v == nil:
		d.To = l.nums(l.before, k.Key)
	}
	changed := !same(d.From, d.To, d.color)
	if changed {
		if err := l.protect(r.by, v, d, r.From); err != nil {
			return err
		}
	}
	if v != nil {
		l.made = v.ID
	} else if l.showing == "before" && r.by == person {
		l.showing = ""
		l.push()
	}
	if !changed {
		return nil
	}
	changes := []delta{d}
	l.write(v, changes)
	d = changes[0]
	if r.Op == "set" {
		l.turned(r.by, v, r.Turn, d)
	} else {
		l.logged(entry{By: r.by, Do: r.Op, ver: v, Changes: []delta{d}})
	}
	return nil
}

func (l *lab) undoAll(by, id string) error {
	e := entry{By: by, Do: "undoAll", ver: l.version(cmp.Or(id, l.showing))}
	if e.ver == nil && id != "" && id != "yours" {
		return fmt.Errorf("there is no version %q", id)
	}
	if v := e.ver; v != nil {
		if err := l.protectVersion(by, v); err != nil {
			return err
		}
		for _, d := range v.contents() {
			e.Changes = append(e.Changes, delta{Key: d.Key, From: d.To, color: d.color})
		}
		l.made = v.ID
		l.write(v, e.Changes)
	} else {
		e.Changes = l.diff(l.tuned, l.before)
		if err := l.protectAll(by, e.Changes); err != nil {
			return err
		}
		keys := l.changeable()
		l.tuned = maps.Clone(l.before)
		if by == person {
			l.showing = ""
		}
		l.edited(keys...)
	}
	if len(e.Changes) > 0 {
		l.logged(e)
	}
	return nil
}

// restore puts the person's values back to how they were after step n.
func (l *lab) restore(by string, n int) error {
	then := l.first
	if n != 0 {
		i := slices.IndexFunc(l.log, func(e *entry) bool { return e.N == n })
		if i < 0 {
			return fmt.Errorf("there is no step %d", n)
		}
		then = l.log[i].after
	}
	changes := l.diff(l.tuned, then)
	if err := l.protectAll(by, changes); err != nil {
		return err
	}
	l.tuned = maps.Clone(then)
	if by == person {
		l.showing = ""
	}
	for _, d := range changes {
		l.edited(d.Key)
	}
	l.push()
	if len(changes) > 0 {
		l.logged(entry{By: by, Do: "restore", Changes: changes})
	}
	return nil
}

// travel takes back the sender's newest step, or does it again.
func (l *lab) travel(by string, back bool) error {
	var s *entry
	if back {
		for _, e := range l.log {
			if e.By == by && step(e.Do) && !e.taken {
				s = e
			}
		}
		if s == nil {
			return errors.New("there is nothing to take back")
		}
	} else {
		// The oldest one that can be done again is the last one taken back.
		i := slices.IndexFunc(l.log, func(e *entry) bool { return e.By == by && e.redo })
		if i < 0 {
			return errors.New("there is nothing to do again")
		}
		s = l.log[i]
	}
	switch {
	case s.Do == "try" && !back, (s.Do == "take" || s.Do == "drop") && back:
		if err := l.add(s.ver); err != nil {
			return err
		}
	case s.Do == "try", s.Do == "take", s.Do == "drop":
		if err := cmp.Or(l.protectVersion(by, s.ver), l.watched(by, s.ver)); err != nil {
			s.taken, l.message = true, "Left as it is: "+err.Error()
			return nil
		}
		l.remove(s.ver)
	}
	v := s.ver
	if s.yours() {
		v = nil
	}
	var apply []delta
	var kept []string
	if s.Do != "try" && s.Do != "drop" {
		for _, d := range s.Changes {
			want, to, wantUnset, toUnset := d.To, d.From, d.unsetTo, d.unsetFrom
			if !back {
				want, to, wantUnset, toUnset = d.From, d.To, d.unsetFrom, d.unsetTo
			}
			now := l.current(v, d.Key)
			if _, ok := l.tuned[d.Key]; v == nil && !ok && wantUnset {
				now = want // still left to the game, whatever its default is now
			}
			if (v != nil && !slices.Contains(l.versions, v)) || !same(now, want, d.color) || (back && l.changedSince(s, d.Key)) {
				kept = append(kept, d.Key)
				continue
			}
			if v == nil && toUnset {
				to = nil
			}
			apply = append(apply, delta{Key: d.Key, From: want, To: to, color: d.color})
		}
	}
	s.taken, s.redo = back, back
	if s.Do == "drop" && back {
		l.message = "Version " + v.ID + " is back."
	} else if by == person {
		l.showing = ""
	}
	if v != nil && slices.Contains(l.versions, v) {
		l.made = v.ID
		if by == person && s.Do != "drop" {
			l.showing, l.shownBy = v.ID, person
		}
	}
	l.write(v, apply)
	l.push()
	// The history names the number that is back, also when the file holds none.
	for i, d := range apply {
		if v == nil && d.To == nil {
			apply[i].To = l.nums(l.tuned, d.Key)
		}
	}
	if len(kept) > 0 {
		l.message = "Left as it is, because it was changed since: " + strings.Join(kept, ", ")
	}
	do := "forward"
	if back {
		do = "back"
	}
	l.logged(entry{By: by, Do: do, ver: s.ver, Changes: apply})
	return nil
}

// changedSince reports whether somebody else chose the value after step s.
func (l *lab) changedSince(s *entry, key string) bool {
	return slices.ContainsFunc(l.log, func(e *entry) bool {
		return e.N > s.N && e.By != s.By && !e.taken && step(e.Do) && e.yours() == s.yours() && (e.yours() || e.ver == s.ver) &&
			slices.ContainsFunc(e.Changes, func(d delta) bool { return d.Key == key })
	})
}

// settled returns the number of the last step that no later set can still be
// joined to, and that has no unfinished step before it.
func (l *lab) settled() int {
	last := 0
	for _, e := range l.log {
		if e.Do == "set" && time.Since(e.updated) < quiet {
			break
		}
		last = e.N
	}
	return last
}

// news returns what others did after step n.
func (l *lab) news(n int, by string) (last int, events []*entry) {
	last, events = l.settled(), []*entry{}
	for _, e := range l.log {
		if e.N > last {
			break
		}
		if e.N > n && e.By != by {
			events = append(events, e)
		}
	}
	return last, events
}

// named is knob for a key that somebody typed, so a slip gets a hint.
func (l *lab) named(key string) (wire.Knob, error) {
	k, err := l.knob(key)
	if err != nil && len(l.knobs) > 0 {
		near := slices.MinFunc(l.knobs, func(a, b wire.Knob) int { return edits(key, a.Key) - edits(key, b.Key) })
		err = fmt.Errorf("%w. Did you mean %q? The lab knows a value once a clip or the game has read it", err, near.Key)
	}
	return k, err
}

// edits counts the letters to add, drop or change to turn a into b.
func edits(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diag := row[0]
		row[0] = i + 1
		for j := range len(b) {
			cost := diag
			if a[i] != b[j] {
				cost = 1 + min(diag, row[j], row[j+1])
			}
			diag, row[j+1] = row[j+1], cost
		}
	}
	return row[len(b)]
}
