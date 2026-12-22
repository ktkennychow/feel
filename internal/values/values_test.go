package values

import "testing"

func TestFormatAndParseAgree(t *testing.T) {
	want := `{
  "deal": {
    "curve": [
      0.34,
      1.56,
      0.64,
      1
    ],
    "time": 0.45
  },
  "tile": {
    "color": "#e6b566",
    "shadow": "#0a090ad2"
  }
}
`
	vals, err := Parse([]byte(want))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(Format(vals)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestFormatOfNothingIsAnEmptyObject(t *testing.T) {
	if got := string(Format(nil)); got != "{}\n" {
		t.Errorf("got %q", got)
	}
}

func TestKeyWithoutASectionSurvivesTheFile(t *testing.T) {
	vals, err := Parse(Format(map[string]Value{"gravity": {Nums: []float64{5}}, "gravity.up": {Nums: []float64{3}}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(vals) != 2 || vals["gravity"].Nums[0] != 5 || vals["gravity.up"].Nums[0] != 3 {
		t.Errorf("got %v", vals)
	}
}
