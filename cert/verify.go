package cert

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tesela/core01/core"
)

// Validity states are computed here and never stored in the certificate:
//
//	current   - bound inputs and sources match and the claim was reproduced
//	obsolete  - the claim may have been true, but its inputs/sources changed
//	invalid   - the claim was NOT reproduced from the inputs
//	rejected  - the claim is stronger than the execution environment allows
type Item struct {
	ID       string   `json:"id"`
	Property string   `json:"property"`
	Result   string   `json:"result"`
	State    string   `json:"state"`
	Reasons  []string `json:"reasons,omitempty"`
}
type Verdict struct {
	CertID   string   `json:"cert_id"`
	IDOK     bool     `json:"cert_id_matches_content"`
	Verifier string   `json:"verifier_note"`
	Items    []Item   `json:"items"`
	AllOK    bool     `json:"all_current"`
	Pending  []string `json:"pending_obligations"`
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }

func VerifyFile(certPath, root string) (Verdict, error) {
	var v Verdict
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return v, err
	}
	var c map[string]any
	if err := json.Unmarshal(raw, &c); err != nil {
		return v, err
	}
	v.CertID = str(c, "id")
	body := map[string]any{}
	for k, x := range c {
		if k != "id" {
			body[k] = x
		}
	}
	cb, err := Canonical(body)
	if err != nil {
		return v, err
	}
	v.IDOK = Hash("cert", cb) == v.CertID
	v.Verifier = "verifier recomputes claims from referenced files; it shares code with the evidence builder (not an independent verifier)"

	env, _ := c["execution_env"].(map[string]any)
	kind := str(env, "kind")

	// Bound inputs.
	inState := map[string]string{} // role -> "" ok | reason
	roleOK := map[string]bool{}
	ins, _ := c["inputs"].([]any)
	for _, x := range ins {
		in := x.(map[string]any)
		role, rel := str(in, "role"), str(in, "path")
		h, err := HashFile("file", filepath.Join(root, filepath.FromSlash(rel)))
		switch {
		case err != nil:
			inState[role] = "input missing: " + rel
		case h != str(in, "hash"):
			inState[role] = "input hash changed: " + rel
		default:
			roleOK[role] = true
		}
	}
	// Source manifest.
	srcReason := ""
	subj, _ := c["subject"].(map[string]any)
	if m, _, err := SourceManifest(root); err != nil {
		srcReason = "cannot read sources: " + err.Error()
	} else if m != str(subj, "source_manifest") {
		srcReason = "source manifest changed"
	}

	// Parse cases once if needed.
	var cases []core.Case
	cmap := map[int64]core.Case{}
	if cp := pathOf(ins, "cases"); cp != "" && roleOK["cases"] {
		cases, _ = core.ReadCases(filepath.Join(root, filepath.FromSlash(cp)))
		for _, cs := range cases {
			cmap[cs.ID] = cs
		}
	}

	v.AllOK = v.IDOK
	evs, _ := c["evidence"].([]any)
	for _, x := range evs {
		e := x.(map[string]any)
		it := Item{ID: str(e, "id"), Property: str(e, "property"), Result: str(e, "result"), State: "current"}
		bad := func(state, why string) {
			if it.State == "current" || (state == "invalid" || state == "rejected") {
				it.State = state
			}
			it.Reasons = append(it.Reasons, why)
		}
		if !v.IDOK {
			bad("invalid", "certificate content does not match its id (tampered or corrupted)")
		}
		if srcReason != "" {
			bad("obsolete", srcReason)
		}
		// Policy: timing/performance claims need native execution.
		p := it.Property
		if (strings.HasPrefix(p, "timing.") || strings.HasPrefix(p, "constant_time.") || strings.HasPrefix(p, "perf.")) && kind != "native" {
			bad("rejected", fmt.Sprintf("property %q requires execution_env.kind=native, got %q", p, kind))
		}
		claim, _ := e["claim"].(map[string]any)
		switch str(e, "method") {
		case "differential":
			l, r := str(e, "left"), str(e, "right")
			for _, role := range []string{"cases", l, r} {
				if why, ok := inState[role]; ok {
					bad("obsolete", why)
				}
			}
			if roleOK["cases"] && roleOK[l] && roleOK[r] {
				lm, _ := core.ReadResults(filepath.Join(root, filepath.FromSlash(pathOf(ins, l))))
				rm, _ := core.ReadResults(filepath.Join(root, filepath.FromSlash(pathOf(ins, r))))
				s, _ := core.CompareResults(cmap, lm, rm, l, r, 0)
				if int64(s.Compared) != num(claim, "compared") || int64(s.Divergences) != num(claim, "divergences") {
					bad("invalid", fmt.Sprintf("recomputed compared=%d divergences=%d differs from claim", s.Compared, s.Divergences))
				}
			}
		case "mutation":
			if why, ok := inState["cases"]; ok {
				bad("obsolete", why)
			} else if roleOK["cases"] {
				mm := core.Mutate(cases)
				want := map[string]int64{}
				rows, _ := claim["mutants"].([]any)
				for _, rr := range rows {
					m := rr.(map[string]any)
					want[str(m, "id")] = num(m, "killed")
				}
				for _, row := range mm.Rows {
					if want[row.ID] != int64(row.Killed) {
						bad("invalid", fmt.Sprintf("mutant %s: recomputed killed=%d, claimed %d", row.ID, row.Killed, want[row.ID]))
					}
				}
			}
		}
		if it.State != "current" {
			v.AllOK = false
		}
		v.Items = append(v.Items, it)
	}
	if p, ok := c["pending_obligations"].([]any); ok {
		for _, x := range p {
			v.Pending = append(v.Pending, fmt.Sprint(x))
		}
	}
	return v, nil
}

func pathOf(ins []any, role string) string {
	for _, x := range ins {
		in := x.(map[string]any)
		if str(in, "role") == role {
			return str(in, "path")
		}
	}
	return ""
}

func num(m map[string]any, k string) int64 {
	f, _ := m[k].(float64)
	return int64(f)
}
