package service

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// CLIProvider validates a static connection, or exchanges custom credentials for
// execution fields. Only the release manifest can name environment variables.
type CLIProvider func(context.Context, map[string]string) (CLIIssuance, error)

type CLIIssuance struct {
	Fields    map[string]string
	ExpiresAt time.Time // Zero means do not reuse.
}

type CLIDefinition struct {
	key       string            // Catalog key used only for the signed Runner policy.
	Commands  []string          `json:"commands"`
	Version   string            `json:"version"`
	Auth      CLIAuth           `json:"auth"`
	Env       map[string]CLIEnv `json:"env,omitempty"`
	ConfigDir string            `json:"config_dir,omitempty"`
	Defaults  map[string]string `json:"defaults,omitempty"`
	Skills    []string          `json:"skills"`
	Pins      []PackageSkill    `json:"pins,omitempty"`
}

type CLIAuth struct {
	Type     string     `json:"type"`
	Provider string     `json:"provider,omitempty"`
	Fields   []CLIField `json:"fields,omitempty"`
}

type CLIField struct {
	Key    string `json:"key"`
	ZH     string `json:"zh"`
	EN     string `json:"en"`
	Secret bool   `json:"secret"`
}

type CLIEnv struct {
	From   string `json:"from,omitempty"`
	Issued string `json:"issued,omitempty"`
	Value  string `json:"value,omitempty"`
	Secret bool   `json:"secret,omitempty"`
}

var cliFieldName = regexp.MustCompile("^[a-z][a-z0-9_]{0,62}$")
var cliEnvName = regexp.MustCompile("^[A-Z][A-Z0-9]*_[A-Z0-9_]{1,96}$")
var reservedEnv = regexp.MustCompile("^(BASH|LD|DYLD|NODE|KIKO|GIT|SHELLOPTS|PROMPT|ENV|PYTHON|RUBY|PERL|SSH|ZDOTDIR|LC)_")

func cliValue(v string) bool {
	return strings.TrimSpace(v) != "" && len(v) <= 8192 && !strings.ContainsAny(v, "\x00\r\n")
}

func (p *CatalogPlugin) prepareCLI(refs map[string]TemplateResource, used map[string]bool) error {
	c := p.CLI
	invalid := fmt.Errorf("invalid CLI plugin %q", p.Key)
	if c == nil || len(c.Commands) == 0 || c.Commands[0] == "" || c.Version == "" || p.Endpoint != "cli://"+c.Commands[0] ||
		len(p.Tools)+len(p.PublicTools)+len(c.Pins) != 0 || p.Distribution != "" || p.HandlerKey != "" || c.Skills == nil {
		return invalid
	}
	if !c.validAuth(p.Auth) {
		return fmt.Errorf("invalid authentication for CLI %q", p.Key)
	}
	if err := c.reserveEnv(used); err != nil {
		return err
	}
	for _, name := range c.Skills {
		ref := refs[strings.ReplaceAll(name, "-", "_")]
		if ref.Kind != "skill" {
			return fmt.Errorf("invalid bundled skill %q", name)
		}
		c.Pins = append(c.Pins, PackageSkill{SkillID: ref.ID, VersionID: ref.VersionID})
	}
	return nil
}

func (c *CLIDefinition) validAuth(method string) bool {
	a := c.Auth
	if a.Type == "none" {
		return method == "none" && len(a.Fields)+len(c.Env) == 0 && a.Provider == ""
	}
	if method != "bearer" || len(a.Fields) == 0 || len(c.Env) == 0 {
		return false
	}
	fields := map[string]bool{}
	for _, f := range a.Fields {
		if _, dup := fields[f.Key]; dup || !cliFieldName.MatchString(f.Key) || f.Key == "constructor" || !cliValue(f.ZH) || !cliValue(f.EN) {
			return false
		}
		fields[f.Key] = f.Secret
	}
	switch a.Type {
	case "token":
		if len(fields) != 1 || !fields["token"] {
			return false
		}
	case "custom":
		if a.Provider == "" {
			return false
		}
	case "fields":
	default:
		return false
	}
	issued, sensitive := false, false
	for _, b := range c.Env {
		if !b.valid(fields, a.Type == "custom") {
			return false
		}
		issued = issued || b.Issued != ""
		sensitive = sensitive || b.Secret
	}
	return sensitive && (a.Type != "custom" || issued)
}

func (b CLIEnv) valid(fields map[string]bool, custom bool) bool {
	switch {
	case b.From != "" && b.Issued == "" && b.Value == "":
		secret, ok := fields[b.From]
		// Custom provider secrets stay in Backend. Static secrets require redaction.
		return ok && (!secret || b.Secret && !custom)
	case b.Issued != "" && b.From == "" && b.Value == "":
		return custom && cliFieldName.MatchString(b.Issued) && b.Secret
	default:
		return cliValue(b.Value) && b.From == "" && b.Issued == "" && !b.Secret
	}
}

func (c *CLIDefinition) reserveEnv(used map[string]bool) error {
	reserve := func(name string) error {
		if used[name] || !cliEnvName.MatchString(name) || reservedEnv.MatchString(name) {
			return fmt.Errorf("invalid or duplicate CLI variable %q", name)
		}
		used[name] = true
		return nil
	}
	for name, v := range c.Defaults {
		if !cliValue(v) {
			return fmt.Errorf("invalid CLI default %q", name)
		}
		if err := reserve(name); err != nil {
			return err
		}
	}
	for name := range c.Env {
		if err := reserve(name); err != nil {
			return err
		}
	}
	if c.ConfigDir != "" {
		return reserve(c.ConfigDir)
	}
	return nil
}

// Provider registration belongs to the composition root, not the catalog parser.
func (c TemplateCatalog) ValidateCLIProviders(providers map[string]CLIProvider) error {
	for _, p := range c.Plugins {
		if p.CLI != nil && p.CLI.Auth.Provider != "" && providers[p.CLI.Auth.Provider] == nil {
			return fmt.Errorf("unknown CLI provider %q for %s", p.CLI.Auth.Provider, p.Key)
		}
	}
	return nil
}

var cliCatalog = sync.OnceValue(func() map[string]*CLIDefinition {
	var c TemplateCatalog
	if _, err := loadResources(&c); err != nil {
		panic(err)
	}
	out := map[string]*CLIDefinition{}
	for _, p := range c.Plugins {
		if p.CLI != nil {
			p.CLI.key = p.Key
			out[p.Ref().ID] = p.CLI
		}
	}
	return out
})

func IsCLIPlugin(id string) bool { return cliCatalog()[id] != nil }

// Keep the version's bundled Skills. Only the shipped runtime policy can
// authorize credential use. Display text and Skill updates are compatible.
func (p Plugin) compatibleCLI() bool {
	d, c := p.CLI, cliCatalog()[p.ID]
	if p.Scope != "official" || d == nil || c == nil || !slices.Equal(c.Commands, d.Commands) || c.Version != d.Version ||
		c.ConfigDir != d.ConfigDir || !maps.Equal(c.Defaults, d.Defaults) || !maps.Equal(c.Env, d.Env) ||
		c.Auth.Type != d.Auth.Type || c.Auth.Provider != d.Auth.Provider {
		return false
	}
	return slices.EqualFunc(c.Auth.Fields, d.Auth.Fields, func(a, b CLIField) bool { return a.Key == b.Key && a.Secret == b.Secret })
}

func (a CLIAuth) parse(secret string) (map[string]string, error) {
	invalid := Fail("invalid_plugin_credential", 422, "CLI 凭据字段无效")
	var fields map[string]string
	if a.Type == "token" {
		fields = map[string]string{"token": secret}
	} else if json.Unmarshal([]byte(secret), &fields) != nil {
		return nil, invalid
	}
	if len(fields) != len(a.Fields) {
		return nil, invalid
	}
	for _, f := range a.Fields {
		if !cliValue(fields[f.Key]) {
			return nil, invalid
		}
	}
	return fields, nil
}

func (c *CLIDefinition) inject(env, fields, issued map[string]string) error {
	for name, b := range c.Env {
		v := b.Value
		if b.From != "" {
			v = fields[b.From]
		} else if b.Issued != "" {
			v = issued[b.Issued]
		}
		if _, dup := env[name]; dup || !cliValue(v) {
			return Fail("cli_unavailable", 502, "CLI 执行凭据无效或冲突")
		}
		env[name] = v
	}
	return nil
}

func (s *PluginService) verifyCLI(ctx context.Context, p Plugin, secret string) error {
	if !p.compatibleCLI() || p.CLI.Auth.Type == "none" {
		return Fail("cli_unavailable", 422, "请更新能力包中的 CLI 版本并重新连接")
	}
	a := p.CLI.Auth
	fields, err := a.parse(secret)
	if err != nil {
		return err
	}
	var issue CLIIssuance
	if a.Provider != "" {
		provider := s.CLIProviders[a.Provider]
		if provider == nil {
			return Fail("cli_unavailable", 503, "CLI 认证未配置")
		}
		issue, err = provider(ctx, fields)
		if err != nil {
			return err
		}
	}
	return p.CLI.inject(map[string]string{}, fields, issue.Fields)
}
