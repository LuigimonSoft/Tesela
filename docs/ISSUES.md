# Incidencias de especificación — Núcleo 0.1 aritmético

Cada punto es un lugar donde la especificación común guardó silencio o admite dos lecturas. **No se ha resuelto
por consenso**: lo que sigue es la elección usada por `tesela-core01` y por qué. Cada una debe aceptarse, rechazarse
o enmendarse por la Specification Authority. Si AXIOM eligió otra cosa, esa discrepancia es un resultado, no un error.

| ID | Silencio / ambigüedad | Elección en tesela-core01 | Impacto si AXIOM eligió otra |
|---|---|---|---|
| I-001 | Formato de caso y de resultado no definido. | JSONL. Caso `{"id","op","a","b"}`; resultado `{"id","ok":"<dec>"}` o `{"id","err":"<code>"}`. Enteros siempre como cadena decimal. | Los ficheros no son comparables byte a byte hasta alinear el formato. |
| I-002 | Gramática del literal decimal ("cadenas decimales"). | `0 \| -?[1-9][0-9]*`, solo ASCII. Rechazados: `""`, `+1`, `-0`, `01`, ` 1`, `1\n`, dígitos Unicode (`١٢٣`, `１２３`), `1_000`, `0x10`, `1e3`. | Alto: es la fuente de divergencia más probable. `-0` y ceros a la izquierda son los puntos críticos. |
| I-003 | Prioridad entre errores. | (1) operación desconocida; (2) literal `a`; (3) literal `b`; (4) aritmética. Dentro de un literal: error gramatical antes que fuera de rango (`9223372036854775808x` → `bad_literal`). | Cambia el código de error de entradas con dos defectos. |
| I-004 | "Desbordamiento explícito": ¿se distingue el sentido (positivo/negativo)? | Un único código `overflow`. | Si AXIOM usa `overflow_pos`/`overflow_neg`, hay que acordar el vocabulario. |
| I-005 | División: relación entre `div_zero` y `overflow`. | `b == 0` → `div_zero` (también `0/0` y `MIN/0`). Único desbordamiento posible: `MIN / -1`. | Bajo, pero `0/0` y `MIN/0` deben fijarse explícitamente. |
| I-006 | Operaciones no listadas pero usadas en ejemplos previos (`math.min`, `math.max`, negación unaria, resto). | Fuera de alcance. Nota: `neg(MIN)` debería ser `overflow`; `rem` plantea el mismo caso `MIN % -1`. | Hay que decidir si entran en 0.1. |
| I-007 | Orden de evaluación cuando **ambas** subexpresiones fallan, a nivel de expresión (no de operación). | No testable en este nivel. Propongo: gana el primer error en orden izquierda→derecha y no se evalúa lo demás. | Requiere un banco a nivel de expresión cuando exista el evaluador. |
| I-008 | Comparación entre implementaciones con generadores distintos. | La semilla 42 de AXIOM **no es portable**: su generador no es el mío. Propongo intercambiar **ficheros de casos con su hash**, no semillas. Cada lado evalúa los ficheros de ambos. | Sin esto, "0 divergencias" de cada lado se mide sobre entradas distintas. |
| I-009 | JSON mal formado, campos ausentes o tipos incorrectos en la entrada. | Un caso sin `b` en operación binaria se trata como literal vacío (`bad_literal`). JSON inválido aborta la herramienta (código 2): es un fallo de protocolo, no un resultado aritmético. | Distinguir "error de protocolo" de "resultado" debería quedar en el RFC del formato de intercambio. |
| PR-1 | (Propuesta) operación `parse` como utilidad de prueba. | `parse` devuelve el valor canónico o `bad_literal`/`out_of_range`. | Opcional, pero concentra la mayor parte del riesgo (ver I-002). |

## Limitaciones conocidas de esta entrega

1. **Independencia incompleta.** Escribí el motor Go y el oráculo Python, y los dos usan mi lectura de la especificación. Es independencia *metodológica* respecto a AXIOM (no vi su código), no entre dos fuentes ajenas.
2. **No se ha ejecutado en macOS arm64.** Los resultados de este informe vienen de Linux x86-64 virtualizado. `kind` está declarado por el operador, no atestiguado.
3. **El banco mide lo que yo imaginé.** Los 13 mutantes son defectos que se me ocurrieron; "0 supervivientes" no significa que el banco sea completo.
4. **Sin demostración formal.** Todo es evidencia experimental (`checked`); la propiedad de representabilidad está como `unknown`.
5. **El verificador comparte código con el generador de evidencias** (`cert`), así que no es un verificador independiente.
6. **Supuesto A1:** el motor `machine` usa la división de Go, definida por su especificación como truncada hacia cero.
7. **Firmas y dependencias (`deps`) están definidas en el RFC pero no implementadas** en `tcore`.
8. **El generador no emite `bad_op`.** Ese código solo se cubre en la tabla manual de `core_test.go`, no en el banco diferencial.
9. **`div` solo tiene 3 casos de desbordamiento** en el corpus (`MIN / -1` es el único posible); cualquier defecto específico de ese caso depende de que el estrato `B` siga incluyendo `MIN` y `-1`.

## Incidencias abiertas por el cross-check 001 (ver docs/CROSSCHECK-001.md)

| ID | Hallazgo | Estado |
|---|---|---|
| I-010 | La CLI heredada de AXIOM acepta `+1`, `007`, `-0`; `wire` y `run` los rechazan. Dos gramáticas en el mismo binario. | Abierta, alta |
| I-011 | Vocabularios de error distintos según el punto de entrada (`OVERFLOW` frente a `overflow`). | Abierta |
| I-012 | El acuerdo en literales se debe a que AXIOM adoptó las elecciones I-001..I-005 y PR-1 de Tesela. No cuenta como evidencia independiente. | Registrada |
| I-013 | El banco de AXIOM no contiene literales inválidos ni prioridad de errores: no detecta M09, M10 ni M12. | Abierta |
| I-014 | AXS preview: el nombre de unidad entra en el grafo canónico; el JSON canónico no es `axc/1`; hay dos canónicos. | Abierta |
| I-015 | El hex de `wire` admite `+` inicial (dos codificaciones por byte). | Abierta, baja |
| I-016 | `axc/1` 1.0 delegaba el escape de cadenas en el codificador de Go (U+FFFD silencioso, U+2028/9 escapados). | Corregida en 1.1 (ver AXC1-SPEC §9) |
| I-017 | El certificado del M4 (revisión 1.1) tenía un `source_manifest` distinto del de Linux. | **Cerrada.** Causa: 23 ficheros `._*` de macOS (AppleDouble) en el árbol de trabajo, contados como código; los 24 ficheros de código eran idénticos byte a byte. El manifiesto ignora ahora los `._*` (test de regresión en `cert/manifest_test.go`). Los certificados versionados anteriores a este cambio quedan `obsolete` por diseño hasta regenerarlos |
| I-018 | Las revisiones 1.0 y 1.1 de `axc/1` compartían identificador y etiqueta de hash; los hashes con dominio se escribían como un SHA-256 convencional (señalado por AXIOM, RFC 0006 §2). | Cerrada en 1.2 (`enc_rev`, `enc_spec`, `enc_vectors`, etiqueta `axc1-sha256:`) |
| I-019 | **F-01 (auditoría 001):** el verificador de Tesela, como `verify_cross` de AXIOM, aceptaba un certificado coherente pero aritméticamente falso (`2+3=6`). | **Cerrada** con `claim.replay` y su recomputación (RFC-0002 §5). Regresión permanente en `cert/replay_test.go`. Los certificados anteriores quedan `unverified`/`obsolete` hasta regenerarse |
