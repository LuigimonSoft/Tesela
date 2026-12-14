package cert

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

type vecFile struct {
	Vectors []struct {
		ID, Title, InputHex, Result, CanonicalHex, HashCert string
	} `json:"vectors"`
	HashVectors []struct {
		Domain, DataHex, Hash string
	} `json:"hash_vectors"`
}

func loadVectors(t testing.TB) vecFile {
	raw, err := os.ReadFile("../spec/axc1-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var f vecFile
	// field names in the file are snake_case; map them explicitly
	var tmp struct {
		Vectors []map[string]any `json:"vectors"`
		HV      []map[string]any `json:"hash_vectors"`
	}
	if err := json.Unmarshal(raw, &tmp); err != nil {
		t.Fatal(err)
	}
	for _, m := range tmp.Vectors {
		v := struct{ ID, Title, InputHex, Result, CanonicalHex, HashCert string }{}
		v.ID, _ = m["id"].(string)
		v.Title, _ = m["title"].(string)
		v.InputHex, _ = m["input_hex"].(string)
		v.Result, _ = m["result"].(string)
		v.CanonicalHex, _ = m["canonical_hex"].(string)
		v.HashCert, _ = m["hash_cert"].(string)
		f.Vectors = append(f.Vectors, v)
	}
	for _, m := range tmp.HV {
		h := struct{ Domain, DataHex, Hash string }{}
		h.Domain, _ = m["domain"].(string)
		h.DataHex, _ = m["data_hex"].(string)
		h.Hash, _ = m["hash"].(string)
		f.HashVectors = append(f.HashVectors, h)
	}
	return f
}

func TestAXC1ReferenceVectors(t *testing.T) {
	f := loadVectors(t)
	if len(f.Vectors) < 50 {
		t.Fatalf("vector file looks truncated: %d", len(f.Vectors))
	}
	for _, v := range f.Vectors {
		in, _ := hex.DecodeString(v.InputHex)
		got, err := CanonicalJSON(in)
		switch v.Result {
		case "ok":
			if err != nil {
				t.Errorf("%s (%s): unexpectedly rejected: %v", v.ID, v.Title, err)
				continue
			}
			if hex.EncodeToString(got) != v.CanonicalHex {
				t.Errorf("%s (%s): canonical bytes differ\n got %q\nwant %q", v.ID, v.Title, got, mustHex(v.CanonicalHex))
			}
			if h := Hash("cert", got); h != v.HashCert {
				t.Errorf("%s: hash %s != %s", v.ID, h, v.HashCert)
			}
		case "reject":
			if err == nil {
				t.Errorf("%s (%s): accepted, must be rejected; got %q", v.ID, v.Title, got)
			}
		}
	}
	for _, h := range f.HashVectors {
		data, _ := hex.DecodeString(h.DataHex)
		if got := Hash(h.Domain, data); got != h.Hash {
			t.Errorf("hash vector (%s,%s): %s != %s", h.Domain, h.DataHex, got, h.Hash)
		}
	}
}

func mustHex(s string) []byte { b, _ := hex.DecodeString(s); return b }

// The previous implementation delegated to encoding/json. These are the properties it violated.
func TestAXC1RegressionAgainstEncodingJSONQuirks(t *testing.T) {
	a, err := Canonical(map[string]any{"k": "\u2028"})
	if err != nil || string(a) != "{\"k\":\"\u2028\"}" {
		t.Fatalf("U+2028 must be raw: %q err=%v", a, err)
	}
	if _, err := Canonical(map[string]any{"k": "\xff"}); err == nil {
		t.Fatal("invalid UTF-8 must be rejected, not replaced with U+FFFD")
	}
	if _, err := Canonical(map[string]any{"k": "\xff\xfe"}); err == nil {
		t.Fatal("two different invalid strings must not collapse into one hash")
	}
}

func FuzzAXC1ParseNeverPanics(f *testing.F) {
	for _, v := range loadVectors(f).Vectors {
		in, _ := hex.DecodeString(v.InputHex)
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		out, err := CanonicalJSON(in)
		if err != nil {
			return
		}
		// idempotence: canonical output must itself be accepted and be a fixed point
		again, err := CanonicalJSON(out)
		if err != nil || string(again) != string(out) {
			t.Fatalf("not idempotent: %q -> %q (%v)", out, again, err)
		}
	})
}
