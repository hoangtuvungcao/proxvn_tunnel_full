package fileserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/net/webdav"
)

const uploadTempPrefix = ".proxvn-upload-"

// rootedFS confines every filesystem operation to the opened directory, even
// when a symlink is replaced while a request is in progress. webdav.Dir only
// confines lexical paths and follows symlinks outside the shared directory.
type rootedFS struct {
	root *os.Root
}

func rootedName(name string) (string, error) {
	if strings.ContainsRune(name, '\x00') ||
		(filepath.Separator != '/' && strings.ContainsRune(name, filepath.Separator)) {
		return "", os.ErrInvalid
	}
	clean := strings.TrimPrefix(path.Clean("/"+name), "/")
	if clean == "" {
		clean = "."
	}
	for _, part := range strings.Split(clean, "/") {
		if strings.HasPrefix(part, uploadTempPrefix) {
			return "", os.ErrPermission
		}
	}
	return filepath.FromSlash(clean), nil
}

func (f *rootedFS) Close() error {
	return f.root.Close()
}

func (f *rootedFS) Mkdir(_ context.Context, name string, perm os.FileMode) error {
	name, err := rootedName(name)
	if err != nil {
		return err
	}
	return f.root.Mkdir(name, perm)
}

func (f *rootedFS) OpenFile(_ context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	name, err := rootedName(name)
	if err != nil {
		return nil, err
	}
	file, err := f.root.OpenFile(name, flag, perm)
	if err != nil {
		return nil, err
	}
	return &rootedFile{File: file}, nil
}

// rootedFile omits in-flight uploads from directory listings and recursive
// WebDAV COPY. Their names are also rejected by every public filesystem API.
type rootedFile struct{ *os.File }

func (f *rootedFile) Readdir(count int) ([]os.FileInfo, error) {
	var visible []os.FileInfo
	for {
		remaining := count
		if count > 0 {
			remaining -= len(visible)
		}
		entries, err := f.File.Readdir(remaining)
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), uploadTempPrefix) {
				visible = append(visible, entry)
			}
		}
		if err != nil || count <= 0 || len(visible) >= count {
			return visible, err
		}
	}
}

// resolveUploadName resolves links inside the opened share, rather than using
// absolute paths that could escape if a parent directory is renamed. Resolve
// the final link as well so editing an alias atomically replaces its target.
func (f *rootedFS) resolveUploadName(name string) (string, error) {
	name, err := rootedName(name)
	if err != nil || name == "." {
		return "", os.ErrInvalid
	}
	parts := strings.Split(filepath.ToSlash(name), "/")
	resolved := ""
	links := 0
	for len(parts) > 0 {
		part := parts[0]
		parts = parts[1:]
		candidate := path.Join(resolved, part)
		info, err := f.root.Lstat(filepath.FromSlash(candidate))
		if os.IsNotExist(err) && len(parts) == 0 {
			return filepath.FromSlash(candidate), nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			resolved = candidate
			continue
		}
		links++
		if links > 40 {
			return "", errors.New("too many symbolic links in upload path")
		}
		target, err := f.root.Readlink(filepath.FromSlash(candidate))
		if err != nil {
			return "", err
		}
		if filepath.IsAbs(target) || strings.ContainsRune(target, '\x00') {
			return "", os.ErrPermission
		}
		target = path.Join(resolved, filepath.ToSlash(target))
		if target == ".." || strings.HasPrefix(target, "../") {
			return "", os.ErrPermission
		}
		if target, err = rootedName(target); err != nil {
			return "", err
		}
		parts = append(strings.Split(filepath.ToSlash(target), "/"), parts...)
		resolved = ""
	}
	return filepath.FromSlash(resolved), nil
}

// stagedUpload lives beside its destination so the final rename stays on one
// filesystem. The opened parent handle confines cleanup and the commit even
// when another operation renames a directory during a slow upload.
type stagedUpload struct {
	file       *os.File
	parent     *os.Root
	parentInfo os.FileInfo
	name       string
	target     string
	request    string
	committed  bool
}

func (f *rootedFS) stageUpload(name string) (*stagedUpload, error) {
	request, err := rootedName(name)
	if err != nil {
		return nil, err
	}
	target, err := f.resolveUploadName(name)
	if err != nil {
		return nil, err
	}
	if err := f.checkUploadTarget(target); err != nil {
		return nil, err
	}
	parent, err := f.root.OpenRoot(filepath.Dir(target))
	if err != nil {
		return nil, err
	}
	parentFile, err := parent.Open(".")
	if err != nil {
		_ = parent.Close()
		return nil, err
	}
	parentInfo, err := parentFile.Stat()
	_ = parentFile.Close()
	if err != nil {
		_ = parent.Close()
		return nil, err
	}
	for range 10 {
		var random [16]byte
		if _, err := rand.Read(random[:]); err != nil {
			_ = parent.Close()
			return nil, err
		}
		temp := uploadTempPrefix + hex.EncodeToString(random[:])
		file, err := parent.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			_ = parent.Close()
			return nil, err
		}
		return &stagedUpload{file: file, parent: parent, parentInfo: parentInfo,
			name: temp, target: target, request: request}, nil
	}
	_ = parent.Close()
	return nil, errors.New("cannot allocate upload temporary file")
}

func (f *rootedFS) checkUploadTarget(target string) error {
	info, err := f.root.Stat(target)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return os.ErrInvalid
	}
	// Match the write-access check the old O_TRUNC open performed, without
	// truncating the original before the replacement body is complete.
	probe, err := f.root.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return probe.Close()
}

func (upload *stagedUpload) cleanup() {
	_ = upload.file.Close()
	if !upload.committed {
		_ = upload.parent.Remove(upload.name)
	}
	_ = upload.parent.Close()
}

// atomicPutFS lets x/net/webdav keep its lock-token/If-header implementation.
// The body is already staged; Close commits it only after WebDAV accepts locks.
type atomicPutFS struct {
	*rootedFS
	upload *stagedUpload
}

func (f *atomicPutFS) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	request, err := rootedName(name)
	if err != nil {
		return nil, err
	}
	if request != f.upload.request || flag&os.O_TRUNC == 0 {
		return f.rootedFS.OpenFile(ctx, name, flag, perm)
	}
	target, err := f.rootedFS.resolveUploadName(name)
	if err != nil || target != f.upload.target {
		return nil, os.ErrInvalid
	}
	parent, err := f.root.Open(filepath.Dir(target))
	if err != nil {
		return nil, err
	}
	parentInfo, err := parent.Stat()
	_ = parent.Close()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(parentInfo, f.upload.parentInfo) {
		return nil, os.ErrInvalid
	}
	if err := f.rootedFS.checkUploadTarget(target); err != nil {
		return nil, err
	}
	if info, err := f.root.Stat(target); err == nil {
		if err := f.upload.file.Chmod(info.Mode().Perm()); err != nil {
			return nil, err
		}
	}
	return &atomicPutFile{File: f.upload.file, upload: f.upload, context: ctx}, nil
}

type atomicPutFile struct {
	*os.File
	upload  *stagedUpload
	context context.Context
	statOK  bool
}

func (f *atomicPutFile) Stat() (os.FileInfo, error) {
	info, err := f.File.Stat()
	f.statOK = err == nil
	return info, err
}

func (f *atomicPutFile) Close() error {
	if err := f.context.Err(); err != nil {
		return err
	}
	if !f.statOK {
		_ = f.File.Close()
		return errors.New("upload was not validated before commit")
	}
	if err := f.File.Close(); err != nil {
		return err
	}
	if err := f.upload.parent.Rename(f.upload.name, filepath.Base(f.upload.target)); err != nil {
		return err
	}
	f.upload.committed = true
	return nil
}

func (f *rootedFS) RemoveAll(_ context.Context, name string) error {
	name, err := rootedName(name)
	if err != nil {
		return err
	}
	if name == "." {
		return os.ErrInvalid
	}
	return f.root.RemoveAll(name)
}

func (f *rootedFS) Rename(_ context.Context, oldName, newName string) error {
	oldName, err := rootedName(oldName)
	if err != nil {
		return err
	}
	newName, err = rootedName(newName)
	if err != nil {
		return err
	}
	if oldName == "." || newName == "." {
		return os.ErrInvalid
	}
	return f.root.Rename(oldName, newName)
}

func (f *rootedFS) Stat(_ context.Context, name string) (os.FileInfo, error) {
	name, err := rootedName(name)
	if err != nil {
		return nil, err
	}
	return f.root.Stat(name)
}
