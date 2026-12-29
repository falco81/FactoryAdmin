package main

import "testing"

func TestFindBuilding(t *testing.T) {
	turn := [4]float32{0, 0, 0.70710678, 0.70710678} // a quarter to the left
	w := &world{Things: []thing{
		{Class: "Build_ConstructorMk1_C", Name: "A", X: 100, Y: 200, Z: 300},
		{Class: "Build_ConstructorMk1_C", Name: "B", X: 100, Y: 1200, Z: 300},
		{Class: "Build_ConveyorBeltMk1_C", Name: "C", X: 0, Y: 0, Z: 0, Turn: turn, Line: []float32{0, 0, 0, 4, 0, 0, 8, 0, 0}},
		{Class: "Build_ConveyorBeltMk1_C", Name: "D", X: 0, Y: 800, Z: 0, Turn: turn, Line: []float32{0, 0, 0, 4, 0, 0}},
	}}
	for _, x := range []struct {
		class   string
		x, y, z float64
		want    string
	}{
		{"Build_ConstructorMk1_C", 101, 1199, 300, "B"}, {"Build_SmelterMk1_C", 100, 200, 300, ""}, {"Build_ConstructorMk1_C", 100, 600, 300, ""},
		{"Build_ConveyorBeltMk1_C", 0, 400, 0, "C"}, {"Build_ConveyorBeltMk1_C", 0, 800, 0, "D"},
	} {
		if got := w.find(x.class, x.x, x.y, x.z); got != x.want {
			t.Errorf("%+v: %q", x, got)
		}
	}
}
