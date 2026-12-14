#!/usr/bin/env python3
"""Adversarial probes against AXIOM's AXS preview (graph/run) using the real binary.
usage: axs_probe.py <axiom-binary> <tcore-binary>   -> JSON report on stdout"""
import itertools, json, subprocess, sys, tempfile, os, time
AX, TC = sys.argv[1], sys.argv[2]
BASE = "unit {name} input a:I64 b:I64 output Result<I64,ArithmeticError> effects {{}} return checked.{op} {x} {y} end"
def src(name="addition", op="add", x="a", y="b"): return BASE.format(name=name, op=op, x=x, y=y)
def run(args, text=None):
    p = subprocess.run([AX] + args, capture_output=True, text=True)
    return p.returncode, p.stdout.strip(), p.stderr.strip()
def graph(text):
    with tempfile.NamedTemporaryFile("w", suffix=".axm", delete=False, encoding="utf-8") as f: f.write(text)
    try: return run(["graph", f.name])
    finally: os.unlink(f.name)
def canon(text):
    rc, out, err = graph(text); return out if rc == 0 else "REJECT:" + err

R = {"probes": []}
def probe(id_, title, observed, expectation, verdict):
    R["probes"].append({"id": id_, "title": title, "observed": observed, "expected_by_principle": expectation, "verdict": verdict})

# --- A. identity / canonicality ---------------------------------------------------------------
a, b = canon(src(name="addition")), canon(src(name="sum"))
probe("A1", "alpha-equivalent units (only the unit NAME differs) -> same canonical graph?",
      {"same": a == b}, "same semantic graph/hash (names are metadata, RFC 0001 cond.1; AXIOM AGENTS.md §3)", "FAIL" if a != b else "PASS")
a, b = canon(src(op="add", x="a", y="b")), canon(src(op="add", x="b", y="a"))
probe("A2", "checked.add a b vs checked.add b a (commutative, same Result semantics)",
      {"same": a == b}, "decision needed: normalise commutative operands, or call the hash structural not semantic", "OPEN" if a != b else "PASS")
nb = "\u00a0"; t = src().replace(" ", nb)
probe("A3", "tokens separated by U+00A0 (NBSP) instead of ASCII space",
      {"result": canon(t)[:60]}, "text projection should be unique; non-canonical text should be rejected or normalised explicitly",
      "FAIL" if not canon(t).startswith("REJECT") else "PASS")
probe("A4", "'effects { }' (space inside braces) vs 'effects {}'",
      {"result": canon(src().replace("effects {}", "effects { }"))[:40]}, "tolerance should be uniform: either any whitespace or none", "FAIL")
probe("A5", "CRLF + tabs between tokens", {"result": canon(src().replace(" ", "\r\n\t"))[:40]}, "same graph as canonical text (whitespace-insensitive)", "PASS" if not canon(src().replace(" ", "\r\n\t")).startswith("REJECT") else "FAIL")
probe("A6", "UTF-8 BOM before 'unit'", {"result": canon("\ufeff" + src())[:40]}, "reject or strip explicitly and document", "OPEN")
probe("A7", "reserved words as unit name ('end', 'return')", {"end": canon(src(name="end"))[:30], "return": canon(src(name="return"))[:30]}, "reserved words must be rejected before the grammar grows", "FAIL" if not canon(src(name="end")).startswith("REJECT") else "PASS")
big = "x" * 1_000_000; t0 = time.time(); c = canon(src(name=big)); dt = time.time() - t0
probe("A8", "1,000,000-char unit name", {"accepted": not c.startswith("REJECT"), "seconds": round(dt, 2)}, "bounded identifier length (resource limits are part of a safety story)", "FAIL" if not c.startswith("REJECT") else "PASS")
c = canon(src())
keys = list(json.loads(c).keys()) if not c.startswith("REJECT") else []
probe("A9", "canonical JSON key order vs axc/1 (bytewise-sorted keys)", {"keys": keys, "sorted": keys == sorted(keys)},
      "one canonical encoding for the whole project: adopt axc/1 or define and version another", "FAIL" if keys != sorted(keys) else "PASS")
probe("A10", "unit names with Unicode letters", {"result": canon(src(name="añadir"))[:30]}, "reject (ASCII identifiers per spec)", "PASS" if canon(src(name="añadir")).startswith("REJECT") else "FAIL")
probe("A11", "trailing second unit after 'end'", {"result": canon(src() + " " + src(name="b"))[:30]}, "reject or define multi-unit files", "PASS" if canon(src() + " " + src(name="b")).startswith("REJECT") else "FAIL")

# --- B. literal grammar consistency across entry points -----------------------------------------
lits = ["+1", "007", "-0", "1_0", "0x10", "٣"]
cli = {l: run(["add", l, "1"])[1] or run(["add", l, "1"])[2] for l in lits}
def wire(op, a, b=""):
    h = lambda s: s.encode().hex()
    p = subprocess.run([AX, "wire"], input=f"{h(op)}\t{h(a)}\t{h(b)}\n", capture_output=True, text=True); return p.stdout.strip()
w = {l: wire("add", l, "1") for l in lits}
with tempfile.NamedTemporaryFile("w", suffix=".axm", delete=False) as f: f.write(src()); P = f.name
runm = {l: (lambda r: r[1] or r[2])(run(["run", P, "--a", l, "--b", "1"])) for l in lits}; os.unlink(P)
probe("B1", "same literal through the three entry points (CLI / wire / run)", {"cli": cli, "wire": w, "run": runm},
      "one literal grammar for every entry point", "FAIL" if any(cli[l].startswith('{"ok"') for l in lits) else "PASS")

# --- C. wire transport leniency ---------------------------------------------------------------
probe("C1", "hex field '+1' vs '01' (Rust from_str_radix accepts a leading '+')",
      {"plus": subprocess.run([AX, "wire"], input=f"{'parse'.encode().hex()}\t+1\t\n", capture_output=True, text=True).stdout.strip(),
       "plain": subprocess.run([AX, "wire"], input=f"{'parse'.encode().hex()}\t01\t\n", capture_output=True, text=True).stdout.strip()},
      "exactly one encoding per byte string (no malleability at a trust boundary)", "FAIL")

# --- D. differential: AXS evaluator vs my spec -----------------------------------------------
B = [-2**63, -2**63+1, -2**62, -3037000500, -3037000499, -2**32, -2**31-1, -2**31, -2, -1, 0, 1, 2, 2**31-1, 2**31, 3037000499, 3037000500, 2**32, 2**62-1, 2**62, 2**63-2, 2**63-1]
pats = {"a b": (0, 1), "b a": (1, 0), "a a": (0, 0), "b b": (1, 1)}
cases, meta, i = [], {}, 0
for op, (pn, (xi, yi)) in itertools.product(["add", "sub", "mul", "div"], pats.items()):
    for av, bv in itertools.product(B, B):
        v = (av, bv); i += 1
        cases.append({"id": i, "op": op, "a": str(v[xi]), "b": str(v[yi])}); meta[i] = (op, pn, av, bv)
cf = tempfile.NamedTemporaryFile("w", suffix=".jsonl", delete=False); cf.write("\n".join(json.dumps(c) for c in cases) + "\n"); cf.close()
exp = {json.loads(l)["id"]: json.loads(l) for l in subprocess.run([TC, "eval", "-engine", "spec", "-in", cf.name], capture_output=True, text=True).stdout.splitlines()}
os.unlink(cf.name)
code = {"overflow": "OVERFLOW", "div_zero": "DIVISION_BY_ZERO"}
bad, tmp = [], {}
for op in ["add", "sub", "mul", "div"]:
    for pn, (xi, yi) in pats.items():
        x, y = "ab"[xi], "ab"[yi]
        with tempfile.NamedTemporaryFile("w", suffix=".axm", delete=False) as f: f.write(src(op=op, x=x, y=y)); tmp[(op, pn)] = f.name
n = 0
for cid, (op, pn, av, bv) in meta.items():
    rc, out, err = run(["run", tmp[(op, pn)], "--a", str(av), "--b", str(bv)])
    e = exp[cid]; want = '{"ok":"%s"}' % e["ok"] if "ok" in e else '{"error":"%s"}' % code[e["err"]]
    n += 1
    if out != want: bad.append({"op": op, "operands": pn, "a": av, "b": bv, "got": out or err, "want": want})
for f in tmp.values(): os.unlink(f)
R["differential_axs_vs_spec"] = {"runs": n, "divergences": len(bad), "first": bad[:5]}
R["summary"] = {v: sum(1 for p in R["probes"] if p["verdict"] == v) for v in ("PASS", "FAIL", "OPEN")}
print(json.dumps(R, indent=1, ensure_ascii=False))
