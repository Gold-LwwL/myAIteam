package web

import (
	"embed"
	"html/template"
	"net/http"
)

//go:embed templates/*.html static/*
var templatesFS embed.FS

var templatesGlobs = []string{"templates/*.html", "static/*"}

// render executes a template and writes the response.
func (s *Server) render(w http.ResponseWriter, name string, status int, data any) {
	if status >= 400 {
		w.WriteHeader(status)
	}
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}