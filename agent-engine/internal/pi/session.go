package pi

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var (
	currentStorageRoot     = "/mnt/kikonow"
	legacyStorageRoot      = "/mnt/kikoteam"
	currentRuntimeTempRoot = "/var/tmp/kikonow/temp"
	legacyRuntimeTempRoot  = "/var/tmp/kikoteam/temp"
)

// ID preserves the platform's native_session_id.
// NativeID is Pi's own identity. Only Engine metadata is written here.
type sessionRecord struct {
	ID       string `json:"id"`
	NativeID string `json:"nativeId"`
	File     string `json:"sessionFile"`
	cwd      string
}

func prepareSession(directory, id string) (sessionRecord, error) {
	if id != "" {
		return loadSession(directory, id)
	}
	if _, err := os.Stat(filepath.Join(directory, "session.json")); err == nil {
		// Recover an uncommitted on-disk session (e.g. Engine crashed right before
		// persisting native_session_id in DB) instead of bricking the session.
		return adoptSession(directory)
	} else if !errors.Is(err, os.ErrNotExist) {
		return sessionRecord{}, errors.New("native session already exists or cannot be inspected")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return sessionRecord{}, err
	}
	dir := filepath.Join(directory, "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return sessionRecord{}, err
	}
	path := filepath.Join(dir, hex.EncodeToString(nonce[:])+".jsonl")
	// Pi initializes an explicitly empty file with its own durable header. This
	// preserves identity even if the process exits before its first model call.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return sessionRecord{}, err
	}
	if err = f.Close(); err != nil {
		return sessionRecord{}, err
	}
	return sessionRecord{File: path}, nil
}
func adoptSession(directory string) (sessionRecord, error) {
	data, err := os.ReadFile(filepath.Join(directory, "session.json"))
	var record sessionRecord
	if err != nil {
		return record, err
	}
	if json.Unmarshal(data, &record) != nil || record.NativeID == "" || record.File == "" {
		return record, errors.New("native session already exists or cannot be inspected")
	}
	path, err := containedHistory(directory, resolveLegacySessionFile(directory, record.File))
	if err != nil {
		return record, err
	}
	nativeID, cwd, err := historyMetadata(path)
	if err != nil {
		return record, err
	}
	if record.NativeID != nativeID {
		return record, errors.New("native history identity mismatch")
	}
	record.File, record.NativeID, record.cwd = path, nativeID, cwd
	return record, nil
}
func loadSession(directory, id string) (sessionRecord, error) {
	data, err := os.ReadFile(filepath.Join(directory, "session.json"))
	var record sessionRecord
	if err != nil {
		return record, err
	}
	if json.Unmarshal(data, &record) != nil || record.ID != id || record.NativeID == "" {
		return record, errors.New("native session identity mismatch")
	}
	path, err := containedHistory(directory, resolveLegacySessionFile(directory, record.File))
	if err != nil {
		return record, err
	}
	nativeID, cwd, err := historyMetadata(path)
	if err != nil {
		return record, err
	}
	if record.NativeID != "" && record.NativeID != nativeID {
		return record, errors.New("native history identity mismatch")
	}
	record.File, record.NativeID, record.cwd = path, nativeID, cwd
	return record, nil
}

func resolveLegacySessionFile(directory, stored string) string {
	cleanDir := filepath.Clean(directory)
	cleanStored := filepath.Clean(stored)
	dirRel, err := filepath.Rel(currentStorageRoot, cleanDir)
	if err != nil || dirRel == "." || !filepath.IsLocal(dirRel) {
		return stored
	}
	legacyDir := filepath.Join(legacyStorageRoot, dirRel)
	fileRel, err := filepath.Rel(legacyDir, cleanStored)
	if err != nil || fileRel == "." || !filepath.IsLocal(fileRel) {
		return stored
	}
	return filepath.Join(cleanDir, fileRel)
}

func prepareWorkDirectory(runtimeDir, recordedCwd string) (string, error) {
	workDir := filepath.Join(runtimeDir, "work")
	if recordedCwd == "" {
		return workDir, nil
	}
	legacy, ok := legacyWorkDirectory(workDir, recordedCwd)
	if !ok {
		return workDir, nil
	}
	if err := ensureLegacyWorkDir(legacyRuntimeTempRoot, legacy); err != nil {
		return "", err
	}
	return legacy, nil
}

func legacyWorkDirectory(workDir, recordedCwd string) (string, bool) {
	cleanWork := filepath.Clean(workDir)
	cleanRecorded := filepath.Clean(recordedCwd)
	if cleanWork == cleanRecorded {
		return "", false
	}
	rel, err := filepath.Rel(currentRuntimeTempRoot, cleanWork)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", false
	}
	legacy := filepath.Join(legacyRuntimeTempRoot, rel)
	if cleanRecorded != legacy {
		return "", false
	}
	return legacy, true
}

func ensureLegacyWorkDir(root, target string) error {
	cleanRoot := filepath.Clean(root)
	if err := os.MkdirAll(cleanRoot, 0755); err != nil {
		return err
	}
	info, err := os.Lstat(cleanRoot)
	if err != nil || !info.IsDir() {
		return errors.New("unsafe legacy runtime temp root")
	}
	rel, err := filepath.Rel(cleanRoot, target)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return errors.New("unsafe legacy session work directory")
	}
	cur := cleanRoot
	for part := range strings.SplitSeq(rel, string(os.PathSeparator)) {
		cur = filepath.Join(cur, part)
		if err := os.Mkdir(cur, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if err := requirePrivateDir(cur); err != nil {
			return err
		}
	}
	return nil
}

func requirePrivateDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || info.Mode().Perm() != 0700 || !ok || int(owner.Uid) != os.Geteuid() {
		return errors.New("unsafe legacy session work directory")
	}
	return nil
}
func containedHistory(directory, path string) (string, error) {
	root, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return "", err
	}
	actual, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", errors.New("native history unavailable")
	}
	rel, err := filepath.Rel(root, actual)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("native history outside session directory")
	}
	return actual, nil
}
func historyIdentity(path string) (string, error) {
	id, _, err := historyMetadata(path)
	return id, err
}

func historyMetadata(path string) (string, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	reader := bufio.NewReaderSize(f, 65536)
	id, cwd := "", ""
	seen := map[string]bool{}
	var offset, validOffset int64
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			offset += int64(len(line))
			trimmed := bytes.TrimRight(line, "\r\n")
			var entry struct {
				Type, ID, Cwd string
				ParentID      *string `json:"parentId"`
			}
			if json.Unmarshal(trimmed, &entry) != nil {
				// Only truncate an incomplete non-newline-terminated tail left by a
				// crash mid-write; a complete newline-terminated corrupted line must
				// fail without mutating the file.
				if errors.Is(readErr, io.EOF) && !bytes.HasSuffix(line, []byte("\n")) && id != "" {
					_ = f.Close() //nolint:errcheck // Closing before truncating partial tail.
					if os.Truncate(path, validOffset) == nil {
						return id, cwd, nil
					}
					return "", "", errors.New("invalid native history")
				}
				_ = f.Close() //nolint:errcheck // Read-only cleanup on invalid history.
				return "", "", errors.New("invalid native history")
			}
			if id == "" {
				if entry.Type != "session" || entry.ID == "" {
					_ = f.Close() //nolint:errcheck // Read-only cleanup on invalid header.
					return "", "", errors.New("missing native history header")
				}
				id, cwd = entry.ID, entry.Cwd
			} else {
				if entry.Type == "" || entry.Type == "session" || entry.ID == "" || seen[entry.ID] || entry.ParentID != nil && !seen[*entry.ParentID] {
					_ = f.Close() //nolint:errcheck // Read-only cleanup on invalid ancestry.
					return "", "", errors.New("invalid native history ancestry")
				}
				seen[entry.ID] = true
			}
			validOffset = offset
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			_ = f.Close() //nolint:errcheck // Read-only cleanup on read failure.
			return "", "", errors.New("native history unreadable or empty")
		}
	}
	_ = f.Close() //nolint:errcheck // Read-only validation completed.
	if id == "" {
		return "", "", errors.New("native history unreadable or empty")
	}
	return id, cwd, nil
}
func (c *Client) bindSession(ctx context.Context, directory string, record sessionRecord, timings *StartupTimings) error {
	at := time.Now()
	state, err := c.GetState(ctx)
	if timings != nil {
		timings.RPCState = time.Since(at)
	}
	if err != nil {
		return err
	}
	if state.SessionID == "" || filepath.Clean(state.SessionFile) != filepath.Clean(record.File) || state.IsStreaming || state.PendingMessageCount != 0 {
		return errors.New("pi did not load the requested native session")
	}
	if record.NativeID != "" && state.SessionID != record.NativeID {
		return errors.New("pi replaced the native session")
	}
	if record.ID == "" {
		record.ID = state.SessionID
	}
	record.NativeID = state.SessionID
	at = time.Now()
	err = saveSession(directory, record)
	if timings != nil {
		timings.SessionMetadata = time.Since(at)
	}
	if err != nil {
		return err
	}
	c.session = record.ID
	return nil
}
func saveSession(directory string, record sessionRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(directory, ".session-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() //nolint:errcheck // Temporary metadata is not authoritative.
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), filepath.Join(directory, "session.json")); err != nil {
		return err
	}
	dir, err := os.Open(directory)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
