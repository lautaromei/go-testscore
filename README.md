# testscore

`testscore` analiza tests Go con AST y tipos, produce hallazgos deterministas y clasifica la
pirámide por tamaño y alcance. No depende de nombres de librerías de assertions o doubles.

```sh
go install github.com/lautaromei/testscore/cmd/testscore@latest
testscore ./...
testscore -json ./... > baseline.json
testscore -baseline baseline.json ./...
```

El último comando devuelve `1` si aparece un fingerprint nuevo o si la distribución de la
pirámide se aleja del target configurado. Devuelve `2` ante errores de uso, carga o config.
La configuración por defecto está embebida; `-config testscore.yaml` permite sustituirla con
el mismo esquema de `internal/score/default.yaml`.
