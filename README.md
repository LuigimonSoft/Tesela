# tesela-core01

Implementación independiente del Núcleo 0.1 aritmético de AXIOM × TESELA (Go 1.22, solo biblioteca estándar), con banco de pruebas, comparación diferencial, certificados de evidencia verificables y la especificación `axc/1`.
Léase `docs/ISSUES.md` antes de interpretar ningún resultado: contiene las limitaciones.

## Estructura

| Ruta | Contenido |
|---|---|
| `core/` | Motores `spec` (big.Int) y `machine` (int64), 13 mutantes, generador `tcore-strata/1`, pruebas |
| `cert/` | `axc/1` (decodificador estricto + codificador canónico), hashes con dominios, certificados, verificador, parches |
| `cmd/tcore` | CLI: `gen eval diff mutate killers evidence cross-evidence verify-cert canon canon-batch patch-check` |
| `oracle/` | Oráculo aritmético y **segunda implementación de `axc/1`** en Python |
| `spec/` | `axc1-vectors.json` (61 vectores + 7 de hash), generador de vectores, fuzzer diferencial Go⇄Python |
| `battery/` | **Batería adversaria congelada contra AXIOM 0.2.1** (`FROZEN.sha256`) y su línea base contra 0.2.0 |
| `regression/` | Corpus permanente de 156 contraejemplos (no se borra; se añade) |
| `crosscheck/` | Cruce con AXIOM: datos, certificado conjunto, sondas de AXS, script para el M4 |
| `results/` | Resultados de referencia y certificado de esta plataforma |
| `docs/` | `AXC1-SPEC.md`, `RFC-0002.md`, `ISSUES.md`, `CROSSCHECK-001.md` |

## Ejecutar en macOS arm64 (M4)

```bash
brew install go                       # python3 viene con las Command Line Tools
ENVKIND=native ./scripts/run_all.sh   # declara 'native' solo si no usas una VM
```
Genera `results/evidence-arm64-darwin-native.json` (tu certificado, con tu entorno declarado) sin pisar el de Linux. Si el verificador lo da por `obsolete`, el motivo nombra los ficheros fuente que difieren. Los cuatro hashes finales de resultados **deben ser** idénticos en cualquier plataforma:

```
839fd58dec44a2aaf1a5dc7be68ab46aa254f65f9c4051b8f023f488bf9a68ce  cases.jsonl
b1520d16b8c6634db9c049d627f5484ea38f4bcb41eef27779f8c079c3278ca7  spec.jsonl  (= machine.jsonl = oracle.jsonl)
```
y los del corpus permanente: `fa2e05fd…` (casos) y `8309665b…` (esperados). Cualquier diferencia es un hallazgo.

## Cruce con AXIOM

```bash
git clone https://github.com/LuigimonSoft/axiom ../axiom        # línea base: commit f4b8c14
ENVKIND=native crosscheck/run_crosscheck.sh ../axiom             # necesita cargo
./scripts/cross_evidence.sh                                       # regenera y verifica el certificado conjunto
```

## Batería adversaria para AXIOM 0.2.1

```bash
python3 battery/axiom_021_adversarial.py --axiom ../axiom/target/release/axiom --full --out informe.json
sha256sum -c battery/FROZEN.sha256       # (Linux)   |   shasum -a 256 -c battery/FROZEN.sha256   (macOS)
```
Las expectativas están escritas desde el RFC 0005, no desde el código de AXIOM, y no se editan para que una versión pase (ver `battery/README.md`).

## `axc/1`

```bash
bin/tcore canon -in fichero.json                 # bytes canónicos, o REJECT <razón>
bin/tcore canon -in fichero.json -hash cert      # H("cert", bytes canónicos)
go test ./cert/ -run AXC1                        # vectores de referencia
python3 spec/diff_fuzz.py bin/tcore 30000 1      # fuzzing diferencial contra la implementación Python
```

## Qué NO se afirma
Ni demostración formal, ni independencia total (las dos implementaciones de `axc/1` y los dos motores aritméticos son del mismo autor), ni ejecución del certificado en un M4 atestada por hardware, ni firma de release. Ver `docs/ISSUES.md`.
