# testscore

`testscore` analiza tests Go con AST y tipos, produce hallazgos deterministas y clasifica la
pirámide por tamaño y alcance. No depende de nombres de librerías de assertions o doubles.

## Instalación

```sh
go install github.com/lautaromei/testscore/cmd/testscore@latest
```

También puede ejecutarse desde este checkout:

```sh
go run ./cmd/testscore [opciones] [patrones...]
```

## Uso de la CLI

La sintaxis general es:

```text
testscore [-json] [-config archivo.yaml] [-baseline reporte.json] [patrones...]
```

Los patrones usan la sintaxis de paquetes de Go. Si no se proporciona ninguno, se analiza
`./...` desde el directorio actual.

### Reporte humano

```sh
testscore ./...
testscore ./internal/auctions/...
```

La salida incluye los scores por paquete y categoría, seguidos de los scores globales y la
matriz `size × scope`.

### Reporte JSON canónico

```sh
testscore -json ./...
testscore -json ./... > testscore-report.json
```

El JSON contiene versión de la herramienta y Go, checksum de configuración, scores,
findings ordenados con fingerprint estable y la matriz de pirámide. Dos ejecuciones sobre el
mismo código y configuración producen los mismos bytes.

### Configuración

La configuración por defecto está embebida. Para sustituir pesos, umbrales, severidades y
targets de pirámide:

```sh
cp internal/score/default.yaml testscore.yaml
testscore -config testscore.yaml ./...
```

El esquema de referencia está en
[`internal/score/default.yaml`](internal/score/default.yaml).

### Baseline y gate de CI

Primero se genera y versiona un baseline:

```sh
testscore -json ./... > testscore-baseline.json
```

Después se usa como ratchet en CI:

```sh
testscore -baseline testscore-baseline.json ./...
```

Puede combinarse con `-json` para guardar el reporte actual mientras se aplica el gate:

```sh
testscore -json -baseline testscore-baseline.json ./... > testscore-current.json
```

El gate falla si aparece un fingerprint que no estaba en el baseline o si la distribución
de la pirámide se aleja de los targets configurados.

### Códigos de salida

| Código | Significado |
|---:|---|
| `0` | análisis completado sin regresiones respecto al baseline |
| `1` | hay findings nuevos o empeoró la distribución de pirámide |
| `2` | error de argumentos, configuración, carga o análisis |

## Estado

La v1 (pasos 0–11) está completa. El detalle de implementación, criterios de aceptación y
commits por fase está en [`implementation-plan.md`](implementation-plan.md). Quedan fuera de
esta versión el modo `-diff`, SSA/callgraph global, caché incremental, mutation testing,
autofixes y cualquier análisis con LLM.

El score actual es experimental. La metodología prevista para medir precisión, reducir falsos
positivos y hacer comparables módulos de distinto tamaño está en
[`calibration-plan.md`](calibration-plan.md).
