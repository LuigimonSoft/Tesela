// tcore: Núcleo 0.1 arithmetic, test bank, differential comparison, evidence and patch tools.
package main

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"

	"tesela/core01/cert"
	"tesela/core01/core"
)

func die(code int, f string, a ...any) { fmt.Fprintf(os.Stderr, "tcore: "+f+"\n", a...); os.Exit(code) }
func must(err error) {
	if err != nil {
		die(2, "%v", err)
	}
}

func createOut(path string) (*os.File, *bufio.Writer) {
	if path == "" || path == "-" {
		return os.Stdout, bufio.NewWriter(os.Stdout)
	}
	f, err := os.Create(path)
	must(err)
	return f, bufio.NewWriter(f)
}

func usage() {
	fmt.Fprint(os.Stderr, `usage: tcore <command> [flags]
  gen          -seed N -n N [-out f]                  generate cases (JSONL), deterministic
  eval         -engine NAME [-in f] [-out f]          evaluate cases with an engine (spec, machine, M01..M13)
  diff         -cases f -left f -right f [-ln -rn -out cx.jsonl -max-cx N]   exit 1 on any divergence
  killers      -cases f [-per N] -out prefix           permanent counterexample corpus from the mutation matrix
  mutate       -cases f [-out matrix.json]            detection matrix of the test bank
  evidence     -root dir -cases rel -spec rel -machine rel [-oracle rel] -seed S -n N -env-kind K -out f
  canon        [-in f|-] [-hash domain]               axc/1 strict decode + canonical bytes (or hash); exit 1 on reject
  cross-evidence -root dir -config cfg.json -env-kind K -out f   certificate for a cross-implementation check
  verify-cert  -root dir cert.json                    compute validity; exit 1 unless all evidence is current
  patch-check  a.json b.json                          classify a pair of structural patches
  engines                                             list engines
`)
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	switch cmd {
	case "gen":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		seed := fs.String("seed", "42", "uint64 seed")
		n := fs.Int("n", 1500, "cases per (op, random stratum)")
		out := fs.String("out", "-", "output file")
		fs.Parse(args)
		s, err := strconv.ParseUint(*seed, 10, 64)
		must(err)
		f, w := createOut(*out)
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		core.Generate(s, *n, func(c core.Case) { must(enc.Encode(c)) })
		must(w.Flush())
		must(f.Close())
	case "eval":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		name := fs.String("engine", "spec", "engine")
		in := fs.String("in", "", "cases file")
		out := fs.String("out", "-", "output file")
		fs.Parse(args)
		e, ok := core.Engines()[*name]
		if !ok {
			die(2, "unknown engine %q", *name)
		}
		cases, err := core.ReadCases(*in)
		must(err)
		f, w := createOut(*out)
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		for _, c := range cases {
			r := core.EvalCase(e, c)
			must(enc.Encode(core.Line{ID: c.ID, Ok: r.Ok, Err: r.Err}))
		}
		must(w.Flush())
		must(f.Close())
	case "diff":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		cf := fs.String("cases", "", "cases file")
		lf := fs.String("left", "", "left results")
		rf := fs.String("right", "", "right results")
		ln := fs.String("ln", "left", "left name")
		rn := fs.String("rn", "right", "right name")
		out := fs.String("out", "", "counterexamples JSONL")
		maxcx := fs.Int("max-cx", 50, "max counterexamples written")
		fs.Parse(args)
		cases, err := core.ReadCases(*cf)
		must(err)
		cm := map[int64]core.Case{}
		for _, c := range cases {
			cm[c.ID] = c
		}
		l, err := core.ReadResults(*lf)
		must(err)
		r, err := core.ReadResults(*rf)
		must(err)
		s, cx := core.CompareResults(cm, l, r, *ln, *rn, *maxcx)
		b, _ := json.Marshal(s)
		fmt.Println(string(b))
		if *out != "" {
			f, w := createOut(*out)
			enc := json.NewEncoder(w)
			enc.SetEscapeHTML(false)
			for i := range cx {
				cx[i].Replay = fmt.Sprintf(`printf '%%s\n' '%s' | tcore eval -engine %s`, mustJSON(cx[i].Input), *rn)
				must(enc.Encode(cx[i]))
			}
			must(w.Flush())
			must(f.Close())
		}
		if s.Divergences > 0 {
			os.Exit(1)
		}
	case "mutate":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		cf := fs.String("cases", "", "cases file")
		out := fs.String("out", "", "matrix JSON")
		fs.Parse(args)
		cases, err := core.ReadCases(*cf)
		must(err)
		m := core.Mutate(cases)
		strata := make([]string, 0, len(m.Strata))
		for s := range m.Strata {
			strata = append(strata, s)
		}
		sort.Strings(strata)
		fmt.Printf("cases=%d strata:", m.Cases)
		for _, s := range strata {
			fmt.Printf(" %s=%d", s, m.Strata[s])
		}
		fmt.Printf("\n%-4s %7s  %-28s %s\n", "id", "killed", "killed-by-stratum", "mutation")
		surv := 0
		for _, r := range m.Rows {
			st := ""
			for _, s := range strata {
				if k := r.ByStratum[s]; k > 0 {
					st += fmt.Sprintf("%s:%d ", s, k)
				}
			}
			flagS := ""
			if r.Survived {
				flagS, surv = "  <-- SURVIVED", surv+1
			}
			fmt.Printf("%-4s %7d  %-28s %s%s\n", r.ID, r.Killed, st, r.Desc, flagS)
		}
		if *out != "" {
			must(cert.WriteJSON(*out, m))
		}
		if surv > 0 {
			os.Exit(3)
		}
	case "killers":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		cf := fs.String("cases", "", "cases file")
		per := fs.Int("per", 5, "killing cases kept per (mutant, stratum)")
		prefix := fs.String("out", "", "output prefix, writes <p>.cases.jsonl <p>.expected.jsonl <p>.index.json")
		fs.Parse(args)
		cases, err := core.ReadCases(*cf)
		must(err)
		ks := core.Killers(cases, *per)
		cfh, cw := createOut(*prefix + ".cases.jsonl")
		efh, ew := createOut(*prefix + ".expected.jsonl")
		ce, ee := json.NewEncoder(cw), json.NewEncoder(ew)
		ce.SetEscapeHTML(false)
		ee.SetEscapeHTML(false)
		index := []any{}
		for _, k := range ks {
			r := core.EvalCase(core.Spec, k.Case)
			must(ce.Encode(k.Case))
			must(ee.Encode(core.Line{ID: k.Case.ID, Ok: r.Ok, Err: r.Err}))
			index = append(index, map[string]any{"id": k.Case.ID, "kills": k.Kills})
		}
		must(cw.Flush())
		must(ew.Flush())
		must(cfh.Close())
		must(efh.Close())
		must(cert.WriteJSON(*prefix+".index.json", index))
		fmt.Printf("%d permanent counterexample cases\n", len(ks))
	case "evidence":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		root := fs.String("root", ".", "project root")
		cases := fs.String("cases", "", "cases (relative to root)")
		spec := fs.String("spec", "", "spec results (relative)")
		mach := fs.String("machine", "", "machine results (relative)")
		orc := fs.String("oracle", "", "oracle results (relative)")
		seed := fs.String("seed", "42", "seed")
		n := fs.Int("n", 1500, "n")
		kind := fs.String("env-kind", "unknown", "native|virtualized|emulated|not_executed|unknown (declared, not attested)")
		out := fs.String("out", "", "output")
		fs.Parse(args)
		res := map[string]string{"spec": *spec, "machine": *mach}
		if *orc != "" {
			res["oracle_py"] = *orc
		}
		b, err := cert.BuildEvidence(cert.BuildOpts{Root: *root, Cases: *cases, Seed: *seed, EnvKind: *kind, N: *n, Results: res})
		must(err)
		must(cert.WriteJSON(*out, b))
		fmt.Println("wrote", *out, "id", b["id"])
	case "canon":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		in := fs.String("in", "-", "JSON file, or - for stdin")
		dom := fs.String("hash", "", "if set, print H(domain, canonical bytes) instead of the bytes")
		fs.Parse(args)
		var raw []byte
		var err error
		if *in == "-" {
			raw, err = io.ReadAll(os.Stdin)
		} else {
			raw, err = os.ReadFile(*in)
		}
		must(err)
		out, err := cert.CanonicalJSON(raw)
		if err != nil {
			fmt.Fprintln(os.Stderr, "REJECT", cert.RejectReason(err), err)
			os.Exit(1)
		}
		if *dom != "" {
			fmt.Println(cert.Hash(*dom, out))
		} else {
			os.Stdout.Write(out)
		}
	case "canon-batch": // one hex-encoded JSON text per line -> "ok <hex>" or "reject <reason>"; used by spec/diff_fuzz.py
		sc := bufio.NewScanner(os.Stdin)
		sc.Buffer(make([]byte, 1<<20), 1<<26)
		w := bufio.NewWriter(os.Stdout)
		for sc.Scan() {
			raw, err := hex.DecodeString(sc.Text())
			if err != nil {
				die(2, "bad hex line")
			}
			out, err := cert.CanonicalJSON(raw)
			if err != nil {
				fmt.Fprintln(w, "reject", cert.RejectReason(err))
			} else {
				fmt.Fprintln(w, "ok", hex.EncodeToString(out))
			}
		}
		must(w.Flush())
	case "cross-evidence":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		root := fs.String("root", ".", "project root")
		cfg := fs.String("config", "", "JSON file: {cases:{role:path}, results:{role:path}, pairs:[{id,property,cases,left,right,scope}], implementer:{...}}")
		kind := fs.String("env-kind", "unknown", "declared execution kind")
		out := fs.String("out", "", "output")
		fs.Parse(args)
		raw, err := os.ReadFile(*cfg)
		must(err)
		var c struct {
			Cases, Results map[string]string
			Pairs          []cert.CrossPair
			Implementer    map[string]any
		}
		must(json.Unmarshal(raw, &c))
		b, err := cert.BuildCross(cert.CrossOpts{Root: *root, EnvKind: *kind, Implementer: c.Implementer, Cases: c.Cases, Results: c.Results, Pairs: c.Pairs})
		must(err)
		must(cert.WriteJSON(*out, b))
		fmt.Println("wrote", *out, "id", b["id"])
	case "verify-cert":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		root := fs.String("root", ".", "project root")
		fs.Parse(args)
		if fs.NArg() != 1 {
			usage()
		}
		v, err := cert.VerifyFile(fs.Arg(0), *root)
		must(err)
		b, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(b))
		if !v.AllOK {
			os.Exit(1)
		}
	case "patch-check":
		if len(args) != 2 {
			usage()
		}
		a, err := cert.LoadPatch(args[0])
		must(err)
		b, err := cert.LoadPatch(args[1])
		must(err)
		v := cert.CheckPair(a, b)
		o, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(o))
	case "engines":
		names := []string{}
		for n := range core.Engines() {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Printf("%-8s %s\n", n, core.Engines()[n].Desc)
		}
	default:
		usage()
	}
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
