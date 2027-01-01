// Package environment defines the private Environment contract shared by
// Backend, Agent Engine and Runner.
package environment

import "time"

const (
	Process     = "process"
	Podman      = "podman"
	LossTimeout = 15 * time.Second

	AccessReadWrite = "rw"
	AccessReadOnly  = "ro"

	IsolationShared      = "shared"
	IsolationGitWorktree = "git_worktree"
	IsolationDirLock     = "dir_lock"

	LifecycleEphemeral  = "ephemeral"
	LifecyclePersistent = "persistent"

	OwnershipConversation = "conversation"
	OwnershipSession      = "session"
	OwnershipLegacyTask   = "legacy_task"
	OwnershipWorkspace    = "workspace"

	RepoPlain = "plain"
	RepoGit   = "git"

	NetworkPrivate = "private"
	NetworkNone    = "none"
)

// Descriptor identifies the logical environment and its current physical instance.
type Descriptor struct {
	ID         string `json:"environment_id"`
	Mode       string `json:"sandbox_mode"`
	Generation int64  `json:"instance_generation,string"`
	ProviderID string `json:"provider_instance_id,omitempty"`

	WorkspaceID         string    `json:"workspace_id"`
	AgentID             string    `json:"agent_id,omitempty"`
	OwnershipKind       string    `json:"ownership_kind,omitempty"`
	LifecycleKind       string    `json:"lifecycle_kind,omitempty"`
	RepoKind            string    `json:"repo_kind,omitempty"`
	DestroyFiles        bool      `json:"destroy_files,omitempty"`
	ImageRef            string    `json:"image_ref,omitempty"`
	MemoryMB            int       `json:"memory_mb,omitempty"`
	PidsLimit           int       `json:"pids_limit,omitempty"`
	NetworkPolicy       string    `json:"network_policy,omitempty"`
	ConversationID      string    `json:"conversation_id,omitempty"`
	TaskSpaceID         string    `json:"task_space_id,omitempty"`
	TaskID              string    `json:"task_id,omitempty"`
	SessionID           string    `json:"sandbox_session_id,omitempty"`
	LegacyTaskDirectory bool      `json:"legacy_task_directory,omitempty"`
	EngineID            string    `json:"engine_id"`
	Lifecycle           string    `json:"lifecycle"`
	State               string    `json:"state"`
	ReclaimAllowed      bool      `json:"reclaim_allowed"`
	ConfigToken         string    `json:"config_token,omitempty"`
	Sessions            []Session `json:"sessions"`
}

// IsWorkspaceOwned reports whether the environment belongs to the decoupled
// workspace sandbox pool rather than a single conversation or session.
func (d Descriptor) IsWorkspaceOwned() bool {
	return d.OwnershipKind == OwnershipWorkspace
}

// Released generations no longer grant Runner configuration or execution.
func (d Descriptor) Released() bool {
	return d.State == "stopped" || (d.Mode == Podman && d.State == "unknown")
}

type Report struct {
	EngineID   string `json:"engine_id"`
	State      string `json:"state"`
	Generation int64  `json:"instance_generation,string,omitempty"`
	ProviderID string `json:"provider_instance_id,omitempty"`
}

type Session struct {
	Chat            bool     `json:"chat,omitempty"`
	ChatTurnID      *string  `json:"chat_turn_id,omitempty"`
	ConversationID  string   `json:"conversation_id,omitempty"`
	TaskSpaceID     string   `json:"task_space_id,omitempty"`
	TaskID          string   `json:"task_id,omitempty"`
	SessionID       string   `json:"session_id"`
	AgentID         string   `json:"agent_id,omitempty"`
	AccessMode      string   `json:"access_mode,omitempty"`
	DisableBash     bool     `json:"disable_bash,omitempty"`
	IsolationMode   string   `json:"isolation_mode,omitempty"`
	WorktreeRelPath string   `json:"worktree_rel_path,omitempty"`
	WorktreeBranch  string   `json:"worktree_branch,omitempty"`
	WriteScopes     []string `json:"write_scopes,omitempty"`
	AssignmentID    *string  `json:"assignment_id"`
	Generation      int64    `json:"generation,string"`
	Lifecycle       string   `json:"lifecycle"`
	EngineID        *string  `json:"engine_id"`
}

// IsReadOnly reports whether this session attachment is restricted to
// read-only inspection (no write tools, no Bash execution).
func (s Session) IsReadOnly() bool {
	return s.AccessMode == AccessReadOnly
}

// BashDisabled reports whether shell/CLI execution is disabled for this session
// (either read-only mode or rw_no_bash step lease).
func (s Session) BashDisabled() bool {
	return s.IsReadOnly() || s.DisableBash
}
