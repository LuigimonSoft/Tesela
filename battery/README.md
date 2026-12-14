# Batería adversaria independiente contra AXIOM 0.2.1

**Qué es.** 40+ pruebas escritas a partir del texto del RFC 0005 y de la especificación de Tesela, **no** del código de AXIOM.
**Congelada.** `FROZEN.sha256` contiene el hash de `axiom_021_adversarial.py` y de `EXPECTATIONS.md`. Si AXIOM cambia una expectativa para que su versión pase, el hash lo delata.
**Regla única de adaptación.** Si la interfaz de 0.2.1 difiere de la supuesta (ver `INTERFACE` en el script), se adaptan **solo** las funciones extractoras (`cli`, `wire_many`, `run_axm`, `graph_json`). Nunca una expectativa.

```bash
python3 battery/axiom_021_adversarial.py --axiom /ruta/axiom --full --out informe.json
python3 battery/axiom_021_adversarial.py --axiom /ruta/axiom --print-cmd "{bin} print {file}"   # cuando exista `print`
```
Estados: `PASS`, `FAIL`, `SKIP` (no se encontró la interfaz necesaria: **nunca** cuenta como éxito), `INFO` (observación sin veredicto), `ERROR`.
Requiere `bin/tcore` (referencia aritmética) y `results/`, `regression/` de este repositorio.

## Línea base: AXIOM 0.2.0 (commit f4b8c14) — `baseline-0.2.0-report.json`
Sirve para demostrar que la batería no está ajustada a nada: falla donde 0.2.0 es defectuoso, pasa donde es correcto, y omite (no aprueba) lo que 0.2.0 no implementa.

## Corrección antes de congelar
La primera versión trataba una operación vacía como fallo de transporte. Era un error de la batería (una operación vacía es hex válido y su resultado definido es `bad_op`); se corrigió antes del congelado y se registra aquí.
