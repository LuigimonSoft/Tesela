#!/usr/bin/env python3
"""Independent adversarial battery for AXIOM 0.2.1 ("Semantic Integrity Release", RFC 0005).

RULES OF THIS BATTERY (frozen; see battery/FROZEN.sha256):
  1. Expectations are derived from the text of RFC 0005 and from the Tesela specification, NOT from AXIOM's code.
  2. If AXIOM's interface differs from the assumptions in INTERFACE below, adapt ONLY the extractor functions
     (cli/wire/run/graph). NEVER edit an expectation. Any edit to this file after freezing is visible in the hash.
  3. SKIP means 'the interface needed to test this was not found'; it is never a pass.
usage: axiom_021_adversarial.py --axiom BIN [--tcore BIN] [--root DIR] [--print-cmd "{bin} print {file}"] [--full] [--list]
"""
import argparse, itertools, json, os, subprocess, sys, tempfile, time

VERSION = "1"
HERE = os.path.dirname(os.path.abspath(__file__))
INTERFACE = """Assumed interface (AXIOM 0.2.0 names; adapt extractors only):
  cli : `axiom <add|sub|mul|div> A B`            -> stdout {"ok":"V"} | {"error":"CODE"}; nonzero exit / stderr on bad input
  wire: `axiom wire`, stdin TSV of hex(op) hex(a) hex(b) -> stdout `ok\\tV` | `err\\tCODE`
  run : `axiom run FILE.axm --a A --b B`          -> stdout {"ok":"V"} | {"error":"CODE"}; stderr CODE + exit 2 on bad literal
  graph: `axiom graph FILE.axm`                    -> JSON; hash fields named in RFC 0005 (structural_hash, normalized_hash) searched recursively
  print: optional, --print-cmd template            -> canonical text on stdout"""

T = []  # registry: (id, rfc_ref, expectation, fn)
def test(id_, ref, expectation):
    def deco(fn): T.append((id_, ref, expectation, fn)); return fn
    return deco

# ---------------------------------------------------------------- plumbing
AX = TC = ROOT = PRINT = None; FULL = False
def sh(args, inp=None, timeout=120):
    try:
        p = subprocess.run(args, input=inp, capture_output=True, timeout=timeout)
        return p.returncode, p.stdout.decode("utf-8", "replace"), p.stderr.decode("utf-8", "replace")
    except subprocess.TimeoutExpired:
        return 124, "", "TIMEOUT"
def hx(s): return s.encode("utf-8", "surrogatepass").hex()
def tmpfile(text, suffix=".axm"):
    f = tempfile.NamedTemporaryFile("w", suffix=suffix, delete=False, encoding="utf-8", newline=""); f.write(text); f.close(); return f.name

def spec_eval(cases):
    """Reference semantics = Tesela spec engine (tcore eval -engine spec)."""
    p = tmpfile("".join(json.dumps(c) + "\n" for c in cases), ".jsonl")
    rc, out, err = sh([TC, "eval", "-engine", "spec", "-in", p]); os.unlink(p)
    if rc != 0: raise RuntimeError("tcore failed: " + err)
    return {json.loads(l)["id"]: json.loads(l) for l in out.splitlines()}

def wire_many(triples):
    inp = "".join(f"{hx(o)}\t{hx(a)}\t{hx(b)}\n" for o, a, b in triples)
    rc, out, err = sh([AX, "wire"], inp.encode())
    return rc, out.splitlines(), err

def norm_code(s):
    s = s.strip().strip('"').lower()
    return {"division_by_zero": "div_zero"}.get(s, s)

def parse_result_text(out, err, rc):
    """Normalise any entry point's outcome to ('ok',v) | ('arith',code) | ('lit',code) | ('reject',None)."""
    out = out.strip()
    if out.startswith("{"):
        try:
            j = json.loads(out)
            if "ok" in j: return ("ok", j["ok"])
            if "error" in j: return ("arith", norm_code(j["error"]))
        except ValueError: pass
    first = out.split("\t")
    if first[0] == "ok" and len(first) > 1: return ("ok", first[1])
    if first[0] == "err" and len(first) > 1:
        c = norm_code(first[1]); return ("lit", c) if c in ("bad_literal", "out_of_range") else ("arith", c)
    e = norm_code(err.splitlines()[-1] if err.strip() else "")
    if e in ("bad_literal", "out_of_range"): return ("lit", e)
    return ("reject", None)

def spec_outcome(line):
    if "ok" in line: return ("ok", line["ok"])
    c = line["err"]; return ("lit", c) if c in ("bad_literal", "out_of_range") else ("arith", c)

SRC = "unit {name} input a:I64 b:I64 output Result<I64,ArithmeticError> effects {{}} return checked.{op} {x} {y} end"
def src(name="addition", op="add", x="a", y="b"): return SRC.format(name=name, op=op, x=x, y=y)
def cli(op, a, b): return parse_result_text(*(lambda r: (r[1], r[2], r[0]))(sh([AX, op, a, b])))
_runfiles = {}
def run_axm(op, a, b, text=None):
    key = (op, text)
    if key not in _runfiles: _runfiles[key] = tmpfile(text or src(op=op))
    return parse_result_text(*(lambda r: (r[1], r[2], r[0]))(sh([AX, "run", _runfiles[key], "--a", a, "--b", b])))

def graph_json(text):
    p = tmpfile(text)
    try:
        rc, out, err = sh([AX, "graph", p])
        if rc != 0: return None, "REJECT"
        try: return json.loads(out), "ok"
        except ValueError: return None, "NOTJSON"
    finally: os.unlink(p)
def find_key(o, k):
    if isinstance(o, dict):
        if k in o: return o[k]
        for v in o.values():
            r = find_key(v, k)
            if r is not None: return r
    elif isinstance(o, list):
        for v in o:
            r = find_key(v, k)
            if r is not None: return r
def hashes(text):
    j, st = graph_json(text)
    if j is None: return None, st
    s, n = find_key(j, "structural_hash"), find_key(j, "normalized_hash")
    return ({"structural": s, "normalized": n} if s and n else None), ("ok" if s and n else "NOHASH")

def literals():
    rows = [json.loads(l) for l in open(os.path.join(ROOT, "results", "cases.jsonl"), encoding="utf-8")]
    P = [r["a"] for r in rows if r.get("s") == "P"]
    R = [r["a"] for r in rows if r.get("s") == "R"][:300]
    V = [r["a"] for r in rows if r.get("s") == "V"][:300]
    return list(dict.fromkeys(P + R + V))

class Skip(Exception): pass
def verdict(bad, total, examples): return ("PASS" if not bad else "FAIL", f"{bad} of {total} mismatches" + (f"; first: {examples[:4]}" if bad else ""))

# ---------------------------------------------------------------- R1: ONE literal grammar everywhere (RFC 0005 §1)
@test("R1.wire", "§1 gramática única", "wire must equal the Tesela spec for every literal (value or error code)")
def _():
    ls = literals(); sp = spec_eval([{"id": i + 1, "op": "parse", "a": a} for i, a in enumerate(ls)])
    rc, out, err = wire_many([("parse", a, "") for a in ls])
    if len(out) != len(ls): return "FAIL", f"wire returned {len(out)} lines for {len(ls)} inputs (rc={rc}) {err[:100]}"
    bad = [(ls[i], out[i]) for i in range(len(ls)) if parse_result_text(out[i], "", 0) != spec_outcome(sp[i + 1])]
    return verdict(len(bad), len(ls), bad)
@test("R1.cli", "§1 'sin excepciones silenciosas para la CLI heredada'", "the CLI must accept exactly the literals wire accepts, with the same value")
def _():
    ls = [a for a in literals() if "\x00" not in a]; sp = spec_eval([{"id": i + 1, "op": "parse", "a": a} for i, a in enumerate(ls)])
    bad = []
    for i, a in enumerate(ls):
        got = cli("sub", a, "0"); want = spec_outcome(sp[i + 1])
        if (got[0] == "ok") != (want[0] == "ok") or (got[0] == "ok" and got[1] != want[1]): bad.append((a, got, want))
    return verdict(len(bad), len(ls), bad)
@test("R1.run", "§1", "`run` must accept exactly the literals wire accepts, with the same value and the same error code")
def _():
    ls = [a for a in literals() if "\x00" not in a]; sp = spec_eval([{"id": i + 1, "op": "parse", "a": a} for i, a in enumerate(ls)])
    bad = []
    for i, a in enumerate(ls):
        got = run_axm("sub", a, "0"); want = spec_outcome(sp[i + 1])
        if got != want: bad.append((a, got, want))
    return verdict(len(bad), len(ls), bad)

# ---------------------------------------------------------------- R2: error priority is part of the contract (RFC 0005 §1)
OPS = ["valid", "bad", "oor", "bad2"]
VAL = {"valid": "5", "bad": "01", "oor": "9223372036854775808", "bad2": "x"}
def prio_cases():
    cs = []
    for op in ["add", "div"]:
        for x, y in itertools.product(OPS, OPS): cs.append({"id": len(cs) + 1, "op": op, "a": VAL[x], "b": VAL[y]})
    cs += [{"id": len(cs) + 1, "op": "div", "a": "0", "b": "x"}, {"id": len(cs) + 2, "op": "div", "a": "x", "b": "0"},
           {"id": len(cs) + 3, "op": "div", "a": "-9223372036854775808", "b": "-1"}, {"id": len(cs) + 4, "op": "div", "a": "0", "b": "0"}]
    for i, c in enumerate(cs): c["id"] = i + 1
    return cs
@test("R2.wire", "§1 'prioridad de errores ... contrato verificable'", "operand a's literal error first, then b's, then arithmetic; grammar error before range error")
def _():
    cs = prio_cases(); sp = spec_eval(cs); rc, out, err = wire_many([(c["op"], c["a"], c["b"]) for c in cs])
    if len(out) != len(cs): return "FAIL", f"{len(out)} lines for {len(cs)} inputs"
    bad = [(cs[i]["op"], cs[i]["a"], cs[i]["b"], out[i]) for i in range(len(cs)) if parse_result_text(out[i], "", 0) != spec_outcome(sp[cs[i]["id"]])]
    return verdict(len(bad), len(cs), bad)
@test("R2.run", "§1", "`run` must apply the same priority as wire")
def _():
    cs = prio_cases(); sp = spec_eval(cs); bad = []
    for c in cs:
        got = run_axm(c["op"], c["a"], c["b"], src(op=c["op"]))
        if got != spec_outcome(sp[c["id"]]): bad.append((c["op"], c["a"], c["b"], got))
    return verdict(len(bad), len(cs), bad)

# ---------------------------------------------------------------- R3: transport hex must be non-malleable (RFC 0005 §5 'hexadecimal')
def rejected_transport(raw_lines):
    rc, out, err = sh([AX, "wire"], raw_lines.encode())
    text = (out + err).lower()
    return rc != 0 or any(w in text for w in ("hex", "protocol", "malformed", "invalid"))
HEX_BAD = {"plus-prefix": "{p}\t+1\t".format(p=hx("parse")), "odd-length": "{p}\t3\t".format(p=hx("parse")),
           "non-hex": "{p}\tzz\t".format(p=hx("parse")), "0x-prefix": "{p}\t0x31\t".format(p=hx("parse")),
           "inner-space": "{p}\t3 1\t".format(p=hx("parse")), "two-fields": "{p}\t31".format(p=hx("parse")),
           "four-fields": "{p}\t31\t\t00".format(p=hx("parse"))}
for _n, _l in HEX_BAD.items():
    def _mk(l):
        def f(): return ("PASS", "rejected") if rejected_transport(l + "\n") else ("FAIL", "malformed transport line was processed as a valid request")
        return f
    test(f"R3.hex.{_n}", "§5 pruebas adversarias sobre hexadecimal", "exactly one encoding per byte string; a malformed transport line must be rejected (nonzero exit or an explicit protocol/hex error)")(_mk(_l))
@test("R3.hex.control", "§5", "control: a well-formed line must still work")
def _():
    rc, out, err = wire_many([("parse", "42", "")]); return ("PASS", "") if rc == 0 and out == ["ok\t42"] else ("FAIL", f"rc={rc} out={out}")
@test("R3.empty-op", "§5", "an EMPTY operation is valid hex (zero bytes) and must yield the defined result bad_op, not a transport failure and not an arithmetic result")
def _():
    rc, out, err = wire_many([("", "31", "")]); return ("PASS", "") if out and out[0].strip().lower() in ("err\tbad_op",) else ("FAIL", f"rc={rc} out={out}")
@test("R3.hex.uppercase", "§5", "OBSERVATION ONLY: uppercase hex digits; RFC 0005 does not say. AXIOM must document its choice.")
def _():
    rc, out, err = sh([AX, "wire"], f"{hx('parse')}\t{hx('42').upper()}\t\n".encode()); return "INFO", f"uppercase hex -> rc={rc} out={out.strip()!r}"

# ---------------------------------------------------------------- R4: batch must not silently skip a malformed line
@test("R4.batch", "§5 consistencia entre interfaces", "a malformed line in the middle must never be silently skipped nor produce an arithmetic result: nonzero exit, or one explicit error line keeping alignment")
def _():
    good = lambda a: f"{hx('parse')}\t{hx(a)}\t\n"
    rc, out, err = sh([AX, "wire"], (good("1") + "garbage-line\n" + good("3")).encode()); lines = out.splitlines()
    aligned = len(lines) == 3 and lines[1].startswith("err") and "ok" not in lines[1].split("\t")[0]
    return ("PASS", f"rc={rc}") if rc != 0 or aligned else ("FAIL", f"rc={rc} out={lines}")

# ---------------------------------------------------------------- R5: identity (RFC 0005 §2)
def need(text):
    h, st = hashes(text)
    if h is None: raise Skip(f"graph output has no structural_hash/normalized_hash ({st}); interface for RFC 0005 §2 not found")
    return h
@test("R5.commutative.add", "§2 normalización conmutativa", "normalized_hash(add a b) == normalized_hash(add b a)")
def _(): a, b = need(src(x="a", y="b")), need(src(x="b", y="a")); return ("PASS", "") if a["normalized"] == b["normalized"] else ("FAIL", "differ")
@test("R5.commutative.mul", "§2", "normalized_hash(mul a b) == normalized_hash(mul b a)")
def _(): a, b = need(src(op="mul", x="a", y="b")), need(src(op="mul", x="b", y="a")); return ("PASS", "") if a["normalized"] == b["normalized"] else ("FAIL", "differ")
@test("R5.noncommutative.sub", "§2 'solo cuando preserve valores'", "normalized_hash(sub a b) != normalized_hash(sub b a): sub is NOT commutative (a-b != b-a)")
def _(): a, b = need(src(op="sub", x="a", y="b")), need(src(op="sub", x="b", y="a")); return ("PASS", "") if a["normalized"] != b["normalized"] else ("FAIL", "sub operands were collapsed")
@test("R5.noncommutative.div", "§2", "normalized_hash(div a b) != normalized_hash(div b a)")
def _(): a, b = need(src(op="div", x="a", y="b")), need(src(op="div", x="b", y="a")); return ("PASS", "") if a["normalized"] != b["normalized"] else ("FAIL", "div operands were collapsed")
@test("R5.structural.is-structural", "§2 structural_hash", "structural_hash(add a b) != structural_hash(add b a): structural identity must not normalise")
def _(): a, b = need(src(x="a", y="b")), need(src(x="b", y="a")); return ("PASS", "") if a["structural"] != b["structural"] else ("FAIL", "structural hash is not structural")
@test("R5.ops-distinct", "§2", "add, sub, mul, div over (a, b) have four pairwise-distinct normalized hashes")
def _():
    hs = [need(src(op=o))["normalized"] for o in ("add", "sub", "mul", "div")]; return ("PASS", "") if len(set(hs)) == 4 else ("FAIL", "operations collapsed")
@test("R5.operands-distinct", "§2", "add a a and add a b are different programs and must have different normalized hashes")
def _(): a, b = need(src(x="a", y="a")), need(src(x="a", y="b")); return ("PASS", "") if a["normalized"] != b["normalized"] else ("FAIL", "collapsed")
@test("R5.deterministic", "§2", "hashes are identical across 20 runs")
def _(): hs = {json.dumps(need(src()), sort_keys=True) for _ in range(20)}; return ("PASS", "") if len(hs) == 1 else ("FAIL", f"{len(hs)} distinct")
@test("R5.whitespace", "§2 / §6 proyección determinista", "CRLF, tabs and runs of spaces between tokens give the same structural_hash")
def _():
    base = need(src())["structural"]; bad = []
    for name, t in {"crlf": src().replace(" ", "\r\n"), "tabs": src().replace(" ", "\t"), "multi": src().replace(" ", "   ")}.items():
        if need(t)["structural"] != base: bad.append(name)
    return ("PASS", "") if not bad else ("FAIL", f"differ: {bad}")
@test("R5.nbsp", "§6 'proyección textual determinista'", "U+00A0 between tokens: either rejected, or accepted with the SAME structural_hash (never accepted with a different identity)")
def _():
    base = need(src())["structural"]; h, st = hashes(src().replace(" ", "\u00a0"))
    if h is None and st == "REJECT": return "PASS", "rejected"
    return ("PASS", "accepted, same identity") if h and h["structural"] == base else ("FAIL", f"accepted with different identity ({st})")
@test("R5.name-observe", "§2 'nombres puramente internos'", "OBSERVATION ONLY: effect of the unit name on each hash. AXIOM must document which names are public interface.")
def _():
    a, b = need(src(name="addition")), need(src(name="sum")); return "INFO", f"unit-name change: structural {'same' if a['structural']==b['structural'] else 'differs'}, normalized {'same' if a['normalized']==b['normalized'] else 'differs'}"

# ---------------------------------------------------------------- R6: identifiers and resources (RFC 0005 §5)
@test("R6.reserved-words", "§5 identificadores", "reserved words (unit, end, input, output, effects, return) are not valid unit names")
def _():
    acc = [w for w in ("unit", "end", "input", "output", "effects", "return") if graph_json(src(name=w))[1] == "ok"]
    return ("PASS", "") if not acc else ("FAIL", f"accepted as names: {acc}")
@test("R6.bad-identifiers", "§5", "names starting with a digit, empty, with Unicode letters or punctuation are rejected")
def _():
    acc = [n for n in ("1abc", "a-b", "a.b", "añadir", "a\u00a0b") if graph_json(src(name=n))[1] == "ok"]
    return ("PASS", "") if not acc else ("FAIL", f"accepted: {acc}")
@test("R6.name-length-limit", "§5 'límites de recursos'", "a 10,000,000-character name is rejected (finite documented limit) in under 20 s")
def _():
    t0 = time.time(); st = graph_json(src(name="x" * 10_000_000))[1]; dt = time.time() - t0
    return ("PASS", f"{st} in {dt:.1f}s") if st != "ok" and dt < 20 else ("FAIL", f"{st} in {dt:.1f}s")
@test("R6.huge-input-literal", "§5", "a 1,000,000-digit literal is rejected as out_of_range or bad_literal in under 20 s, without crashing")
def _():
    t0 = time.time(); rc, out, err = wire_many([("parse", "9" * 1_000_000, "")]); dt = time.time() - t0
    return ("PASS", f"{out[:1]} in {dt:.1f}s") if out and parse_result_text(out[0], "", 0)[0] == "lit" and dt < 20 else ("FAIL", f"rc={rc} out={out[:1]} {dt:.1f}s")

# ---------------------------------------------------------------- R7: regressions (RFC 0005 §5, §7)
def corpus_via_wire(cases_file, expected_file):
    cs = [json.loads(l) for l in open(cases_file, encoding="utf-8")]; ex = {json.loads(l)["id"]: json.loads(l) for l in open(expected_file, encoding="utf-8")}
    rc, out, err = wire_many([(c["op"], c["a"], c.get("b", "")) for c in cs])
    if len(out) != len(cs): return "FAIL", f"{len(out)} lines for {len(cs)} cases"
    bad = [cs[i]["id"] for i in range(len(cs)) if parse_result_text(out[i], "", 0) != spec_outcome(ex[cs[i]["id"]])]
    return verdict(len(bad), len(cs), bad)
@test("R7.killers-156", "§5 'adoptaremos los 156 casos'", "all 156 permanent counterexample cases agree with the spec")
def _(): return corpus_via_wire(os.path.join(ROOT, "regression", "mutation-killers.cases.jsonl"), os.path.join(ROOT, "regression", "mutation-killers.expected.jsonl"))
@test("R7.tesela-31092", "§7", "all 31,092 Tesela cases (incl. literals, error priority) agree with the spec; byte-identical results")
def _(): return corpus_via_wire(os.path.join(ROOT, "results", "cases.jsonl"), os.path.join(ROOT, "results", "spec.jsonl"))
@test("R7.axs-vs-spec", "§7 (needs --full)", "the graph evaluator agrees with the spec for 4 ops x 4 operand patterns x 22^2 boundary pairs (7,744 runs)")
def _():
    if not FULL: raise Skip("heavy; run with --full")
    B = [-2**63, -2**63+1, -2**62, -3037000500, -3037000499, -2**32, -2**31-1, -2**31, -2, -1, 0, 1, 2, 2**31-1, 2**31, 3037000499, 3037000500, 2**32, 2**62-1, 2**62, 2**63-2, 2**63-1]
    pats = {"ab": ("a", "b"), "ba": ("b", "a"), "aa": ("a", "a"), "bb": ("b", "b")}; bad = n = 0
    for op in ("add", "sub", "mul", "div"):
        for pn, (x, y) in pats.items():
            text = src(op=op, x=x, y=y); cs = []
            for av, bv in itertools.product(B, B):
                v = {"a": av, "b": bv}; cs.append({"id": len(cs) + 1, "op": op, "a": str(v[x]), "b": str(v[y]), "_a": str(av), "_b": str(bv)})
            sp = spec_eval([{k: c[k] for k in ("id", "op", "a", "b")} for c in cs])
            for c in cs:
                n += 1
                if run_axm(op, c["_a"], c["_b"], text) != spec_outcome(sp[c["id"]]): bad += 1
    return verdict(bad, n, [])

# ---------------------------------------------------------------- R8: print / parse round trip (RFC 0005 §6)
@test("R8.print-roundtrip", "§6 parse(print(x)) == x", "for each example: graph(print(x)) == graph(x) and print(print-source) == print-source (idempotent)")
def _():
    if not PRINT: raise Skip("no --print-cmd given; RFC 0005 §6 commits AXIOM to a deterministic textual projection")
    bad = []
    for op, x, y in itertools.product(("add", "sub", "mul", "div"), ("a", "b"), ("a", "b")):
        orig = src(op=op, x=x, y=y); f = tmpfile(orig); rc, out, err = sh(PRINT.format(bin=AX, file=f).split()); os.unlink(f)
        if rc != 0: bad.append((op, x, y, "print failed")); continue
        g1, g2 = graph_json(orig)[0], graph_json(out)[0]
        f2 = tmpfile(out); rc2, out2, _e = sh(PRINT.format(bin=AX, file=f2).split()); os.unlink(f2)
        if g1 != g2 or out2 != out: bad.append((op, x, y, "roundtrip"))
    return verdict(len(bad), 16, bad)

# ---------------------------------------------------------------- driver
def main():
    global AX, TC, ROOT, PRINT, FULL
    ap = argparse.ArgumentParser(); ap.add_argument("--axiom"); ap.add_argument("--tcore", default=os.path.join(HERE, "..", "bin", "tcore"))
    ap.add_argument("--root", default=os.path.join(HERE, "..")); ap.add_argument("--print-cmd"); ap.add_argument("--full", action="store_true")
    ap.add_argument("--list", action="store_true"); ap.add_argument("--out"); a = ap.parse_args()
    if a.list:
        print(f"# Expectations frozen in battery version {VERSION}\n\n```\n{INTERFACE}\n```\n\n| id | RFC 0005 ref | expectation |\n|---|---|---|")
        for id_, ref, exp, _f in T: print(f"| {id_} | {ref} | {exp} |")
        return 0
    AX, TC, ROOT, PRINT, FULL = a.axiom, a.tcore, a.root, a.print_cmd, a.full
    res = []
    for id_, ref, exp, fn in T:
        try: st, detail = fn()
        except Skip as e: st, detail = "SKIP", str(e)
        except Exception as e: st, detail = "ERROR", f"{type(e).__name__}: {e}"
        res.append({"id": id_, "rfc_ref": ref, "expectation": exp, "status": st, "detail": str(detail)[:400]})
        print(f"{st:5} {id_:34} {str(detail)[:110]}", flush=True)
    summ = {s: sum(1 for r in res if r["status"] == s) for s in ("PASS", "FAIL", "SKIP", "INFO", "ERROR")}
    report = {"battery_version": VERSION, "axiom_binary": a.axiom, "summary": summ, "results": res}
    print("\nSUMMARY", summ)
    if a.out: json.dump(report, open(a.out, "w"), indent=1)
    return 1 if summ["FAIL"] or summ["ERROR"] else 0
sys.exit(main())
