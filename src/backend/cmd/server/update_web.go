package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"proxvn/backend/internal/config"
)

const updateWebMarker = ".proxvn-update-id"

type updateWebSnapshot struct {
	Target    string `json:"target"`
	Backup    string `json:"backup"`
	Candidate string `json:"candidate"`
	ID        string `json:"id"`
}

func prepareUpdateWeb(cfg *config.Config, staged *serverWebStage) (*updateWebSnapshot, error) {
	info, err := updateRegularFile(staged.Path)
	if err != nil {
		return nil, err
	}
	hash, err := updateFileHash(staged.Path)
	if err != nil || hash != staged.Asset.SHA256 || info.Size() != staged.Asset.Size {
		return nil, fmt.Errorf("staged website archive failed integrity verification: %v", err)
	}
	root := firstExistingDir(cfg.Server.FrontendDir, "frontend", "../frontend", "src/frontend", "../../frontend")
	if root == "" {
		return nil, fmt.Errorf("cannot safely update a website whose frontend directory does not exist")
	}
	if err := validateUpdateWebTree(root); err != nil {
		return nil, err
	}
	// Rename siblings only: this keeps activation on one filesystem and avoids
	// any change to files currently being served while an update is staged.
	parent, err := filepath.EvalSymlinks(filepath.Dir(root))
	if err != nil {
		return nil, err
	}
	root = filepath.Join(parent, filepath.Base(root))
	candidate, err := os.MkdirTemp(parent, "."+filepath.Base(root)+".proxvn-candidate-")
	if err != nil {
		return nil, err
	}
	snapshot := &updateWebSnapshot{
		Target: root, Candidate: candidate, ID: rand.Text(),
		Backup: filepath.Join(parent, "."+filepath.Base(root)+".proxvn-previous-"+rand.Text()),
	}
	if err := extractUpdateWeb(staged.Path, candidate); err != nil {
		return nil, err
	}
	for _, required := range []string{"index.html", "console/index.html", "download.html"} {
		if _, err := updateRegularFile(filepath.Join(candidate, filepath.FromSlash(required))); err != nil {
			return nil, fmt.Errorf("website archive is incomplete (%s): %w", required, err)
		}
	}
	marker, err := os.OpenFile(filepath.Join(candidate, updateWebMarker), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304,G703 -- fresh generated candidate directory under the configured website parent and a fixed marker name.
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(marker, snapshot.ID); err != nil {
		marker.Close()
		return nil, err
	}
	if err := marker.Sync(); err != nil {
		marker.Close()
		return nil, err
	}
	if err := marker.Close(); err != nil {
		return nil, err
	}
	if err := os.Chmod(candidate, 0o755); err != nil { // #nosec G302,G703 -- candidate is a fresh generated directory under the configured website parent; public static files must remain readable by the service account.
		return nil, err
	}
	if err := syncUpdateWebDirectories(candidate); err != nil {
		return nil, err
	}
	// The activation journal may live on a different filesystem. Its durable
	// publication must follow persistence of the candidate's own directory entry.
	if err := syncUpdateDirectory(parent); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func syncUpdateWebDirectories(root string) error {
	var directories []string
	if err := filepath.WalkDir(root, func(name string, entry os.DirEntry, err error) error { // #nosec G703 -- root is the freshly extracted candidate directory under the configured website parent.
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("refusing website update with a link or special file: %s", name)
		}
		if entry.IsDir() {
			directories = append(directories, name)
		}
		return nil
	}); err != nil {
		return err
	}
	// WalkDir visits each parent before its children, so reverse order persists
	// every nested entry before the directory that points to it.
	for index := len(directories) - 1; index >= 0; index-- {
		if err := syncUpdateDirectory(directories[index]); err != nil {
			return err
		}
	}
	return nil
}

func validateUpdateWebTree(root string) error {
	return filepath.WalkDir(root, func(name string, entry os.DirEntry, err error) error { // #nosec G703 -- root is the locally configured website directory; this read-only traversal rejects links and special files before activation.
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("refusing website update with a link or special file: %s", name)
		}
		return nil
	})
}

func extractUpdateWeb(archive, destination string) error {
	file, err := os.Open(archive) // #nosec G304 -- exact archive path and digest were validated before extraction.
	if err != nil {
		return err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer compressed.Close()
	reader := tar.NewReader(compressed)
	seen := make(map[string]bool)
	var total int64
	for count := 0; ; count++ {
		header, err := reader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if count >= 20000 || header.Size < 0 || header.Size > 256<<20 || total+header.Size > 256<<20 {
			return fmt.Errorf("website archive exceeds extraction limits")
		}
		total += header.Size
		name := path.Clean(header.Name)
		if strings.ContainsAny(header.Name, "\\:\x00") || strings.HasPrefix(name, "/") || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("unsafe website archive path %q", header.Name)
		}
		if name == "." && header.Typeflag == tar.TypeDir {
			continue
		}
		if name == "." || name == updateWebMarker || seen[name] {
			return fmt.Errorf("invalid or duplicate website archive entry %q", header.Name)
		}
		seen[name] = true
		target := filepath.Join(destination, filepath.FromSlash(name))
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil { // #nosec G301,G703 -- validated relative archive name stays in a fresh link-free candidate; static directories must be readable by the service account.
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { // #nosec G301,G703 -- validated relative archive name stays in a fresh link-free candidate; static directories must be readable by the service account.
				return err
			}
			output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G304,G302,G703 -- validated relative archive member stays inside a fresh link-free directory; O_EXCL prevents overwrites and static assets must be readable by the service.
			if err != nil {
				return err
			}
			written, copyErr := io.Copy(output, io.LimitReader(reader, header.Size))
			if copyErr == nil && written != header.Size {
				copyErr = io.ErrUnexpectedEOF
			}
			if copyErr == nil {
				copyErr = output.Sync()
			}
			if err := output.Close(); copyErr == nil {
				copyErr = err
			}
			if copyErr != nil {
				return copyErr
			}
		default:
			return fmt.Errorf("website archive contains a link or unsupported entry %q", header.Name)
		}
	}
}

func validateUpdateWebSnapshot(snapshot *updateWebSnapshot) error {
	if snapshot == nil || snapshot.ID == "" || !filepath.IsAbs(snapshot.Target) || !filepath.IsAbs(snapshot.Backup) || !filepath.IsAbs(snapshot.Candidate) {
		return fmt.Errorf("invalid website update snapshot")
	}
	parent := filepath.Dir(snapshot.Target)
	base := filepath.Base(snapshot.Target)
	if filepath.Dir(snapshot.Backup) != parent || filepath.Dir(snapshot.Candidate) != parent ||
		!strings.HasPrefix(filepath.Base(snapshot.Backup), "."+base+".proxvn-previous-") ||
		!strings.HasPrefix(filepath.Base(snapshot.Candidate), "."+base+".proxvn-candidate-") {
		return fmt.Errorf("website update snapshot paths do not match")
	}
	for _, name := range []string{snapshot.Target, snapshot.Backup, snapshot.Candidate} {
		info, err := os.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe website update directory %s", name)
		}
	}
	return nil
}

func activateUpdateWeb(snapshot *updateWebSnapshot) error {
	if err := validateUpdateWebSnapshot(snapshot); err != nil {
		return err
	}
	if _, err := os.Lstat(snapshot.Backup); !os.IsNotExist(err) {
		return fmt.Errorf("website backup destination already exists")
	}
	if err := os.Rename(snapshot.Target, snapshot.Backup); err != nil {
		return err
	}
	if err := syncUpdateDirectory(filepath.Dir(snapshot.Target)); err != nil {
		return err
	}
	if err := os.Rename(snapshot.Candidate, snapshot.Target); err != nil {
		return err
	}
	return syncUpdateDirectory(filepath.Dir(snapshot.Target))
}

func restoreUpdateWeb(snapshot *updateWebSnapshot) error {
	if err := validateUpdateWebSnapshot(snapshot); err != nil {
		return err
	}
	if _, err := os.Lstat(snapshot.Backup); os.IsNotExist(err) {
		// The process stopped before the first website rename. The old tree is
		// still in place and must not be removed.
		if _, err := os.Lstat(snapshot.Target); err != nil {
			return err
		}
		return nil
	} else if err != nil {
		return err
	}
	if _, err := os.Lstat(snapshot.Target); err == nil {
		marker := filepath.Join(snapshot.Target, updateWebMarker)
		if _, err := updateRegularFile(marker); err != nil {
			return fmt.Errorf("cannot identify updated website for rollback: %w", err)
		}
		data, err := os.ReadFile(marker) // #nosec G304 -- validated fixed marker in the exact update target directory.
		if err != nil || string(data) != snapshot.ID {
			return fmt.Errorf("website changed after activation; refusing unsafe removal")
		}
		if err := validateUpdateWebTree(snapshot.Target); err != nil {
			return err
		}
		// Preserve the failed new tree under its original, unique candidate name
		// instead of deleting user-visible files while handling startup failure.
		if _, err := os.Lstat(snapshot.Candidate); !os.IsNotExist(err) {
			return fmt.Errorf("website recovery candidate path is occupied")
		}
		if err := os.Rename(snapshot.Target, snapshot.Candidate); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(snapshot.Backup, snapshot.Target); err != nil {
		return err
	}
	return syncUpdateDirectory(filepath.Dir(snapshot.Target))
}
