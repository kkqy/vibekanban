package main

import (
	"net/http"
	"time"

	"github.com/kkqy/vibekanban/internal/board"
)

func registerArtifacts(mux *http.ServeMux, b *board.Board, route routeFunc) {
	route("GET /projects/{projectId}/artifacts", 200, func(r *http.Request) (any, error) {
		return b.ProjectArtifacts(r.PathValue("projectId"))
	})
	route("GET /artifacts/{artifactId}", 200, func(r *http.Request) (any, error) {
		return b.Artifact(r.PathValue("artifactId"))
	})
	mux.HandleFunc("GET /api/v1/artifacts/{artifactId}/download", func(w http.ResponseWriter, r *http.Request) {
		if err := serveArtifact(w, r, b, r.PathValue("artifactId")); err != nil {
			http.NotFound(w, r)
		}
	})
}

func serveArtifact(w http.ResponseWriter, r *http.Request, b *board.Board, id string) error {
	a, file, err := b.OpenArtifact(id)
	if err != nil {
		return err
	}
	defer file.Close()
	downloadHeaders(w, a.Name, "application/octet-stream")
	http.ServeContent(w, r, a.Name, time.Time{}, file)
	return nil
}
