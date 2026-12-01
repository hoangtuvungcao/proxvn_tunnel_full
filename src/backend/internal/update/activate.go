package update

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const preparedActivationName = "activation-prepared.json"

type activation struct {
	Schema             int         `json:"schema"`
	TargetPath         string      `json:"target_path"`
	SourceURL          string      `json:"source_url"`
	OldVersion         string      `json:"old_version"`
	NewVersion         string      `json:"new_version"`
	Previous           Asset       `json:"previous"`
	Installed          Asset       `json:"installed"`
	PreparedAt         time.Time   `json:"prepared_at"`
	BackupName         string      `json:"backup_name"`
	PreviousActivation *activation `json:"previous_activation,omitempty"`
}

// Activate replaces the binary only after the caller's isolated health/version
// probe succeeds. The caller must select a lifecycle boundary without live
// traffic. An error leaves the target unchanged. A successful replacement is
// atomic on supported filesystems and retains a verified rollback copy.
// Windows may reject replacing a running executable; that failure is safe.
func (m *Manager) Activate(ctx context.Context, probe func(context.Context, string, string) error) (bool, error) {
	state, unlock, err := m.lockState()
	if err != nil {
		return false, err
	}
	defer unlock()
	pending, err := m.readPending(state)
	if err != nil || pending == nil {
		return false, err
	}
	v, err := parseVersion(pending.Release.Version)
	if err != nil {
		return false, err
	}
	if v.compare(m.current) <= 0 {
		// A crash after the atomic rename can leave pending metadata behind.
		// The already installed version must never be installed a second time.
		if v.compare(m.current) == 0 {
			return false, nil
		}
		return false, errors.New("refusing to activate an older release")
	}
	if probe == nil {
		return false, errors.New("update activation requires a health/version probe")
	}
	if err = ctx.Err(); err != nil {
		return false, err
	}
	if err = verifyFile(state, candidateName(pending.Release.Version), pending.Release.Asset); err != nil {
		return false, err
	}
	target, targetUnlock, err := m.lockTarget()
	if err != nil {
		return false, err
	}
	defer targetUnlock()
	base := filepath.Base(m.opts.TargetPath)
	old, err := fingerprint(target, base)
	if err != nil {
		return false, err
	}
	// A different updater or installer may have replaced the executable while
	// this process was still running its old in-memory image. Never infer the
	// on-disk version from this caller's compiled version alone.
	installedProbeCtx, installedProbeCancel := context.WithTimeout(ctx, 15*time.Second)
	err = probe(installedProbeCtx, m.opts.TargetPath, m.opts.CurrentVersion)
	installedProbeCancel()
	if err != nil {
		return false, fmt.Errorf("installed binary version changed: %w", err)
	}
	if err = verifyFile(target, base, old); err != nil {
		return false, fmt.Errorf("installed binary changed during version probe: %w", err)
	}
	previousActivation, err := m.reconcileActivation(state, target, old)
	if err != nil {
		return false, err
	}
	oldFile, err := openRegular(target, base)
	if err != nil {
		return false, err
	}
	info, err := oldFile.Stat()
	closeQuietly(oldFile)
	if err != nil {
		return false, err
	}
	mode := info.Mode().Perm() | 0500
	candidate, err := copyVerified(state, candidateName(pending.Release.Version), target, ".proxvn-candidate-", pending.Release.Asset, mode)
	if err != nil {
		return false, err
	}
	defer func() { _ = target.Remove(candidate) }()
	probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	err = probe(probeCtx, filepath.Join(filepath.Dir(m.opts.TargetPath), candidate), pending.Release.Version)
	cancel()
	if err != nil {
		return false, fmt.Errorf("update health/version probe failed: %w", err)
	}
	if err = ctx.Err(); err != nil {
		return false, err
	}
	if err = verifyFile(target, candidate, pending.Release.Asset); err != nil {
		return false, err
	}
	backupTemp, err := copyVerified(target, base, target, ".proxvn-backup-", old, info.Mode().Perm())
	if err != nil {
		return false, err
	}
	defer func() { _ = target.Remove(backupTemp) }()
	backupName := m.backupPrefix() + rand.Text()
	committed := false
	defer func() {
		if !committed {
			_ = state.Remove(preparedActivationName)
			_ = syncDirectory(state)
			_ = target.Remove(backupName)
			_ = syncDirectory(target)
		}
	}()
	if err = rejectRootSpecial(target, backupName); err != nil {
		return false, err
	}
	if err = target.Rename(backupTemp, backupName); err != nil {
		return false, err
	}
	if err = syncDirectory(target); err != nil {
		return false, err
	}
	journal := activation{Schema: 1, TargetPath: m.opts.TargetPath, SourceURL: m.opts.SourceURL, OldVersion: m.opts.CurrentVersion, NewVersion: pending.Release.Version, Previous: old, Installed: pending.Release.Asset, PreparedAt: time.Now().UTC(), BackupName: backupName}
	if previousActivation != nil {
		// Keep the prior successful recovery point if this release later fails
		// its real startup health check. Bound metadata history to one parent.
		previous := *previousActivation
		previous.PreviousActivation = nil
		journal.PreviousActivation = &previous
	}
	if err = writeJSON(state, preparedActivationName, journal); err != nil {
		return false, err
	}
	if err = ctx.Err(); err != nil {
		return false, err
	}
	if err = verifyFile(target, base, old); err != nil {
		return false, fmt.Errorf("installed binary changed during update: %w", err)
	}
	// Do not emulate replacement by deleting or renaming the old target first:
	// an OS refusal (including Windows executable locks) leaves it available.
	if err = target.Rename(candidate, base); err != nil {
		return false, fmt.Errorf("atomic binary replacement failed: %w", err)
	}
	committed = true
	// The durable backup and journal already exist. If flushing the commit's
	// directory fails, retain pending metadata as additional crash recovery
	// evidence; the successful replacement still must be reported as changed.
	promotedDurably := false
	if syncDirectory(target) == nil {
		// If this promotion fails, Rollback recognizes the prepared journal
		// by the installed digest and can still recover the old executable.
		if state.Rename(preparedActivationName, activationName) == nil {
			promotedDurably = syncDirectory(state) == nil
		}
		_ = state.Remove(pendingName)
		_ = state.Remove(candidateName(pending.Release.Version))
		_ = syncDirectory(state)
	}
	if promotedDurably && previousActivation != nil && previousActivation.PreviousActivation != nil {
		// The previous release has survived until a subsequent activation.
		// Its older ancestor is outside the two retained recovery points.
		_ = target.Remove(previousActivation.PreviousActivation.BackupName)
		_ = syncDirectory(target)
	}
	return true, nil
}

func (m *Manager) backupPrefix() string {
	return "." + filepath.Base(m.opts.TargetPath) + ".proxvn-previous-"
}

func (m *Manager) lockTarget() (*os.Root, func(), error) {
	if err := rejectSpecialPath(m.opts.TargetPath, false); err != nil {
		return nil, nil, err
	}
	root, err := os.OpenRoot(filepath.Dir(m.opts.TargetPath))
	if err != nil {
		return nil, nil, err
	}
	unlock, err := lockRoot(root, "."+filepath.Base(m.opts.TargetPath)+".proxvn-update.lock")
	if err != nil {
		closeQuietly(root)
		return nil, nil, err
	}
	return root, func() { unlock(); closeQuietly(root) }, nil
}

// Rollback restores only a matching, verified backup. A concurrently changed
// installation is preserved rather than overwritten with an unrelated file.
func (m *Manager) Rollback() error {
	state, unlock, err := m.lockState()
	if err != nil {
		return err
	}
	defer unlock()
	target, targetUnlock, err := m.lockTarget()
	if err != nil {
		return err
	}
	defer targetUnlock()
	base := filepath.Base(m.opts.TargetPath)
	current, err := fingerprint(target, base)
	if err != nil {
		return err
	}
	journal, err := m.journalForTarget(state, current)
	if err != nil {
		return err
	}
	backup := journal.BackupName
	if err = verifyFile(target, backup, journal.Previous); err != nil {
		return fmt.Errorf("rollback backup verification failed: %w", err)
	}
	if current.SHA256 != journal.Installed.SHA256 && current.SHA256 != journal.Previous.SHA256 {
		return errors.New("installed binary changed; refusing to overwrite it during rollback")
	}
	file, err := openRegular(target, backup)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	closeQuietly(file)
	if err != nil {
		return err
	}
	temp, err := copyVerified(target, backup, target, ".proxvn-rollback-", journal.Previous, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer func() { _ = target.Remove(temp) }()
	if err = verifyFile(target, base, current); err != nil {
		return err
	}
	if err = target.Rename(temp, base); err != nil {
		return fmt.Errorf("atomic rollback failed: %w", err)
	}
	if syncDirectory(target) == nil {
		var journalErr error
		if journal.PreviousActivation != nil {
			journalErr = writeJSON(state, activationName, journal.PreviousActivation)
		} else {
			journalErr = state.Remove(activationName)
			if errors.Is(journalErr, os.ErrNotExist) {
				journalErr = nil
			}
		}
		if journalErr == nil {
			_ = state.Remove(preparedActivationName)
		}
		if journalErr == nil && syncDirectory(state) == nil {
			_ = target.Remove(backup)
			_ = syncDirectory(target)
		}
	}
	return nil
}

func (m *Manager) loadActivation(state *os.Root, name string) (*activation, error) {
	data, err := readRegular(state, name, maxManifestSize)
	if err != nil {
		return nil, err
	}
	var journal activation
	if err = decodeJSON(data, &journal); err != nil {
		return nil, err
	}
	if err = m.validateActivation(&journal, 0); err != nil {
		return nil, err
	}
	return &journal, nil
}

func (m *Manager) validateActivation(journal *activation, depth int) error {
	if depth > 1 || journal.Schema != 1 || journal.TargetPath != m.opts.TargetPath || journal.SourceURL != m.opts.SourceURL || journal.Previous.Size <= 0 || journal.Previous.Size > maxBinarySize || journal.Installed.Size <= 0 || journal.Installed.Size > maxBinarySize || !strings.HasPrefix(journal.BackupName, m.backupPrefix()) || strings.ContainsAny(journal.BackupName, `/\\`) || len(journal.BackupName) > 255 {
		return errors.New("invalid rollback metadata")
	}
	if _, err := parseVersion(journal.OldVersion); err != nil {
		return err
	}
	if _, err := parseVersion(journal.NewVersion); err != nil {
		return err
	}
	if journal.PreviousActivation != nil {
		return m.validateActivation(journal.PreviousActivation, depth+1)
	}
	return nil
}

// A prepared journal is authoritative only if the corresponding binary commit
// actually happened. Before commit the last successful recovery point wins.
func (m *Manager) journalForTarget(state *os.Root, current Asset) (*activation, error) {
	prepared, err := m.loadActivation(state, preparedActivationName)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if prepared != nil && current.SHA256 == prepared.Installed.SHA256 {
		return prepared, nil
	}
	return m.loadActivation(state, activationName)
}

func (m *Manager) reconcileActivation(state, target *os.Root, current Asset) (*activation, error) {
	prepared, err := m.loadActivation(state, preparedActivationName)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if prepared != nil {
		if current.SHA256 == prepared.Installed.SHA256 {
			if err = writeJSON(state, activationName, prepared); err != nil {
				return nil, err
			}
		} else if current.SHA256 != prepared.Previous.SHA256 {
			return nil, errors.New("unfinished update does not match installed binary")
		} else {
			_ = target.Remove(prepared.BackupName)
		}
		if err = state.Remove(preparedActivationName); err != nil {
			return nil, err
		}
		if err = syncDirectory(state); err != nil {
			return nil, err
		}
	}
	previous, err := m.loadActivation(state, activationName)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if current.SHA256 == previous.Previous.SHA256 {
		// A previous rollback committed before its metadata cleanup completed.
		if previous.PreviousActivation == nil {
			if err = state.Remove(activationName); err != nil {
				return nil, err
			}
			return nil, syncDirectory(state)
		}
		previous = previous.PreviousActivation
		if err = writeJSON(state, activationName, previous); err != nil {
			return nil, err
		}
	}
	if current.SHA256 != previous.Installed.SHA256 {
		return nil, errors.New("installed binary differs from previous activation metadata")
	}
	return previous, nil
}

func fingerprint(root *os.Root, name string) (Asset, error) {
	file, err := openRegular(root, name)
	if err != nil {
		return Asset{}, err
	}
	defer closeQuietly(file)
	info, err := file.Stat()
	if err != nil {
		return Asset{}, err
	}
	if info.Size() <= 0 || info.Size() > maxBinarySize {
		return Asset{}, errors.New("installed binary has invalid size")
	}
	hash := sha256.New()
	count, err := io.Copy(hash, io.LimitReader(file, maxBinarySize+1))
	if err != nil {
		return Asset{}, err
	}
	if count != info.Size() {
		return Asset{}, errors.New("installed binary changed during hashing")
	}
	return Asset{Name: name, SHA256: hex.EncodeToString(hash.Sum(nil)), Size: count}, nil
}

func copyVerified(source *os.Root, name string, target *os.Root, prefix string, expected Asset, mode os.FileMode) (string, error) {
	input, err := openRegular(source, name)
	if err != nil {
		return "", err
	}
	defer closeQuietly(input)
	temp, output, err := createTemp(target, prefix)
	if err != nil {
		return "", err
	}
	success := false
	defer func() {
		closeQuietly(output)
		if !success {
			_ = target.Remove(temp)
		}
	}()
	hash := sha256.New()
	count, err := io.Copy(io.MultiWriter(output, hash), io.LimitReader(input, expected.Size+1))
	if err != nil {
		return "", err
	}
	if count != expected.Size || hex.EncodeToString(hash.Sum(nil)) != expected.SHA256 {
		return "", fmt.Errorf("%w: candidate changed while copying", ErrIntegrity)
	}
	if err = output.Chmod(mode); err != nil {
		return "", err
	}
	if err = output.Sync(); err != nil {
		return "", err
	}
	if err = output.Close(); err != nil {
		return "", err
	}
	success = true
	return temp, nil
}
