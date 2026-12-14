# axc/1 — Especificación normativa de la codificación canónica y el hash

Revisión normativa: **1.2** (ver §10 para el historial de revisiones y qué certificados siguen siendo válidos). Palabras **DEBE**, **NO DEBE**, **PUEDE** como en RFC 2119.
Vectores de referencia: `spec/axc1-vectors.json` (20 positivos, 41 negativos, 7 de hash). Implementaciones de referencia: `cert/axc1.go` (Go) y `oracle/axc1.py` (Python). Una tercera implementación (p. ej. Rust) es conforme si y solo si pasa todos los vectores.

## 1. Modelo de valores

Un valor es exactamente uno de: `null`, booleano, cadena, entero, arreglo, objeto.

- **Cadena:** secuencia de *escalares Unicode* (U+0000–U+10FFFF salvo sustitutos U+D800–U+DFFF). No se aplica ninguna normalización Unicode (NFC/NFD): `é` precompuesta y `e`+U+0301 son valores distintos.
- **Entero:** entero matemático con |n| ≤ 2^53. **No existe** el cero negativo. Todo valor mayor (I64, semillas, contadores grandes) DEBE transportarse como cadena decimal.
- **No hay números de coma flotante** de ningún tipo (`1.5`, `1e3`, `1.0`, `NaN`, `Infinity`).
- **Objeto:** conjunto de pares clave/valor. Las claves DEBEN ser ASCII (bytes 0x00–0x7F) y DEBEN ser únicas tras decodificar escapes.
- **Profundidad:** el anidamiento de arreglos y objetos NO DEBE superar 64 niveles (un `[]` en la raíz es profundidad 1).

## 2. Decodificación estricta (JSON de entrada → valor)

Un decodificador conforme DEBE **rechazar** (no corregir, no sustituir) la entrada si:

1. no es UTF-8 válido (incluye secuencias sobrelargas y sustitutos codificados en UTF-8);
2. empieza por una marca BOM (EF BB BF);
3. contiene una clave duplicada, comparada tras decodificar escapes (`{"a":1,"\u0061":2}` se rechaza);
4. contiene una clave no ASCII, incluso escrita mediante escape (`"\u00e9"`);
5. contiene un sustituto suelto en un escape (`\ud800` sin pareja baja válida, o `\udc00` solo);
6. contiene un número que no es un entero JSON válido en rango, incluidos `-0`, ceros a la izquierda, `+1`, `.5`, `1.`, exponentes y enteros con |n| > 2^53;
7. contiene un carácter de control (< U+0020) sin escapar dentro de una cadena;
8. contiene `NaN`, `Infinity`, comentarios, comillas simples, claves sin comillas, comas finales o texto tras el valor raíz;
9. supera la profundidad máxima;
10. no está sintácticamente bien formado según RFC 8259 en cualquier otro aspecto.

Entre tokens solo se admite espacio en blanco JSON: espacio, tabulador, LF y CR. Cualquier otro (form feed, U+00A0, etc.) se rechaza. Los escapes `\uXXXX` aceptan mayúsculas y minúsculas; `\/` se acepta y se decodifica a `/`.

## 3. Codificación canónica (valor → bytes)

La salida son bytes UTF-8, sin espacio en blanco, sin salto de línea final.

- `null`, `true`, `false` en minúsculas.
- **Enteros:** decimal, sin `+`, sin ceros a la izquierda, sin `-` salvo en negativos.
- **Arreglos:** `[` elementos separados por `,` `]`, en el orden dado.
- **Objetos:** `{` pares `"clave":valor` separados por `,` `}`, con las claves **ordenadas por sus bytes UTF-8** (aquí, como son ASCII, orden de punto de código).
- **Cadenas** (y claves), entre comillas dobles. Se escapan **únicamente**:

| Carácter | Salida |
|---|---|
| `"` | `\"` |
| `\` | `\\` |
| U+0008 | `\b` |
| U+0009 | `\t` |
| U+000A | `\n` |
| U+000C | `\f` |
| U+000D | `\r` |
| cualquier otro < U+0020 | `\u00xx` con **hexadecimal en minúsculas** (4 dígitos) |

**Todo lo demás se escribe tal cual en UTF-8**, incluidos `/`, U+007F (DEL), U+2028, U+2029, `<`, `>`, `&`, `'` y los caracteres fuera del plano básico (que **no** se escriben como pares de sustitutos). Esta regla coincide con RFC 8785 (JCS) para las cadenas.

## 4. Hash con separación de dominios

```
H(dominio, datos) = SHA-256( "axc/1" ∥ 0x00 ∥ dominio ∥ 0x00 ∥ u64_big_endian(len(datos)) ∥ datos )
```
Se escribe **`axc1-sha256:<64 hex en minúsculas>`**. Esa etiqueta distingue un hash *con dominio* de un SHA-256 convencional (el de `sha256sum`/`shasum`, que se escribe `sha256:<hex>` donde haga falta citarlo y es un valor distinto, porque aquí se hashean además el prefijo, el dominio y la longitud). Un verificador DEBE rechazar un hash con dominio escrito sin la etiqueta. `dominio` es una cadena ASCII. El prefijo de longitud evita ambigüedades de frontera: `H("a","bc") ≠ H("ab","c")`. Dominios definidos: `cert`, `file`, `manifest`, `axs`, `axir`, `axn`, `cx`, `patch`, `contract`. Un identificador de certificado es `H("cert", bytes canónicos del certificado sin su campo "id")`.

**Certificados:** todo certificado DEBE llevar, dentro del material que cubre su `id`, `enc_rev` (la revisión normativa con la que se emitió), `enc_spec` (hash con dominio `file` de los bytes de este documento) y `enc_vectors` (ídem de `spec/axc1-vectors.json`). Un verificador DEBE tratar como **histórico y no vigente** un certificado cuyo `enc_rev` no sea el suyo o no exista, y como `obsolete` uno cuyos `enc_spec`/`enc_vectors` ya no coincidan con los ficheros que tiene.

## 5. Conformidad

Una implementación es conforme **si y solo si**, para cada vector de `spec/axc1-vectors.json`:

- `result = "ok"`: acepta la entrada, produce exactamente `canonical_hex` y `H("cert", esos bytes) = hash_cert`;
- `result = "reject"`: rechaza la entrada (la razón es informativa y no se compara);
- y para cada `hash_vectors[]`: `H(dominio, datos) = hash`.

Se recomienda además fuzzing diferencial frente a otra implementación (`spec/diff_fuzz.py`) y comprobar que la salida canónica es un punto fijo: `canon(canon(x)) = canon(x)`.

## 6. Qué cubren y qué no cubren los vectores

Cubren: orden de claves, todos los escapes, caracteres que los codificadores comunes tratan distinto (U+2028/9, DEL, no-BMP, `/`), ausencia de normalización, cotas de enteros, profundidad 64/65, 41 clases de rechazo.
**No** cubren: rendimiento ni entradas gigantes (el límite de tamaño total es decisión de cada aplicación), ni claves no ASCII (rechazadas a propósito), ni semántica de los campos del certificado (ver RFC 0002).

## 7. Evidencia de calidad de esta especificación

- 61 vectores: los positivos tienen la salida esperada **escrita a mano** y comprobada contra Python (no son "lo que sale del código").
- Fuzzing diferencial Go ⇄ Python: 60.000 entradas mutadas, 0 desacuerdos. Se comprobó que el fuzzer **detecta** cuatro defectos plantados a propósito (escapar DEL, permitir claves duplicadas, aceptar `-0`, profundidad 65).
- Fuzzer nativo de Go (idempotencia, no entra en pánico): 735.901 ejecuciones sin fallos.
- Ambas implementaciones son del mismo autor y comparten esta lectura de la especificación: **un malentendido común no se detectaría.** La tercera implementación (AXIOM, Rust) es justamente lo que lo cerraría.

## 8. Limitaciones conocidas

1. Claves solo ASCII (decisión para evitar la diferencia entre orden UTF-8 y UTF-16 de JCS).
2. Enteros limitados a 2^53 por compatibilidad con consumidores que usan IEEE 754.
3. Sin normalización Unicode: dos cadenas visualmente idénticas pueden dar hashes distintos. Es intencionado; normalizar sería una regla autorizada aparte.
4. No hay límite de tamaño total en la especificación.

## 9. Historial: defecto de la versión 1.0 (corregido en 1.1)

La versión 1.0 no especificaba el escape de cadenas: delegaba en el codificador de Go (`encoding/json`). Comprobado con Go 1.22.2:

- bytes inválidos como `\xff\xfe` se **sustituían en silencio por U+FFFD**, de modo que cadenas distintas daban el mismo hash;
- U+2028 y U+2029 se escapaban como `\u2028`/`\u2029` (peculiaridad de Go; JCS y la mayoría de codificadores no lo hacen), lo que haría que otra implementación diera hashes distintos;
- el escape de `\b` y `\f` depende de la versión de Go.

Se detectó al recibir la petición de AXIOM de reimplementar el formato (RFC 0005 §3), antes de que existiera ninguna otra implementación. Los certificados emitidos con 1.0 **no** son válidos bajo 1.1 y han sido regenerados.

## 10. Revisiones

| Revisión | Estado | Qué cambia | Certificados |
|---|---|---|---|
| 1.0 | **Defectuosa, histórica** | Escape de cadenas delegado en `encoding/json` de Go (ver §9). Hashes escritos `sha256:` | No vigentes. Se conservan como registro (`docs/examples/`) |
| 1.1 | **Superada** | Escape explícito, rechazo de entradas inválidas, vectores. Hashes aún escritos `sha256:`, indistinguibles de un SHA-256 convencional; certificados sin `enc_rev` | No vigentes |
| **1.2** | **Vigente** | Misma codificación canónica de bytes que 1.1 (los vectores de bytes no cambian). Añade la etiqueta `axc1-sha256:`, los campos `enc_rev`/`enc_spec`/`enc_vectors`, y el inventario por fichero `source_files` | Vigentes |

Motivo de 1.2: las revisiones 1.0 y 1.1 compartían identificador (`axc/1`) y prefijo de hash, de modo que un certificado antiguo no se distinguía de uno nuevo (observado por AXIOM, RFC 0006 §2). Regla: **cualquier cambio al texto de este documento o a los vectores es un cambio de revisión** y deja obsoletos los certificados anteriores, porque su `enc_spec` o `enc_vectors` dejará de coincidir.
