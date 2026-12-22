package cert

import (
	"path/filepath"

	"tesela/core01/core"
)

// CrossOpts describes a cross-check between two independent implementations over two (or more) case files.
type CrossOpts struct {
	Root        string
	EnvKind     string
	Implementer map[string]any // free-form description of the OTHER implementation (repo, commit, toolchain, ...)
	// each set: cases role -> path; results: role -> path; claims: pairs to compare
	Cases   map[string]string
	Results map[string]string
	Pairs   []CrossPair
}
type CrossPair struct{ ID, Property, Cases, Left, Right, Scope, Provenance string }

func BuildCross(o CrossOpts) (map[string]any, error) {
	manifest, srcFiles, err := SourceInventory(o.Root)
	if err != nil {
		return nil, err
	}
	specPin, vecPin, err := SpecPins(o.Root)
	if err != nil {
		return nil, err
	}
	var inputs []any
	for role, rel := range o.Cases {
		in, err := relInput(o.Root, role, rel)
		if err != nil {
			return nil, err
		}
		cs, err := core.ReadCases(filepath.Join(o.Root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		in["count"] = len(cs)
		inputs = append(inputs, in)
	}
	for role, rel := range o.Results {
		in, err := relInput(o.Root, role, rel)
		if err != nil {
			return nil, err
		}
		m, err := core.ReadResults(filepath.Join(o.Root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		in["count"] = len(m)
		inputs = append(inputs, in)
	}
	sortInputs(inputs)
	var evs []any
	for _, p := range o.Pairs {
		cs, _ := core.ReadCases(filepath.Join(o.Root, filepath.FromSlash(o.Cases[p.Cases])))
		cm := map[int64]core.Case{}
		for _, c := range cs {
			cm[c.ID] = c
		}
		lm, err := core.ReadResults(filepath.Join(o.Root, filepath.FromSlash(o.Results[p.Left])))
		if err != nil {
			return nil, err
		}
		rm, err := core.ReadResults(filepath.Join(o.Root, filepath.FromSlash(o.Results[p.Right])))
		if err != nil {
			return nil, err
		}
		s, _ := core.CompareResults(cm, lm, rm, p.Left, p.Right, 0)
		rep, repOK := replayClaim(cm, lm, rm)
		res := "checked"
		if s.Divergences > 0 || !repOK {
			res = "refuted"
		}
		ev := map[string]any{
			"id": p.ID, "property": p.Property, "level": "host-impl", "result": res, "method": "differential",
			"scope": p.Scope, "cases": p.Cases, "left": p.Left, "right": p.Right,
			"claim": map[string]any{"compared": s.Compared, "divergences": s.Divergences, "replay": rep},
		}
		if p.Provenance != "" {
			ev["provenance"] = p.Provenance
		}
		evs = append(evs, ev)
	}
	body := map[string]any{
		"enc": Enc, "enc_rev": EncRev, "enc_spec": specPin, "enc_vectors": vecPin, "hash_alg": "sha256", "kind": "evidence-bundle",
		"subject": map[string]any{
			"kind": "cross-check", "semantics": "core-0.1-arith@draft-0", "lineage": nil,
			"implementations": []any{
				map[string]any{"id": "tesela-core01", "source_manifest": manifest, "source_files": srcFiles, "language": "go"},
				o.Implementer,
			},
		},
		"toolchain":     map[string]any{"compiler": "see subject.implementations", "verifier": "tcore (this binary)"},
		"execution_env": DetectEnv(o.EnvKind),
		"inputs":        inputs,
		"deps":          []any{},
		"assumptions": []any{
			map[string]any{"id": "X1", "kind": "provenance", "what": "each AXIOM result file declares its provenance in the evidence that uses it (field 'provenance'); no provenance is attested by hardware or by the producing binary, and no result file records the AXIOM commit or binary hash that produced it"},
			map[string]any{"id": "X2", "kind": "independence", "what": "AXIOM's wire vocabulary and literal grammar adopt Tesela's choices I-001..I-005 and PR-1: agreement on literal handling is by adoption, not independent convergence. Agreement on add/sub/mul/div over valid I64 operands is independent (Rust checked_* vs big.Int and bits.Mul64)"},
			map[string]any{"id": "X3", "kind": "reference", "what": "the 'left' side in every pair is the Tesela spec engine; a shared misreading of the common specification would not be detected"},
		},
		"evidence": evs,
		"pending_obligations": []any{
			"AXIOM-side certificate for the same inputs, produced on Apple M4 and bound to AXIOM's own artifact hash",
			"entry-point consistency: legacy CLI accepts '+1', '007', '-0' that wire/run reject (see crosscheck/axs-probe-report.json, B1)",
			"formal proof of representability checks",
			"approval by external release authority",
		},
		"approval": map[string]any{"authority": "none", "state": "unsigned"},
	}
	c, err := Canonical(body)
	if err != nil {
		return nil, err
	}
	body["id"] = Hash("cert", c)
	return body, nil
}

func sortInputs(in []any) {
	for i := 1; i < len(in); i++ {
		for j := i; j > 0 && in[j].(map[string]any)["role"].(string) < in[j-1].(map[string]any)["role"].(string); j-- {
			in[j], in[j-1] = in[j-1], in[j]
		}
	}
}
