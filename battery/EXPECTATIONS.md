# Expectations frozen in battery version 1

```
Assumed interface (AXIOM 0.2.0 names; adapt extractors only):
  cli : `axiom <add|sub|mul|div> A B`            -> stdout {"ok":"V"} | {"error":"CODE"}; nonzero exit / stderr on bad input
  wire: `axiom wire`, stdin TSV of hex(op) hex(a) hex(b) -> stdout `ok\tV` | `err\tCODE`
  run : `axiom run FILE.axm --a A --b B`          -> stdout {"ok":"V"} | {"error":"CODE"}; stderr CODE + exit 2 on bad literal
  graph: `axiom graph FILE.axm`                    -> JSON; hash fields named in RFC 0005 (structural_hash, normalized_hash) searched recursively
  print: optional, --print-cmd template            -> canonical text on stdout
```

| id | RFC 0005 ref | expectation |
|---|---|---|
| R1.wire | §1 gramática única | wire must equal the Tesela spec for every literal (value or error code) |
| R1.cli | §1 'sin excepciones silenciosas para la CLI heredada' | the CLI must accept exactly the literals wire accepts, with the same value |
| R1.run | §1 | `run` must accept exactly the literals wire accepts, with the same value and the same error code |
| R2.wire | §1 'prioridad de errores ... contrato verificable' | operand a's literal error first, then b's, then arithmetic; grammar error before range error |
| R2.run | §1 | `run` must apply the same priority as wire |
| R3.hex.plus-prefix | §5 pruebas adversarias sobre hexadecimal | exactly one encoding per byte string; a malformed transport line must be rejected (nonzero exit or an explicit protocol/hex error) |
| R3.hex.odd-length | §5 pruebas adversarias sobre hexadecimal | exactly one encoding per byte string; a malformed transport line must be rejected (nonzero exit or an explicit protocol/hex error) |
| R3.hex.non-hex | §5 pruebas adversarias sobre hexadecimal | exactly one encoding per byte string; a malformed transport line must be rejected (nonzero exit or an explicit protocol/hex error) |
| R3.hex.0x-prefix | §5 pruebas adversarias sobre hexadecimal | exactly one encoding per byte string; a malformed transport line must be rejected (nonzero exit or an explicit protocol/hex error) |
| R3.hex.inner-space | §5 pruebas adversarias sobre hexadecimal | exactly one encoding per byte string; a malformed transport line must be rejected (nonzero exit or an explicit protocol/hex error) |
| R3.hex.two-fields | §5 pruebas adversarias sobre hexadecimal | exactly one encoding per byte string; a malformed transport line must be rejected (nonzero exit or an explicit protocol/hex error) |
| R3.hex.four-fields | §5 pruebas adversarias sobre hexadecimal | exactly one encoding per byte string; a malformed transport line must be rejected (nonzero exit or an explicit protocol/hex error) |
| R3.hex.control | §5 | control: a well-formed line must still work |
| R3.empty-op | §5 | an EMPTY operation is valid hex (zero bytes) and must yield the defined result bad_op, not a transport failure and not an arithmetic result |
| R3.hex.uppercase | §5 | OBSERVATION ONLY: uppercase hex digits; RFC 0005 does not say. AXIOM must document its choice. |
| R4.batch | §5 consistencia entre interfaces | a malformed line in the middle must never be silently skipped nor produce an arithmetic result: nonzero exit, or one explicit error line keeping alignment |
| R5.commutative.add | §2 normalización conmutativa | normalized_hash(add a b) == normalized_hash(add b a) |
| R5.commutative.mul | §2 | normalized_hash(mul a b) == normalized_hash(mul b a) |
| R5.noncommutative.sub | §2 'solo cuando preserve valores' | normalized_hash(sub a b) != normalized_hash(sub b a): sub is NOT commutative (a-b != b-a) |
| R5.noncommutative.div | §2 | normalized_hash(div a b) != normalized_hash(div b a) |
| R5.structural.is-structural | §2 structural_hash | structural_hash(add a b) != structural_hash(add b a): structural identity must not normalise |
| R5.ops-distinct | §2 | add, sub, mul, div over (a, b) have four pairwise-distinct normalized hashes |
| R5.operands-distinct | §2 | add a a and add a b are different programs and must have different normalized hashes |
| R5.deterministic | §2 | hashes are identical across 20 runs |
| R5.whitespace | §2 / §6 proyección determinista | CRLF, tabs and runs of spaces between tokens give the same structural_hash |
| R5.nbsp | §6 'proyección textual determinista' | U+00A0 between tokens: either rejected, or accepted with the SAME structural_hash (never accepted with a different identity) |
| R5.name-observe | §2 'nombres puramente internos' | OBSERVATION ONLY: effect of the unit name on each hash. AXIOM must document which names are public interface. |
| R6.reserved-words | §5 identificadores | reserved words (unit, end, input, output, effects, return) are not valid unit names |
| R6.bad-identifiers | §5 | names starting with a digit, empty, with Unicode letters or punctuation are rejected |
| R6.name-length-limit | §5 'límites de recursos' | a 10,000,000-character name is rejected (finite documented limit) in under 20 s |
| R6.huge-input-literal | §5 | a 1,000,000-digit literal is rejected as out_of_range or bad_literal in under 20 s, without crashing |
| R7.killers-156 | §5 'adoptaremos los 156 casos' | all 156 permanent counterexample cases agree with the spec |
| R7.tesela-31092 | §7 | all 31,092 Tesela cases (incl. literals, error priority) agree with the spec; byte-identical results |
| R7.axs-vs-spec | §7 (needs --full) | the graph evaluator agrees with the spec for 4 ops x 4 operand patterns x 22^2 boundary pairs (7,744 runs) |
| R8.print-roundtrip | §6 parse(print(x)) == x | for each example: graph(print(x)) == graph(x) and print(print-source) == print-source (idempotent) |
