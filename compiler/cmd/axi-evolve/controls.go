package main

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"

	axi "github.com/fssrepository/axi/compiler"
)

type timings struct {
	times  []float64
	ratios map[string]float64
}

// A profiled harness reports ten samples per input family. Compare against
// the fastest control median for each family, even when the winners differ.
// Keep elapsed time in ns/element for the normal cost model.
func readTimings(raw []byte, profiles []string, count int) (map[int]timings, error) {
	width := max(1, len(profiles))
	best := make([]float64, width)
	out := map[int]timings{}
	rows := bufio.NewScanner(bytes.NewReader(raw))
	for rows.Scan() {
		row := strings.NewReader(rows.Text())
		var id int
		if _, err := fmt.Fscan(row, &id); err != nil {
			return nil, err
		}
		if _, dup := out[id]; dup || id >= count || (id < 0 && len(profiles) == 0) {
			return nil, fmt.Errorf("unexpected benchmark index %d", id)
		}
		t := timings{times: make([]float64, 10)}
		if len(profiles) > 0 {
			t.ratios = map[string]float64{}
		}
		var samples [10]float64
		for i := 0; i < width; i++ {
			for j := range samples {
				if _, err := fmt.Fscan(row, &samples[j]); err != nil || !(samples[j] > 0) || math.IsInf(samples[j], 0) {
					return nil, fmt.Errorf("invalid timing for index %d", id)
				}
				t.times[j] += samples[j] / float64(width)
			}
			if id < 0 {
				if m := median(samples[:]); best[i] == 0 || m < best[i] {
					best[i] = m
				}
			} else if len(profiles) > 0 {
				t.ratios[profiles[i]] = median(samples[:])
			}
		}
		var extra string
		if _, err := fmt.Fscan(row, &extra); err == nil {
			return nil, fmt.Errorf("extra timing for index %d", id)
		}
		if id >= 0 {
			out[id] = t
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, name := range profiles {
		if best[i] == 0 {
			return nil, fmt.Errorf("missing control for %s", name)
		}
		for _, t := range out {
			t.ratios[name] /= best[i]
		}
	}
	return out, nil
}

func worstRatio(t axi.Trial) float64 {
	var worst float64
	for _, r := range t.ControlRatios {
		worst = max(worst, r)
	}
	return worst
}

// Only Evolve screens the shortlist. Keep the original cost order among
// candidates that beat every control. Until one does, expand the closest
// misses first. An unsatisfied target must remain visible on replay.
func screenControls(ordered []axi.Trial) []axi.Trial {
	if len(ordered) == 0 || len(ordered[0].ControlRatios) == 0 {
		return ordered
	}
	slices.SortStableFunc(ordered, func(a, b axi.Trial) int {
		x, y := worstRatio(a), worstRatio(b)
		if x < 1 && y < 1 {
			return 0
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
		return 0
	})
	return ordered
}
