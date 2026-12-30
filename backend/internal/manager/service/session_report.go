package service

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type SessionReport struct {
	ID      string        `json:"session_id"`
	Status  string        `json:"status"`
	Usage   ReportUsage   `json:"usage"`
	Metrics ReportMetrics `json:"metrics"`
}

type OutputScope struct {
	Conversation, Agent, Turn string
}

type reportStore interface {
	SessionReport(context.Context, string, string, string) (SessionReport, error)
	PublishedArtifacts(context.Context, string, string, string, time.Time, string, int) ([]PublishedArtifact, error)
	OutputScope(context.Context, string, string, string) (OutputScope, error)
}

type PublishedArtifact struct {
	Artifact
	Created time.Time `json:"created_at"`
}

func (s *Service) reports(w, actor, id string) (reportStore, error) {
	if !ValidID(w) || !ValidID(actor) || !ValidID(id) {
		return nil, Fail("invalid_argument", 400, "会话标识无效")
	}
	db, ok := s.Store.(reportStore)
	if !ok {
		return nil, Fail("dependency_unavailable", 503, "会话服务不可用")
	}
	return db, nil
}

func (s *Service) SessionReport(ctx context.Context, w, actor, id string) (SessionReport, error) {
	db, err := s.reports(w, actor, id)
	if err != nil {
		return SessionReport{}, err
	}
	return db.SessionReport(ctx, w, actor, id)
}

func (s *Service) SessionArtifacts(ctx context.Context, w, actor, id, raw string, limit int) (Page[PublishedArtifact], error) {
	var out Page[PublishedArtifact]
	db, err := s.reports(w, actor, id)
	if err != nil {
		return out, err
	}
	n, err := pageLimit(limit)
	if err != nil {
		return out, err
	}
	scope := "artifacts:" + w + ":" + actor + ":" + id
	var c cursor
	if raw != "" {
		c, err = s.decodeCursor(raw, scope)
		if err != nil || !ValidID(c.ID) || c.Time.IsZero() {
			return out, Fail("invalid_cursor", 400, "分页游标无效")
		}
	}
	items, err := db.PublishedArtifacts(ctx, w, actor, id, c.Time, c.ID, n+1)
	if err != nil {
		return out, err
	}
	if len(items) > n {
		items = items[:n]
		last := items[n-1]
		next, e := s.encodeCursor(cursor{Scope: scope, Time: last.Created, ID: last.ID})
		if e != nil {
			return out, e
		}
		out.NextCursor = &next
	}
	out.Items = items
	return out, nil
}

var outputName = regexp.MustCompile("^[A-Za-z0-9_-]{1,120}[.](txt|md|py|js|csv|json)$")

const outputLimit = 2 << 20

// Only the final component's ENOENT proves absence. A missing mount, revoked
// scope or a changed turn must never look like a successful negative check.
func (s *Service) SessionOutput(ctx context.Context, w, actor, id, name string) ([]byte, error) {
	db, err := s.reports(w, actor, id)
	if err != nil {
		return nil, err
	}
	hidden := Fail("resource_not_found", 404, "资源不存在")
	if s.OutputScope == "" || !outputName.MatchString(name) {
		return nil, hidden
	}
	before, err := db.OutputScope(ctx, w, actor, id)
	if err != nil {
		return nil, err
	}
	if s.OutputScope != w+"/"+before.Agent {
		return nil, hidden
	}
	c := Conversation{ID: before.Conversation, WorkspaceID: w}
	data, readErr := readOutput(s.ProjectRoot, projectBase(c), name)
	after, err := db.OutputScope(ctx, w, actor, id)
	if err != nil {
		return nil, err
	}
	if after != before {
		return nil, Fail("output_busy", 409, "会话发生变化")
	}
	return data, readErr
}

func readOutput(root, base, name string) ([]byte, error) {
	if !outputName.MatchString(name) {
		return nil, Fail("invalid_argument", 400, "文件名无效")
	}
	dir, err := projectDir(root, base, false)
	if err != nil {
		return nil, Fail("storage_unavailable", 503, "项目存储不可用")
	}
	defer closeProjectHandle(dir)
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Fail("output_missing", 404, "目标文件不存在")
	}
	if err != nil {
		return nil, Fail("output_unavailable", 409, "目标文件不可读")
	}
	f := os.NewFile(uintptr(fd), name)
	defer closeProjectHandle(f)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, Fail("output_unavailable", 409, "非独立普通文件")
	}
	if info.Size() > outputLimit {
		return nil, Fail("output_too_large", 413, "文件超过 2 MiB")
	}
	data, err := io.ReadAll(io.LimitReader(f, outputLimit+1))
	if err != nil {
		return nil, err
	}
	post, err := f.Stat()
	if err != nil || post.Size() != int64(len(data)) || post.Size() != info.Size() || !post.ModTime().Equal(info.ModTime()) || post.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, Fail("output_busy", 409, "文件发生变化")
	}
	return data, nil
}
