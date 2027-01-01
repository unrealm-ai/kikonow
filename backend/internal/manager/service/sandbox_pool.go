package service

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/unrealm-ai/kikonow/contracts/environment"
)

type SandboxTemplate struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspace_id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	ImageRef      string    `json:"image_ref"`
	MemoryMB      int       `json:"memory_mb"`
	PidsLimit     int       `json:"pids_limit"`
	NetworkPolicy string    `json:"network_policy"`
	CreatedBy     *string   `json:"created_by,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type SandboxTemplateCreate struct {
	Name          string `json:"name"`
	Description   string `json:"description"`
	ImageRef      string `json:"image_ref"`
	MemoryMB      int    `json:"memory_mb"`
	PidsLimit     int    `json:"pids_limit"`
	NetworkPolicy string `json:"network_policy"`
}

type SandboxAttachment struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspace_id"`
	SandboxID       string     `json:"sandbox_id"`
	SessionID       string     `json:"session_id"`
	AgentID         string     `json:"agent_id"`
	AgentName       string     `json:"agent_name,omitempty"`
	AccessMode      string     `json:"access_mode"`
	IsolationMode   string     `json:"isolation_mode"`
	WorktreeRelPath string     `json:"worktree_rel_path,omitempty"`
	WorktreeBranch  string     `json:"worktree_branch,omitempty"`
	WriteScopes     []string   `json:"write_scopes"`
	State           string     `json:"state"`
	CreatedAt       time.Time  `json:"created_at"`
	ReleasedAt      *time.Time `json:"released_at,omitempty"`
}

type WorkspaceSandbox struct {
	ID                string              `json:"id"`
	WorkspaceID       string              `json:"workspace_id"`
	Name              string              `json:"name"`
	PoolManaged       bool                `json:"pool_managed"`
	OwnershipKind     string              `json:"ownership_kind"`
	LifecycleKind     string              `json:"lifecycle_kind"`
	RepoKind          string              `json:"repo_kind"`
	TemplateID        *string             `json:"template_id,omitempty"`
	TemplateName      string              `json:"template_name,omitempty"`
	SandboxMode       string              `json:"sandbox_mode"`
	State             string              `json:"state"`
	Lifecycle         string              `json:"lifecycle"`
	KeepAlive         bool                `json:"keep_alive"`
	IdleTTLSeconds    *int                `json:"idle_ttl_seconds,omitempty"`
	ConversationID    *string             `json:"conversation_id,omitempty"`
	SessionID         *string             `json:"session_id,omitempty"`
	EngineID          *string             `json:"engine_id,omitempty"`
	HostID            *string             `json:"host_id,omitempty"`
	ActiveAttachments int                 `json:"active_attachments"`
	Attachments       []SandboxAttachment `json:"attachments,omitempty"`
	CreatedBy         *string             `json:"created_by,omitempty"`
	CreatedAt         time.Time           `json:"created_at"`
	DestroyedAt       *time.Time          `json:"destroyed_at,omitempty"`
}

type WorkspaceSandboxCreate struct {
	Name           string  `json:"name"`
	LifecycleKind  string  `json:"lifecycle_kind"`
	RepoKind       string  `json:"repo_kind"`
	TemplateID     *string `json:"template_id,omitempty"`
	KeepAlive      bool    `json:"keep_alive"`
	IdleTTLSeconds *int    `json:"idle_ttl_seconds,omitempty"`
}

type WorkspaceSandboxUpdate struct {
	Name           *string `json:"name,omitempty"`
	RepoKind       *string `json:"repo_kind,omitempty"`
	KeepAlive      *bool   `json:"keep_alive,omitempty"`
	IdleTTLSeconds *int    `json:"idle_ttl_seconds,omitempty"`
	ClearIdleTTL   bool    `json:"clear_idle_ttl,omitempty"`
}

type SandboxAttachmentCreate struct {
	SessionID       string   `json:"session_id"`
	AccessMode      string   `json:"access_mode"`
	IsolationMode   string   `json:"isolation_mode"`
	WorktreeRelPath string   `json:"worktree_rel_path,omitempty"`
	WorktreeBranch  string   `json:"worktree_branch,omitempty"`
	WriteScopes     []string `json:"write_scopes,omitempty"`
}

type SandboxPoolStore interface {
	ListSandboxTemplates(context.Context, string, string) ([]SandboxTemplate, error)
	CreateSandboxTemplate(context.Context, string, string, SandboxTemplateCreate) (SandboxTemplate, error)
	DeleteSandboxTemplate(context.Context, string, string, string) error
	ListWorkspaceSandboxes(context.Context, string, string, bool) ([]WorkspaceSandbox, error)
	CreateWorkspaceSandbox(context.Context, string, string, WorkspaceSandboxCreate) (WorkspaceSandbox, error)
	GetWorkspaceSandbox(context.Context, string, string, string) (WorkspaceSandbox, error)
	UpdateWorkspaceSandbox(context.Context, string, string, string, WorkspaceSandboxUpdate) (WorkspaceSandbox, error)
	DestroyWorkspaceSandbox(context.Context, string, string, string) (WorkspaceSandbox, error)
	AttachSandboxSession(context.Context, string, string, string, SandboxAttachmentCreate) (SandboxAttachment, error)
	ReleaseSandboxAttachment(context.Context, string, string, string, string) (SandboxAttachment, error)
}

var sandboxGitBranchRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)

func validateSandboxGitBranch(branch string) bool {
	if !sandboxGitBranchRE.MatchString(branch) {
		return false
	}
	return !strings.Contains(branch, "..") && !strings.Contains(branch, "//") && !strings.Contains(branch, "@{") &&
		!strings.HasSuffix(branch, "/") && !strings.HasSuffix(branch, ".lock") && !strings.HasSuffix(branch, ".")
}

// NormalizeWriteScope cleans a relative directory lock scope and rejects path traversal.
func NormalizeWriteScope(raw string) (string, bool) {
	clean := strings.TrimSpace(raw)
	if clean == "" || strings.Contains(clean, "\\") || strings.ContainsRune(clean, 0) {
		return "", false
	}
	for strings.HasPrefix(clean, "./") {
		clean = strings.TrimPrefix(clean, "./")
	}
	clean = strings.TrimSuffix(clean, "/")
	if clean == "" || clean == "." || filepath.IsAbs(clean) {
		return "", false
	}
	parts := strings.Split(clean, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return strings.Join(parts, "/"), true
}

// WriteScopesOverlap reports whether two normalized relative path prefixes overlap
// (identical path or one is an ancestor directory of the other).
func WriteScopesOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func (s *Service) sandboxPoolStore() (SandboxPoolStore, error) {
	store, ok := s.Store.(SandboxPoolStore)
	if !ok {
		return nil, Fail("sandbox_pool_unavailable", 503, "沙箱资源池不可用")
	}
	return store, nil
}

func (s *Service) ListSandboxTemplates(ctx context.Context, w, actor string) ([]SandboxTemplate, error) {
	if !ValidID(w) {
		return nil, Fail("invalid_argument", 400, "工作区标识无效")
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return nil, err
	}
	return store.ListSandboxTemplates(ctx, w, actor)
}

func (s *Service) CreateSandboxTemplate(ctx context.Context, w, actor string, in SandboxTemplateCreate) (SandboxTemplate, error) {
	if !ValidID(w) {
		return SandboxTemplate{}, Fail("invalid_argument", 400, "工作区标识无效")
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.ImageRef = strings.TrimSpace(in.ImageRef)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 || strings.ContainsRune(in.Name, 0) {
		return SandboxTemplate{}, Fail("invalid_argument", 400, "模板名称不能为空且不超过120字")
	}
	if utf8.RuneCountInString(in.Description) > 1000 || strings.ContainsRune(in.Description, 0) {
		return SandboxTemplate{}, Fail("invalid_argument", 400, "模板说明不能超过1000字")
	}
	if len(in.ImageRef) > 512 || strings.HasPrefix(in.ImageRef, "-") || strings.ContainsAny(in.ImageRef, " \t\r\n\x00") {
		return SandboxTemplate{}, Fail("invalid_argument", 400, "镜像地址格式无效")
	}
	if in.MemoryMB == 0 {
		in.MemoryMB = 2048
	}
	if in.MemoryMB < 256 || in.MemoryMB > 65536 {
		return SandboxTemplate{}, Fail("invalid_argument", 400, "内存配额必须在 256–65536 MiB 之间")
	}
	if in.PidsLimit == 0 {
		in.PidsLimit = 256
	}
	if in.PidsLimit < 32 || in.PidsLimit > 4096 {
		return SandboxTemplate{}, Fail("invalid_argument", 400, "进程上限必须在 32–4096 之间")
	}
	if in.NetworkPolicy == "" {
		in.NetworkPolicy = environment.NetworkPrivate
	}
	if in.NetworkPolicy != environment.NetworkPrivate && in.NetworkPolicy != environment.NetworkNone {
		return SandboxTemplate{}, Fail("invalid_argument", 400, "不支持的网络策略")
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return SandboxTemplate{}, err
	}
	return store.CreateSandboxTemplate(ctx, w, actor, in)
}

func (s *Service) DeleteSandboxTemplate(ctx context.Context, w, actor, id string) error {
	if !ValidID(w) || !ValidID(id) {
		return Fail("invalid_argument", 400, "沙箱模板标识无效")
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return err
	}
	return store.DeleteSandboxTemplate(ctx, w, actor, id)
}

func (s *Service) ListWorkspaceSandboxes(ctx context.Context, w, actor string, includeSessionOwned bool) ([]WorkspaceSandbox, error) {
	if !ValidID(w) {
		return nil, Fail("invalid_argument", 400, "工作区标识无效")
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return nil, err
	}
	return store.ListWorkspaceSandboxes(ctx, w, actor, includeSessionOwned)
}

func (s *Service) CreateWorkspaceSandbox(ctx context.Context, w, actor string, in WorkspaceSandboxCreate) (WorkspaceSandbox, error) {
	if !ValidID(w) {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "工作区标识无效")
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 || strings.ContainsRune(in.Name, 0) {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "沙箱名称不能为空且不超过120字")
	}
	if in.LifecycleKind == "" {
		in.LifecycleKind = environment.LifecyclePersistent
	}
	if in.LifecycleKind != environment.LifecycleEphemeral && in.LifecycleKind != environment.LifecyclePersistent {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "沙箱类型必须为 ephemeral 或 persistent")
	}
	if in.LifecycleKind == environment.LifecycleEphemeral && in.KeepAlive {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "临时沙箱不支持常开")
	}
	if in.RepoKind == "" {
		in.RepoKind = environment.RepoPlain
	}
	if in.RepoKind != environment.RepoPlain && in.RepoKind != environment.RepoGit {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "仓库类型必须为 plain 或 git")
	}
	if in.TemplateID != nil && *in.TemplateID != "" && !ValidID(*in.TemplateID) {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "沙箱模板标识无效")
	}
	if in.IdleTTLSeconds != nil && (*in.IdleTTLSeconds < 60 || *in.IdleTTLSeconds > 2592000) {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "空闲回收时间必须在 60 秒到 30 天之间")
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return WorkspaceSandbox{}, err
	}
	return store.CreateWorkspaceSandbox(ctx, w, actor, in)
}

func (s *Service) GetWorkspaceSandbox(ctx context.Context, w, actor, id string) (WorkspaceSandbox, error) {
	if !ValidID(w) || !ValidID(id) {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "沙箱标识无效")
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return WorkspaceSandbox{}, err
	}
	return store.GetWorkspaceSandbox(ctx, w, actor, id)
}

func (s *Service) UpdateWorkspaceSandbox(ctx context.Context, w, actor, id string, in WorkspaceSandboxUpdate) (WorkspaceSandbox, error) {
	if !ValidID(w) || !ValidID(id) {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "沙箱标识无效")
	}
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		if trimmed == "" || utf8.RuneCountInString(trimmed) > 120 || strings.ContainsRune(trimmed, 0) {
			return WorkspaceSandbox{}, Fail("invalid_argument", 400, "沙箱名称不能为空且不超过120字")
		}
		in.Name = &trimmed
	}
	if in.RepoKind != nil && *in.RepoKind != environment.RepoPlain && *in.RepoKind != environment.RepoGit {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "仓库类型必须为 plain 或 git")
	}
	if in.IdleTTLSeconds != nil && (*in.IdleTTLSeconds < 60 || *in.IdleTTLSeconds > 2592000) {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "空闲回收时间必须在 60 秒到 30 天之间")
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return WorkspaceSandbox{}, err
	}
	return store.UpdateWorkspaceSandbox(ctx, w, actor, id, in)
}

func (s *Service) DestroyWorkspaceSandbox(ctx context.Context, w, actor, id string) (WorkspaceSandbox, error) {
	if !ValidID(w) || !ValidID(id) {
		return WorkspaceSandbox{}, Fail("invalid_argument", 400, "沙箱标识无效")
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return WorkspaceSandbox{}, err
	}
	return store.DestroyWorkspaceSandbox(ctx, w, actor, id)
}

func (s *Service) AttachSandboxSession(ctx context.Context, w, actor, sandboxID string, in SandboxAttachmentCreate) (SandboxAttachment, error) {
	if !ValidID(w) || !ValidID(sandboxID) || !ValidID(in.SessionID) {
		return SandboxAttachment{}, Fail("invalid_argument", 400, "工作区、沙箱或会话标识无效")
	}
	if in.AccessMode == "" {
		in.AccessMode = environment.AccessReadWrite
	}
	if in.AccessMode != environment.AccessReadWrite && in.AccessMode != environment.AccessReadOnly {
		return SandboxAttachment{}, Fail("invalid_argument", 400, "访问模式必须为 rw 或 ro")
	}
	if in.IsolationMode == "" {
		in.IsolationMode = environment.IsolationShared
	}
	if in.IsolationMode != environment.IsolationShared && in.IsolationMode != environment.IsolationGitWorktree && in.IsolationMode != environment.IsolationDirLock {
		return SandboxAttachment{}, Fail("invalid_argument", 400, "隔离模式必须为 shared、git_worktree 或 dir_lock")
	}
	if in.AccessMode == environment.AccessReadOnly {
		if in.IsolationMode != environment.IsolationShared || len(in.WriteScopes) > 0 || in.WorktreeRelPath != "" || in.WorktreeBranch != "" {
			return SandboxAttachment{}, Fail("invalid_argument", 400, "只读验收挂载仅支持 shared 模式且不可声明写范围")
		}
		in.WriteScopes = []string{}
	} else {
		if err := normalizeAttachmentIsolation(&in); err != nil {
			return SandboxAttachment{}, err
		}
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return SandboxAttachment{}, err
	}
	return store.AttachSandboxSession(ctx, w, actor, sandboxID, in)
}

func normalizeAttachmentIsolation(in *SandboxAttachmentCreate) error {
	switch in.IsolationMode {
	case environment.IsolationGitWorktree:
		if strings.TrimSpace(in.WorktreeRelPath) == "" {
			in.WorktreeRelPath = environment.WorktreeRootSubdir + "/session-" + in.SessionID[:8]
		}
		if strings.TrimSpace(in.WorktreeBranch) == "" {
			in.WorktreeBranch = "kiko/session-" + in.SessionID[:8]
		}
		if _, err := environment.SandboxWorktreeDir("/workspace", in.WorktreeRelPath); err != nil {
			return Fail("invalid_argument", 400, "Worktree 路径必须位于 .kiko-worktrees/ 下")
		}
		if !validateSandboxGitBranch(in.WorktreeBranch) {
			return Fail("invalid_argument", 400, "Git 分支名称格式无效")
		}
		in.WriteScopes = []string{}
	case environment.IsolationDirLock:
		if len(in.WriteScopes) == 0 || len(in.WriteScopes) > 64 {
			return Fail("invalid_argument", 400, "目录锁模式必须指定 1–64 个写路径范围")
		}
		if in.WorktreeRelPath != "" || in.WorktreeBranch != "" {
			return Fail("invalid_argument", 400, "非 Worktree 模式不可填写 Worktree 字段")
		}
		seen := make(map[string]bool, len(in.WriteScopes))
		cleaned := make([]string, 0, len(in.WriteScopes))
		for _, raw := range in.WriteScopes {
			norm, ok := NormalizeWriteScope(raw)
			if !ok {
				return Fail("invalid_argument", 400, "写路径范围格式无效")
			}
			if !seen[norm] {
				seen[norm] = true
				cleaned = append(cleaned, norm)
			}
		}
		in.WriteScopes = cleaned
	default:
		if in.WorktreeRelPath != "" || in.WorktreeBranch != "" || len(in.WriteScopes) > 0 {
			return Fail("invalid_argument", 400, "共享挂载模式不可填写 Worktree 或目录锁参数")
		}
		in.WriteScopes = []string{}
	}
	return nil
}

func (s *Service) ReleaseSandboxAttachment(ctx context.Context, w, actor, sandboxID, attachmentID string) (SandboxAttachment, error) {
	if !ValidID(w) || !ValidID(sandboxID) || !ValidID(attachmentID) {
		return SandboxAttachment{}, Fail("invalid_argument", 400, "沙箱或挂载标识无效")
	}
	store, err := s.sandboxPoolStore()
	if err != nil {
		return SandboxAttachment{}, err
	}
	return store.ReleaseSandboxAttachment(ctx, w, actor, sandboxID, attachmentID)
}
