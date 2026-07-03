# Plan de calibración de `testscore`

Este documento define cómo convertir los findings deterministas de `testscore` en scores
comparables y defendibles. La calibración no consiste en ajustar pesos hasta obtener números
plausibles: primero mide la precisión de cada detector, después define la función de puntuación
y finalmente valida el resultado sobre corpus de tamaños y estilos distintos.

## Problema observado

El análisis conjunto de `encoding/json`, `os`, `testing` y `net/http` detectó 1.039 tests y
558 findings, pero produjo scores entre 98,4 y 100. La fórmula v1 divide la suma de
penalizaciones por todos los tests del corpus:

```text
score = 100 - Σ(weight(rule) × findings(rule)) / testCount
```

Esto introduce dos problemas:

1. **Dilución por tamaño**: agregar tests limpios reduce artificialmente el impacto de los
   mismos problemas.
2. **Ruido de detectores**: una regla amplia, como L4 `assertion-helper`, puede producir muchos
   falsos positivos. Cambiar su peso no corrige su precisión.

La severidad también se muestra en cada finding, pero la fórmula v1 no la incorpora.

## Objetivos

- Obtener scores comparables entre módulos pequeños y grandes.
- Evitar que tests limpios oculten findings existentes.
- Evitar que una regla repetitiva domine indefinidamente el resultado.
- Penalizar únicamente reglas con precisión medida suficiente.
- Mostrar por separado calidad observada y confianza de la medición.
- Mantener determinismo byte a byte y configuración versionada.

## No objetivos

- Ajustar scores para que proyectos conocidos reciban una nota deseada.
- Usar un LLM para clasificar findings o calcular puntuaciones.
- Convertir heurísticas contextuales en errores universales.
- Comparar scores generados con versiones o configuraciones diferentes.

## Fase 13.1 — Corpus etiquetado

Crear un corpus de calibración con tres clases:

1. **Referencia**: paquetes de la stdlib y proyectos Go maduros.
2. **Representativo**: `testigo-usage` y otros módulos similares a los usuarios objetivo.
3. **Negativo controlado**: fixtures con violaciones deliberadas, una por regla y varias
   combinaciones realistas.

Por cada regla se seleccionará una muestra estratificada de al menos 30 findings cuando el
corpus los proporcione. Cada caso se revisará manualmente y recibirá una etiqueta:

```yaml
rule: assertion-helper
module: stdlib
package: net/http
file: client_test.go
line: 123
fingerprint: 0123456789abcdef
label: true-positive # true-positive | false-positive | contextual
reason: helper oculta una comprobación de comportamiento
reviewer: identificador-estable
```

Los archivos etiquetados se guardarán ordenados y sin timestamps. El fingerprint identifica
el caso; la línea es solo informativa.

### Métricas por regla

```text
precision = truePositive / (truePositive + falsePositive)
contextRate = contextual / reviewed
support = reviewed
```

Clasificación inicial:

| Precisión | Estado de la regla | Efecto en score |
|---:|---|---|
| `>= 0,90` | calibrada | peso completo |
| `>= 0,70` | provisional | peso reducido |
| `< 0,70` | informativa | no penaliza |
| soporte insuficiente | no calibrada | no penaliza |

Los casos `contextual` no cuentan como verdaderos ni falsos hasta definir suficiente contexto
estático para resolverlos.

## Fase 13.2 — Refinamiento de detectores

Priorizar reglas por volumen y baja precisión. La primera candidata es L4
`assertion-helper`.

L4 debe distinguir al menos:

- helper que verifica comportamiento y falla el test;
- helper de setup que solo falla ante un error de preparación;
- helper que declara `t.Helper()`;
- helper compartido de infraestructura;
- función de entrada `Test`, `Benchmark` o `Fuzz`.

Los helpers de setup y de infraestructura pueden seguir apareciendo como información, pero no
deben recibir la misma penalización que una assertion de comportamiento oculta.

Aplicar el mismo proceso a P3 `intent-mismatch` y P4 `phantom-skip` antes de considerarlas
reglas puntuables en corpus generales.

## Fase 13.3 — Nueva función de scoring

### Unidad de cálculo

Calcular primero cada categoría por paquete. Nunca dividir directamente por todos los tests
del módulo.

Para cada regla y paquete:

```text
density = findings(rule, package) / max(1, tests(package))
densityFactor = min(1, density / referenceDensity(rule))
repeatFactor = log2(1 + findings(rule, package))
rawPenalty = weight(rule) × severityMultiplier
             × (presenceFloor + (1 - presenceFloor) × densityFactor)
             × repeatFactor
penalty = min(rawPenalty, ruleCap)
```

`presenceFloor` (inicialmente `0,5`) impide que muchos tests limpios oculten por completo un
finding existente. `referenceDensity` se obtiene del corpus etiquetado, no de una constante
elegida para producir una nota concreta. La curva logarítmica hace importante la primera
incidencia sin permitir que cientos de findings idénticos crezcan linealmente para siempre.

Multiplicadores iniciales de severidad:

| Severidad | Multiplicador |
|---|---:|
| low | `0,5` |
| medium | `1,0` |
| high | `2,0` |
| critical | `4,0` |

Cada categoría queda limitada al intervalo `[0, 100]` y se redondea a una cifra decimal.

### Agregación del módulo

Agregar scores de paquetes con peso sublineal:

```text
packageWeight = sqrt(testCount(package))
moduleScore = Σ(packageScore × packageWeight) / Σ(packageWeight)
```

Así un paquete grande importa más que uno mínimo, pero no domina en proporción directa a su
número de tests.

### Reglas no calibradas

Los findings de reglas no calibradas permanecen en el reporte como `informational`, con peso
cero. No deben desaparecer: son datos necesarios para continuar la calibración.

## Fase 13.4 — Confianza del score

Añadir al reporte una estructura fija:

```go
type Confidence struct {
    Level              string `json:"level"` // low | medium | high
    CalibratedRules    int    `json:"calibratedRules"`
    ProvisionalRules   int    `json:"provisionalRules"`
    InformationalRules int    `json:"informationalRules"`
    ReviewedFindings   int    `json:"reviewedFindings"`
}
```

El score y su confianza son conceptos distintos. Un score alto con confianza baja no permite
concluir que los tests tengan alta calidad.

## Fase 13.5 — Configuración versionada

Extender el YAML efectivo con datos explícitos por regla:

```yaml
rules:
  assertion-helper:
    weight: 4
    cap: 12
    status: informational
    precision: 0.61
    support: 50
    referenceDensity: 0.10
severityMultipliers:
  low: 0.5
  medium: 1.0
  high: 2.0
  critical: 4.0
aggregation:
  packageWeight: sqrt-tests
  repeatCurve: log2
  presenceFloor: 0.5
```

El checksum debe cubrir estos campos. Cambiar fórmula, pesos, estados o métricas genera una
configuración distinta y, por tanto, scores no comparables con baselines anteriores.

## Fase 13.6 — Validación

Preparar goldens separados para corpus pequeño, mediano y grande. Como mínimo:

- fixtures negativos controlados;
- `testigo-usage`;
- muestra fijada de paquetes stdlib.

### Propiedades obligatorias

1. Añadir un finding a un paquete pequeño reduce perceptiblemente su categoría.
2. Añadir tests limpios no cambia el impacto de findings de otro paquete.
3. Dos módulos con igual densidad y distribución obtienen scores similares aunque tengan
   tamaños distintos.
4. Duplicar repetidamente el mismo smell aumenta la penalización de forma sublineal.
5. Una regla con precisión inferior a `0,70` no modifica el score.
6. La severidad alta penaliza más que la media para el mismo finding.
7. Dos ejecuciones producen JSON idéntico byte a byte.
8. `go test -race ./...` permanece en verde.

### Pruebas metamórficas

Además de snapshots, probar transformaciones controladas:

- duplicar todos los tests y findings conserva aproximadamente el score;
- añadir un paquete totalmente limpio no mejora el score de otros paquetes;
- mover un finding de severidad medium a high reduce el score;
- convertir una regla de calibrated a informational elimina solo su penalización;
- reordenar paquetes o findings no cambia ningún byte del reporte final.

## Entregables

- `testdata/calibration/labels.yaml`: muestra revisada y ordenada.
- métricas de precisión generadas de forma determinista.
- detectores refinados con regresiones de verdaderos y falsos positivos.
- configuración tipada con estado, precisión, soporte y cap por regla.
- scoring por paquete y agregación sublineal.
- confianza explícita en el reporte.
- goldens y pruebas metamórficas de los tres tamaños de corpus.
- documentación de migración desde el score v1.

## Criterio de finalización

La fase termina cuando todas las propiedades de validación pasan y cada regla que afecta el
score tiene precisión `>= 0,70`, soporte documentado y casos positivos/negativos versionados.
Hasta entonces, el score debe presentarse como experimental.
