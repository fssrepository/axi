package main

import (
	"strings"
	"testing"

	axi "github.com/fssrepository/axi/compiler"
)

func TestControlMedians(t *testing.T) {
	row := func(id, a, b string) string { return id + strings.Repeat(" "+a, 10) + strings.Repeat(" "+b, 10) + "\n" }
	// Different C implementations are fastest for different inputs.
	profiles := []string{"sparse", "dense"}
	data := row("-1", "1", "8") + row("-2", "4", "2") + row("1", "1.25", "1")
	got, err := readTimings([]byte(data), profiles, 2)
	if err != nil || len(got) != 1 || got[1].ratios["sparse"] != 1.25 || got[1].ratios["dense"] != .5 || median(got[1].times) != 1.125 {
		t.Fatal(got, err)
	}
	for _, bad := range []string{row("1", "1", "2"), data + row("0", "NaN", "1"), data + row("0", "0", "2"), data + "0 1", data + row("2", "1", "2"), data + row("1", "1", "2")} {
		if _, err := readTimings([]byte(bad), profiles, 2); err == nil {
			t.Fatal("accepted invalid measurements", bad)
		}
	}
	plain, err := readTimings([]byte("0"+strings.Repeat(" 7", 10)), nil, 1)
	if err != nil || plain[0].ratios != nil || median(plain[0].times) != 7 {
		t.Fatal(plain, err)
	}
}

func TestControlScreenPreservesCostOrderForWinners(t *testing.T) {
	trial := func(recipe string, a, b float64) axi.Trial {
		return axi.Trial{Recipe: recipe, ControlRatios: map[string]float64{"a": a, "b": b}}
	}
	ordered := screenControls([]axi.Trial{trial("fast-average", .1, 1.1), trial("weighted", .99, .98), trial("tie", 1, .99), trial("fast-runtime", .9, .8)})
	for i, name := range []string{"weighted", "fast-runtime", "tie", "fast-average"} {
		if ordered[i].Recipe != name {
			t.Fatal(ordered)
		}
	}
}
