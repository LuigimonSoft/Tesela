package cert

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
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
	cv, err := ParseStrict(raw)
	if err != nil {
		return v, fmt.Errorf("certificate rejected by axc/1 strict decoder: %w", err)
	}
	c, ok := cv.(map[string]any)
	if !ok {
		return v, fmt.Errorf("certificate is not a JSON object")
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
	// Source manifest: on mismatch, say WHICH files differ when the certificate carries the inventory.
	srcReason := ""
	subj, _ := c["subject"].(map[string]any)
	if m, cur, err := SourceInventory(root); err != nil {
		srcReason = "cannot read sources: " + err.Error()
	} else if m != expectedManifest(subj) {
		srcReason = "source manifest changed" + diffInventory(expectedInventory(subj), cur)
	}
	// axc/1 revision and pins of the normative text/vectors.
	revReason, pinReason := "", ""
	if rev := str(c, "enc_rev"); rev != EncRev {
		revReason = fmt.Sprintf("certificate declares axc/1 revision %q (this verifier implements %q): historical record, not current evidence", rev, EncRev)
	} else if sp, vp, err := SpecPins(root); err != nil {
		pinReason = "cannot read axc/1 spec or vectors: " + err.Error()
	} else if sp != str(c, "enc_spec") {
		pinReason = "docs/AXC1-SPEC.md changed since the certificate was issued"
	} else if vp != str(c, "enc_vectors") {
		pinReason = "spec/axc1-vectors.json changed since the certificate was issued"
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
		// A certificate of another axc/1 revision never matches its id under this revision's hash label:
		// that is a version difference, not tampering, so only the historical reason is reported for it.
		if !v.IDOK && revReason == "" {
			bad("invalid", "certificate content does not match its id (tampered or corrupted)")
		}
		if revReason != "" {
			// Nothing else about a certificate of another revision is comparable (labels, pins and inventories differ
			// by construction), so report the single true reason rather than a pile of artefacts.
			bad("rejected", revReason)
			v.AllOK = false
			v.Items = append(v.Items, it)
			continue
		}
		if pinReason != "" {
			bad("obsolete", pinReason)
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
			cr := str(e, "cases")
			if cr == "" {
				cr = "cases"
			}
			for _, role := range []string{cr, l, r} {
				if why, ok := inState[role]; ok {
					bad("obsolete", why)
				}
			}
			if roleOK[cr] && roleOK[l] && roleOK[r] {
				cm := caseMap(root, ins, cr)
				lm, _ := core.ReadResults(filepath.Join(root, filepath.FromSlash(pathOf(ins, l))))
				rm, _ := core.ReadResults(filepath.Join(root, filepath.FromSlash(pathOf(ins, r))))
				s, _ := core.CompareResults(cm, lm, rm, l, r, 0)
				if int64(s.Compared) != num(claim, "compared") || int64(s.Divergences) != num(claim, "divergences") {
					bad("invalid", fmt.Sprintf("recomputed compared=%d divergences=%d differs from claim", s.Compared, s.Divergences))
				}
				// F-01: agreement is not correctness. Replay both sides against the reference engine and compare.
				a, b := Replay(cm, lm), Replay(cm, rm)
				rep, hasRep := claim["replay"].(map[string]any)
				switch {
				case !hasRep:
					bad("unverified", "claim carries no replay against the reference engine: agreement between two result files is not correctness")
				case num(rep, "cases") != int64(len(cm)) || num(rep, "left_mismatches") != int64(a) || num(rep, "right_mismatches") != int64(b):
					bad("invalid", fmt.Sprintf("recomputed replay mismatches left=%d right=%d (cases=%d) differ from the claim", a, b, len(cm)))
				}
				if it.Result == "checked" && (a > 0 || b > 0) {
					bad("invalid", fmt.Sprintf("result 'checked' but %d/%d results differ from the reference replay", a, b))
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
		switch str(e, "method") {
		case "differential", "mutation", "none", "":
		default:
			if r := it.Result; r == "proved" || r == "checked" || r == "refuted" {
				bad("unverified", fmt.Sprintf("method %q is not recomputable by this verifier: claim carried, not checked", str(e, "method")))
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

func caseMap(root string, ins []any, role string) map[int64]core.Case {
	cs, _ := core.ReadCases(filepath.Join(root, filepath.FromSlash(pathOf(ins, role))))
	m := make(map[int64]core.Case, len(cs))
	for _, c := range cs {
		m[c.ID] = c
	}
	return m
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
	switch n := m[k].(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return -1
}

// expectedManifest finds the source manifest the certificate binds: either subject.source_manifest
// (host-impl) or the entry of subject.implementations[] that describes THIS repository (cross-check).
func expectedManifest(subj map[string]any) string {
	if m := str(subj, "source_manifest"); m != "" {
		return m
	}
	impls, _ := subj["implementations"].([]any)
	for _, x := range impls {
		if im, ok := x.(map[string]any); ok && str(im, "id") == "tesela-core01" {
			return str(im, "source_manifest")
		}
	}
	return ""
}

func expectedInventory(subj map[string]any) map[string]string {
	list, _ := subj["source_files"].([]any)
	if list == nil {
		impls, _ := subj["implementations"].([]any)
		for _, x := range impls {
			if im, ok := x.(map[string]any); ok && str(im, "id") == "tesela-core01" {
				list, _ = im["source_files"].([]any)
			}
		}
	}
	out := map[string]string{}
	for _, x := range list {
		if e, ok := x.(map[string]any); ok {
			out[str(e, "path")] = str(e, "hash")
		}
	}
	return out
}

func diffInventory(want map[string]string, cur []any) string {
	if len(want) == 0 {
		return " (certificate has no per-file inventory)"
	}
	have := map[string]string{}
	for _, x := range cur {
		e := x.(map[string]any)
		have[str(e, "path")] = str(e, "hash")
	}
	var changed, missing, extra []string
	for p, h := range want {
		switch hh, ok := have[p]; {
		case !ok:
			missing = append(missing, p)
		case hh != h:
			changed = append(changed, p)
		}
	}
	for p := range have {
		if _, ok := want[p]; !ok {
			extra = append(extra, p)
		}
	}
	sort.Strings(changed)
	sort.Strings(missing)
	sort.Strings(extra)
	return fmt.Sprintf(": changed=%v missing=%v extra=%v", changed, missing, extra)
}
