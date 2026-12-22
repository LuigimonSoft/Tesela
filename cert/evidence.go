package cert

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"tesela/core01/core"
)

type BuildOpts struct {
	Root, Cases, Seed, EnvKind string
	N                          int
	Results                    map[string]string // name -> relative path; first is "left" reference ("spec")
}

func sh(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func DetectEnv(kind string) map[string]any {
	cpu, osv := "unknown", "unknown"
	switch runtime.GOOS {
	case "darwin":
		cpu = sh("sysctl", "-n", "machdep.cpu.brand_string")
		osv = "macOS " + sh("sw_vers", "-productVersion")
	case "linux":
		if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if strings.HasPrefix(l, "model name") {
					cpu = strings.TrimSpace(l[strings.Index(l, ":")+1:])
					break
				}
			}
		}
		osv = sh("uname", "-sr")
	}
	if kind == "" {
		kind = "unknown"
	}
	return map[string]any{
		"kind": kind, "kind_attested": false, // declared by the operator, not attested by hardware
		"host_cpu": cpu, "os": osv, "goos": runtime.GOOS, "goarch": runtime.GOARCH,
		"hypervisor": nil,
		"dit":        "not_applicable", // functional arithmetic evidence; no timing claim is made
	}
}

func relInput(root, role, rel string) (map[string]any, error) {
	h, err := HashFile("file", filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	return map[string]any{"role": role, "path": rel, "hash": h}, nil
}

func BuildEvidence(o BuildOpts) (map[string]any, error) {
	manifest, srcFiles, err := SourceInventory(o.Root)
	if err != nil {
		return nil, err
	}
	specPin, vecPin, err := SpecPins(o.Root)
	if err != nil {
		return nil, err
	}
	genHash, err := HashFile("file", filepath.Join(o.Root, "core", "gen.go"))
	if err != nil {
		return nil, err
	}
	exe, _ := os.Executable()
	verifier := "unknown"
	if h, err := HashFile("file", exe); err == nil {
		verifier = "tcore@" + h
	}
	cases, err := core.ReadCases(filepath.Join(o.Root, filepath.FromSlash(o.Cases)))
	if err != nil {
		return nil, err
	}
	casesIn, err := relInput(o.Root, "cases", o.Cases)
	if err != nil {
		return nil, err
	}
	casesIn["count"] = len(cases)
	inputs := []any{casesIn}
	order := []string{"spec", "machine", "oracle_py"}
	loaded := map[string]map[int64]core.Line{}
	for _, name := range order {
		rel, ok := o.Results[name]
		if !ok {
			continue
		}
		in, err := relInput(o.Root, "results_"+name, rel)
		if err != nil {
			return nil, err
		}
		m, err := core.ReadResults(filepath.Join(o.Root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		in["count"] = len(m)
		inputs = append(inputs, in)
		loaded[name] = m
	}
	cmap := map[int64]core.Case{}
	for _, c := range cases {
		cmap[c.ID] = c
	}

	var evs []any
	diffEv := func(id, l, r, scope string) {
		if loaded[l] == nil || loaded[r] == nil {
			return
		}
		s, _ := core.CompareResults(cmap, loaded[l], loaded[r], l, r, 0)
		rep, repOK := replayClaim(cmap, loaded[l], loaded[r])
		res := "checked"
		if s.Divergences > 0 || !repOK {
			res = "refuted"
		}
		evs = append(evs, map[string]any{
			"id": id, "property": "arith.agree:" + l + "~" + r, "level": "host-impl", "result": res,
			"method": "differential", "scope": scope, "left": "results_" + l, "right": "results_" + r,
			"claim": map[string]any{"compared": s.Compared, "divergences": s.Divergences, "replay": rep},
		})
	}
	diffEv("E1", "spec", "machine", "two independent engines in one codebase (big.Int vs int64+bits); same author")
	diffEv("E2", "spec", "oracle_py", "cross-language oracle (Python ints); same author, NOT independent of this implementation's design")

	mm := core.Mutate(cases)
	var rows []any
	var surv []any
	for _, r := range mm.Rows {
		rows = append(rows, map[string]any{"id": r.ID, "killed": r.Killed})
		if r.Survived {
			surv = append(surv, r.ID)
		}
	}
	res := "checked"
	if len(surv) > 0 {
		res = "refuted"
	}
	if surv == nil {
		surv = []any{}
	}
	evs = append(evs, map[string]any{
		"id": "E3", "property": "bank.kills_all_mutants", "level": "host-impl", "result": res,
		"method": "mutation", "scope": "13 hand-written mutants of the machine engine vs the spec engine",
		"claim": map[string]any{"mutants": rows, "survivors": surv}, "inputs_used": []any{"cases"},
	})
	evs = append(evs, map[string]any{
		"id": "E4", "property": "arith.representability_proof", "level": "host-impl", "result": "unknown",
		"method": "none", "scope": "no formal proof attempted; evidence above is experimental only",
	})

	body := map[string]any{
		"enc": Enc, "enc_rev": EncRev, "enc_spec": specPin, "enc_vectors": vecPin, "hash_alg": "sha256", "kind": "evidence-bundle",
		"subject": map[string]any{
			"kind": "host-impl", "impl_id": "tesela-core01", "language": runtime.Version(),
			"source_manifest": manifest, "source_files": srcFiles, "semantics": "core-0.1-arith@draft-0", "lineage": nil,
		},
		"toolchain":     map[string]any{"compiler": runtime.Version() + " " + runtime.GOOS + "/" + runtime.GOARCH, "verifier": verifier},
		"execution_env": DetectEnv(o.EnvKind),
		"generator":     map[string]any{"name": "tcore-strata/1", "seed": o.Seed, "n_per_stratum": o.N, "source": genHash},
		"inputs":        inputs,
		"deps":          []any{},
		"assumptions": []any{
			map[string]any{"id": "A1", "kind": "host-language", "what": "Go integer division truncates toward zero (language spec); the machine engine relies on it"},
			map[string]any{"id": "A2", "kind": "interpretation", "what": "literal grammar, error priority and wire format as in docs/ISSUES.md I-001..I-004 (spec was silent)"},
		},
		"evidence": evs,
		"pending_obligations": []any{
			"independent cross-check against the AXIOM implementation (exchange of case files, not seeds)",
			"execution on macOS arm64 (Apple M4) with byte-identical result files",
			"formal proof of representability checks (SMT) once AXIR exists",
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

func WriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
