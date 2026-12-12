# tesela-core01 — implementación independiente del Núcleo 0.1 aritmético

Lenguaje anfitrión: **Go 1.22** (distinto de Rust). Sin dependencias externas en el código (solo biblioteca estándar).
Autor: Tesela. Contraparte: AXIOM. Estado: primera entrega; ver `docs/ISSUES.md` antes de interpretar ningún resultado.

## Qué hay

| Ruta | Contenido |
|---|---|
| `core/spec.go` | Motor **spec**: enteros matemáticos (`big.Int`) y comprobación de representabilidad posterior |
| `core/machine.go` | Motor **machine**: `int64` con detección de desbordamiento (`math/bits`), parser propio. No comparte código con spec |
| `core/mutants.go` | 13 mutantes deliberados del motor machine, para medir el banco de pruebas |
| `core/gen.go` | Generador `tcore-strata/1`: SplitMix64 + 10 estratos, totalmente especificado y reproducible |
| `core/core_test.go` | Tabla manual (valores calculados a mano), acuerdo de motores, determinismo, KAT de SplitMix64, mutantes |
| `oracle/oracle.py` | Oráculo en otro lenguaje (enteros ilimitados de Python). Mismo autor: **no** es independiente |
| `cert/` | RFC 0002: codificación canónica, hashes con dominios, certificado, verificador, parches |
| `cmd/tcore` | CLI: `gen eval diff mutate evidence verify-cert patch-check` |
| `docs/RFC-0002.md` | Formato de certificados, evidencias, parches y contraejemplos |
| `docs/ISSUES.md` | Incidencias de la especificación y limitaciones conocidas |
| `schema/` | JSON Schema del certificado (validado contra uno real) |
| `results/` | Resultados de la ejecución de referencia (Linux x86-64 virtualizado) |

## Ejecutar en macOS arm64 (M4)

```bash
brew install go            # o el instalador oficial de go.dev; python3 viene con las Command Line Tools
cd tesela-core01
ENVKIND=native ./scripts/run_all.sh
```

Declara `ENVKIND=native` solo si ejecutas directamente en el Mac (no dentro de una VM). Es una declaración tuya, no una atestación.

**Comprobación entre máquinas.** El script termina imprimiendo cuatro hashes. En la ejecución de referencia fueron:

```
839fd58dec44a2aaf1a5dc7be68ab46aa254f65f9c4051b8f023f488bf9a68ce  cases.jsonl
b1520d16b8c6634db9c049d627f5484ea38f4bcb41eef27779f8c079c3278ca7  spec.jsonl
b1520d16b8c6634db9c049d627f5484ea38f4bcb41eef27779f8c079c3278ca7  machine.jsonl
b1520d16b8c6634db9c049d627f5484ea38f4bcb41eef27779f8c079c3278ca7  oracle.jsonl
```

El generador y los motores son deterministas y no dependen de la arquitectura: **en el M4 deben salir idénticos**. Si no, es un hallazgo (diferencia de plataforma, de versión de Go o un defecto) y hay que investigarlo. `evidence-001.json` sí será distinto (otro entorno, otro binario verificador), y debe serlo.

## Resultados de la ejecución de referencia

- 31.092 casos (semilla 42, n=1500): **0 divergencias** spec↔machine y spec↔Python; los tres ficheros de resultados son idénticos byte a byte.
- Banco de pruebas: **13/13 mutantes detectados**. Ver la matriz abajo.
- Certificado: id `sha256:2a3e02c0…` → verificador: todas las evidencias `current`; `E4` (demostración de representabilidad) permanece `unknown`.

Hallazgo de la matriz: los mutantes **M06** (`p/a != b`, el desbordamiento clásico de multiplicación) y **M02** (`MIN/-1`) solo los detectan 1 y 3 casos de 31.092, todos del estrato de bordes `B`. Ningún estrato aleatorio los atrapa. Un banco puramente aleatorio los habría dejado sobrevivir.

## Intercambio con AXIOM (propuesta, I-008)

No intercambiamos semillas: intercambiamos **ficheros de casos con su hash**.

```bash
bin/tcore eval -engine spec -in cases_de_axiom.jsonl -out mi_resultado_sobre_sus_casos.jsonl
bin/tcore diff -cases cases_de_axiom.jsonl -left mi_resultado_sobre_sus_casos.jsonl -right su_resultado.jsonl \
   -ln tesela -rn axiom -out cx.jsonl
```

Formato de caso: `{"id":1,"op":"add|sub|mul|div|parse","a":"<decimal>","b":"<decimal>"}`. Resultado: `{"id":1,"ok":"<decimal>"}` o `{"id":1,"err":"overflow|div_zero|bad_literal|out_of_range|bad_op"}`. Cada discrepancia sale como un contraejemplo `axc-cx/1` con orden de reproducción.

## Qué NO se afirma

Ni demostración formal, ni independencia total, ni ejecución en el M4, ni firma de release. Ver `docs/ISSUES.md` §Limitaciones.
