package core

import "sort"

type Counterexample struct {
	Format   string `json:"cx"` // "axc-cx/1"
	Property string `json:"property"`
	Input    Case   `json:"input"`
	Left     Side   `json:"left"`
	Right    Side   `json:"right"`
	Replay   string `json:"replay"`
}
type Side struct {
	Impl   string `json:"impl"`
	Ok     string `json:"ok,omitempty"`
	Err    string `json:"err,omitempty"`
	Absent bool   `json:"absent,omitempty"`
}

type DiffSummary struct {
	Compared    int     `json:"compared"`
	Divergences int     `json:"divergences"`
	OnlyLeft    []int64 `json:"only_left,omitempty"`
	OnlyRight   []int64 `json:"only_right,omitempty"`
}

func CompareResults(cases map[int64]Case, left, right map[int64]Line, ln, rn string, maxCX int) (DiffSummary, []Counterexample) {
	var s DiffSummary
	var cx []Counterexample
	ids := map[int64]bool{}
	for id := range left {
		ids[id] = true
	}
	for id := range right {
		ids[id] = true
	}
	sorted := make([]int64, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	for _, id := range sorted {
		l, lok := left[id]
		r, rok := right[id]
		bad := false
		switch {
		case !lok:
			s.OnlyRight = append(s.OnlyRight, id)
			bad = true
		case !rok:
			s.OnlyLeft = append(s.OnlyLeft, id)
			bad = true
		default:
			s.Compared++
			bad = l.Result() != r.Result()
		}
		if bad {
			s.Divergences++
			if len(cx) < maxCX {
				cx = append(cx, Counterexample{
					Format: "axc-cx/1", Property: "arith.agree:" + ln + "~" + rn,
					Input: cases[id],
					Left:  Side{Impl: ln, Ok: l.Ok, Err: l.Err, Absent: !lok},
					Right: Side{Impl: rn, Ok: r.Ok, Err: r.Err, Absent: !rok},
				})
			}
		}
	}
	return s, cx
}

// ---- mutation detection matrix ----

type MutRow struct {
	ID        string          `json:"id"`
	Desc      string          `json:"desc"`
	Killed    int             `json:"killed"`
	ByStratum map[string]int  `json:"by_stratum"`
	Survived  bool            `json:"survived"`
	FirstCX   *Counterexample `json:"first_counterexample,omitempty"`
}

type MutMatrix struct {
	Cases  int            `json:"cases"`
	Strata map[string]int `json:"cases_by_stratum"`
	Rows   []MutRow       `json:"mutants"`
}

func Mutate(cases []Case) MutMatrix {
	m := MutMatrix{Cases: len(cases), Strata: map[string]int{}}
	expect := make([]Result, len(cases))
	for i, c := range cases {
		m.Strata[c.S]++
		expect[i] = EvalCase(Spec, c)
	}
	for _, mu := range Mutants() {
		row := MutRow{ID: mu.ID, Desc: mu.Desc, ByStratum: map[string]int{}}
		for i, c := range cases {
			got := EvalCase(mu.Engine, c)
			if got != expect[i] {
				row.Killed++
				row.ByStratum[c.S]++
				if row.FirstCX == nil {
					row.FirstCX = &Counterexample{
						Format: "axc-cx/1", Property: "arith.agree:spec~" + mu.ID, Input: c,
						Left:  Side{Impl: "spec", Ok: expect[i].Ok, Err: expect[i].Err},
						Right: Side{Impl: mu.ID, Ok: got.Ok, Err: got.Err},
					}
				}
			}
		}
		row.Survived = row.Killed == 0
		m.Rows = append(m.Rows, row)
	}
	return m
}

// ---- permanent counterexample corpus ----

type Killer struct {
	Case  Case     `json:"case"`
	Kills []string `json:"kills"`
}

// Killers selects, deterministically, up to `per` killing cases per (mutant, stratum) and merges
// duplicates by (op,a,b). The result is a small regression corpus: every mutant is killed by it,
// and any implementation can be evaluated against Expected (spec results) without trusting this repo's engines.
func Killers(cases []Case, per int) []Killer {
	var out []Killer
	idx := map[string]int{}
	expect := make([]Result, len(cases))
	for i, c := range cases {
		expect[i] = EvalCase(Spec, c)
	}
	for _, mu := range Mutants() {
		taken := map[string]int{}
		for i, c := range cases {
			if taken[c.S] >= per || EvalCase(mu.Engine, c) == expect[i] {
				continue
			}
			taken[c.S]++
			k := c.Op + "\x00" + c.A + "\x00" + c.B
			if j, ok := idx[k]; ok {
				out[j].Kills = append(out[j].Kills, mu.ID)
				continue
			}
			idx[k] = len(out)
			out = append(out, Killer{Case: c, Kills: []string{mu.ID}})
		}
	}
	for i := range out {
		out[i].Case.ID = int64(i + 1)
		out[i].Case.S = "K"
	}
	return out
}
