package runner

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/unrealm-ai/kikonow/contracts/environment"
)

var validGitBranch = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)

func validBranchName(name string) bool {
	if !validGitBranch.MatchString(name) {
		return false
	}
	if strings.Contains(name, "..") || strings.Contains(name, "//") || strings.Contains(name, "@{") ||
		strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".lock") || strings.HasSuffix(name, ".") {
		return false
	}
	return true
}

func validWriteScope(raw string) bool {
	clean := strings.TrimSpace(raw)
	if clean == "" || strings.Contains(clean, "\\") || strings.ContainsRune(clean, 0) {
		return false
	}
	clean = strings.TrimPrefix(clean, "./")
	clean = strings.TrimSuffix(clean, "/")
	if clean == "" || clean == "." || filepath.IsAbs(clean) {
		return false
	}
	for _, part := range strings.Split(clean, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// The owner selects the persistent project shared by this Environment's Sessions.
func (s scope) validOwner() bool {
	if s.OwnershipKind == environment.OwnershipWorkspace {
		return validID(s.ID) && s.ConversationID == "" && s.TaskSpaceID == "" && s.TaskID == "" && s.SessionID == "" && !s.LegacyTaskDirectory
	}
	if s.TaskSpaceID != "" {
		return s.ConversationID == "" && validID(s.TaskSpaceID) && validID(s.TaskID) && (validID(s.SessionID) || (s.LegacyTaskDirectory && s.Lifecycle == "archived" && s.SessionID == ""))
	}
	return validID(s.ConversationID) && s.TaskID == "" && s.SessionID == "" && !s.LegacyTaskDirectory
}

func (s scope) sameOwner(other scope) bool {
	return s.ID == other.ID && s.WorkspaceID == other.WorkspaceID && s.OwnershipKind == other.OwnershipKind && s.AgentID == other.AgentID && s.EngineID == other.EngineID && s.ConversationID == other.ConversationID && s.TaskSpaceID == other.TaskSpaceID && s.TaskID == other.TaskID && s.SessionID == other.SessionID && s.LegacyTaskDirectory == other.LegacyTaskDirectory
}

func (s scope) directory(root string) (string, error) {
	if !filepath.IsAbs(root) || !validID(s.WorkspaceID) || !s.validOwner() {
		return "", errors.New("invalid sandbox directory owner")
	}
	if s.OwnershipKind == environment.OwnershipWorkspace {
		return environment.SandboxProjectDir(root, s.WorkspaceID, s.ID), nil
	}
	if !validID(s.AgentID) {
		return "", errors.New("invalid sandbox directory owner")
	}
	return environment.ProjectDir(root, s.WorkspaceID, s.ConversationID, s.TaskID, s.SessionID, s.LegacyTaskDirectory), nil
}

func validateSessionAttachment(session sessionScope) error {
	switch session.AccessMode {
	case "", environment.AccessReadWrite, environment.AccessReadOnly:
	default:
		return errors.New("invalid sandbox session access mode")
	}
	switch session.IsolationMode {
	case "", environment.IsolationShared, environment.IsolationGitWorktree, environment.IsolationDirLock:
	default:
		return errors.New("invalid sandbox session isolation mode")
	}
	if session.AccessMode == environment.AccessReadOnly {
		if (session.IsolationMode != "" && session.IsolationMode != environment.IsolationShared) || len(session.WriteScopes) > 0 || session.WorktreeRelPath != "" || session.WorktreeBranch != "" {
			return errors.New("read-only sandbox session cannot declare write isolation")
		}
		return nil
	}
	if session.IsolationMode == environment.IsolationGitWorktree {
		if _, err := environment.SandboxWorktreeDir("/workspace", session.WorktreeRelPath); err != nil {
			return err
		}
		if !validBranchName(session.WorktreeBranch) {
			return errors.New("invalid git worktree branch")
		}
		return nil
	}
	if session.WorktreeRelPath != "" || session.WorktreeBranch != "" {
		return errors.New("worktree fields require git_worktree isolation")
	}
	if session.IsolationMode == environment.IsolationDirLock {
		if len(session.WriteScopes) == 0 || len(session.WriteScopes) > 64 {
			return errors.New("dir_lock isolation requires valid write scopes")
		}
		for _, ws := range session.WriteScopes {
			if !validWriteScope(ws) {
				return errors.New("invalid write scope")
			}
		}
	}
	return nil
}

func (s scope) validateSessions() error {
	seen := map[string]bool{}
	for _, session := range s.Sessions {
		if !validID(session.SessionID) || seen[session.SessionID] {
			return errors.New("invalid or duplicated sandbox session")
		}
		seen[session.SessionID] = true
		if err := validateSessionAttachment(session); err != nil {
			return err
		}
		if s.OwnershipKind == environment.OwnershipWorkspace {
			continue
		}
		// Explicitly attached cross-employee or isolated sessions (e.g. Reviewer RO
		// or Swarm Worktree) carry an explicit attachment mode from Backend.
		if session.AccessMode != "" || session.IsolationMode != "" {
			continue
		}
		if s.TaskSpaceID != "" && (session.SessionID != s.SessionID || session.TaskID != s.TaskID || session.TaskSpaceID != s.TaskSpaceID || session.ConversationID != "") {
			return errors.New("sandbox task/session owner mismatch")
		}
		if s.TaskSpaceID == "" && (session.TaskSpaceID != "" || session.ConversationID != "" && session.ConversationID != s.ConversationID) {
			return errors.New("sandbox conversation/session owner mismatch")
		}
	}
	return nil
}
