#!/usr/bin/env python3
"""Differential fuzzing of axc/1: Go (tcore canon-batch) vs Python (oracle/axc1.py).
Compares accept/reject and canonical bytes. Seeded, reproducible.  usage: diff_fuzz.py TCORE [N] [SEED]"""
import json, os, random, subprocess, sys
sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "oracle"))
import axc1
TC = sys.argv[1]; N = int(sys.argv[2]) if len(sys.argv) > 2 else 30000; SEED = int(sys.argv[3]) if len(sys.argv) > 3 else 1
rnd = random.Random(SEED)
seeds = [bytes.fromhex(v["input_hex"]) for v in json.load(open(os.path.join(os.path.dirname(__file__), "axc1-vectors.json")))["vectors"]]
ALPHA = [b'"', b'\\', b'{', b'}', b'[', b']', b',', b':', b' ', b'\n', b'0', b'1', b'-', b'.', b'e', b'u', b'd', b'8', b'\xff', b'\xc2', b'\xe2\x80\xa8', b'\x00', b'\x7f', b'\\u0041', b'\\ud83d', b'\\ude00', b'"a"', b'true', b'null', b'9007199254740993']
def mutate(b):
    b = bytearray(b)
    for _ in range(rnd.choice([1, 1, 2, 3])):
        op = rnd.random()
        if op < .3 and b: b[rnd.randrange(len(b))] ^= 1 << rnd.randrange(8)
        elif op < .55: b[rnd.randrange(len(b) + 1):0] = rnd.choice(ALPHA)
        elif op < .75 and b: del b[rnd.randrange(len(b))]
        elif op < .9 and b: b[rnd.randrange(len(b))] = rnd.randrange(256)
        else: b += rnd.choice(seeds)[:rnd.randrange(8)]
    return bytes(b)
def gen_tree(d=0):
    r = rnd.random()
    if d > 4 or r < .3: return rnd.choice([None, True, False, rnd.randint(-2**53, 2**53), "".join(rnd.choice('aé"\\\n\t/<\u2028😀\x7f\x01') for _ in range(rnd.randrange(6)))])
    if r < .6: return [gen_tree(d + 1) for _ in range(rnd.randrange(4))]
    return {"".join(rnd.choice('abz_0AZ"\\ ') for _ in range(rnd.randrange(1, 4))): gen_tree(d + 1) for _ in range(rnd.randrange(4))}
inputs = []
for i in range(N):
    inputs.append(mutate(rnd.choice(seeds)) if i % 3 else json.dumps(gen_tree(), ensure_ascii=rnd.random() < .5, indent=rnd.choice([None, 1])).encode())
def py(b):
    try: return "ok " + axc1.canonical(axc1.parse_strict(b)).hex()
    except axc1.Reject: return "reject"
go = subprocess.run([TC, "canon-batch"], input="\n".join(b.hex() for b in inputs) + "\n", capture_output=True, text=True, check=True).stdout.splitlines()
assert len(go) == len(inputs)
bad, acc = [], 0
for b, g in zip(inputs, go):
    p = py(b); g = g.split(" ")[0] if g.startswith("reject") else g; acc += p.startswith("ok")
    if p != g: bad.append((b, p, g))
print(f"inputs={N} seed={SEED} accepted={acc} rejected={N-acc} disagreements={len(bad)}")
for b, p, g in bad[:8]: print("  input", b[:80], "\n   py:", p[:90], "\n   go:", g[:90])
sys.exit(1 if bad else 0)
