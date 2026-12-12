package cert

import (
	"encoding/json"
	"os"
	"sort"
)

// Structural patch (axc-patch/1). Nodes are addressed by lineage id, never by text position.
type Patch struct {
	Format string `json:"patch"` // "axc-patch/1"
	ID     string `json:"id"`
	Base   string `json:"base"` // hash of the graph state the patch applies to
	Author string `json:"author"`
	Ops    []struct {
		Op   string `json:"op"`
		Node string `json:"node"`
		With string `json:"with,omitempty"`
	} `json:"ops"`
	Preconditions []struct {
		Kind string `json:"kind"` // node_hash | contract_unchanged | evidence_current
		Node string `json:"node"`
		Hash string `json:"hash,omitempty"`
	} `json:"preconditions"`
	Reads     []string `json:"reads"`
	Writes    []string `json:"writes"`
	Contracts []string `json:"contracts_affected"`
}

func LoadPatch(path string) (Patch, error) {
	var p Patch
	b, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(b, &p)
}

type PatchVerdict struct {
	Class       string   `json:"class"` // independent | order_dependent | conflict | needs_rebase
	WriteWrite  []string `json:"write_write,omitempty"`
	WriteRead   []string `json:"a_writes_b_reads,omitempty"`
	ReadWrite   []string `json:"b_writes_a_reads,omitempty"`
	SharedContr []string `json:"shared_contracts,omitempty"`
	Merge       string   `json:"merge"`
}

func inter(a, b []string) []string {
	m := map[string]bool{}
	for _, x := range a {
		m[x] = true
	}
	var out []string
	for _, y := range b {
		if m[y] {
			out = append(out, y)
		}
	}
	sort.Strings(out)
	return out
}

// CheckPair classifies two patches. Independence of read/write sets never replaces re-verification:
// every merge, whatever its class, must enter the integration queue and pass the verifier.
func CheckPair(a, b Patch) PatchVerdict {
	v := PatchVerdict{}
	if a.Base != b.Base {
		v.Class, v.Merge = "needs_rebase", "rebase one patch onto the other's result, then re-run the check"
		return v
	}
	v.WriteWrite = inter(a.Writes, b.Writes)
	v.WriteRead = inter(a.Writes, b.Reads)
	v.ReadWrite = inter(b.Writes, a.Reads)
	v.SharedContr = inter(a.Contracts, b.Contracts)
	switch {
	case len(v.WriteWrite) > 0:
		v.Class, v.Merge = "conflict", "reject automatic merge; a human or the Specification Authority must decide"
	case len(v.WriteRead)+len(v.ReadWrite) > 0:
		v.Class, v.Merge = "order_dependent", "serialize in the integration queue; second patch re-verified against the first's result"
	case len(v.SharedContr) > 0:
		v.Class, v.Merge = "order_dependent", "disjoint nodes but shared contracts: serialize and re-verify those contracts"
	default:
		v.Class, v.Merge = "independent", "may merge in parallel; merged graph still enters the integration queue for full verification"
	}
	return v
}
