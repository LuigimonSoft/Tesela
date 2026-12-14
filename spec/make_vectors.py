#!/usr/bin/env python3
"""Generates spec/axc1-vectors.json. Expected canonical bytes for the positive vectors are WRITTEN BY HAND here
and asserted against the Python implementation, so the vectors are not merely 'whatever the code outputs'."""
import json, os, sys
sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "oracle"))
import axc1

U2028, U2029 = b"\xe2\x80\xa8", b"\xe2\x80\xa9"
POS = [  # id, title, input bytes, hand-written expected canonical bytes
 ("P01", "keys are sorted", b'{"b":1,"a":2}', b'{"a":2,"b":1}'),
 ("P02", "insignificant whitespace removed", b' \n\t{ "a" : [ 1 , 2 ] ,\r\n "b" : { } } \n', b'{"a":[1,2],"b":{}}'),
 ("P03", "bytewise key order: digits < uppercase < underscore < lowercase", b'{"a":1,"B":2,"_":3,"0":4}', b'{"0":4,"B":2,"_":3,"a":1}'),
 ("P04", "required escapes; solidus is NOT escaped", rb'{"s":"\"\\\/\b\f\n\r\t\u0001\u001f"}', b'{"s":"\\"\\\\/\\b\\f\\n\\r\\t\\u0001\\u001f"}'),
 ("P05", "U+2028 and U+2029 are written raw, not escaped", rb'{"s":"\u2028\u2029"}', b'{"s":"' + U2028 + U2029 + b'"}'),
 ("P06", "DEL (U+007F) is written raw", rb'{"s":"\u007f"}', b'{"s":"\x7f"}'),
 ("P07", "non-BMP via surrogate-pair escape becomes raw UTF-8", rb'{"s":"\ud83d\ude00"}', b'{"s":"\xf0\x9f\x98\x80"}'),
 ("P08", "non-BMP given raw is unchanged", b'{"s":"\xf0\x9f\x98\x80"}', b'{"s":"\xf0\x9f\x98\x80"}'),
 ("P09", "no Unicode normalization: 'e' + combining acute stays two code points", rb'{"s":"e\u0301"}', b'{"s":"e\xcc\x81"}'),
 ("P10", "integers at the +-2^53 bounds", b'[0,-1,9007199254740992,-9007199254740992]', b'[0,-1,9007199254740992,-9007199254740992]'),
 ("P11", "empty containers and empty string", b'[{},[],""]', b'[{},[],""]'),
 ("P12", "literals", b'[true,false,null]', b'[true,false,null]'),
 ("P13", "HTML-sensitive characters are not escaped", b'{"s":"<>&\'"}', b'{"s":"<>&\'"}'),
 ("P14", "depth exactly 64 is accepted", b"[" * 64 + b"]" * 64, b"[" * 64 + b"]" * 64),
 ("P15", "uppercase hex digits in escapes", rb'{"s":"\u00E9\uD83D\uDE00"}', b'{"s":"\xc3\xa9\xf0\x9f\x98\x80"}'),
 ("P16", "NUL is escaped as \\u0000", rb'{"s":"\u0000"}', b'{"s":"\\u0000"}'),
 ("P17", "ASCII key with a quote is escaped like a string", rb'{"a\"b":1}', b'{"a\\"b":1}'),
 ("P18", "escaped key sorts by decoded bytes", rb'{"\u0062":1,"a":2}', b'{"a":2,"b":1}'),
 ("P19", "escape forms of the same char are equal; \\u000a becomes \\n", rb'{"s":"\u000a\u000d"}', b'{"s":"\\n\\r"}'),
 ("P20", "duplicate VALUES are fine, only duplicate keys are rejected", b'{"a":1,"b":1}', b'{"a":1,"b":1}'),
]
NEG = [  # id, title, input bytes, informative reason
 ("N01", "duplicate key", b'{"a":1,"a":2}', "duplicate-key"),
 ("N02", "duplicate key after unescaping", rb'{"a":1,"\u0061":2}', "duplicate-key"),
 ("N03", "invalid UTF-8 byte", b'{"a":"\xff"}', "invalid-utf8"),
 ("N04", "overlong UTF-8 encoding of NUL", b'{"a":"\xc0\x80"}', "invalid-utf8"),
 ("N05", "UTF-8-encoded surrogate", b'{"a":"\xed\xa0\x80"}', "invalid-utf8"),
 ("N06", "BOM prefix", b'\xef\xbb\xbf{}', "bom"),
 ("N07", "lone high surrogate escape", rb'{"a":"\ud800"}', "lone-surrogate"),
 ("N08", "lone low surrogate escape", rb'{"a":"\udc00"}', "lone-surrogate"),
 ("N09", "high surrogate followed by non-low", rb'{"a":"\ud800\u0041"}', "lone-surrogate"),
 ("N10", "float", b'[1.5]', "float"),
 ("N11", "exponent", b'[1e3]', "float"),
 ("N12", "exponent with sign", b'[1E+2]', "float"),
 ("N13", "2^53 + 1", b'[9007199254740993]', "int-range"),
 ("N14", "-(2^53 + 1)", b'[-9007199254740993]', "int-range"),
 ("N15", "negative zero", b'[-0]', "negative-zero"),
 ("N16", "leading zero", b'[01]', "syntax"),
 ("N17", "negative leading zero", b'[-01]', "syntax"),
 ("N18", "non-ASCII key", '{"é":1}'.encode(), "non-ascii-key"),
 ("N19", "non-ASCII key via escape", rb'{"\u00e9":1}', "non-ascii-key"),
 ("N20", "trailing comma in array", b'[1,]', "syntax"),
 ("N21", "trailing comma in object", b'{"a":1,}', "syntax"),
 ("N22", "trailing data", b'{} x', "trailing-data"),
 ("N23", "NaN", b'[NaN]', "syntax"),
 ("N24", "Infinity", b'[Infinity]', "syntax"),
 ("N25", "depth 65", b"[" * 65 + b"]" * 65, "depth"),
 ("N26", "raw control character inside a string", b'{"a":"\t"}', "control-char"),
 ("N27", "single quotes", b"{'a':1}", "syntax"),
 ("N28", "unquoted key", b'{a:1}', "syntax"),
 ("N29", "empty input", b'', "syntax"),
 ("N30", "leading plus", b'[+1]', "syntax"),
 ("N31", "number starting with a dot", b'[.5]', "syntax"),
 ("N32", "number ending with a dot", b'[1.]', "float"),
 ("N33", "invalid escape", rb'{"a":"\x41"}', "syntax"),
 ("N34", "short \\u escape", rb'{"a":"\u12"}', "syntax"),
 ("N35", "capitalised literal", b'[True]', "syntax"),
 ("N36", "400-digit integer", b'[' + b'9' * 400 + b']', "int-range"),
 ("N37", "comment", b'{/*x*/}', "syntax"),
 ("N38", "two top-level values", b'1 2', "trailing-data"),
 ("N39", "unterminated string", b'{"a":"x', "syntax"),
 ("N40", "whitespace other than space/tab/LF/CR (form feed)", b'\x0c{}', "syntax"),
 ("N41", "non-breaking space as whitespace", b'\xc2\xa0{}', "syntax"),
]
HASHES = [("cert", b""), ("cert", b"{}"), ("file", b"{}"), ("manifest", b"{}"), ("a", b"bc"), ("ab", b"c"), ("cert", b'{"a":1}')]

def main():
    vs = []
    for id_, title, inp, want in POS:
        got = axc1.canonical(axc1.parse_strict(inp))
        assert got == want, f"{id_}: hand-written expectation disagrees with implementation: {got!r} != {want!r}"
        vs.append({"id": id_, "title": title, "input_hex": inp.hex(), "result": "ok", "canonical_hex": want.hex(),
                   "canonical_text": want.decode("utf-8"), "hash_cert": axc1.H("cert", want)})
    for id_, title, inp, reason in NEG:
        try:
            axc1.canonical(axc1.parse_strict(inp)); raise SystemExit(f"{id_}: expected rejection, implementation accepted")
        except axc1.Reject:
            pass
        vs.append({"id": id_, "title": title, "input_hex": inp.hex(), "result": "reject", "reason_informative": reason})
    out = {"axc1_vectors": 1, "revision": "1.2",
           "note": "An implementation conforms iff for every vector: result 'ok' => canonical bytes equal canonical_hex and H('cert', bytes) equals hash_cert; result 'reject' => the input is rejected. Reasons are informative only.",
           "hash_definition": "H(domain,data) = sha256( 'axc/1' 0x00 domain 0x00 u64be(len(data)) data ), rendered 'axc1-sha256:<hex>' (a conventional sha256sum is 'sha256:<hex>' and is a different value)",
           "vectors": vs,
           "hash_vectors": [{"domain": d, "data_hex": b.hex(), "hash": axc1.H(d, b)} for d, b in HASHES]}
    path = os.path.join(os.path.dirname(__file__), "axc1-vectors.json")
    with open(path, "w") as f: json.dump(out, f, indent=1)
    print(f"{len(POS)} positive, {len(NEG)} negative, {len(HASHES)} hash vectors -> {path}")
main()
