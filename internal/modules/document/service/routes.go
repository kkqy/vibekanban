package service

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/kkqy/vibekanban/internal/modhost"
)

func (b Store) register(route, _ modhost.Route) {
	route("GET /projects/{projectId}/document-folders", 200, func(r *http.Request) (any, error) {
		return b.DocumentFolders(r.PathValue("projectId"))
	})
	route("POST /projects/{projectId}/document-folders", 201, modhost.Body(func(r *http.Request, in DocumentFolderChange) (any, error) {
		in.Action = "create"
		return b.ChangeDocumentFolder(r.PathValue("projectId"), "", in)
	}))
	route("PATCH /projects/{projectId}/document-folders/{id}", 200, modhost.Body(func(r *http.Request, in DocumentFolderChange) (any, error) {
		return b.ChangeDocumentFolder(r.PathValue("projectId"), r.PathValue("id"), in)
	}))
	route("GET /projects/{projectId}/documents", 200, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		f := DocumentFilter{Query: q.Get("q"), FolderID: q.Get("folderId"), Root: q.Has("folderId") && q.Get("folderId") == "", Deleted: q.Get("deleted") == "true", Favorite: q.Get("favorite") == "true"}
		if q.Has("taskId") {
			id, err := strconv.ParseInt(q.Get("taskId"), 10, 64)
			if err != nil || id <= 0 {
				return nil, modhost.Malformed{Err: errors.New("任务编号应为正整数")}
			}
			f.TaskID = id
		}
		return b.Documents(r.PathValue("projectId"), f)
	})
	route("GET /projects/{projectId}/documents/{id}", 200, func(r *http.Request) (any, error) {
		return b.Document(r.PathValue("projectId"), r.PathValue("id"))
	})
	route("POST /projects/{projectId}/documents", 201, modhost.Body(func(r *http.Request, in DocumentChange) (any, error) {
		in.Action = "create"
		return b.ChangeDocument(r.PathValue("projectId"), "", in)
	}))
	route("PATCH /projects/{projectId}/documents/{id}", 200, modhost.Body(func(r *http.Request, in DocumentChange) (any, error) {
		return b.ChangeDocument(r.PathValue("projectId"), r.PathValue("id"), in)
	}))
	route("GET /projects/{projectId}/documents/{id}/versions", 200, func(r *http.Request) (any, error) {
		return b.DocumentVersions(r.PathValue("projectId"), r.PathValue("id"))
	})
	route("GET /projects/{projectId}/documents/{id}/versions/{version}", 200, func(r *http.Request) (any, error) {
		version, err := strconv.ParseInt(r.PathValue("version"), 10, 64)
		if err != nil || version < 1 {
			return nil, modhost.Malformed{Err: errors.New("文档版本应为正整数")}
		}
		return b.DocumentVersion(r.PathValue("projectId"), r.PathValue("id"), version)
	})
}
