// Package claudecode adapts the installed Claude Code headless process to the
// Engine's native harness contract. It does not run Claude Code's local tools.
package claudecode

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
)

type Server struct {
	Type     string   `json:"type"`
	URL      string   `json:"url"`
	Tools    []string `json:"-"`
	Required []string `json:"-"`
}

type Config struct {
	Command, Work, Home, State, Scratch  string
	Model, BaseURL, Key, ID, Instruction string
	Effort                               string
	Resume, Ephemeral                    bool
	Servers                              map[string]Server
	Tools                                []string
	ToolSteering                         ToolSteering
	RevokeTools                          func()
}

var validEfforts = []string{"low", "medium", "high", "xhigh", "max"}

type Client struct {
	cfg    Config
	mu     sync.Mutex
	closed bool
	cancel context.CancelFunc
	done   chan struct{}
	stream *streamInput
}

func New(cfg Config) *Client        { return &Client{cfg: cfg} }
func (c *Client) SessionID() string { return c.cfg.ID }
func (c *Client) Alive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.closed
}
func (c *Client) GetState(context.Context) (harness.State, error) {
	c.mu.Lock()
	active := c.done != nil
	c.mu.Unlock()
	return harness.State{SessionID: c.cfg.ID, IsStreaming: active && c.cfg.ToolSteering != nil && c.cfg.ToolSteering.Available()}, nil
}
func (*Client) Confirm(context.Context, string, bool) error {
	return errors.New("native confirmation is unavailable in Claude Code; use KIKO confirmation tools")
}
func (c *Client) Close() error {
	c.mu.Lock()
	c.closed = true
	cancel, done := c.cancel, c.done
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
			return errors.New("the Claude Code process did not stop")
		}
	}
	return nil
}

func (c *Client) RunTurn(ctx context.Context, prompt string, accepted func(), emit func(harness.Event)) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if !c.begin(cancel) {
		return "", harness.ErrInputRejected
	}
	defer c.end()

	dir, err := os.MkdirTemp(c.cfg.Scratch, "cc-turn-")
	if err != nil {
		return "", errors.Join(harness.ErrInputRejected, err)
	}
	defer os.RemoveAll(dir) //nolint:errcheck // Scratch cleanup must not replace the native turn result.
	args, err := c.args(dir)
	if err != nil {
		return "", errors.Join(harness.ErrInputRejected, err)
	}
	cmd := exec.CommandContext(ctx, c.cfg.Command, args...)
	cmd.Dir, cmd.Env = c.cfg.Work, c.environment()
	var rootID string
	var stream *streamInput
	var childInput *os.File
	if c.cfg.ToolSteering != nil {
		cmd.Args = append(cmd.Args, "--input-format", "stream-json", "--replay-user-messages")
		rootID, err = commandID()
		if err != nil {
			return "", errors.Join(harness.ErrInputRejected, err)
		}
		readPipe, writePipe, e := os.Pipe()
		if e != nil {
			return "", errors.Join(harness.ErrInputRejected, e)
		}
		childInput = readPipe
		cmd.Stdin = childInput
		defer readPipe.Close() //nolint:errcheck // The pipe may already be closed after child start.
		stream = &streamInput{file: writePipe, session: c.cfg.ID}
		defer stream.file.Close() //nolint:errcheck // The result handler may already have closed the pipe.
	} else {
		cmd.Stdin = strings.NewReader(prompt)
	}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", errors.Join(harness.ErrInputRejected, err)
	}
	if err := cmd.Start(); err != nil {
		return "", errors.Join(harness.ErrInputRejected, err)
	}

	read := newTurnReader(c.cfg.ID, prompt, accepted, emit)
	read.required = requiredServers(c.cfg.Servers)
	read.origins, read.servers = configuredToolOrigins(c.cfg.Servers)
	if stream != nil {
		_ = childInput.Close() //nolint:errcheck // The child owns its copy of the pipe.
		if _, e := stream.write(rootID, prompt, time.Now().Add(2*time.Second)); e != nil {
			cancel()
			_ = out.Close() //nolint:errcheck // Preserve the failure that already ended the turn.
			_ = cmd.Wait()  //nolint:errcheck // Reap the canceled child; preserve the original failure.
			return "", harness.ErrModelFailed
		}
		c.mu.Lock()
		c.stream = stream
		c.mu.Unlock()
		read.stream = stream
		read.onResult = func(p packet) {
			stream.mu.Lock()
			stream.resultHasReceipts = !p.IsError && p.Subtype == "success" && slices.Contains(p.UserMessageUUIDs, rootID)
			var confirmed *nativeSteer
			if stream.next != nil && slices.Contains(p.UserMessageUUIDs, stream.next.id) {
				stream.next.started = true
				if stream.resultHasReceipts {
					confirmed, stream.next = stream.next, nil
				}
			}
			stream.stopped = true
			unresolved := stream.next != nil
			stream.mu.Unlock()
			if c.cfg.RevokeTools != nil {
				c.cfg.RevokeTools()
			}
			_ = stream.file.Close() //nolint:errcheck // Best-effort EOF; the process may already have exited.
			if confirmed != nil {
				read.emit(harness.Event{Kind: harness.UserMessage, Text: confirmed.text, UserTextKnown: true})
			}
			if unresolved {
				// Never let an unconsumed input launch a separate native
				// execution after this KIKO turn's tool window has closed.
				_ = cmd.Process.Signal(syscall.SIGTERM) //nolint:errcheck // A child that already exited needs no signal.
			}
		}
	}
	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 64<<10), 16<<20)
	for scan.Scan() {
		if err := read.event(scan.Bytes()); err != nil {
			cancel()
			_ = out.Close() //nolint:errcheck // Preserve the failure that already ended the turn.
			_ = cmd.Wait()  //nolint:errcheck // Reap the canceled child; preserve the original failure.
			return "", err
		}
	}
	if scan.Err() != nil {
		cancel()
		_ = out.Close() //nolint:errcheck // Preserve the failure that already ended the turn.
	}
	waitErr := cmd.Wait()
	if stream != nil && scan.Err() == nil && ctx.Err() == nil {
		stream.collectUnstarted()
	}
	switch {
	case ctx.Err() != nil:
		return "", harness.ErrTurnAborted
	case read.terminalErr != nil:
		return "", read.terminalErr
	case scan.Err() != nil || !read.result || (waitErr != nil && stream == nil):
		return "", harness.ErrModelFailed
	default:
		return read.answer, nil
	}
}

func (c *Client) begin(cancel context.CancelFunc) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.done != nil {
		return false
	}
	c.cancel, c.done, c.stream = cancel, make(chan struct{}), nil
	return true
}

func (c *Client) end() {
	c.mu.Lock()
	defer c.mu.Unlock()
	close(c.done)
	c.cancel, c.done = nil, nil
}

func (c *Client) args(dir string) ([]string, error) {
	cfg := c.cfg
	systemFile, mcpFile := filepath.Join(dir, "system.md"), filepath.Join(dir, "mcp.json")
	if err := os.WriteFile(systemFile, []byte(cfg.Instruction), 0600); err != nil {
		return nil, err
	}
	conf, err := json.Marshal(map[string]any{"mcpServers": cfg.Servers})
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(mcpFile, conf, 0600); err != nil {
		return nil, err
	}
	args := []string{"--print", "--bare", "--verbose", "--output-format", "stream-json", "--include-partial-messages",
		"--tools", "", "--permission-mode", "dontAsk", "--disable-slash-commands", "--setting-sources", "",
		"--strict-mcp-config", "--mcp-config", mcpFile,
		"--model", cfg.Model, "--system-prompt-file", systemFile, "--system-prompt-snapshot", "off"}
	if cfg.Effort != "" {
		if !slices.Contains(validEfforts, cfg.Effort) {
			return nil, errors.New("unsupported Claude Code effort level")
		}
		args = append(args, "--effort", cfg.Effort)
	}
	if len(cfg.Tools) != 0 {
		args = append(args, "--allowedTools", strings.Join(cfg.Tools, ","))
	}
	switch {
	case cfg.Ephemeral:
		args = append(args, "--no-session-persistence", "--session-id", cfg.ID)
	case cfg.Resume:
		args = append(args, "--resume", cfg.ID)
	default:
		args = append(args, "--session-id", cfg.ID)
	}
	return args, nil
}

func (c *Client) environment() []string {
	cfg := c.cfg
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + cfg.Home,
		"TMPDIR=" + cfg.Scratch,
		"CLAUDE_CONFIG_DIR=" + cfg.State,
		"CLAUDE_CODE_PROJECT_DIR_NAME=kiko-session",
		"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1",
		"DISABLE_AUTOUPDATER=1",
		"ENABLE_TOOL_SEARCH=false",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"ANTHROPIC_API_KEY=" + cfg.Key,
	}
	if cfg.BaseURL != "" {
		env = append(env, "ANTHROPIC_BASE_URL="+strings.TrimSuffix(strings.TrimRight(cfg.BaseURL, "/"), "/v1"))
	}
	for _, name := range []string{"LANG", "TZ", "SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, fmt.Sprintf("%s=%s", name, value))
		}
	}
	hasProxy := false
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		if value, ok := os.LookupEnv(name); ok && strings.TrimSpace(value) != "" {
			env = append(env, fmt.Sprintf("%s=%s", name, value))
			hasProxy = true
		}
	}
	if noProxy := c.noProxy(hasProxy); noProxy != "" {
		env = append(env, "NO_PROXY="+noProxy, "no_proxy="+noProxy)
	}
	return env
}

func (c *Client) noProxy(hasProxy bool) string {
	var items []string
	seen := map[string]bool{}
	add := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			v := strings.TrimSpace(part)
			if v == "" {
				continue
			}
			key := strings.ToLower(v)
			if !seen[key] {
				seen[key] = true
				items = append(items, v)
			}
		}
	}
	add(os.Getenv("NO_PROXY"))
	add(os.Getenv("no_proxy"))
	if hasProxy && !seen["*"] {
		for _, host := range []string{"127.0.0.1", "localhost", "::1"} {
			add(host)
		}
		var serverHosts []string
		for _, srv := range c.cfg.Servers {
			if u, err := url.Parse(srv.URL); err == nil && u.Hostname() != "" {
				serverHosts = append(serverHosts, u.Hostname())
			}
		}
		slices.Sort(serverHosts)
		for _, host := range serverHosts {
			add(host)
		}
	}
	return strings.Join(items, ",")
}
