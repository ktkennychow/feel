// Package values reads and writes feel.json, the file of tuned values shared
// by the game and the lab.
package values

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Value is one tuned value: a single number, the four numbers of a curve, or
// the red, green, blue and alpha of a color.
type Value struct {
	Nums  []float64
	Color bool
}

// Parse reads feel.json. Keys in the result join section and name with a dot,
// such as "shuffle.slideTime".
func Parse(data []byte) (map[string]Value, error) {
	var file map[string]map[string]any
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("feel.json: %w", err)
	}
	out := map[string]Value{}
	for section, entries := range file {
		for name, raw := range entries {
			key := section
			if name != "" {
				key += "." + name
			}
			v, err := parseValue(raw)
			if err != nil {
				return nil, fmt.Errorf("feel.json: %s: %w", key, err)
			}
			out[key] = v
		}
	}
	return out, nil
}

func parseValue(raw any) (Value, error) {
	switch raw := raw.(type) {
	case float64:
		return Value{Nums: []float64{raw}}, nil
	case string:
		b, err := hex.DecodeString(strings.TrimPrefix(raw, "#"))
		if err != nil || (len(b) != 3 && len(b) != 4) {
			return Value{}, fmt.Errorf("%q is not a color like #e6b566", raw)
		}
		v := Value{Nums: []float64{0, 0, 0, 255}, Color: true}
		for i, c := range b {
			v.Nums[i] = float64(c)
		}
		return v, nil
	case []any:
		v := Value{}
		for _, n := range raw {
			f, ok := n.(float64)
			if !ok {
				break
			}
			v.Nums = append(v.Nums, f)
		}
		if len(raw) == 4 && len(v.Nums) == 4 {
			return v, nil
		}
	}
	return Value{}, fmt.Errorf("want a number, a color or a curve of four numbers, got %v", raw)
}

// Format writes values in the form Parse reads, sorted so diffs stay small.
func Format(vals map[string]Value) []byte {
	file := map[string]map[string]any{}
	for key, v := range vals {
		section, name, _ := strings.Cut(key, ".")
		if file[section] == nil {
			file[section] = map[string]any{}
		}
		file[section][name] = v.Plain()
	}
	b, _ := json.MarshalIndent(file, "", "  ")
	return append(b, '\n')
}

// Plain returns the value as feel.json writes it.
func (v Value) Plain() any {
	if v.Color && len(v.Nums) == 4 {
		s := fmt.Sprintf("#%02x%02x%02x", int(v.Nums[0]), int(v.Nums[1]), int(v.Nums[2]))
		if a := int(v.Nums[3]); a != 255 {
			s += fmt.Sprintf("%02x", a)
		}
		return s
	}
	round := make([]float64, len(v.Nums))
	for i, n := range v.Nums {
		round[i] = math.Round(n*1e4) / 1e4
	}
	if len(round) == 1 {
		return round[0]
	}
	return round
}
