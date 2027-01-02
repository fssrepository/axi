package evolve

// RunOptions describes independent choices for the reduction and its surrounding code.
type RunOptions struct {
	Rule                                        string
	Plan                                        RunPlan
	AVX2, Cursor, Direct, Align, Lanes          bool
	BranchPrefix, DeferLimit, CompactScan, Leaf bool
}

// Paired reductions interleave two halves on AVX2. Both targets use
// a separate full-block path and a precomputed last valid block start.
func (opts RunOptions) Paired() bool {
	switch opts.Rule {
	case "generated-runs", "paired-runs", "triple-runs", "tiered-runs", "narrow-runs", "probe-runs", "quad-runs", "edge-runs":
		return true
	}
	return false
}

func (opts RunOptions) apply(p Backend, code string, names []string) (string, []string) {
	if opts.Rule == "" && opts != (RunOptions{AVX2: opts.AVX2}) {
		opts.Rule = "doubling-runs"
		if opts.BranchPrefix {
			opts.Rule = "tiered-runs"
		}
		if opts.AVX2 {
			opts.Rule = "paired-runs"
		}
	}
	if opts.Rule != "" {
		opts.BranchPrefix = opts.BranchPrefix && opts.Paired() && opts.Rule != "edge-runs"
		if opts.Rule == "edge-runs" || opts.Rule == "register-runs" {
			opts.DeferLimit, opts.CompactScan = false, false
		}
		if opts.Rule == "register-runs" || opts.Rule == "packed-runs" {
			opts.Cursor, opts.Lanes, opts.Align = false, false, false
		}
		if runs, usedDirect := p.RegisterRuns(code, opts); runs != code {
			code = runs
			if opts.Rule == "generated-runs" {
				names = append(names, opts.Plan.String())
			} else {
				names = append(names, opts.Rule)
			}
			if opts.Cursor {
				names = append(names, "cursor-runs")
			}
			if opts.Align {
				names = append(names, "align-runs")
			}
			if opts.Lanes {
				names = append(names, "lane-runs")
			}
			if opts.BranchPrefix {
				names = append(names, "branch-prefix-runs")
			}
			if opts.DeferLimit {
				names = append(names, "defer-limit-runs")
			}
			if opts.CompactScan {
				names = append(names, "compact-scan-runs")
			}
			if usedDirect {
				names = append(names, "direct-run-output")
				if opts.Leaf {
					names = append(names, "leaf-runs")
				}
			}
		}
	}
	return code, names
}

// RunLevels supplies the original checkpoints for replay and mutation.
func RunLevels(rule string) []int {
	switch rule {
	case "paired-runs", "doubling-runs", "triple-runs", "edge-runs":
		return []int{1, 2, 4, 8, 16, 32}
	case "quad-runs":
		return []int{1, 4, 8, 16, 32}
	case "probe-runs":
		return []int{1, 3, 4, 8, 16, 32}
	case "tiered-runs":
		return []int{1, 3, 6, 12, 24, 32}
	case "narrow-runs":
		return []int{1, 3, 6, 9, 16, 24, 32}
	}
	return nil
}
