package feel

import (
	"image/color"
	"math"
	"testing"
)

func load(t *testing.T, json string) {
	t.Helper()
	if err := Load([]byte(json)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Load([]byte("{}")) })
}

func TestValuesFallBackToTheirDefaults(t *testing.T) {
	load(t, `{"tile": {"color": 3, "size": "#ffffff"}}`)
	if got := Num("tile.missing", 2.5); got != 2.5 {
		t.Errorf("Num = %v, want 2.5", got)
	}
	if got := Num("tile.size", 7); got != 7 {
		t.Errorf("Num with a color in the file = %v, want 7", got)
	}
	want := color.RGBA{1, 2, 3, 255}
	if got := Color("tile.color", want); got != want {
		t.Errorf("Color with a number in the file = %v, want %v", got, want)
	}
}

func TestTunedValuesReplaceDefaults(t *testing.T) {
	before := Version()
	load(t, `{"tile": {"radius": 8, "color": "#0a0b0c80", "curve": [0, 0, 1, 1]}, "slide": {"time": 0.5}, "allMotion": {"time": 2}}`)
	if Version() == before {
		t.Error("Version did not change")
	}
	if got := Px("tile.radius", 0); got != 8 {
		t.Errorf("Px = %v, want 8", got)
	}
	if got, want := Color("tile.color", color.RGBA{}), (color.RGBA{10, 11, 12, 128}); got != want {
		t.Errorf("Color = %v, want %v", got, want)
	}
	if got := Seconds("slide.time", 0.1); got != 1 {
		t.Errorf("Seconds = %v, want 0.5 stretched by allMotion.time to 1", got)
	}
	if got := Ease("tile.curve", 0.3, Overshoot); math.Abs(got-0.3) > 1e-6 {
		t.Errorf("Ease = %v, want 0.3", got)
	}
}

func TestCurveStaysPutOutsideItsTime(t *testing.T) {
	for _, in := range []float64{math.NaN(), math.Inf(-1), -1, 0} {
		if got := Overshoot.At(in); got != 0 {
			t.Errorf("At(%v) = %v, want 0", in, got)
		}
	}
	if got := Overshoot.At(1.5); got != 1 {
		t.Errorf("At(1.5) = %v, want 1", got)
	}
}

func TestCurveMatchesTheCubicItDescribes(t *testing.T) {
	c := Curve{1.0 / 3, 1, 2.0 / 3, 1}
	for x := 0.0; x <= 1; x += 0.05 {
		want := 1 - math.Pow(1-x, 3)
		if got := c.At(x); math.Abs(got-want) > 1e-6 {
			t.Errorf("At(%.2f) = %v, want %v", x, got, want)
		}
	}
}

func TestLoadRejectsABrokenFile(t *testing.T) {
	for _, bad := range []string{`{`, `{"a": 1}`, `{"a": {"b": "red"}}`, `{"a": {"b": [1, 2]}}`, `{"a": {"b": true}}`} {
		if err := Load([]byte(bad)); err == nil {
			t.Errorf("Load(%s) gave no error", bad)
		}
	}
}

func TestOutsideTheLabNothingChanges(t *testing.T) {
	if Step(0.02) != 0.02 || Seed(42) != 42 || InLab() || Looping() {
		t.Error("a normal build must keep its own time, seed and music")
	}
}

func BenchmarkNum(b *testing.B) {
	if err := Load([]byte(`{"tile": {"radius": 8}}`)); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		Num("tile.radius", 1)
	}
}

func TestTunedNumberStaysWithinItsLimits(t *testing.T) {
	load(t, `{"sound": {"pitch": 0, "volume": 9}}`)
	if got := Num("sound.pitch", 1, 0.5, 2); got != 0.5 {
		t.Errorf("pitch = %v, want the lower limit 0.5", got)
	}
	if got := Num("sound.volume", 1, 0, 2); got != 2 {
		t.Errorf("volume = %v, want the upper limit 2", got)
	}
}
