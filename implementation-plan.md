# Plan de implementación de `testscore` — paso a paso

Plan ejecutable para implementar el motor determinista descrito en `deterministic-engine.md`,
con las reglas de `scoring-rules.md`. Escrito para ejecutarse en orden estricto, un paso por
sesión de trabajo. **No saltar pasos ni fusionarlos.** Cada paso termina con criterios de
aceptación verificables; si no se cumplen, no avanzar.

## Estado de implementación

La v1 quedó completada el 3 de julio de 2026. Cada paso conserva su commit independiente:

| Paso | Estado | Commit |
|---:|---|---|
| 0 | completado | `4336935` |
| 1 | completado | `1d576df` |
| 2 | completado | `ada009d` |
| 3 | completado | `eb498ab` |
| 4 | completado | `e16b4a4` |
| 5 | completado | `69c0a00` |
| 6 | completado | `f3c9d29` |
| 7 | completado | `90d17fd` |
| 8 | completado | `268eec2` |
| 9 | completado | `393d138` |
| 10 | completado | `94149b9` |
| 11 | completado | `b5205bc` |
| 12 | completado | `step 12` |

Validación final: `go build ./...`, `go vet ./...`, `go test ./...`, `go test -race ./...`
y comparación byte a byte de dos ejecuciones de `testscore -json ./...`. El modo `-diff`
continúa fuera de v1, tal como se especifica en el paso 11.

## Reglas globales (aplican a TODO paso)

1. **Determinismo obligatorio**:
   - PROHIBIDO emitir findings/output iterando un `map` directamente. Siempre: volcar a slice,
     `sort.Slice` con criterio total (PkgPath, File, Line, Col, RuleID, Message), después emitir.
   - PROHIBIDO `time.Now()`, `os.Hostname()`, rutas absolutas o números aleatorios en cualquier
     output. Rutas siempre relativas al módulo analizado.
   - JSON siempre con structs (orden de campos fijo), nunca `map[string]any`.
2. **Dependencias permitidas**: `golang.org/x/tools` y `gopkg.in/yaml.v3`. Nada más sin
   justificación escrita en el PR.
3. **PROHIBIDO analizar código fuente como texto** (regex/strings sobre el source). Todo se
   decide con `go/ast` + `go/types`. Si un paso parece necesitar regex, el diseño está mal leído.
4. **PROHIBIDO hardcodear librerías de test** (testify, testigo, gomock...). Los únicos nombres
   permitidos en el código son de la **stdlib** (`testing`, `net`, `os`, `time`, ...): son los
   axiomas del sistema.
5. Cada paso: `go build ./... && go vet ./... && go test ./...` en verde antes de commit.
   Un commit por paso, mensaje `step N: <título>`.
6. Tests de analyzers: usar `golang.org/x/tools/go/analysis/analysistest` con directorios
   `testdata/src/<caso>/` — es el mecanismo estándar, no inventar harness propio.
7. Corpus golden: este repo (`testigo-usage`). La tool vive en repo/módulo aparte.

## Paso 0 — Esqueleto del módulo

Crear módulo nuevo (directorio hermano, no dentro de testigo-usage):

```
testscore/
├── go.mod                    (module github.com/lautaromei/testscore)
├── cmd/testscore/main.go     (CLI mínimo)
├── internal/load/load.go
├── internal/classify/        (analyzers de capa 1)
├── internal/detect/          (analyzers de capa 2)
├── internal/model/           (TestModel, Finding, Report)
├── internal/score/           (scoring + config)
└── internal/report/          (render JSON/markdown)
```

`main.go` v0: parsea `testscore [-json] <patterns...>`, imprime "not implemented", exit 2.

**Aceptación**: `go build ./...` verde; `go run ./cmd/testscore ./...` imprime el mensaje.

## Paso 1 — Loader con variantes de test normalizadas

`internal/load/load.go`:

```go
type Corpus struct {
    Dir  string               // raíz del módulo analizado
    Pkgs []*packages.Package  // ordenados por ID, deduplicados
}
func Load(dir string, patterns ...string) (*Corpus, error)
```

Config de `packages.Load`: `Mode: NeedName|NeedFiles|NeedSyntax|NeedTypes|NeedTypesInfo|NeedImports|NeedDeps|NeedModule`, `Tests: true`, `Dir: dir`.

**Trampa conocida (leer dos veces)**: con `Tests: true`, por cada paquete `foo` con tests
aparecen hasta 4 variantes: `foo` (sin tests), `foo [foo.test]` (foo recompilado con sus
`_test.go` internos), `foo_test [foo.test]` (test package externo) y `foo.test` (binario main
sintético). Regla de normalización:
- Descartar `foo.test` (main sintético): `strings.HasSuffix(pkg.PkgPath, ".test")` o
  `pkg.Name == "main"` con ID terminando en `.test`.
- Conservar las variantes `[foo.test]` — son las que contienen los tests.
- Descartar `foo` pelado cuando existe `foo [foo.test]` (mismo PkgPath, ID distinto).
- Ordenar resultado por `pkg.ID`.

**Aceptación**: test que carga testigo-usage y verifica: (a) ninguna variante `.test` presente,
(b) `internal/auctions` aparece una sola vez (la variante con tests), (c) dos llamadas a `Load`
devuelven exactamente el mismo slice de IDs.

## Paso 2 — Clasificador `assertsink`

`internal/classify/assertsink.go`. Analyzer `assertsink` con Fact:

```go
type IsAssertSink struct{}          // sobre *types.Func
func (*IsAssertSink) AFact()        {}
```

Algoritmo:
1. Raíces (axioma stdlib): llamada a método con nombre en
   `{Error, Errorf, Fatal, Fatalf, Fail, FailNow, Skip, Skipf, SkipNow}` cuyo receiver sea
   `*testing.T`, `*testing.B`, `*testing.F` o `testing.TB` (comparar por `types.Type` del
   paquete `testing`, no por string del nombre del tipo).
2. Una función es sink si: recibe `*testing.T`/`testing.TB` (param o receiver) Y su cuerpo
   contiene una llamada a una raíz o a una función ya marcada con `IsAssertSink` (Fact
   importado — cubre helpers de otros paquetes y librerías de assert enteras).
3. Iterar hasta punto fijo dentro del paquete (un helper puede llamar a otro helper local
   definido más abajo).
4. Exportar `pass.ExportObjectFact(fn, &IsAssertSink{})` por cada sink.
5. `ResultType`: `map[*types.Func]bool` con los sinks visibles en el paquete (raíces no
   incluidas, solo funciones clasificadas).

**Aceptación**: `analysistest` con testdata que incluya: helper directo (`func check(t *testing.T)`
que llama `t.Fatalf`), helper indirecto (llama al helper), helper en paquete separado importado,
y una función con `*testing.T` que NO asserta (solo setup, retorna valores) → no marcada.

## Paso 3 — Clasificador `sut`

`internal/classify/sut.go`. Analyzer `sut`, `Requires: []*analysis.Analyzer{}` (independiente).

```go
type SUTInfo struct {
    SUTPkg   *types.Package // paquete bajo test; nil si el paquete no es de tests
    WhiteBox bool           // true si los tests viven en el package interno
}
```

Reglas:
- Paquete `foo_test` (Name termina en `_test`): SUT = el import cuyo `types.Package.Path()`
  coincide con `PkgPath` sin el sufijo de variante. `WhiteBox = false`.
- Variante `foo [foo.test]`: SUT = el propio paquete. `WhiteBox = true` **solo si** algún
  archivo `_test.go` de esa variante contiene funciones `TestXxx` (si solo tiene
  `export_test.go` sin tests, no cuenta como white-box: es el patrón legítimo).
- Función auxiliar exportada: `IsSUTCall(info *types.Info, call *ast.CallExpr, sut *types.Package) bool`
  — el `types.Object` del callee pertenece al SUT.

**Aceptación**: testdata con package interno con tests, package externo, y `export_test.go` solo.

## Paso 4 — Clasificador `capability`

`internal/classify/capability.go`. Analyzer `capability` con Fact transitivo:

```go
type CapSet uint16
const (
    CapNet CapSet = 1 << iota  // red no-loopback
    CapLoopback                // httptest.Server, net a localhost explícito
    CapFS                      // filesystem fuera de t.TempDir/testdata
    CapProc                    // os/exec, procesos
    CapEnv                     // os.Getenv y variantes
    CapSleep                   // time.Sleep
    CapDB                      // database/sql.Open y drivers
)
type HasCapability struct{ Caps CapSet }  // sobre *types.Func
func (*HasCapability) AFact() {}
```

Tabla de raíces (única tabla de datos permitida; stdlib = axiomas), como slice ordenado:

| Paquete | Símbolo | Cap |
|---|---|---|
| `net` | `Dial`, `DialTimeout`, `Listen` | CapNet |
| `net/http` | `(*Client).Do/Get/Post/PostForm/Head`, `Get`, `Post`, ... | CapNet |
| `net/http/httptest` | `NewServer`, `NewTLSServer` | CapLoopback |
| `database/sql` | `Open`, `OpenDB` | CapDB |
| `os/exec` | `Command`, `CommandContext` | CapProc |
| `os` | `Open`, `Create`, `ReadFile`, `WriteFile`, `Mkdir*`, `Remove*` | CapFS |
| `os` | `Getenv`, `LookupEnv` | CapEnv |
| `time` | `Sleep` | CapSleep |

Propagación: función que llama a una raíz o a función con Fact `HasCapability` acumula
(OR de bits) esas caps. Punto fijo local + Facts para cruce de paquetes (idéntico al paso 2).
Excepción FS: llamadas cuyo argumento deriva de `t.TempDir()` o de path literal bajo `testdata/`
no marcan CapFS (chequeo del origen del arg, mismo mecanismo del paso 6).
Terceros: al analizar con `NeedDeps`, las deps con fuente disponible se clasifican solas.
Fallback: `capability_overrides.yaml` con `importpath → caps` para deps opacas (cargar solo si
existe; formato documentado en el archivo de ejemplo).

**Aceptación**: testdata con: test que llama helper local que llama `sql.Open` → CapDB; helper
en otro paquete con `time.Sleep` → CapSleep propagado; uso de `t.TempDir()` → sin CapFS.

## Paso 5 — Clasificador `double`

`internal/classify/double.go`. Fact `IsDouble struct{ Spy bool }` sobre `*types.TypeName`.

Reglas:
1. Candidato: tipo declarado en archivo `_test.go` o en paquete cuyo nombre termina en `test`
   (convención `footest` — refuerzo, no requisito).
2. Confirmación estructural: `types.Implements(T o *T, iface)` para alguna interfaz que aparezca
   como parámetro de función/constructor exportado de algún paquete no-test del módulo.
   (Construir el set de "interfaces consumidas" una vez por módulo, ordenado.)
3. `Spy = true` si el tipo tiene campos de slice/map que se escriben en sus métodos de interfaz
   (registro de llamadas) o métodos exportados que devuelven esos campos.

**Aceptación**: testdata con: double en `_test.go`, double en paquete `xxxtest`, struct de test
que NO implementa interfaz consumida (fixture de datos) → no marcada.

## Paso 6 — TestModel (el IR)

`internal/model/model.go` + analyzer `testmodel` en `internal/classify/testmodel.go`,
`Requires: assertsink, sut, capability, double`.

```go
type TestModel struct {
    Module   string      `json:"module"`
    Packages []PkgModel  `json:"packages"` // sorted PkgPath
}
type PkgModel struct {
    PkgPath  string      `json:"pkgPath"`
    SUT      string      `json:"sut"`
    WhiteBox bool        `json:"whiteBox"`
    Tests    []TestFunc  `json:"tests"`   // sorted Name
}
type TestFunc struct {
    Name     string     `json:"name"`      // TestXxx o TestXxx/subtest (t.Run literal)
    File     string     `json:"file"`      // relativo al módulo
    Line     int        `json:"line"`
    SetupLOC int        `json:"setupLOC"`
    Caps     []string   `json:"caps"`      // nombres de CapSet, sorted
    SUTCalls []SUTCall  `json:"sutCalls"`
    Asserts  []Assert   `json:"asserts"`
    Doubles  []DoubleUse `json:"doubles"`
}
type Assert struct {
    Line   int    `json:"line"`
    Origin string `json:"origin"` // "sut-return" | "double-state" | "error-string" | "literal" | "unknown"
}
```

Clasificación de `Origin` (v1, intra-función, sin SSA): para cada argumento de una llamada a
assert sink, resolver identificadores a su asignación local más cercana (recorrer el bloque
hacia atrás):
- resultado de `IsSUTCall` → `sut-return`
- selector/llamada sobre valor cuyo tipo tiene Fact `IsDouble` → `double-state`
- expresión de tipo `string` cuyo origen contiene llamada a método `Error()` de un tipo que
  implementa `error`, o `fmt.Sprintf/Sprint` con arg de tipo `error` → `error-string`
- literal/const → `literal`
- resto → `unknown` (NUNCA adivinar; `unknown` es un resultado válido)

Subtests: `t.Run("nombre", func(t *testing.T){...})` con string literal → TestFunc separado
`Parent/nombre`. Si el nombre no es literal (variable, sprintf), registrar como
`Parent/<dynamic>` — no intentar evaluarlo.

`SetupLOC`: líneas desde el inicio del cuerpo hasta la primera llamada al SUT (exclusive).

**Aceptación**: correr contra `testigo-usage/internal/auctions` y verificar a mano en el JSON:
`TestService_PlaceBid_AcceptsFirstBid` tiene asserts `sut-return` Y `double-state` (usa spy
de notifier), caps vacías, doubles de 4 paquetes. Snapshot de este JSON = primer golden
(`testdata/golden/auctions.json`), comparación byte a byte.

## Paso 7 — Primeros detectores

`internal/detect/`, un archivo por regla, `Requires: testmodel`. Cada uno emite
`analysis.Diagnostic` con `Category = ruleID`. Implementar en este orden:

1. **F1** `error-string-compare`: assert con `Origin == "error-string"`.
2. **D1** `sleep-in-test`: TestFunc con `CapSleep`.
3. **L4** `assertion-helper`: Fact `IsAssertSink` sobre función que no es `TestXxx` ni
   fixture/setup (setup legítimo: sink cuyo único fail es `t.Fatal` ante error de preparación —
   v1: marcar igual, severidad baja, refinar después).
4. **C1** `interaction-ratio`: por TestFunc, `ratio = double-state / max(1, sut-return)`;
   finding si `ratio > umbral` (default 2.0, configurable).

**Aceptación**: `analysistest` por detector con casos positivo/negativo mínimos (usar
`// want "..."` comments, formato estándar de analysistest).

## Paso 8 — Size × Scope y pirámide

`internal/detect/pyramid.go`, consume TestModel:

- **Size**: `large` si CapNet o CapEnv-alimentando-cliente-HTTP; `medium` si CapLoopback,
  CapDB o CapProc; si no, `small`.
- **Scope**: contar paquetes internos del módulo cuyas implementaciones **reales** (tipos sin
  Fact `IsDouble`) se instancian en el test y se pasan al constructor del SUT.
  `narrow` = 0 reales (solo doubles); `medium` = 1–2; `broad` = ≥3 o entrada vía
  `httptest.Server` sobre el handler del módulo.
- Agregar a `PkgModel`: `Size`, `Scope` por test; a `TestModel`: matriz de distribución
  (struct fijo 3×3, no map).
- Detectores: **P2** (`narrow`×`large`), **P3** (build tag/nombre vs detección), **P4**
  (skip condicional: llamada a método `Skip*` de testing.TB dentro de `if` — reportar % por paquete).

**Aceptación**: contra testigo-usage: tests de `internal/*` con doubles → `small/narrow`;
`cmd/api/httpapi` e2e con testcontainers → `medium|large / broad`; los tests de postgres
aparecen en P4 (skip sin Docker). Actualizar golden.

## Paso 9 — Scoring, config y reporte canónico

- `internal/score/config.go`: YAML → struct tipada. Campos: pesos por regla, umbrales
  (C1 ratio, L3 setup, targets de pirámide 3×3), severidad por clase de test. Default embebido
  (`//go:embed default.yaml`). `ConfigChecksum = sha256(bytes del yaml efectivo)`.
- `internal/model/finding.go`:

```go
type Finding struct {
    Rule        string `json:"rule"`
    Severity    string `json:"severity"`
    PkgPath     string `json:"pkgPath"`
    File        string `json:"file"`
    Line        int    `json:"line"`
    TestName    string `json:"testName"`
    Message     string `json:"message"`
    Fingerprint string `json:"fingerprint"`
}
```

- Fingerprint: `sha256(rule + "\x00" + file + "\x00" + funcContenedora + "\x00" + cuerpoNormalizado)[:16]`
  hex, donde cuerpoNormalizado = `types.ExprString`/`format.Node` del cuerpo de la función sin
  posiciones. NO incluir número de línea.
- Reporte: `Report{ToolVersion, GoVersion, ConfigChecksum, Scores, Findings, Matrix}` —
  findings ordenados por la clave total del punto 1 global. `json.MarshalIndent` de structs.
- Score por categoría: `100 - Σ(peso × findings) / testCount`, floor 0, redondeo fijo
  (`math.Round(x*10)/10`), nunca floats sin redondear en el JSON.

**Aceptación**: correr dos veces `testscore -json ./...` sobre testigo-usage → `diff` vacío
entre outputs. Correr con `-race` sin data races.

## Paso 10 — Golden + gate de determinismo en CI

- `testdata/golden/testigo-usage.json`: output completo contra el corpus pinneado (commit hash
  del corpus anotado en el golden).
- Test de determinismo: en el mismo proceso, correr el pipeline completo 3 veces sobre el
  corpus, comparar bytes. Además `go test -count=2 ./...` en CI.
- Test negativo de reglas globales: lint interno (puede ser un TestXxx que parsee el propio
  código de testscore) verificando que ningún `range` sobre map alimenta directamente un
  `append` de findings sin sort posterior. Simple y suficiente v1: grep AST por
  `pass.Report`/`append(findings` dentro de `ast.RangeStmt` sobre map.

**Aceptación**: CI verde con golden + determinismo + race.

## Paso 11 — CLI final y modo PR

- `testscore ./...` → tabla humana (score por categoría por paquete + matriz pirámide).
- `testscore -json` → reporte canónico completo.
- `testscore -baseline baseline.json` → exit code 1 solo si hay findings nuevos
  (fingerprint no presente en baseline) o si la distribución de pirámide empeora vs target.
- `testscore -diff <ref>` (fase posterior, no bloquear v1): filtra a paquetes con `_test.go`
  modificados según `git diff --name-only <ref>`.

**Aceptación**: flujo completo sobre testigo-usage documentado en README del módulo:
generar baseline, introducir a mano un test malo (assert de `err.Error()` con contains),
ver exit 1 con F1 y fingerprint nuevo.

## Paso 12 — Robustez de origin-flow y soporte de stdlib

- La resolución léxica de orígenes debe detectar ciclos entre identificadores, asignaciones,
  llamadas y receptores. Un ciclo devuelve `Origin: "unknown"`; nunca debe recursar sin límite.
- Añadir una regresión con una asignación autorreferencial, por ejemplo
  `values = append(values, value)`, cuyo valor se entrega después a un assert sink.
- Añadir smoke tests que ejecuten el pipeline completo sobre paquetes sin módulo de la stdlib.
  Las rutas de sus archivos deben ser deterministas y no depender del checkout del proyecto.

**Aceptación**: `go test ./...` y `go test -race ./...` en verde; ejecutar `testscore -json`
contra `encoding/json`, `os`, `testing` y `net/http` sin panic ni stack overflow; dos corridas
producen exactamente los mismos bytes.

La siguiente fase de producto —calibración de precisión y scores— se especifica por separado
en `calibration-plan.md`. No forma parte del paso 12.

## Fuera de alcance de v1 (NO implementar aunque parezca fácil)

- Mutation testing (job separado, otra fase).
- SSA / callgraph global (VTA/RTA) — `Origin: "unknown"` es la respuesta correcta v1.
- Cache incremental content-addressed (fase 2; el diseño ya lo contempla, no anticiparlo).
- Cualquier llamada a LLM. La frontera es el TestModel JSON.
- Autofixes (`SuggestedFixes`).

## Orden de lectura previa obligatoria para quien implemente

1. `scoring-rules.md` (qué se detecta y por qué)
2. `deterministic-engine.md` (cómo, sin hardcode)
3. Doc del framework: https://pkg.go.dev/golang.org/x/tools/go/analysis (secciones Analyzer,
   Pass, Facts) y https://pkg.go.dev/golang.org/x/tools/go/analysis/analysistest
4. Código de referencia de Facts transitivos: analyzer `printf` en
   `golang.org/x/tools/go/analysis/passes/printf` (detección de wrappers)
