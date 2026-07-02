# Reglas de scoring de tests — validadas contra fuentes

Investigación de respaldo para la tool de scoring de calidad de tests (más allá del coverage).
Cada regla cita su fuente. Nada inventado: si una regla no tiene respaldo oficial (Go) o
canónico (Meszaros, Fowler, SWE at Google), se marca como **heurística** y se pondera menos.

Alineado con los tres ejes del deck "Test Craftsmanship": **Confidence**, **Fragility**, **Coupling**.

## Fuentes primarias

| Fuente | Autoridad | Qué aporta |
|---|---|---|
| [Go Wiki: Test Comments](https://go.dev/wiki/TestComments) | Oficial Go | 13 reglas concretas de tests idiomáticos |
| [Google Go Style Guide — Decisions](https://google.github.io/styleguide/go/decisions) / [Best Practices](https://google.github.io/styleguide/go/best-practices) | Google (semi-oficial) | Test doubles, helpers, mensajes de fallo, paquetes `*test` |
| [SWE at Google — cap. 11](https://abseil.io/resources/swe-book/html/ch11.html), [12](https://abseil.io/resources/swe-book/html/ch12.html), [13](https://abseil.io/resources/swe-book/html/ch13.html) | Canónico | Test sizes, unit testing, test doubles |
| xUnit Test Patterns — Meszaros (2007) | Canónico | Fragile Test, Eager Test, Indirect Testing, taxonomía de doubles |
| [Mocks Aren't Stubs — Fowler](https://martinfowler.com/articles/mocksArentStubs.html) | Canónico | State vs behavior verification, acoplamiento mockista |
| [Testing Time — Go blog](https://go.dev/blog/testing-time), [synctest — Go blog](https://go.dev/blog/synctest) | Oficial Go | Determinismo temporal |
| [Testable Examples — Go blog](https://go.dev/blog/examples) | Oficial Go | Tests como documentación ejecutable |
| Inozemtseva & Holmes (ICSE 2014); [Just et al. (FSE 2014)](https://dada.cs.washington.edu/research/tr/2014/02/UW-CSE-14-02-02.PDF) | Académico | Coverage no correlaciona fuerte con efectividad; mutation sí (moderado) |
| Osherove — Art of Unit Testing; Freeman/Mackinnon — Mock Roles, not Objects | Canónico | Disciplina de mocks (≤5% interaction-based; "mock overuse amplifies tight coupling") |

---

## Categoría 1: Acoplamiento (Coupling)

Definición operativa (Meszaros): el acoplamiento test↔implementación produce el **Fragile Test
Problem** — "tests que antes pasaban empiezan a fallar" ante cambios que no cambian comportamiento.
Uncle Bob (Clean Craftsmanship p.163): los módulos de test deben tratarse como cualquier otro
módulo del sistema — independientes y desacoplados.

| Regla | Señal | Fuente | Detección |
|---|---|---|---|
| C1. Verificación de interacción sobre verificación de estado | ratio `asserts-de-llamadas / asserts-de-resultado` alto = penaliza | SWE at Google ch12 ("test state, not interactions"), ch13 ("interaction testing = last resort"), Fowler (mockist coupling), Osherove (≤5% mock-based) | AST: contar asserts sobre spies/`Calls` vs sobre valores retornados |
| C2. Un test por función privada (1 test – 1 función) | correspondencia uno-a-uno test↔función = penaliza | Uncle Bob (Clean Craftsmanship: "one-to-one correspondence leads to fragile tests"), Meszaros (Indirect Testing) | AST: mapear nombres de tests a funciones; detectar espejado estructural |
| C3. Test de funciones/símbolos no exportados | señal débil, contextual — NO error automático | Go permite ambos: package interno (white-box) es soportado y la stdlib lo usa (`export_test.go`). Consenso: preferir `_test` package / API pública (SWE at Google "test via public APIs", Fowler "test for observable behaviour", Kent Beck: "testing private methods is a design problem in disguise") | AST: package name; ratio de archivos white-box vs black-box por paquete |
| C4. Mock del tipo bajo test o de tipos que se poseen | doble hand-rolled del propio SUT = penaliza fuerte | SWE at Google ch13 (preferir implementación real si es rápida/determinista/simple); Google Style: doubles viven en paquete `footest` mantenido por el dueño del API | AST: doubles locales duplicados vs import de `*test` package |
| C5. Sobre-especificación de parámetros en verificaciones | matchear structs completos irrelevantes en `WithParams` = penaliza | Meszaros (Overspecified Software → Fragile Test), Freeman/Mackinnon ("mock overuse amplifies tight coupling") | Heurística AST: tamaño/campos del struct pasado a verificación de interacción |
| C6. Dependencia de output no estable de terceros | comparar bytes de `json.Marshal`, strings formateados de libs ajenas = penaliza | Go Wiki TestComments #4 ("compare stable results") | AST: asserts de igualdad sobre resultados de serialización |

**Corrección respecto a la propuesta inicial**: testear no-exportados NO es violación per se en Go.
La regla validada es de proporción y dirección: el comportamiento importante debe ser testeable vía
API pública (Uncle Bob: "statement of mathematical certainty"); white-box queda para lógica interna
puntual, idealmente vía `export_test.go`. Penalizar solo: paquetes 100% white-box, o tests de
privados que dupliquen lo ya cubierto por el API público.

## Categoría 2: Fragilidad / Anti-fragilidad

Definición formal (Meszaros): cuatro sensibilidades — interfaz, comportamiento, datos, contexto.
Causas: Eager Tests, Indirect Testing, Overcoupled Software, inexperiencia con doubles.

| Regla | Señal | Fuente | Detección |
|---|---|---|---|
| F1. Comparar errores por string | `strings.Contains(err.Error(), ...)`, `assert` sobre `err.Error()` = penaliza | Go Wiki TestComments #13 ("Test Error Semantics": string comparison = change-detector test; usar `errors.Is`/sentinel) | AST directo |
| F2. Recomputar el valor esperado con la lógica del SUT | expected calculado en el test con el mismo algoritmo = tautología, penaliza | SWE at Google ch12 ("no logic in tests"; "if you need a test for your test, something went wrong") | AST: expected derivado de llamadas/aritmética espejo del SUT |
| F3. `reflect.DeepEqual` en tests nuevos | penaliza leve; preferir `cmp.Diff`/`cmp.Equal` | Go Wiki TestComments #5; Google Style Decisions | AST directo |
| F4. Comparación campo-por-campo de structs | penaliza; construir struct esperado completo y comparar con diff | Go Wiki TestComments #3 ("compare full structures") | AST: N asserts consecutivos sobre campos del mismo valor |
| F5. Lógica condicional/loops en el cuerpo del test | `if`/`switch`/loops que deciden qué se asserta = penaliza | SWE at Google ch12; Meszaros (Conditional Test Logic smell) | AST directo (excluir table-driven range) |
| F6. Fixture compartida mutable entre tests | estado global mutado por tests = penaliza fuerte | Meszaros (Test Run War, Shared Fixture); SWE at Google (hermetic tests) | AST: vars package-level mutables referenciadas desde varios tests |

## Categoría 3: Legibilidad / Claridad

Norte: SWE at Google ch12 — "clear tests": completos (todo lo relevante visible en el cuerpo)
y concisos (nada irrelevante). DAMP sobre DRY.

| Regla | Señal | Fuente | Detección |
|---|---|---|---|
| L1. Eager Test | asserts sobre resultados de múltiples llamadas distintas al SUT en un test = penaliza | Meszaros; heurística formalizada: "un test NO es eager cuando todas sus assertions evalúan el resultado de una única llamada al SUT" (paper 2025 citado en el deck) | AST: contar llamadas-al-SUT cuyos resultados se assertan |
| L2. Nombre no descriptivo del comportamiento | `TestPlaceBid2`, `TestOK` = penaliza; `TestService_PlaceBid_RejectsSellerBid` = ok. **El nombre es la documentación primaria del test — pesa más que cualquier comentario**; comentarios no puntúan | SWE at Google ch12 ("a test's name should summarize the behavior"; buen nombre = diagnóstico sin leer el cuerpo); Go Wiki #2 (subtest names legibles) | AST: nombres de `TestXxx` + string literals de `t.Run` (datos estructurados, extraíbles determinísticamente) |
| L3. Setup desproporcionado | ratio LOC-setup / LOC-act+assert alto = penaliza | SWE at Google ch12 (shared setup esconde valores relevantes; "tests que dependen de valores deben declararlos explícitos") | AST: medir bloques |
| L4. Assertion helpers / helpers que fallan el test | helper que recibe `*testing.T` y asserta = no idiomático, penaliza | Google Style Best Practices ("leave testing to the Test function"); Go Wiki #1 (evitar assert libraries caseras) | AST: funciones con param `*testing.T` que llaman `t.Error/Fatal` fuera de setup |
| L5. Mensajes de fallo pobres | sin got/want, sin identificar función e input = penaliza leve | Go Wiki #6, #7, #8 (got before want; identify function; identify input) | AST sobre args de `t.Errorf` |
| L6. `t.Fatal` donde corresponde `t.Error` | test que aborta al primer mismatch = penaliza leve | Go Wiki #9 ("keep going") | AST |
| L7. Repetición sin tabla / tabla con lógica distinta por caso | N tests clonados = sugerir table-driven; tabla con branching por caso = sugerir separar | Go Wiki #12 (table-driven cuando la lógica es la misma; funciones separadas cuando no) | AST: similitud estructural entre tests |
| L8. Helpers sin `t.Helper()` | penaliza leve | Go Wiki #10; Google Style | AST directo |

**Matiz importante (no penalizar)**: assert libraries de terceros. El Go Wiki y Google las
desaconsejan, pero testify es de facto mayoritario en la comunidad y este repo usa `testigo/assert`.
Regla configurable, default off. Lo que sí se penaliza siempre: helpers de aserción *caseros* que
ocultan el flujo (L4).

## Categoría 4: Determinismo / Hermeticidad (categoría que faltaba)

SWE at Google ch11: flakiness >1% y los ingenieros dejan de confiar en la suite. Test sizes:
small = sin I/O, sin red, sin disco, sin sleep; medium = localhost; large = todo lo demás.

| Regla | Señal | Fuente | Detección |
|---|---|---|---|
| D1. `time.Sleep` en tests | penaliza fuerte; esperar eventos, no tiempo | [Go blog: Testing Time](https://go.dev/blog/testing-time) ("si es asíncrono, poll, nunca un sleep largo"); [synctest](https://go.dev/blog/synctest) (Go 1.24+) | AST directo |
| D2. `time.Now()` en producción sin seam de reloj | el test hereda no-determinismo = penaliza | Go blog: Testing Time (fake clock); SWE at Google ch13 (seams/DI) | AST cross: SUT llama `time.Now` y el paquete no inyecta Clock |
| D3. Red / filesystem / env en tests unitarios | acceso fuera de `testdata/` o `t.TempDir()` = reclasifica el test como medium/large | SWE at Google ch11 (test sizes) | AST: imports + llamadas (`net`, `os.Getenv`, paths) |
| D4. Peso de infraestructura | % de tests del paquete que exigen Docker/testcontainers = métrica de pirámide, no de test individual | SWE at Google (~80/15/5 unit/integration/e2e); consenso comunidad: fakes deterministas para unit + containers solo en integración acotada | imports de `testcontainers` por paquete |
| D5. Dependencia de orden / paralelismo inseguro | tests que fallan con `-shuffle=on` o carecen de `t.Parallel()` por estado compartido | `go test -shuffle` (oficial); Meszaros (Interacting Tests) | dinámico: correr con `-shuffle=on`; AST para estado compartido |

## Categoría 5: Cobertura documental (Confidence)

El diferencial de la tool. Coverage mide ejecución, no verificación: Inozemtseva & Holmes (2014)
— la cobertura no correlaciona fuerte con la efectividad de la suite; Just et al. (2014) — la
detección de mutantes correlaciona mejor con detección de fallas reales que el coverage.
SWE at Google ch11: coverage tratado como techo en vez de piso degrada la calidad.
Kent Beck: "test things that might break"; "as little as possible to reach a given level of confidence".

| Regla | Señal | Fuente | Detección |
|---|---|---|---|
| B1. Comportamientos, no métodos | cada regla de negocio del paquete tiene ≥1 test que la nombra y la asserta | SWE at Google ch12 ("test behaviors, not methods", given/when/then) | estático: mapear error sentinels y branches de decisión → asserts que los referencian; el índice documental se construye desde **nombres** de `TestXxx` + `t.Run` (no comentarios); capa LLM solo para matching semántico fino |
| B2. Mutation score como proxy de aserción real | mutante sobrevive = comportamiento no verificado | Just et al. 2014; [gremlins](https://github.com/go-gremlins/gremlins) para Go | dinámico, job nocturno (caro) |
| B3. Example functions como documentación ejecutable | `ExampleX` con `// Output:` = señal positiva; API pública sin examples = oportunidad | [Go blog: Testable Examples](https://go.dev/blog/examples) (mecanismo oficial de docs verificadas, visible en pkg.go.dev) | AST directo |
| B4. Boundary coverage | inputs de borde (vacío, cero, límites de ventana temporal) presentes en tablas | práctica estándar (Beck, "things that might break") — **heurística** | heurística sobre valores en test tables |

## Categoría 6: Pirámide y clasificación (size × scope)

SWE at Google ch11 define dos ejes **ortogonales**: *size* (small/medium/large — costo y fuentes
de no-determinismo: I/O, red, procesos) y *scope* (narrow/medium/broad — cuánto sistema se
ejercita). La tool clasifica cada test en ambos ejes por **capacidades detectadas** (ver
`deterministic-engine.md`), nunca por carpeta, sufijo de archivo o build tag — eso es intención
declarada y se contrasta, no se confía.

| Regla | Señal | Fuente | Detección |
|---|---|---|---|
| P1. Distribución size×scope vs target | desvío de la pirámide objetivo del proyecto (default 80/15/5) = penaliza a nivel módulo; modo PR reporta delta | SWE at Google ch11 (~80/15/5); deck "design your own pyramid" → target configurable (honeycomb, trophy) | capacidades I/O transitivas (Facts) + composición del fixture |
| P2. Cuadrante inválido narrow×large | test de alcance unitario que exige Docker/red = penaliza fuerte | SWE at Google ch11 (small tests no deben tener acceso a fuentes de lentitud/no-determinismo) | size por capacidades, scope por fixture |
| P3. Intención declarada ≠ detectada | build tag `integration` en test small; test sin tag con capacidad de red | consistencia interna — **heurística** propia, pero determinista | comparar tags/nombres vs capacidades |
| P4. Skip-rate potencial (cobertura fantasma) | % de tests que se saltan cuando falta infra (`testing.Short()`, `SkipIfProviderIsNotHealthy`) | SWE at Google ch11 (suite en la que no se confía = suite que no protege); observado en este repo: los tests de postgres se saltan sin Docker | AST: llamadas de skip condicionales |
| P5. Fake sin contract test | `footest` expone fake, existe impl real, ningún acceptance test corre contra ambas | SWE at Google ch13 (fakes se validan contra el contrato de la impl real); Google Style Best Practices (acceptance tests estilo `testing/fstest.TestFS`) | estático: fake + impl real implementan misma interfaz; buscar test parametrizado por la interfaz |
| P6. Umbrales por clase | reglas de calidad ponderadas según celda: L3 relajado en integration; D1 reforzado; C1 con peso máximo en e2e (un e2e asserta resultados por el borde público, no llamadas a repos internos) | Fowler (Practical Test Pyramid: cada capa asserta a su nivel) | config por clase |

## Disciplina de test doubles (transversal, Go-específico)

Google Style Best Practices, sección test doubles — coincide con la convención ya adoptada en
este repo ([[test-doubles-convention]]):

- Paquete `footest` junto a `foo`, mantenido por el dueño del API. Doubles hand-rolled duplicados
  en consumidores = penaliza (C4).
- Jerarquía de preferencia (SWE at Google ch13): **real > fake > stub > interaction testing**.
- Nombrar por rol/comportamiento (`AlwaysDeclines`, `spyCC`), no genérico (`mockSvc`).
- Interaction testing legítimo solo para: frecuencia de llamadas (caché), orden que afecta
  correctitud, o dependencias imposibles de fakear. En esos casos, no penalizar.

## Qué NO va a penalizar la tool (anti-dogma)

Todas las fuentes convergen en "heuristics, not rules" (deck, slide 72):

1. Tests white-box existiendo `export_test.go` o lógica interna genuina (C3 es proporción, no veto).
2. Assert library del proyecto (configurable).
3. Duplicación entre tests cuando aporta claridad (DAMP over DRY — SWE at Google ch12).
4. Mocks donde el interaction testing es el punto (notificaciones, caché, ordering).
5. Testcontainers en tests de integración declarados como tales — el problema es la pirámide
   invertida, no la herramienta.

## Pesos sugeridos (a calibrar contra corpus)

Severidad por respaldo de fuente: reglas con respaldo oficial Go (F1, F3, F4, L5–L8, D1, B3)
y canónico múltiple (C1, C2, F2, F5, L1, L3, L4, D2–D4) pesan alto; heurísticas (C5, B4, L2)
pesan bajo hasta validar contra corpus: este repo como golden (score alto esperado) y un repo
con tests generados por IA sin curar como corpus negativo.
