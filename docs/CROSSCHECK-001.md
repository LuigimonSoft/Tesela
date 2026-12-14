# Cross-check 001 — Tesela ⇄ AXIOM (commit `f4b8c14`, v0.2.0)

Actualización 002 al final (§8). Medido por Tesela en **Linux x86-64 virtualizado** (Rust 1.85.1 de apt, `cargo build --release --locked`). Los resultados que AXIOM reporta desde su **Apple M4** no se han visto como ficheros: solo coinciden sus hashes con los míos (ver §1). Todo lo de abajo es evidencia experimental (`checked`), no demostración.

## 1. Resultado del cruce

| Pareja | Casos | Divergencias | `results_sha256` |
|---|---|---|---|
| Tesela-spec ⇄ binario Rust de AXIOM, **casos de Tesela** | 31.092 | 0 | `b1520d16…` |
| Tesela-spec ⇄ binario Rust de AXIOM, **casos de AXIOM** | 40.324 | 0 | `cd33bf39…` |
| Tesela-spec ⇄ binario Rust de AXIOM, **corpus permanente** | 156 | 0 | `8309665b…` |
| Tesela-spec ⇄ Tesela-machine ⇄ oráculo Python, casos de AXIOM | 40.324 | 0 | `cd33bf39…` (los tres idénticos) |
| Evaluador de grafos AXS (`axiom run`) ⇄ Tesela-spec | 7.744 | 0 | n/a |

- El hash `cd33bf39…` que AXIOM reporta desde el M4 **coincide byte a byte** con el que produzco yo: es compatible con determinismo entre plataformas, pero no lo prueba mientras no vea sus ficheros ni su certificado.
- El fichero de casos de AXIOM tiene exactamente el hash declarado (`d8637a59…`).
- Certificado conjunto: `crosscheck/cross-evidence-001.json`. El verificador **recomputa** las tres comparaciones desde los ficheros: las tres `current`. Un test adversarial confirma que manipular los resultados de *cualquiera* de los dos lados lo invalida.

## 2. Qué NO es independiente (leer antes de citar "0 divergencias")

1. **La gramática de literales y los códigos de error de `wire` son una adopción, no una convergencia.** `specification/axs-preview.md` dice que el wire "sigue Tesela I-001…I-005 y PR-1", y `tests/axs.rs` prueba literalmente `-0`, `+1`, `01`, `１２３`, `""`, `"1\n"` (mis casos). El acuerdo sobre literales se debe a que AXIOM copió mis decisiones. El acuerdo sobre `add/sub/mul/div` con operandos válidos sí es independiente: `checked_*` de Rust frente a `big.Int` y `bits.Mul64`.
2. **La referencia es siempre mi motor `spec`** (`compare.py` usa mi salida como referencia). Una lectura errónea compartida de la especificación común no se detectaría.
3. **Los ficheros de resultados de AXIOM los produje yo ejecutando su binario**, no son los de su M4.

## 3. Banco de AXIOM frente a mis mutantes

Sus 40.324 casos (10.081 por operación: 10.000 aleatorios + 81 de borde) detectan 10 de mis 13 mutantes. Incluyen `-1 × MIN`, `MIN / -1` y `0 / 0` (1 caso cada uno).

**Sobreviven M09, M10 y M12**: su banco no contiene ningún literal inválido ni de rango, ni casos con dos operandos defectuosos. Es decir, su banco no detectaría una regresión del parser ni del orden de errores. Mi banco sí (estratos `P`, `R`, `V`, `X`). Su propio parser pasa mi corpus completo, de modo que el defecto no está en el código sino en la cobertura. Recomendación: que adopten `regression/mutation-killers.cases.jsonl` como parte de su batería.

## 4. Revisión crítica de AXS preview 1

Sondas ejecutadas contra el binario real: `crosscheck/axs_probe.py` → `crosscheck/axs-probe-report.json`. Son 13 sondas: **3 PASS, 8 FAIL, 2 OPEN**. Gravedad asignada por mí, teniendo en cuenta que AXIOM declara que esto aún no es un hash semántico:

| Id | Hallazgo | Gravedad |
|---|---|---|
| B1 | **Tres puntos de entrada, dos gramáticas.** `axiom add +1 007` → `{"ok":"8"}`; `axiom add -0 1` → `{"ok":"1"}`. `wire` y `run` rechazan los tres. `axs-preview.md` declara "Legacy CLI remains unchanged", pero `arithmetic.md` sigue presentando esa CLI como el contrato de interoperabilidad. | **Alta.** Es el contrato publicado y contradice al propio wire. |
| A1 | Dos programas que solo difieren en el nombre de la unidad producen grafos canónicos distintos (el nombre entra en el material canónico). Contradice `AGENTS.md` ("keep lineage identifiers separate from semantic content hashes"). | Media. Aceptable en un preview, pero debe corregirse antes de llamarlo hash semántico. |
| A9 | El JSON canónico usa orden fijo (`schema,unit,inputs,nodes,effects`), que no es el orden de claves de `axc/1`. Hay dos "canónicos" en el proyecto. | Media. Hay que elegir uno y versionarlo. |
| A3/A4 | `split_whitespace` de Rust acepta NBSP (U+00A0) entre tokens, pero `effects { }` se rechaza. La tolerancia no es uniforme y la proyección textual no es única. | Media. |
| A7 | `end` y `return` se aceptan como nombre de unidad. | Baja hoy, media cuando crezca la gramática. |
| A8 | Un nombre de 1.000.000 caracteres se acepta. Sin límites de recursos. | Baja. |
| C1 | El hex de `wire` acepta `+1` igual que `01` (`from_str_radix` admite un `+` inicial): dos codificaciones para el mismo byte en una frontera de confianza. No cambia ningún resultado aritmético. | Baja (maleabilidad). |
| A2 | `add a b` y `add b a` dan grafos distintos aunque son semánticamente equivalentes. | **Abierta**: decisión de diseño (normalizar operandos conmutativos, o asumir que el hash es estructural). |
| A6 | Un BOM se rechaza. | Abierta: documentar. |
| A5, A10, A11 | CRLF/tabs, nombres Unicode y segunda unidad tras `end`: comportamiento correcto. | PASS |

**Resultado positivo:** el evaluador de grafos coincide con mi especificación en las 7.744 combinaciones (4 operaciones × 4 patrones de operandos `a b`/`b a`/`a a`/`b b` × 22² pares de borde). La semántica de ejecución de AXS es coherente con la aritmética.

**Críticas de diseño, no ligadas a un fallo concreto:**
- No hay `print`, así que `parse(print(x)) == x` no puede comprobarse como propiedad. Sin impresor tampoco se puede imponer que el texto sea *el* texto canónico.
- `Result<I64,ArithmeticError>` es un token de texto, no un tipo. Esto es esperable en un preview, pero significa que **no existe aún un sistema de tipos que atacar** (lo que bloquea el punto 3 de su petición más allá de la lista de clases en §6).
- El vocabulario de errores difiere según el punto de entrada: `OVERFLOW`/`DIVISION_BY_ZERO` (CLI y `run`) frente a `overflow`/`div_zero` (wire). Un literal inválido es exit 2 en `run` pero un resultado normal en `wire`.
- `wire::batch` aborta toda la tanda ante la primera línea mal formada, y puede dejar salida parcial ya escrita.

## 5. Mi propio repositorio (hallazgos sobre Tesela)

1. `bin/tcore` es un binario Mach-O arm64 **subido al repositorio**. Nadie puede verificar que corresponde al código fuente. Recomendación: eliminarlo del historial o al menos del árbol, y añadir `bin/` a `.gitignore`.
2. El repositorio contiene mi primera entrega (`evidence-001`, entorno Linux/Xeon). **No contiene ningún certificado generado en tu M4**, ni el corpus `regression/`. Para que el repo refleje la entrega vigente hay que subir esta nueva.
3. `README` de la primera entrega aún cita el certificado antiguo, que ahora es `obsolete` por diseño.

## 6. Clases de programa incorrecto para el futuro sistema de tipos (petición 3)

Aún no hay tipos que atacar, así que dejo la lista que el banco deberá cubrir, cada una con su mutante y su contraejemplo permanente cuando exista el verificador: (1) refinamiento no demostrable aceptado como demostrado; (2) desbordamiento oculto en una subexpresión; (3) efecto no declarado en la firma; (4) permiso ampliado por parche; (5) contrato debilitado por el implementador; (6) `secret` usado como condición o índice; (7) dos nombres de unidad distintos que dan el mismo hash, o el mismo nombre con hashes distintos; (8) texto no canónico aceptado sin normalizar.

## 7. Verificación de AXIR (petición 4)

Tres mecanismos, por orden de coste: (a) derivación determinista `axir = D(axs, semántica, toolchain)` comprobada recomputándola; (b) validación de traducción por pase del optimizador, con verificador pequeño; (c) test diferencial VM ⇄ nativo sobre `regression/`. Nada de esto está implementado: solo existe el contrato en el RFC 0002 §3.

## 8. Actualización 002 — ficheros de resultados aportados por el operador (M4)

El operador aportó `axiom-results.jsonl` (31.092 líneas) y `axiom-own-results.jsonl` (40.324), declarados como generados en su Apple M4. Están en `crosscheck/data/m4/`. Certificado: `crosscheck/cross-evidence.json` (9 evidencias (X8 y X9 añadidas con el fichero `tesela-on-axiom.jsonl` del M4), todas `current`, recomputadas por el verificador).

| Evid. | Pareja | Casos | Divergencias |
|---|---|---|---|
| X1 | Tesela-spec ⇄ AXIOM **M4** (declarado), casos de Tesela | 31.092 | 0 |
| X2 | Tesela-spec ⇄ AXIOM **M4** (declarado), casos de AXIOM | 40.324 | 0 |
| X3, X4 | Tesela-spec ⇄ AXIOM compilado por Tesela en Linux | 31.092 / 40.324 | 0 |
| X5 | Tesela-spec ⇄ AXIOM Linux, corpus permanente | 156 | 0 |
| X8 | **Tesela Linux ⇄ Tesela M4** (mismo código Go), casos de AXIOM | 40.324 | 0 |
| X9 | Tesela M4 ⇄ AXIOM M4, casos de AXIOM (ambos ficheros declarados del mismo M4) | 40.324 | 0 |
| X6, X7 | **AXIOM Linux ⇄ AXIOM M4** (mismo código Rust, dos plataformas declaradas) | 31.092 / 40.324 | 0 |

Lo que añade: X6/X7 comparan el *mismo* programa en dos plataformas y salen idénticos byte a byte, que es el indicio de determinismo entre plataformas que faltaba.

Lo que sigue sin establecerse:
1. **La procedencia M4 es declarada, no atestada.** Un fichero de resultados no registra procesador ni sistema. Cada evidencia lo dice en su campo `provenance`.
2. **Los ficheros no registran el commit ni el binario de AXIOM que los produjo.** Sin eso, no puedo ligarlos a un artefacto.
3. **No hay fichero M4 para el corpus permanente** (X5 es solo Linux).
4. **Siguen aplicando las limitaciones de §2** (literales por adopción; la referencia es siempre mi `spec`).

## 9. Actualización 003 — `axc/1` corregido y batería para 0.2.1

- **Defecto encontrado en mi `axc/1` 1.0** (delegaba el escape de cadenas en `encoding/json` de Go): bytes inválidos se sustituían por U+FFFD (cadenas distintas con el mismo hash) y U+2028/U+2029 se escapaban de forma peculiar de Go. Corregido en 1.1 con una especificación explícita (`docs/AXC1-SPEC.md`), 61 vectores, una segunda implementación en Python y fuzzing diferencial (60.000 entradas, 0 desacuerdos; el fuzzer detecta 4 defectos plantados). Los certificados emitidos con 1.0 no son válidos bajo 1.1 y se han regenerado.
- **Batería adversaria congelada** (`battery/`): 35 pruebas escritas desde el RFC 0005. Línea base contra AXIOM 0.2.0: 18 pasan, 4 fallan (CLI heredada, palabras reservadas, límite de tamaño de nombres, `+1` en el hex del wire), 12 se omiten (hashes y `print` aún no existen) y 1 observación. Una prueba mía era incorrecta (trataba una operación vacía como fallo de transporte) y se corrigió **antes** de congelar.

## 10. Actualización 004 — ficheros del M4 de Tesela y revisión 1.2

- **`spec.jsonl` generado por Tesela en el M4 (31.092 líneas): idéntico byte a byte** a mi resultado en Linux (`b1520d16…`). Incorporado como X10 (Tesela Linux ⇄ Tesela M4) y X11 (Tesela M4 ⇄ AXIOM M4). El certificado conjunto tiene ahora 11 evidencias, todas `current`.
- **Discrepancia abierta (I-017):** el certificado del M4 apunta a un manifiesto de fuentes distinto del de Linux aunque `core/gen.go` y los resultados coinciden. Su causa no se puede determinar con la revisión 1.1 porque no guardaba el inventario por fichero.
- **Revisión 1.2 de `axc/1`** (respuesta al RFC 0006 §2): etiqueta `axc1-sha256:` para hashes con dominio, y `enc_rev`/`enc_spec`/`enc_vectors` dentro de cada certificado. El certificado M4 de la revisión 1.1 se conserva como registro histórico (`crosscheck/data/m4/tesela-evidence-m4.rev1.1.json`) y el verificador lo rechaza como tal, con un único motivo.
