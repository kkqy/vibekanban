package main

import (
	"io"
	"mime"
	"net/http"

	"github.com/kkqy/vibekanban/internal/board"
	"github.com/kkqy/vibekanban/internal/modules/document/service"
)

func registerDocumentDownloads(mux *http.ServeMux, b *board.Board) {
	mux.HandleFunc("GET /api/v1/projects/{projectId}/documents/{id}/download", func(w http.ResponseWriter, r *http.Request) {
		doc, err := b.Document(r.PathValue("projectId"), r.PathValue("id"))
		if err != nil {
			status, _ := failure(err)
			http.Error(w, err.Error(), status)
			return
		}
		downloadHeaders(w, service.DocumentName(doc.Title, ".md")+".md", "text/markdown; charset=utf-8")
		io.WriteString(w, doc.Content)
	})
	mux.HandleFunc("GET /api/v1/projects/{projectId}/documents/export", func(w http.ResponseWriter, r *http.Request) {
		folders, files, err := b.ExportDocuments(r.PathValue("projectId"))
		if err != nil {
			status, _ := failure(err)
			http.Error(w, err.Error(), status)
			return
		}
		downloadHeaders(w, "项目文档.zip", "application/zip")
		if err := service.WriteDocumentsZip(w, folders, files); err != nil {
			panic(http.ErrAbortHandler)
		}
	})
}

func downloadHeaders(w http.ResponseWriter, filename, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Header().Set("Cache-Control", "no-store")
}
