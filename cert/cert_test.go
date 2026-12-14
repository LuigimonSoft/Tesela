package cert

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tesela/core01/core"
)

// pins creates the files every certificate now pins (axc/1 spec text and vectors) in a temp root.
func pins(root string) {
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	os.MkdirAll(filepath.Join(root, "spec"), 0o755)
	os.WriteFile(filepath.Join(root, "docs", "AXC1-SPEC.md"), []byte("spec v1\n"), 0o644)
	os.WriteFile(filepath.Join(root, "spec", "axc1-vectors.json"), []byte("{}\n"), 0o644)
}

// reseal recomputes a certificate id after a test edited its body (a forger who fixes the id).
func reseal(c map[string]any) {
	delete(c, "id")
	cb, _ := Canonical(c)
	c["id"] = Hash("cert", cb)
}

func writeLines(t *testing.T, path string, e core.Engine, cases []core.Case) {
	f, _ := os.Create(path)
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, c := range cases {
		r := core.EvalCase(e, c)
		enc.Encode(core.Line{ID: c.ID, Ok: r.Ok, Err: r.Err})
	}
}

// mini project: dummy sources + real generated cases + results from two engines.
func mini(t *testing.T) (root string, certPath string) {
	root = t.TempDir()
	os.MkdirAll(filepath.Join(root, "core"), 0o755)
	os.MkdirAll(filepath.Join(root, "results"), 0o755)
	pins(root)
	os.WriteFile(filepath.Join(root, "core", "gen.go"), []byte("package core\n"), 0o644)
	var cases []core.Case
	core.Generate(5, 40, func(c core.Case) { cases = append(cases, c) })
	cf, _ := os.Create(filepath.Join(root, "results", "cases.jsonl"))
	enc := json.NewEncoder(cf)
	for _, c := range cases {
		enc.Encode(c)
	}
	cf.Close()
	writeLines(t, filepath.Join(root, "results", "spec.jsonl"), core.Spec, cases)
	writeLines(t, filepath.Join(root, "results", "machine.jsonl"), core.Machine, cases)
	b, err := BuildEvidence(BuildOpts{Root: root, Cases: "results/cases.jsonl", Seed: "5", N: 40, EnvKind: "virtualized",
		Results: map[string]string{"spec": "results/spec.jsonl", "machine": "results/machine.jsonl"}})
	if err != nil {
		t.Fatal(err)
	}
	certPath = filepath.Join(root, "results", "cert.json")
	if err := WriteJSON(certPath, b); err != nil {
		t.Fatal(err)
	}
	return
}

func states(v Verdict) map[string]string {
	m := map[string]string{}
	for _, it := range v.Items {
		m[it.ID] = it.State
	}
	return m
}

func TestHonestCertificateIsCurrent(t *testing.T) {
	root, cp := mini(t)
	v, err := VerifyFile(cp, root)
	if err != nil || !v.AllOK || !v.IDOK {
		t.Fatalf("expected all current: %+v err=%v", v, err)
	}
}

func TestTamperedResultMakesEvidenceObsolete(t *testing.T) {
	root, cp := mini(t)
	p := filepath.Join(root, "results", "machine.jsonl")
	b, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(b), `"ok":"0"`, `"ok":"1"`, 1)), 0o644)
	v, _ := VerifyFile(cp, root)
	if v.AllOK || states(v)["E1"] != "obsolete" {
		t.Fatalf("expected E1 obsolete: %+v", v)
	}
}

func TestChangedSourceMakesEverythingObsolete(t *testing.T) {
	root, cp := mini(t)
	os.WriteFile(filepath.Join(root, "core", "gen.go"), []byte("package core // edited\n"), 0o644)
	v, _ := VerifyFile(cp, root)
	for id, s := range states(v) {
		if s != "obsolete" {
			t.Fatalf("%s should be obsolete, got %s", id, s)
		}
	}
}

func TestForgedClaimIsInvalidAndIdBreaks(t *testing.T) {
	root, cp := mini(t)
	raw, _ := os.ReadFile(cp)
	var c map[string]any
	json.Unmarshal(raw, &c)
	ev := c["evidence"].([]any)[0].(map[string]any)
	ev["claim"].(map[string]any)["compared"] = 999999
	WriteJSON(cp, c)
	v, _ := VerifyFile(cp, root)
	if v.IDOK || states(v)["E1"] != "invalid" {
		t.Fatalf("forged claim must break id and be invalid: %+v", v)
	}
}

func TestClaimRecomputedEvenWhenIdIsRecomputedByForger(t *testing.T) {
	root, cp := mini(t)
	raw, _ := os.ReadFile(cp)
	var c map[string]any
	json.Unmarshal(raw, &c)
	ev := c["evidence"].([]any)[0].(map[string]any)
	ev["claim"].(map[string]any)["divergences"] = 7 // forger also fixes the id below
	delete(c, "id")
	cb, _ := Canonical(c)
	c["id"] = Hash("cert", cb)
	WriteJSON(cp, c)
	v, _ := VerifyFile(cp, root)
	if !v.IDOK || states(v)["E1"] != "invalid" {
		t.Fatalf("verifier must recompute, not trust: %+v", v)
	}
}

func TestTimingClaimRejectedWithoutNativeExecution(t *testing.T) {
	root, cp := mini(t)
	raw, _ := os.ReadFile(cp)
	var c map[string]any
	json.Unmarshal(raw, &c)
	c["evidence"] = append(c["evidence"].([]any), map[string]any{"id": "E9", "property": "constant_time.decaps", "result": "checked", "method": "statistical"})
	delete(c, "id")
	cb, _ := Canonical(c)
	c["id"] = Hash("cert", cb)
	WriteJSON(cp, c)
	v, _ := VerifyFile(cp, root)
	if states(v)["E9"] != "rejected" {
		t.Fatalf("timing claim in a virtualized env must be rejected: %+v", v)
	}
}

func TestCanonicalAndDomainSeparation(t *testing.T) {
	a, _ := Canonical(map[string]any{"b": 1, "a": []any{"x<y>&", nil, true}})
	if string(a) != `{"a":["x<y>&",null,true],"b":1}` {
		t.Fatalf("got %s", a)
	}
	if _, err := Canonical(map[string]any{"f": 1.5}); err == nil {
		t.Fatal("floats must be rejected")
	}
	if _, err := Canonical(map[string]any{"big": int64(1) << 60}); err == nil {
		t.Fatal("integers beyond 2^53 must be strings")
	}
	if _, err := Canonical(map[string]any{"ñ": 1}); err == nil {
		t.Fatal("non-ASCII keys rejected")
	}
	if Hash("cert", []byte("x")) == Hash("file", []byte("x")) {
		t.Fatal("domain separation failed")
	}
	// length prefix: ("ab","c") vs ("a","bc") style ambiguity must not collide
	if Hash("a", []byte("bc")) == Hash("ab", []byte("c")) {
		t.Fatal("domain/data boundary ambiguity")
	}
}

func TestPatchClassification(t *testing.T) {
	base := "sha256:aa"
	p := func(reads, writes, contracts []string) Patch {
		return Patch{Base: base, Reads: reads, Writes: writes, Contracts: contracts}
	}
	cases := []struct {
		a, b Patch
		want string
	}{
		{p(nil, []string{"L1"}, nil), p(nil, []string{"L2"}, nil), "independent"},
		{p(nil, []string{"L1"}, nil), p(nil, []string{"L1"}, nil), "conflict"},
		{p(nil, []string{"L1"}, nil), p([]string{"L1"}, []string{"L2"}, nil), "order_dependent"},
		{p(nil, []string{"L1"}, []string{"C1"}), p(nil, []string{"L2"}, []string{"C1"}), "order_dependent"},
		{p(nil, []string{"L1"}, nil), Patch{Base: "sha256:bb", Writes: []string{"L2"}}, "needs_rebase"},
	}
	for i, c := range cases {
		if got := CheckPair(c.a, c.b).Class; got != c.want {
			t.Errorf("case %d: got %s want %s", i, got, c.want)
		}
	}
}

func TestCrossCertificateDetectsTamperingOnEitherSide(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "core"), 0o755)
	pins(root)
	os.WriteFile(filepath.Join(root, "x.go"), []byte("package x\n"), 0o644)
	var cases []core.Case
	core.Generate(9, 30, func(c core.Case) { cases = append(cases, c) })
	cf, _ := os.Create(filepath.Join(root, "c.jsonl"))
	enc := json.NewEncoder(cf)
	for _, c := range cases {
		enc.Encode(c)
	}
	cf.Close()
	writeLines(t, filepath.Join(root, "left.jsonl"), core.Spec, cases)
	writeLines(t, filepath.Join(root, "right.jsonl"), core.Machine, cases)
	b, err := BuildCross(CrossOpts{Root: root, EnvKind: "virtualized", Implementer: map[string]any{"id": "other"},
		Cases: map[string]string{"c": "c.jsonl"}, Results: map[string]string{"l": "left.jsonl", "r": "right.jsonl"},
		Pairs: []CrossPair{{ID: "X1", Property: "arith.agree:l~r", Cases: "c", Left: "l", Right: "r"}}})
	if err != nil {
		t.Fatal(err)
	}
	cp := filepath.Join(root, "cert.json")
	WriteJSON(cp, b)
	if v, _ := VerifyFile(cp, root); !v.AllOK {
		t.Fatalf("honest cross cert must be current: %+v", v)
	}
	for _, f := range []string{"left.jsonl", "right.jsonl"} {
		p := filepath.Join(root, f)
		orig, _ := os.ReadFile(p)
		os.WriteFile(p, []byte(strings.Replace(string(orig), `"ok":"0"`, `"ok":"9"`, 1)), 0o644)
		if v, _ := VerifyFile(cp, root); v.AllOK || states(v)["X1"] != "obsolete" {
			t.Fatalf("tampering %s must obsolete X1: %+v", f, v)
		}
		os.WriteFile(p, orig, 0o644)
	}
	raw, _ := os.ReadFile(cp)
	var c map[string]any
	json.Unmarshal(raw, &c)
	c["evidence"].([]any)[0].(map[string]any)["method"] = "oracle-says-so"
	delete(c, "id")
	cb, _ := Canonical(c)
	c["id"] = Hash("cert", cb)
	WriteJSON(cp, c)
	if v, _ := VerifyFile(cp, root); states(v)["X1"] != "unverified" {
		t.Fatalf("non-recomputable method must be 'unverified', got %+v", v)
	}
}

func TestHistoricalRevisionIsRejected(t *testing.T) {
	root, cp := mini(t)
	raw, _ := os.ReadFile(cp)
	v, _ := ParseStrict(raw)
	c := v.(map[string]any)
	delete(c, "enc_rev") // a revision-1.1 certificate has no such field
	reseal(c)
	WriteJSON(cp, c)
	vd, _ := VerifyFile(cp, root)
	if vd.AllOK || states(vd)["E1"] != "rejected" || !strings.Contains(vd.Items[0].Reasons[0], "historical") {
		t.Fatalf("pre-1.2 certificate must be rejected as historical: %+v", vd.Items)
	}
}

func TestHistoricalCertificateIsNotAccusedOfTampering(t *testing.T) {
	root, cp := mini(t)
	raw, _ := os.ReadFile(cp)
	v, _ := ParseStrict(raw)
	c := v.(map[string]any)
	delete(c, "enc_rev") // and DO NOT reseal: id no longer matches, exactly like a real old-revision certificate
	WriteJSON(cp, c)
	vd, _ := VerifyFile(cp, root)
	if len(vd.Items[0].Reasons) != 1 || !strings.Contains(vd.Items[0].Reasons[0], "historical") || strings.Contains(strings.Join(vd.Items[0].Reasons, ";"), "tampered") {
		t.Fatalf("must say historical, not tampered: %+v", vd.Items[0].Reasons)
	}
}

func TestSpecTextChangeMakesCertificatesObsolete(t *testing.T) {
	root, cp := mini(t)
	os.WriteFile(filepath.Join(root, "docs", "AXC1-SPEC.md"), []byte("spec v1 edited\n"), 0o644)
	vd, _ := VerifyFile(cp, root)
	if states(vd)["E1"] != "obsolete" || !strings.Contains(strings.Join(vd.Items[0].Reasons, ";"), "AXC1-SPEC") {
		t.Fatalf("editing the normative text must obsolete certificates: %+v", vd.Items)
	}
	pins(root)
	os.WriteFile(filepath.Join(root, "spec", "axc1-vectors.json"), []byte("{\"x\":1}\n"), 0o644)
	vd, _ = VerifyFile(cp, root)
	if states(vd)["E1"] != "obsolete" || !strings.Contains(strings.Join(vd.Items[0].Reasons, ";"), "vectors") {
		t.Fatalf("editing the vectors must obsolete certificates: %+v", vd.Items)
	}
}

func TestSourceDiffNamesTheFiles(t *testing.T) {
	root, cp := mini(t)
	os.WriteFile(filepath.Join(root, "core", "gen.go"), []byte("package core // edited\n"), 0o644)
	os.WriteFile(filepath.Join(root, "extra.py"), []byte("print(1)\n"), 0o644)
	vd, _ := VerifyFile(cp, root)
	r := strings.Join(vd.Items[0].Reasons, ";")
	if !strings.Contains(r, "changed=[core/gen.go]") || !strings.Contains(r, "extra=[extra.py]") {
		t.Fatalf("verifier must name the differing files, got: %s", r)
	}
}

func TestHashLabelDistinguishesDomainHashFromPlainSHA256(t *testing.T) {
	h := Hash("file", []byte("abc"))
	if !strings.HasPrefix(h, "axc1-sha256:") || strings.HasPrefix(h, "sha256:") {
		t.Fatalf("domain-separated hashes must carry the axc1-sha256: label, got %s", h)
	}
	// plain sha256("abc") must NOT equal the domain hash
	if strings.HasSuffix(h, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad") {
		t.Fatal("domain hash collapsed to plain sha256")
	}
}
