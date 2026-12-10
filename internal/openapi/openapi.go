// Package openapi
package openapi

import (
	"bytes"
	_ "embed"
	"net/http"

	"github.com/go-chi/chi/v5"
)

const (
	SpecPath = "/openapi.yaml"
	DocsPath = "/docs"
)

//go:embed openapi.yaml
var specYAML []byte

const docsHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>bron API Reference</title>
</head>
<body>
  <script id="api-reference" data-url="/openapi.yaml"></script>
  <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
</body>
</html>
`

func Spec() []byte {
	return bytes.Clone(specYAML)
}

func Mount(r chi.Router) {
	r.Get(SpecPath, serveSpec)
	r.Get(DocsPath, serveDocs)
}

func serveSpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(specYAML)
}

func serveDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(docsHTML))
}
