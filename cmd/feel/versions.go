package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ktkennychow/feel/internal/values"
)

// version is a set of changes on top of the person's values.
type version struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Why  string `json:"why,omitempty"`
	By   string `json:"by"`
	// Hands are the others who worked on it. Nobody may throw that away for them.
	Hands  []string                `json:"changed_by,omitempty"`
	Values map[string]values.Value `json:"-"`
}

// savedVersion is a version as the file holds it, with values as in feel.json.
type savedVersion struct {
	version
	Values json.RawMessage `json:"values"`
}

func versionsPath(valuesPath string) string {
	return strings.TrimSuffix(valuesPath, ".json") + ".versions.json"
}

func loadVersions(path string) ([]*version, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var saved []savedVersion
	if err := json.Unmarshal(b, &saved); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var out []*version
	for _, s := range saved {
		v := s.version
		if v.Values, err = values.Parse(s.Values); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, &v)
	}
	return out, nil
}

func formatVersions(versions []*version) []byte {
	saved := make([]savedVersion, len(versions))
	for i, v := range versions {
		saved[i] = savedVersion{*v, values.Format(v.Values)}
	}
	b, _ := json.MarshalIndent(saved, "", "  ")
	return append(b, '\n')
}

// saveVersions writes the versions, unless someone else wrote the file since.
func (l *lab) saveVersions() {
	path := versionsPath(l.valuesPath)
	var b []byte
	if len(l.versions) > 0 {
		b = formatVersions(l.versions)
	}
	now, err := os.ReadFile(path)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
	case string(now) != l.versionsOnDisk:
		err = fmt.Errorf("%s was changed outside this lab, so your versions are not saved. Start the lab again to read it", rel(path))
	case b != nil:
		err = os.WriteFile(path, b, 0o644)
	case now != nil:
		err = os.Remove(path)
	default:
		err = nil
	}
	if err != nil {
		l.versionTrouble, l.versionedAt = err.Error(), time.Now()
		return
	}
	l.versionTrouble, l.unsaved, l.versionsOnDisk = "", false, string(b)
}

// versionsChanged saves the versions soon and shows the game what changed.
func (l *lab) versionsChanged() {
	l.unsaved, l.versionedAt = true, time.Now()
	l.push()
}

// version returns the version with that id, or nil.
func (l *lab) version(id string) *version {
	for _, v := range l.versions {
		if v.ID == id {
			return v
		}
	}
	return nil
}

// add keeps the id of a version that comes back, if nothing else took it.
func (l *lab) add(v *version) error {
	if slices.Contains(l.versions, v) {
		return nil
	}
	if v.ID == "" || l.version(v.ID) != nil {
		if len(l.versions) == 26 {
			return errors.New("there are 26 versions already: drop some first")
		}
		// A letter that was just in use would mean two things in the history.
		for v.ID = ""; v.ID == ""; l.letters++ {
			if id := string(rune('A' + l.letters%26)); l.version(id) == nil {
				v.ID = id
			}
		}
	}
	l.versions = append(l.versions, v)
	slices.SortFunc(l.versions, func(a, b *version) int { return cmp.Compare(a.ID, b.ID) })
	l.versionsChanged()
	return nil
}

func (l *lab) remove(v *version) {
	l.versions = slices.DeleteFunc(l.versions, func(o *version) bool { return o == v })
	if l.showing == v.ID {
		l.showing = ""
	}
	l.versionsChanged()
}

// contents lists what a version holds, as values that appear in it.
func (v *version) contents() []delta {
	out := []delta{}
	for _, key := range slices.Sorted(maps.Keys(v.Values)) {
		val := v.Values[key]
		out = append(out, delta{Key: key, To: val.Nums, color: val.Color})
	}
	return out
}

func (l *lab) try(r request) error {
	v := &version{Name: strings.TrimSpace(r.Text), Why: strings.TrimSpace(r.Why), By: r.by, Values: map[string]values.Value{}}
	if on := l.version(l.showing); r.Values == nil && on != nil {
		maps.Copy(v.Values, on.Values)
	}
	for _, key := range slices.Sorted(maps.Keys(r.Values)) {
		k, err := l.named(key)
		if err != nil {
			return err
		}
		if len(r.Values[key]) != len(k.Def) {
			return fmt.Errorf("%s needs %d numbers", key, len(k.Def))
		}
		v.Values[key] = values.Value{Nums: fit(k, r.Values[key]), Color: k.Kind == "color"}
	}
	if err := l.add(v); err != nil {
		return err
	}
	v.Name, l.made = cmp.Or(v.Name, "Version "+v.ID), v.ID
	l.logged(entry{By: r.by, Do: "try", ver: v, Changes: v.contents()})
	return nil
}

func (l *lab) show(what string) error {
	switch {
	case what == "yours":
		l.showing = ""
	case what == "before":
		l.showing = what
	case l.version(what) != nil:
		l.showing, l.made = what, what
	default:
		return fmt.Errorf(`there is no version %q: show "yours", "before" or the id of a version`, what)
	}
	l.push()
	return nil
}

// finish takes a version into the person's values, or drops it.
func (l *lab) finish(r request) error {
	v := l.version(r.Text)
	if v == nil {
		return fmt.Errorf("there is no version %q", r.Text)
	}
	if err := l.protectVersion(r.by, v); err != nil {
		return err
	}
	if r.Op == "drop" {
		if err := l.watched(r.by, v); err != nil {
			return err
		}
	}
	e := entry{By: r.by, Do: r.Op, ver: v}
	if r.Op == "take" {
		taken := maps.Clone(l.tuned)
		maps.Copy(taken, v.Values)
		e.Changes = l.diff(l.tuned, taken)
		if err := l.protectAll(r.by, e.Changes); err != nil {
			return err
		}
		if r.by == person {
			l.showing = ""
		}
		l.write(nil, e.Changes)
	} else {
		for _, d := range v.contents() {
			e.Changes = append(e.Changes, delta{Key: d.Key, From: d.To, color: d.color})
		}
	}
	l.remove(v)
	l.made = v.ID
	l.logged(e)
	return nil
}
