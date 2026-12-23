package runtime

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

// Group history lives outside the old conversation-wide record. Channel groups
// retain one journal per KIKO chat; Web groups retain per-actor journals.
type groupNativeLane struct {
	isolated   bool
	persistent bool
	key        string
	legacyKey  string
}

func groupLane(w repository.Work, cfg integration.HarnessConfig, input repository.Input) groupNativeLane {
	if w.Mode != "chat" || (!w.ChatGroup && !cfg.ChatCatalogGroup) {
		return groupNativeLane{}
	}
	lane := groupNativeLane{isolated: true}
	if cfg.ChatCatalogChannel != nil && *cfg.ChatCatalogChannel && !cfg.ConfirmationOnly {
		// Start a fresh journal for the group instead of adopting earlier history
		// from either the legacy chat record or an individual group member.
		return groupNativeLane{isolated: true, persistent: true, key: "shared"}
	}
	if cfg.ConfirmationOnly || cfg.ReportOnly || cfg.ChatAdmissionKey == "" ||
		input.ProcessCompletion || input.CorrectionOnly || input.ConfirmationRequestID != nil || input.HumanRequestID != nil {
		return lane
	}
	actor := ""
	switch {
	case input.PrincipalType == "web" && input.ChannelPrincipalID == nil && uuidPattern.MatchString(input.SubmittedBy):
		actor = "web:" + input.SubmittedBy
	case input.PrincipalType == "channel" && input.ChannelPrincipalID != nil && uuidPattern.MatchString(*input.ChannelPrincipalID):
		actor = "channel:" + *input.ChannelPrincipalID
	default:
		return lane
	}

	// A package's grant is frozen at admission, but a revoked account, Skill,
	// or unavailable tool may no longer be usable at run time. Bind the lane
	// to the actual resolved resource set as well, without any bearer/key.
	resources := make([]string, 0, len(cfg.Resources.Skills)+len(cfg.Resources.Plugins))
	legacyResources := make([]string, 0, len(cfg.Resources.Skills)+len(cfg.Resources.Plugins))
	hasPluginTools := false
	for _, s := range cfg.Resources.Skills {
		entry := "skill:" + s.SkillID + ":" + s.VersionID
		resources = append(resources, entry)
		legacyResources = append(legacyResources, entry)
	}
	for _, p := range cfg.Resources.Plugins {
		prefix := "mcp:" + p.PluginID + ":" + p.VersionID + ":" + p.AccountID + ":" + strconv.FormatInt(p.AccountVersion, 10)
		for _, tool := range p.Tools {
			hasPluginTools = true
			// Omit volatile tool.SchemaDigest so upstream description tweaks do
			// not silently discard a user's persistent group conversation history.
			resources = append(resources, prefix+":"+tool.Name)
			legacyResources = append(legacyResources, prefix+":"+tool.Name+":"+tool.SchemaDigest)
		}
	}
	sort.Strings(resources)
	type lanePayload struct {
		Actor, Admission string
		Resources        []string
	}
	key, err := json.Marshal(lanePayload{actor, cfg.ChatAdmissionKey, resources})
	if err != nil {
		return lane
	}
	newKey := digest(key)
	legacyKey := ""
	if hasPluginTools {
		sort.Strings(legacyResources)
		if legacyRaw, err := json.Marshal(lanePayload{actor, cfg.ChatAdmissionKey, legacyResources}); err == nil {
			if candidate := digest(legacyRaw); candidate != newKey {
				legacyKey = candidate
			}
		}
	}
	return groupNativeLane{isolated: true, persistent: true, key: newKey, legacyKey: legacyKey}
}

func (lane groupNativeLane) directory(base string) (string, error) {
	parent := filepath.Join(base, "group-contexts")
	if err := ensurePrivateDir(parent); err != nil {
		return "", err
	}
	dir := filepath.Join(parent, lane.key)
	if lane.legacyKey != "" && lane.legacyKey != lane.key {
		migrated, err := migrateLegacyGroupDirectory(parent, lane.legacyKey, dir)
		if err != nil {
			return "", err
		}
		if migrated != "" {
			return migrated, ensurePrivateDir(migrated)
		}
	}
	return dir, ensurePrivateDir(dir)
}

func migrateLegacyGroupDirectory(parent, legacyKey, dir string) (string, error) {
	const maxRecord = 8192
	legacyDir := filepath.Join(parent, legacyKey)
	resolvedLegacy := legacyDir
	if resolvedParent, err := filepath.EvalSymlinks(parent); err == nil {
		resolvedLegacy = filepath.Join(resolvedParent, legacyKey)
	}
	if _, err := os.Lstat(filepath.Join(dir, "session.json")); err == nil {
		// Finish path rewrite if a prior process exited between os.Rename and rewriting session.json.
		if err := rewriteMigratedSessionFile(dir, legacyDir, resolvedLegacy); err != nil {
			return "", err
		}
		return "", nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	dirInfo, err := os.Lstat(legacyDir)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !dirInfo.IsDir() {
		return "", nil
	}
	legacyRecord := filepath.Join(legacyDir, "session.json")
	recInfo, err := os.Lstat(legacyRecord)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !recInfo.Mode().IsRegular() || recInfo.Mode().Perm() != 0600 || recInfo.Size() > maxRecord {
		return "", nil
	}
	if evalLegacy, err := filepath.EvalSymlinks(legacyDir); err == nil {
		resolvedLegacy = evalLegacy
	}
	// Remove an empty placeholder directory if one was created before any session record existed.
	_ = os.Remove(dir) //nolint:errcheck // Succeeds only if dir is already empty; rename handles non-empty conflicts below.
	if err := os.Rename(legacyDir, dir); err != nil {
		if _, statErr := os.Lstat(filepath.Join(dir, "session.json")); statErr == nil {
			if rewriteErr := rewriteMigratedSessionFile(dir, legacyDir, resolvedLegacy); rewriteErr != nil {
				return "", rewriteErr
			}
			return dir, nil
		}
		if _, statErr := os.Lstat(legacyRecord); statErr == nil {
			return legacyDir, nil
		}
		return "", err
	}
	if err := rewriteMigratedSessionFile(dir, legacyDir, resolvedLegacy); err != nil {
		return "", err
	}
	return dir, nil
}

func rewriteMigratedSessionFile(dir, legacyDir, resolvedLegacy string) error {
	const maxRecord = 8192
	recordPath := filepath.Join(dir, "session.json")
	info, err := os.Lstat(recordPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > maxRecord {
		return nil
	}
	reader, err := os.Open(recordPath)
	if err != nil {
		return err
	}
	raw, readErr := io.ReadAll(io.LimitReader(reader, maxRecord+1))
	if closeErr := reader.Close(); closeErr != nil && readErr == nil {
		readErr = closeErr
	}
	if readErr != nil || int64(len(raw)) > maxRecord {
		return readErr
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	sessionFile, ok := doc["sessionFile"].(string)
	if !ok || sessionFile == "" {
		return nil
	}
	rel, matched := relativeWithinBase(sessionFile, legacyDir, resolvedLegacy)
	if !matched {
		return nil
	}
	resolvedDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		resolvedDir = dir
	}
	doc["sessionFile"] = filepath.Join(resolvedDir, rel)
	updated, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".session-migrate-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath) //nolint:errcheck // Best-effort cleanup of temp file on error.
		}
	}()
	if err = tmp.Chmod(0600); err != nil {
		_ = tmp.Close() //nolint:errcheck // Returning chmod error.
		return err
	}
	if _, err = tmp.Write(updated); err != nil {
		_ = tmp.Close() //nolint:errcheck // Returning write error.
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close() //nolint:errcheck // Returning sync error.
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmpPath, recordPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func relativeWithinBase(target string, bases ...string) (string, bool) {
	for _, base := range bases {
		if base == "" {
			continue
		}
		rel, err := filepath.Rel(base, target)
		if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return rel, true
		}
	}
	return "", false
}

func groupTurnDirectory(runtimeDir, turnID string) (string, error) {
	if !uuidPattern.MatchString(turnID) {
		return "", errors.New("invalid isolated group Turn")
	}
	parent := filepath.Join(runtimeDir, "group-turns")
	if err := ensurePrivateDir(parent); err != nil {
		return "", err
	}
	dir := filepath.Join(parent, turnID)
	return dir, ensurePrivateDir(dir)
}

// Read the native identity from the selected directory, without a legacy fallback.
func groupNativeRecord(directory, protocol string) (string, error) {
	file := filepath.Join(directory, "session.json")
	const maxRecord = 8192
	info, err := os.Lstat(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > maxRecord {
		return "", errors.New("unsafe isolated group native record")
	}
	reader, err := os.Open(file)
	if err != nil {
		return "", err
	}
	var record struct {
		PiID     string `json:"id"`
		CodexID  string `json:"native_thread_id"`
		Protocol string `json:"protocol"`
	}
	err = errors.Join(json.NewDecoder(io.LimitReader(reader, maxRecord)).Decode(&record), reader.Close())
	if err != nil {
		return "", errors.New("invalid isolated group native record")
	}
	if protocol == "" && uuidPattern.MatchString(record.PiID) && record.CodexID == "" && record.Protocol == "" {
		return record.PiID, nil
	}
	if protocol != "" && uuidPattern.MatchString(record.CodexID) && record.PiID == "" && protocol == record.Protocol {
		return record.CodexID, nil
	}
	return "", errors.New("wrong native identity for isolated group record")
}
