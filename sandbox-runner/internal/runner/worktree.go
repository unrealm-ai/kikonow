package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/unrealm-ai/kikonow/contracts/environment"
)

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=KIKO",
		"GIT_AUTHOR_EMAIL=kiko@local",
		"GIT_COMMITTER_NAME=KIKO",
		"GIT_COMMITTER_EMAIL=kiko@local",
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// ensureWorktree creates (or idempotently reuses) a step-isolated git worktree
// under <project>/.kiko-worktrees/... so parallel Swarm workers sharing a
// persistent sandbox never clobber each other's working files.
func ensureWorktree(ctx context.Context, projectDir, repoKind, relPath, branch string) (string, error) {
	target, err := environment.SandboxWorktreeDir(projectDir, relPath)
	if err != nil {
		return "", err
	}
	if !validBranchName(branch) {
		return "", errors.New("invalid git worktree branch")
	}
	if info, err := os.Stat(filepath.Join(target, ".git")); err == nil && info != nil {
		return target, nil
	}
	if _, err := os.Stat(filepath.Join(projectDir, ".git")); errors.Is(err, os.ErrNotExist) {
		if repoKind != environment.RepoGit {
			return "", errors.New("sandbox project is not a git repository")
		}
		if _, err := runGit(ctx, projectDir, "init"); err != nil {
			return "", err
		}
		if _, err := runGit(ctx, projectDir, "commit", "--allow-empty", "-m", "Initialize sandbox repository"); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	// Ensure at least one commit exists so HEAD can be branched into a worktree.
	if _, err := runGit(ctx, projectDir, "rev-parse", "--verify", "HEAD"); err != nil {
		if _, commitErr := runGit(ctx, projectDir, "commit", "--allow-empty", "-m", "Initialize sandbox repository"); commitErr != nil {
			return "", commitErr
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return "", err
	}
	// If the branch already exists (e.g. session restarted), check it out directly;
	// otherwise create a new branch from HEAD.
	if _, err := runGit(ctx, projectDir, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		if _, err := runGit(ctx, projectDir, "worktree", "add", target, branch); err != nil {
			return "", err
		}
		return target, nil
	}
	if _, err := runGit(ctx, projectDir, "worktree", "add", "-b", branch, target, "HEAD"); err != nil {
		return "", err
	}
	return target, nil
}
