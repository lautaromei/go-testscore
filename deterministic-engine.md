# Motor determinista de scoring — diseño (etapa 1, sin IA)

Requisitos: mismo input ⇒ mismo output byte a byte, rápido, y **sin hardcodear** librerías de
assert ni patrones textuales (`strings.Contains` como string, nombres de testify, etc.).

Principio rector: **clasificar por capacidades semánticas (type system), no por nombres**.
Una regla nunca pregunta "¿es `assert.Equal` de testify?"; pregunta "¿esta llamada puede fallar
el test?" — propiedad derivable de `types.Info` para cualquier librería presente o futura.

## Precedente que valida el enfoque

El vet oficial de Go ya resuelve este problema exacto para printf: el
[printf analyzer](https://pkg.go.dev/golang.org/x/tools/go/analysis) no tiene una lista de
funciones printf-like — detecta *wrappers* automáticamente (función que delega en `fmt.Printf`)
y propaga ese conocimiento entre paquetes vía **Facts** serializables (gob, determinista por
requisito del framework, pensado para caches content-addressed). Mismo mecanismo, aplicado a
asserts, helpers, doubles y SUT. [thelper](https://github.com/kulti/thelper) valida la otra
mitad: detecta helpers genéricamente por firma (`*testing.T` como parámetro), sin listas.

## Arquitectura en capas

```
go/packages (1 sola carga, Tests: true)
        │
Capa 1: CLASIFICADORES (analyzers con Facts — el conocimiento semántico)
  assertsink │ sut │ double │ originflow │ testmodel
        │  (Requires)
Capa 2: DETECTORES (1 analyzer por regla; consumen ResultOf, no re-parsean)
  C1..C6, F1..F6, L1..L8, D1..D5, B1/B3/B4
        │
Capa 3: SCORING (findings ordenados + config versionada → score)
        │
Reportes: JSON canónico │ markdown PR │ SARIF │ TestModel para etapa IA
```

### Capa 1 — clasificadores (donde muere el hardcodeo)

**`assertsink`** — "llamada que puede fallar el test".
Base: los métodos de `testing.TB` (`Error*`, `Fatal*`, `Fail*`, `Skip*`) — interfaz de la
stdlib, único conocimiento a priori. Cierre transitivo vía Facts: si `f(t *testing.T, ...)`
llama a un assert sink pasándole su `t`, `f` es assert sink (exportado como Fact, cruza
paquetes igual que printf wrappers). Resultado: cubre `t.Errorf` directo, testify, `testigo/assert`,
gocmp+Errorf y helpers caseros de cualquier profundidad, sin nombrar ninguno.

**`sut`** — "qué se está testeando".
Package under test = paquete no-`_test` del mismo directorio (regla estructural del toolchain
de Go, no convención nuestra). Llamada-al-SUT = `CallExpr` cuyo callee (`types.Object`)
pertenece a ese paquete. Da también white-box vs black-box (nombre de package del archivo).

**`double`** — "qué es un doble".
Tipo declarado en archivos de test o en paquete `*test` que `types.Implements` una interfaz
que el SUT consume (parámetro de constructor/campo). Estructural puro: no depende de sufijos
`Mock`/`Stub` ni de frameworks. Métodos con estado de registro de llamadas ⇒ spy.

**`originflow`** — "de dónde viene el valor que se asserta".
Clasifica cada argumento de un assert sink por origen:
- `sut-return`: resultado (directo o vía asignación local) de llamada al SUT ⇒ verificación de estado.
- `double-state`: lectura de estado/registro de un double ⇒ verificación de interacción.
- `error-string`: expresión `string` cuyo origen tipado es `(error).Error()` o formateo de un
  `error` (`%v/%s` sobre tipo error) ⇒ F1, sin buscar `strings.Contains` textualmente: cualquier
  comparación/contains/assert con ese origen cae, en cualquier librería.
- `recomputed`: derivado aritméticamente de los mismos inputs que recibió el SUT ⇒ F2.
v1: resolución léxico-tipada intra-función (asignaciones locales, sin aliasing complejo) —
cubre la enorme mayoría de tests reales, que son lineales. v2 (si hace falta precisión):
`buildssa` por paquete. **Evitar callgraph global** (RTA/VTA requieren whole-program y son
caros); los Facts inter-paquete dan el mismo poder para lo que necesitamos.

**`testmodel`** — el IR que consume todo lo demás.
Por cada `TestXxx` y subtest `t.Run` (nombre = string literal, extraíble estáticamente):
nombre, bloques setup/act/assert, llamadas al SUT, asserts clasificados por origen, doubles
usados, imports sensibles (`time.Sleep`, red, fs, testcontainers), LOC por bloque.
**Los nombres de tests y subtests son datos estructurados de primera clase**: forman el índice
documental del paquete (el nombre es la documentación; el comentario no se usa para scoring).

### Capa 2 — detectores

Cada regla de `scoring-rules.md` = un analyzer de ~50-100 líneas que consume el TestModel y
los clasificadores vía `Requires`/`ResultOf`. Agregar una regla nueva no toca parsing ni
clasificación. Ejemplos:

- C1 (interacción vs estado) = contar asserts `double-state` / asserts `sut-return`. Umbral en config.
- F1 (error por string) = asserts con origen `error-string`.
- L1 (eager test) = nº de llamadas-al-SUT distintas cuyos resultados se assertan en un mismo test.
- L4 (assertion helper) = Fact `assertsink` sobre función que no es Test ni está en paquete del dueño del API.
- D1 = `time.Sleep` en cuerpo de test (types: función `time.Sleep`, no texto).

### Capa 3 — scoring

`score = Σ peso(regla) × hallazgos normalizados por tamaño de paquete`, pesos en YAML
versionado. El checksum del config y la versión de la tool viajan en el reporte: dos scores
solo son comparables si comparten ambos.

## Determinismo — amenazas concretas en Go y mitigación

| Amenaza | Mitigación |
|---|---|
| Iteración de maps es aleatoria por diseño | Prohibido emitir iterando maps; todo finding pasa por sort canónico final (path, line, col, ruleID, message). Lint interno del propio proyecto para vigilarlo |
| Paralelismo del driver (orden de llegada) | Los workers solo acumulan; el orden lo impone el sort final, no la ejecución |
| Líneas cambian con cualquier edit → baselines inestables | Fingerprint estable por finding: `hash(ruleID + path relativo + nombre función contenedora + hash normalizado del cuerpo)` — estilo SARIF partialFingerprints. Sobrevive a moves/reformats; permite ratchet |
| Versiones distintas de tool/toolchain/config | Tripleta `(toolVersion, goVersion, configChecksum)` embebida en el reporte; el modo CI falla si el baseline fue generado con otra tripleta |
| Timestamps/entorno en el output | Cuerpo del reporte 100% libre de tiempo, hostname, paths absolutos. JSON canónico (claves ordenadas) |
| Facts corruptos entre versiones | gob determinista es requisito documentado del framework analysis; cache keyed por hash de contenido |
| Regresiones del propio scorer | Golden tests: corpus fijo (este repo) → output esperado byte a byte en CI |

## Velocidad

Lo caro es **cargar y type-checkear**, no analizar. Diseño alrededor de eso:

1. **Una sola llamada** a `go/packages.Load` (`NeedSyntax|NeedTypes|NeedTypesInfo`, `Tests: true`)
   por módulo; todos los analyzers comparten el resultado (es exactamente lo que hace multichecker).
2. Análisis por paquete = embarrassingly parallel; merge ordenado al final.
3. **Cache content-addressed**: key = hash(archivos del paquete + deps directas + toolVersion +
   configChecksum) → findings serializados. Precedente: golangci-lint cacheando facts de
   go/analysis logró [10x en corridas repetidas](https://github.com/golangci/golangci-lint/pull/699).
4. **Modo diff para PR**: solo paquetes con `_test.go` tocados se re-analizan; el resto sale del
   cache. Con cache caliente, un PR típico = segundos.
5. Sin SSA ni callgraph en v1 (originflow léxico-tipado). `buildssa` es por-paquete y cacheable
   si v2 lo necesita; callgraph whole-program (RTA/VTA) queda explícitamente fuera.
6. Mutation testing (B2) fuera del camino rápido: job nocturno separado, alimenta el mismo
   formato de reporte.

## Extensibilidad sin hardcode — tres niveles

1. **Core semántico** (Go): clasificadores por capacidades. Cero nombres de librerías. Nuevas
   librerías de assert/mocking funcionan solas mientras terminen llamando a `testing.TB` — y
   todas lo hacen, es la única forma de fallar un test en Go.
2. **Config declarativa** (YAML versionado): pesos, umbrales (ratio C1, LOC setup L3), y un
   escape hatch: declarar sinks/doubles extra por import path para casos exóticos (ej. una
   librería que falla vía `panic` propio). Extensión, nunca requisito.
3. **Reglas de proyecto ad-hoc**: [ruleguard](https://github.com/quasilyte/go-ruleguard)/gogrep
   como plugin opcional — patrones tipados declarativos (`Match` + `Where` con filtros de tipos),
   cargados en runtime, deterministas, sin recompilar la tool. Para reglas locales de un equipo
   que no ameritan un detector en el core.

## Detección multipaquete

El mecanismo de Facts es el puente entre paquetes; el driver analiza en orden topológico de
dependencias, así que cuando se analiza un paquete, los Facts de todo lo que importa ya existen.
Cuatro flujos multipaquete concretos:

1. **Assert sinks remotos**: helper en `internal/testutil` que envuelve `t.Fatalf` → Fact
   `isAssertSink` sobre el `types.Func`; cualquier paquete que lo importe lo ve clasificado.
2. **Doubles remotos**: `producttest.NewRepository` → Fact `isDouble` exportado desde
   `producttest`; `auctions_test` lo importa ya clasificado. Cubre la convención de paquetes
   `footest` (Google Style) sin depender del sufijo: la clasificación es estructural
   (`types.Implements` sobre interfaz consumida por algún SUT), el sufijo solo refuerza.
3. **Capacidades de I/O transitivas** (la clave para clasificar tests): mismo cierre transitivo
   que assertsink pero con raíces en los límites de I/O de la stdlib — finitos y estables:
   `net.Dial`/`net/http` (cliente), `database/sql`, `os/exec`, apertura de archivos, `syscall`.
   Función que alcanza una raíz adquiere el Fact de capacidad (`net`, `proc`, `fs`, …) y lo
   propaga a sus callers. Así `startPostgres(t)` definido en otro paquete marca con `net+proc`
   a todo test que lo llame, sin nombrar testcontainers.
   - Dependencias de terceros (pgx, testcontainers-go): dos vías, complementarias —
     (a) analizar deps con el mismo pipeline (Facts content-addressed: se calcula una vez por
     versión de dependencia y queda en cache); (b) mapa declarativo import-path → capacidades
     en el config para librerías con CGO/syscall opacas. (a) default, (b) escape hatch.
4. **Acoplamiento cross-package**: test del paquete A que asserta sobre internals/doubles del
   paquete B (ej. test de `httpapi` verificando llamadas al repo de `auctions`) = smell C1/C5
   amplificado — el TestModel registra el paquete dueño de cada double usado, comparar con el
   SUT del test es trivial.

## Clasificación unit/integration/e2e y métrica de pirámide

Nada de carpetas, sufijos `_integration_test.go` ni build tags como fuente de verdad: eso es
**intención declarada**. La tool computa la **clasificación detectada** por dos ejes ortogonales
(SWE at Google ch11 los separa explícitamente):

**Eje 1 — Size** (costo/determinismo), derivado de las capacidades transitivas del punto 3:
- `small`: sin I/O, sin red, sin disco, sin sleep, un proceso.
- `medium`: localhost solamente (`httptest.Server`, contenedor local, `database/sql` a loopback).
- `large`: red externa, multi-máquina, URLs desde env (`os.Getenv` alimentando un cliente HTTP).

**Eje 2 — Scope** (cuánto sistema ejercita), derivado de la composición del fixture:
- Qué implementaciones se cablean en el constructor del SUT: ¿doubles (`footest`) o
  implementaciones reales de otros paquetes del módulo? Contar paquetes internos *reales*
  cableados = amplitud.
- Punto de entrada: ¿se ejercita por el borde exterior (handler HTTP vía `httptest`) o por
  llamada directa al servicio?
- `narrow` (SUT + doubles) / `medium` (≥2 capas reales del módulo) / `broad` (entrada por el
  adaptador exterior + capas reales).

**La matriz size × scope es la métrica**. La distribución por módulo (ej. 78% small/narrow,
15% medium, 7% large/broad) se compara contra un target en config versionada — default 80/15/5
(Google), pero configurable por proyecto ("design your own pyramid": honeycomb para
microservicios, etc.). El modo PR reporta el **delta de distribución**: "este PR agrega 6 tests,
5 son medium+ — la pirámide se invierte".

Detectores nuevos que caen gratis de la matriz:

| Detector | Qué detecta | Por qué importa |
|---|---|---|
| Cuadrante inválido `narrow × large` | test unitario que exige Docker/red | exactamente el dolor de "levantar 10 dependencias para un test que no lo necesita" |
| Cuadrante `broad × small` | e2e simulado 100% con doubles | puede ser legítimo (sociable tests) pero merece ojo: confianza aparente |
| Intención ≠ detección | build tag `integration` en test small, o test sin tag con capacidad `net` | clasificación honesta; el tag deja de mentir |
| Skip-rate potencial | tests con `testing.Short()` / `SkipIfProviderIsNotHealthy` que se saltan sin Docker | **cobertura fantasma**: suite verde con N% de tests nunca ejecutados en CI — % reportado |
| Fake sin contract test | paquete expone fake + existe impl real + ningún acceptance test compartido corre contra ambas | SWE at Google ch13: los fakes deben validarse contra el contrato de la impl real; Google Style: acceptance tests estilo `testing/fstest.TestFS` |

**Reglas con umbral por clase**: los detectores de calidad no aplican igual en cada celda.
En config, umbrales por clase: setup largo es normal en integration (L3 relajado), `time.Sleep`
es aún más grave (D1 reforzado), y en e2e la verificación de interacción sobre internals es
smell máximo — un e2e debe afirmar resultados observables por el borde público (respuesta HTTP,
estado consultable vía API), no llamadas a repos internos (C1 con peso e2e).

## Frontera con la etapa 2 (IA)

La etapa 1 emite, además del score, el **TestModel en JSON**: por test — nombre, asserts
clasificados, llamadas al SUT, doubles, sentinels de error afirmados. La IA de la etapa 2
consume ese JSON como ground truth y **nunca re-deriva hechos**; solo agrega lo indecidible
estáticamente: matching semántico nombre-de-test ↔ regla de negocio (B1 fino) y juicio de
legibilidad. Así la parte no determinista queda aislada y auditable contra el modelo determinista.
