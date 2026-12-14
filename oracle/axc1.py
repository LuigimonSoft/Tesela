#!/usr/bin/env python3
"""Independent axc/1 implementation (Python stdlib json + rejection hooks). Normative text: docs/AXC1-SPEC.md.
   usage: axc1.py canon FILE        -> canonical bytes on stdout, or 'REJECT <reason>' on stderr (exit 1)
          axc1.py hash DOMAIN FILE  -> sha256:<hex> of H(DOMAIN, FILE bytes)"""
import hashlib, json, struct, sys

MAXINT, MAXDEPTH = 2**53, 64

class Reject(Exception):
    pass

def parse_strict(b: bytes):
    try:
        s = b.decode("utf-8")                      # strict: rejects invalid UTF-8, overlongs, encoded surrogates
    except UnicodeDecodeError:
        raise Reject("invalid-utf8")
    if s.startswith("\ufeff"):
        raise Reject("bom")
    def pairs(ps):
        d = {}
        for k, v in ps:
            if k in d: raise Reject("duplicate-key")
            if not k.isascii(): raise Reject("non-ascii-key")
            d[k] = v
        return d
    def pint(t):
        if t == "-0": raise Reject("negative-zero")
        n = int(t)
        if abs(n) > MAXINT: raise Reject("int-range")
        return n
    def pfloat(t): raise Reject("float")
    def pconst(t): raise Reject("syntax")
    try:
        v = json.loads(s, object_pairs_hook=pairs, parse_int=pint, parse_float=pfloat, parse_constant=pconst)
    except Reject: raise
    except RecursionError: raise Reject("depth")
    except ValueError as e:                          # JSONDecodeError and int() digit limit
        raise Reject("int-range" if "digits" in str(e) else "syntax")
    _check(v, 0)
    return v

def _check(v, d):
    if isinstance(v, str):
        try: v.encode("utf-8")
        except UnicodeEncodeError: raise Reject("lone-surrogate")
    elif isinstance(v, dict):
        if d + 1 > MAXDEPTH: raise Reject("depth")
        for k, x in v.items(): _check(k, d + 1); _check(x, d + 1)
    elif isinstance(v, list):
        if d + 1 > MAXDEPTH: raise Reject("depth")
        for x in v: _check(x, d + 1)

def _str(s: str) -> bytes:
    out = bytearray(b'"')
    for ch in s:
        o = ord(ch)
        if ch == '"': out += b'\\"'
        elif ch == "\\": out += b"\\\\"
        elif o == 8: out += b"\\b"
        elif o == 9: out += b"\\t"
        elif o == 10: out += b"\\n"
        elif o == 12: out += b"\\f"
        elif o == 13: out += b"\\r"
        elif o < 0x20: out += b"\\u%04x" % o
        else: out += ch.encode("utf-8")
    return bytes(out + b'"')

def canonical(v) -> bytes:
    if v is None: return b"null"
    if v is True: return b"true"
    if v is False: return b"false"
    if isinstance(v, int): return str(v).encode()
    if isinstance(v, str): return _str(v)
    if isinstance(v, list): return b"[" + b",".join(canonical(x) for x in v) + b"]"
    if isinstance(v, dict):
        return b"{" + b",".join(_str(k) + b":" + canonical(v[k]) for k in sorted(v, key=lambda k: k.encode())) + b"}"
    raise Reject("unsupported-type")

def H(domain: str, data: bytes) -> str:
    h = hashlib.sha256()
    h.update(b"axc/1\x00" + domain.encode() + b"\x00" + struct.pack(">Q", len(data)) + data)
    return "axc1-sha256:" + h.hexdigest()

if __name__ == "__main__":
    try:
        if sys.argv[1] == "canon":
            sys.stdout.buffer.write(canonical(parse_strict(open(sys.argv[2], "rb").read())))
        elif sys.argv[1] == "hash":
            print(H(sys.argv[2], open(sys.argv[3], "rb").read()))
    except Reject as e:
        print("REJECT", e, file=sys.stderr); sys.exit(1)
