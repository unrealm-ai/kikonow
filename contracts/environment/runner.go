package environment

import (
	"errors"
	"path/filepath"
	"strings"
)

const (
	ContainerPort      = "18081"
	RunnerBinary       = "/opt/kikonow/sandbox-runner/bin/sandbox-runner"
	BuiltinScript      = "/opt/kikonow/sandbox-runner/builtin-mcp/dist/http-main.js"
	WorktreeRootSubdir = ".kiko-worktrees"
)

// Launch bootstraps one Runner instance.
type Launch struct {
	BackendURL         string `json:"backend_url"`
	ConfigToken        string `json:"config_token"`
	ManagementToken    string `json:"management_token"`
	EnvironmentID      string `json:"environment_id"`
	Mode               string `json:"sandbox_mode"`
	EngineID           string `json:"engine_id"`
	Root               string `json:"root"`
	Builtin            string `json:"builtin"`
	InstanceGeneration int64  `json:"instance_generation,string"`
}

// Callers validate the owner IDs before deriving any host paths.
func ProjectName(conversation, task, session string, legacyTask bool) string {
	if conversation != "" {
		return "conv-" + conversation
	}
	if legacyTask {
		return "task-" + task
	}
	return "session-" + session
}

func ProjectDir(root, workspace, conversation, task, session string, legacyTask bool) string {
	return filepath.Join(root, "workspaces", workspace, "projects", ProjectName(conversation, task, session, legacyTask))
}

// SandboxProjectDir returns the durable project root for a workspace-owned
// pooled sandbox decoupled from any conversation or single employee.
func SandboxProjectDir(root, workspace, environmentID string) string {
	return filepath.Join(root, "workspaces", workspace, "sandboxes", environmentID)
}

// SandboxWorktreeDir validates and resolves a relative worktree path strictly
// beneath <project>/.kiko-worktrees/.
func SandboxWorktreeDir(projectDir, relPath string) (string, error) {
	if projectDir == "" || !filepath.IsAbs(projectDir) {
		return "", errors.New("project directory must be absolute")
	}
	clean := filepath.ToSlash(filepath.Clean(strings.TrimSpace(relPath)))
	if clean == "" || clean == "." || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "..") {
		return "", errors.New("worktree path must be relative")
	}
	prefix := WorktreeRootSubdir + "/"
	if !strings.HasPrefix(clean, prefix) || len(clean) <= len(prefix) || strings.Contains(clean, "/../") {
		return "", errors.New("worktree path must stay inside " + WorktreeRootSubdir)
	}
	target := filepath.Join(projectDir, filepath.FromSlash(clean))
	rel, err := filepath.Rel(filepath.Join(projectDir, WorktreeRootSubdir), target)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", errors.New("worktree path escapes root")
	}
	return target, nil
}

func RunnerSessionsDir(root, workspace, environmentID string) string {
	return filepath.Join(root, "workspaces", workspace, "environments", environmentID, "sessions")
}

func RunnerSessionDir(root, workspace, environmentID, sessionID string) string {
	return filepath.Join(RunnerSessionsDir(root, workspace, environmentID), sessionID, "runner")
}
