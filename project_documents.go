package main

import (
	"archive/zip"
	"cmp"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/kkqy/vibekanban/internal/board"
)

func registerDocuments(mux *http.ServeMux, b *board.Board, route func(string, int, endpoint)) {
	route("GET /projects/{projectId}/document-folders", 200, func(r *http.Request) (any, error) {
		return b.DocumentFolders(r.PathValue("projectId"))
	})
	route("POST /projects/{projectId}/document-folders", 201, body(func(r *http.Request, in board.DocumentFolderChange) (any, error) {
		in.Action = "create"
		return b.ChangeDocumentFolder(r.PathValue("projectId"), "", in)
	}))
	route("PATCH /projects/{projectId}/document-folders/{id}", 200, body(func(r *http.Request, in board.DocumentFolderChange) (any, error) {
		return b.ChangeDocumentFolder(r.PathValue("projectId"), r.PathValue("id"), in)
	}))
	route("GET /projects/{projectId}/documents", 200, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		f := board.DocumentFilter{Query: q.Get("q"), FolderID: q.Get("folderId"), Root: q.Has("folderId") && q.Get("folderId") == "", Deleted: q.Get("deleted") == "true", Favorite: q.Get("favorite") == "true"}
		if q.Has("taskId") {
			id, err := strconv.ParseInt(q.Get("taskId"), 10, 64)
			if err != nil || id <= 0 {
				return nil, malformed{errors.New("任务编号应为正整数")}
			}
			f.TaskID = id
		}
		return b.Documents(r.PathValue("projectId"), f)
	})
	route("GET /projects/{projectId}/documents/{id}", 200, func(r *http.Request) (any, error) {
		return b.Document(r.PathValue("projectId"), r.PathValue("id"))
	})
	route("POST /projects/{projectId}/documents", 201, body(func(r *http.Request, in board.DocumentChange) (any, error) {
		in.Action = "create"
		return b.ChangeDocument(r.PathValue("projectId"), "", in)
	}))
	route("PATCH /projects/{projectId}/documents/{id}", 200, body(func(r *http.Request, in board.DocumentChange) (any, error) {
		return b.ChangeDocument(r.PathValue("projectId"), r.PathValue("id"), in)
	}))
	route("GET /projects/{projectId}/documents/{id}/versions", 200, func(r *http.Request) (any, error) {
		return b.DocumentVersions(r.PathValue("projectId"), r.PathValue("id"))
	})
	route("GET /projects/{projectId}/documents/{id}/versions/{version}", 200, func(r *http.Request) (any, error) {
		version, err := strconv.ParseInt(r.PathValue("version"), 10, 64)
		if err != nil || version < 1 {
			return nil, malformed{errors.New("文档版本应为正整数")}
		}
		return b.DocumentVersion(r.PathValue("projectId"), r.PathValue("id"), version)
	})
	mux.HandleFunc("GET /api/v1/projects/{projectId}/documents/{id}/download", func(w http.ResponseWriter, r *http.Request) {
		doc, err := b.Document(r.PathValue("projectId"), r.PathValue("id"))
		if err != nil {
			status, _ := failure(err)
			http.Error(w, err.Error(), status)
			return
		}
		downloadHeaders(w, documentName(doc.Title, ".md")+".md", "text/markdown; charset=utf-8")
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
		if err := writeDocumentsZip(w, folders, files); err != nil {
			panic(http.ErrAbortHandler)
		}
	})
}

func downloadHeaders(w http.ResponseWriter, filename, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Header().Set("Cache-Control", "no-store")
}

// 标题是单个文件名。目录分隔符只来自文档树，导出时补上扩展名。
func documentName(name, ext string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if ext != "" && strings.HasSuffix(strings.ToLower(name), ext) {
		name = strings.TrimRight(name[:len(name)-len(ext)], " .")
	}
	return cmp.Or(name, "未命名")
}

func writeDocumentsZip(dst io.Writer, folders []board.DocumentFolder, files []board.DocumentFile) error {
	archive := zip.NewWriter(dst)
	// 同一目录的标题可能重复，或转换成了相同的文件名。按导出顺序编号。
	used := map[string]bool{}
	nextPath := func(parent, name, ext string) string {
		base := parent + documentName(name, ext)
		path := base + ext
		for i := 2; used[strings.ToLower(path)]; i++ {
			path = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		used[strings.ToLower(path)] = true
		return path
	}
	byID := make(map[string]board.DocumentFolder, len(folders))
	for _, folder := range folders {
		byID[folder.ID] = folder
	}
	paths := map[string]string{"": ""}
	var directory func(string) string
	directory = func(id string) string {
		if path, found := paths[id]; found {
			return path
		}
		f := byID[id]
		paths[id] = nextPath(directory(f.ParentID), f.Name, "") + "/"
		return paths[id]
	}
	for _, folder := range folders {
		if _, err := archive.Create(directory(folder.ID)); err != nil {
			return err
		}
	}
	for _, file := range files {
		w, err := archive.Create(nextPath(directory(file.FolderID), file.Title, ".md"))
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, file.Content); err != nil {
			return err
		}
	}
	return archive.Close()
}
