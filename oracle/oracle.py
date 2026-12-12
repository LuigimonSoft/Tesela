#!/usr/bin/env python3
"""Cross-language oracle for Núcleo 0.1 arithmetic. Python ints are unbounded, so the
mathematical-integer semantics are literal. Same author as the Go code: NOT an independent implementation.
usage: oracle.py cases.jsonl > results.jsonl"""
import json, re, sys

MIN, MAX = -(2**63), 2**63 - 1
LIT = re.compile(r"0|-?[1-9][0-9]*")  # used with fullmatch: Python's '$' would accept a trailing '\n'

def parse(s):
    if not isinstance(s, str) or LIT.fullmatch(s) is None:
        return None, "bad_literal"
    v = int(s)
    if v < MIN or v > MAX:
        return None, "out_of_range"
    return v, None

def trunc_div(a, b):
    q = abs(a) // abs(b)
    return -q if (a < 0) != (b < 0) else q

def ev(op, a, b):
    if op not in ("add", "sub", "mul", "div", "parse"):
        return {"err": "bad_op"}
    x, e = parse(a)
    if e: return {"err": e}
    if op == "parse": return {"ok": str(x)}
    y, e = parse(b)
    if e: return {"err": e}
    if op == "div":
        if y == 0: return {"err": "div_zero"}
        r = trunc_div(x, y)
    else:
        r = {"add": x + y, "sub": x - y, "mul": x * y}[op]
    if r < MIN or r > MAX: return {"err": "overflow"}
    return {"ok": str(r)}

def main():
    out = sys.stdout
    with open(sys.argv[1], encoding="utf-8") as f:
        for line in f:
            if not line.strip(): continue
            c = json.loads(line)
            r = ev(c["op"], c.get("a", ""), c.get("b", ""))
            out.write(json.dumps({"id": c["id"], **r}, separators=(",", ":")) + "\n")

if __name__ == "__main__":
    main()
