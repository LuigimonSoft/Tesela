package cert

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tesela/core01/core"
)

// forgedPair builds a cross-check over three cases whose two result files carry the SAME FALSE results.
func forgedPair(t *testing.T) (root, cp string, b map[string]any) {
	root = t.TempDir()
	pins(root)
	os.WriteFile(filepath.Join(root, "x.go"), []byte("package x\n"), 0o644)
	os.WriteFile(filepath.Join(root, "cases.jsonl"), []byte(
		`{"id":1,"op":"add","a":"2","b":"3"}`+"\n"+`{"id":2,"op":"mul","a":"4","b":"4"}`+"\n"+`{"id":3,"op":"sub","a":"9223372036854775807","b":"-1"}`+"\n"), 0o644)
	lies := `{"id":1,"ok":"6"}` + "\n" + `{"id":2,"ok":"17"}` + "\n" + `{"id":3,"ok":"0"}` + "\n" // truth: 5, 16, overflow
	os.WriteFile(filepath.Join(root, "left.jsonl"), []byte(lies), 0o644)
	os.WriteFile(filepath.Join(root, "right.jsonl"), []byte(lies), 0o644)
	var err error
	b, err = BuildCross(CrossOpts{Root: root, EnvKind: "virtualized", Implementer: map[string]any{"id": "other"},
		Cases: map[string]string{"c": "cases.jsonl"}, Results: map[string]string{"l": "left.jsonl", "r": "right.jsonl"},
		Pairs: []CrossPair{{ID: "X1", Property: "arith.agree:l~r", Cases: "c", Left: "l", Right: "r"}}})
	if err != nil {
		t.Fatal(err)
	}
	cp = filepath.Join(root, "cert.json")
	WriteJSON(cp, b)
	return
}

func load(t *testing.T, cp string) map[string]any {
	raw, _ := os.ReadFile(cp)
	v, err := ParseStrict(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v.(map[string]any)
}

// Permanent regression for audit finding F-01.
func TestF01_CoherentButFalseResultsCannotBeCertifiedAsChecked(t *testing.T) {
	root, cp, b := forgedPair(t)
	ev := b["evidence"].([]any)[0].(map[string]any)
	rep := ev["claim"].(map[string]any)["replay"].(map[string]any)
	if ev["result"] != "refuted" || rep["left_mismatches"] != 3 || rep["right_mismatches"] != 3 {
		t.Fatalf("an honest builder must record that both sides disagree with the replay and not call it 'checked': %+v", ev)
	}
	if v, _ := VerifyFile(cp, root); states(v)["X1"] != "current" || v.Items[0].Result != "refuted" {
		t.Fatalf("the honest 'refuted' claim is true and must verify as current+refuted: %+v", v.Items)
	}
	// The forger rewrites the claim to say 'checked' with zero replay mismatches, and fixes every hash and the id.
	c := load(t, cp)
	f := c["evidence"].([]any)[0].(map[string]any)
	f["result"] = "checked"
	r := f["claim"].(map[string]any)["replay"].(map[string]any)
	r["left_mismatches"], r["right_mismatches"] = int64(0), int64(0)
	reseal(c)
	WriteJSON(cp, c)
	v, _ := VerifyFile(cp, root)
	if states(v)["X1"] != "invalid" || !strings.Contains(strings.Join(v.Items[0].Reasons, ";"), "replay") {
		t.Fatalf("forged coherent claim must be INVALID and say why: %+v", v.Items)
	}
}

func TestF01_ForgerKeepingHonestReplayButSayingCheckedIsInvalid(t *testing.T) {
	root, cp, _ := forgedPair(t)
	c := load(t, cp)
	c["evidence"].([]any)[0].(map[string]any)["result"] = "checked" // replay numbers left honest
	reseal(c)
	WriteJSON(cp, c)
	if v, _ := VerifyFile(cp, root); states(v)["X1"] != "invalid" {
		t.Fatalf("'checked' with replay mismatches must be invalid: %+v", v.Items)
	}
}

func TestF01_CertificateWithoutReplayIsUnverifiedNotCurrent(t *testing.T) {
	root, cp := mini(t)
	c := load(t, cp)
	delete(c["evidence"].([]any)[0].(map[string]any)["claim"].(map[string]any), "replay")
	reseal(c)
	WriteJSON(cp, c)
	v, _ := VerifyFile(cp, root)
	if states(v)["E1"] != "unverified" {
		t.Fatalf("an agreement claim without replay must be 'unverified': %+v", v.Items)
	}
}

func TestReplayCountsMissingAndExtraResults(t *testing.T) {
	cs := map[int64]core.Case{1: {ID: 1, Op: "add", A: "1", B: "1"}, 2: {ID: 2, Op: "add", A: "1", B: "2"}}
	good := map[int64]core.Line{1: {ID: 1, Ok: "2"}, 2: {ID: 2, Ok: "3"}}
	if Replay(cs, good) != 0 {
		t.Fatal("correct results must have zero mismatches")
	}
	bad := map[int64]core.Line{1: {ID: 1, Ok: "2"}, 9: {ID: 9, Ok: "0"}} // case 2 missing, id 9 unknown
	if Replay(cs, bad) != 2 {
		t.Fatalf("missing and extra results must both count, got %d", Replay(cs, bad))
	}
	_ = json.Marshal
}
