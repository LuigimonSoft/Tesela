package cert

import "tesela/core01/core"

// Replay counts how many results of one side differ from the Tesela reference engine (core.Spec) evaluated on the
// same cases. A missing result, or a result for an unknown id, counts as a mismatch.
//
// Why it exists (audit finding F-01): agreement between two result files is NOT correctness. Two files that
// contain the same false results, with correct hashes, agree perfectly. Every differential certificate therefore
// also records how each side compares with an independent replay, and the verifier recomputes it.
func Replay(cases map[int64]core.Case, side map[int64]core.Line) int {
	n := 0
	for id, c := range cases {
		got, ok := side[id]
		if !ok || got.Result() != core.EvalCase(core.Spec, c) {
			n++
		}
	}
	for id := range side {
		if _, ok := cases[id]; !ok {
			n++
		}
	}
	return n
}

func replayClaim(cases map[int64]core.Case, left, right map[int64]core.Line) (map[string]any, bool) {
	a, b := Replay(cases, left), Replay(cases, right)
	return map[string]any{"engine": "spec", "cases": len(cases), "left_mismatches": a, "right_mismatches": b}, a == 0 && b == 0
}
