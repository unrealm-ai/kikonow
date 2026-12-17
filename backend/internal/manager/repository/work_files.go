package repository

import (
	"context"
	"database/sql"
)

type workFile struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Digest string `json:"sha256"`
	Size   int64  `json:"size_bytes"`
	Grant  string `json:"-"`
}

// Follow just the explicitly forwarded selection for this file. Revoking an
// earlier hop fences both a read and a subsequent grant, even with cached bytes.
func assignedFiles(ctx context.Context, tx *sql.Tx, src workSource, w workItem) ([]workFile, error) {
	rows, err := tx.QueryContext(ctx, `SELECT f.id,f.name,f.digest,f.size_bytes,s.boundary_id FROM manager_work_file_selections s
 JOIN manager_work_files f ON f.id=s.file_id WHERE s.boundary_id=CASE WHEN $1='review' THEN NULLIF($2,'')::uuid
 ELSE (SELECT a.boundary_id FROM manager_work_assignments a WHERE a.id=NULLIF($3,'')::uuid AND a.session_id=$4) END AND manager_work_file_allowed(s.boundary_id,f.id) ORDER BY f.name,f.id`, src.role, w.submission, w.assignment, src.session)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration errors are returned.
	files := []workFile{}
	for rows.Next() {
		var f workFile
		if err = rows.Scan(&f.ID, &f.Name, &f.Digest, &f.Size, &f.Grant); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

// Project ownership follows the executing session, not the task card's source
// conversation or task space, which stay fixed over a handoff chain.
type workProjectScope struct{ conversation, space, task, session string }

func loadWorkProjectScope(ctx context.Context, tx *sql.Tx, session string) (v workProjectScope, err error) {
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(conversation_id::text,''),COALESCE(task_space_id::text,''),COALESCE(task_id::text,''),
 CASE WHEN task_space_id IS NOT NULL AND NOT legacy_task_sandbox THEN id::text ELSE '' END
 FROM manager_sessions WHERE id=$1`, session).Scan(&v.conversation, &v.space, &v.task, &v.session)
	return
}
