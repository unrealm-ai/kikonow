package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Only an active, usable plugin contributes Skills. An independent Skill
// reference survives removal of the plugin and never authorizes a credential.
func (s *RuntimeService) attachCLI(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, packs []CapabilityPackage) ([]string, error) {
	usable := map[PackagePlugin]*CLIDefinition{}
	var problems []string
	var skills, bundled []string
	for _, pack := range packs {
		for _, skill := range pack.Skills {
			skills = append(skills, skill.VersionID)
		}
		for _, pin := range pack.Plugins {
			if !IsCLIPlugin(pin.PluginID) {
				continue
			}
			if _, checked := usable[pin]; !checked {
				def, err := s.cliAvailable(ctx, w, actor, employee, snapshot, pin)
				if err != nil && !runtimeUnavailable(err) {
					return nil, err
				}
				var problem *Error
				if errors.As(err, &problem) && problem.Code == "cli_version_incompatible" {
					problems = append(problems, problem.Code+":"+pin.PluginID)
				}
				usable[pin] = def
				if def != nil && len(def.Pins) > 0 {
					bundled = append(bundled, pin.VersionID)
				}
			}
		}
	}
	if len(usable) == 0 {
		return problems, nil
	}
	// Historical configurations can predate validation. Resolve only the
	// admitted pins and exclude conflicting CLIs before issuing any grant.
	if len(bundled) > 0 && len(bundled)+len(skills) > 1 {
		var conflicts []string
		err := s.Packages.Store.WithWorkspace(ctx, w, func(t PackageTx) error {
			var e error
			conflicts, e = t.ConflictingCLIs(ctx, skills, bundled)
			return e
		})
		if err != nil {
			return nil, err
		}
		for pin := range usable {
			if slices.Contains(conflicts, pin.VersionID) {
				problems = append(problems, "cli_skill_conflict:"+pin.PluginID)
				delete(usable, pin)
			}
		}
		slices.Sort(problems)
	}
	for i := range packs {
		if !slices.ContainsFunc(packs[i].Plugins, func(pin PackagePlugin) bool { return IsCLIPlugin(pin.PluginID) }) {
			continue
		}
		packs[i].Skills = slices.Clone(packs[i].Skills)
		for _, pin := range packs[i].Plugins {
			if def := usable[pin]; def != nil {
				for _, skill := range def.Pins {
					if !slices.Contains(packs[i].Skills, skill) {
						packs[i].Skills = append(packs[i].Skills, skill)
					}
				}
			}
		}
		packs[i].Plugins = slices.DeleteFunc(slices.Clone(packs[i].Plugins), func(pin PackagePlugin) bool { return IsCLIPlugin(pin.PluginID) && usable[pin] == nil })
	}
	return problems, nil
}

func cliIncompatible() error {
	return Fail("cli_version_incompatible", 409, "请更新能力包中的 CLI 版本并重新连接")
}

func (s *RuntimeService) cliAvailable(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, pin PackagePlugin) (*CLIDefinition, error) {
	if s.Plugins == nil || s.Plugins.Store == nil {
		return nil, nil
	}
	if cliCatalog()[pin.PluginID].Auth.Type == "none" {
		var def *CLIDefinition
		err := s.Plugins.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
			if e := authorizeRuntime(ctx, t, actor, employee, func() error { return pluginAuthorize(ctx, t, actor, false) }); e != nil {
				return e
			}
			p, e := t.GetVersion(ctx, pin.PluginID, pin.VersionID)
			if e != nil || !p.Enabled {
				return e
			}
			if !p.compatibleCLI() {
				return cliIncompatible()
			}
			def = p.CLI
			return nil
		})
		if err != nil {
			return nil, err
		}
		return def, nil
	}
	for _, a := range snapshot.Accounts {
		if a.Source == "agent" && a.PluginID == pin.PluginID && a.PluginVersionID == pin.VersionID {
			p, err := s.Plugins.runtimePlugin(ctx, w, actor, employee, a, pin.VersionID, true)
			if err != nil {
				return nil, err
			}
			return p.cli, nil
		}
	}
	return nil, nil
}

// Sign the policy key with the opaque revision so Runner can require the
// exact set of environment fields without learning any account IDs.
func cliRevision(pin RuntimeAccountPin) string {
	def := cliCatalog()[pin.PluginID]
	if def == nil || def.Auth.Type == "none" {
		return ""
	}
	data, err := json.Marshal(pin)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(data)
	return def.key + ":" + hex.EncodeToString(digest[:])
}

func CLIAccountDigest(accounts []RuntimeAccountPin) string {
	pins := make([]string, 0, len(accounts))
	for _, a := range accounts {
		revision := cliRevision(a)
		if revision == "" {
			return ""
		}
		pins = append(pins, revision)
	}
	slices.Sort(pins)
	return strings.Join(pins, ",")
}

// Revalidate the exact signed launch set, or the original subset for a
// running process. Repeat after provider I/O, including cache hits.
func (s *RuntimeService) CLIEnvironment(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, digest string, checkOnly bool) (map[string]string, error) {
	denied := Fail("cli_authorization_changed", 403, "CLI 授权已变更，请重新发起请求")
	if snapshot == nil || digest == "" || s.Plugins == nil {
		return nil, denied
	}
	env := map[string]string{}
	required := strings.Split(digest, ",")
	for issue := !checkOnly; ; issue = false {
		packs, err := s.effectivePackages(ctx, w, actor, employee, snapshot, true)
		if err != nil {
			return nil, err
		}
		var pins []RuntimeAccountPin
		for _, a := range snapshot.Accounts {
			def := cliCatalog()[a.PluginID]
			if def == nil || def.Auth.Type == "none" || a.Source != "agent" || !slices.Contains(required, cliRevision(a)) {
				continue
			}
			pin := PackagePlugin{PluginID: a.PluginID, VersionID: a.PluginVersionID}
			if slices.ContainsFunc(packs, func(p CapabilityPackage) bool { return slices.Contains(p.Plugins, pin) }) {
				pins = append(pins, a)
			}
		}
		if CLIAccountDigest(pins) != digest {
			return nil, denied
		}
		for _, a := range pins {
			p, err := s.Plugins.runtimePlugin(ctx, w, actor, employee, a, a.PluginVersionID, !issue)
			if err != nil {
				if runtimeUnavailable(err) {
					return nil, denied
				}
				return nil, err
			}
			if p.Source != "agent" || p.cli == nil {
				return nil, denied
			}
			if issue {
				if err = s.Plugins.injectCLI(ctx, w, employee, a, p.cliSecret, env); err != nil {
					return nil, err
				}
			}
		}
		if !issue {
			return env, nil
		}
	}
}
