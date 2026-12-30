package board

import (
	"database/sql"

	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules/document/service"
)

type documentServiceStore = service.Store
type Document = service.Document
type DocumentDetail = service.DocumentDetail
type DocumentVersionDetail = service.DocumentVersionDetail
type DocumentChange = service.DocumentChange
type DocumentFilter = service.DocumentFilter
type DocumentFolder = service.DocumentFolder
type DocumentFolderChange = service.DocumentFolderChange

var ErrDocumentConflict = service.ErrDocumentConflict

func (b *Board) documentService() modhost.Service {
	var binding modhost.Service
	b.documentServiceStore, binding = service.Open(b.db, b.updateProject, func(tx *sql.Tx, pid, kind string, payload object, runID string, stepID int64) error {
		_, err := b.dispatchEvent(tx, pid, kind, "", 0, payload, Origin{RunID: runID, StepID: stepID})
		return err
	})
	return binding
}
