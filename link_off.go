//go:build !ebitenginevmguest

package feel

const linked, active, looping = false, false, false

var edges [4]float64

func note(key, kind, unit string, def, limits []float64) {}
func act(name string)                                    {}
func element(id, label string, x, y, w, h float64)       {}
func step(dt float64) float64                            { return dt }
