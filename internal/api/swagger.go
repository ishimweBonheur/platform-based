package api

import (
	"embed"
	"net/http"
)

//go:embed docs/openapi.yaml docs/swagger.html
var swaggerFiles embed.FS

func swaggerUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	file, err := swaggerFiles.ReadFile("docs/swagger.html")
	if err != nil {
		http.Error(w, "Swagger UI is unavailable", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(file)
}

func openAPISpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	file, err := swaggerFiles.ReadFile("docs/openapi.yaml")
	if err != nil {
		http.Error(w, "OpenAPI specification is unavailable", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(file)
}
