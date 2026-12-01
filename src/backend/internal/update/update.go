// Package update stages verified releases without stopping a running tunnel.
// Callers explicitly activate a staged release at a safe lifecycle boundary.
package update

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultSourceURL = "https://proxvn.io.vn/bin"
	maxManifestSize  = 256 << 10
	maxBinarySize    = 512 << 20
	pendingName      = "pending.json"
	activationName   = "activation.json"
)

var (
	ErrBusy         = errors.New("another updater is using this directory")
	ErrIncompatible = errors.New("release is incompatible with this version")
	ErrIntegrity    = errors.New("update integrity check failed")
)

type Options struct {
	SourceURL      string
	CurrentVersion string
	Component      string
	TargetPath     string
	StateDir       string
	GOOS           string
	GOARCH         string
	HTTPClient     *http.Client
	ProtocolMajor  int
}

type Asset struct {
	Name   string `json:"-"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type Release struct {
	Version       string           `json:"version"`
	ProtocolMajor int              `json:"protocol_major"`
	PublishedAt   time.Time        `json:"published_at"`
	Asset         Asset            `json:"asset"`
	Assets        map[string]Asset `json:"assets"`
}

type Pending struct {
	Release     Release   `json:"release"`
	PayloadPath string    `json:"-"`
	StagedAt    time.Time `json:"staged_at"`
}

type Manager struct {
	opts    Options
	base    *url.URL
	client  *http.Client
	current version
	name    string
}

type version struct{ major, minor, patch int }

func parseVersion(value string) (version, error) {
	parts := strings.Split(value, ".")
	if len(value) > 64 || len(parts) != 3 {
		return version{}, fmt.Errorf("invalid stable release version %q", value)
	}
	numbers := [3]int{}
	for i, part := range parts {
		if part == "" || len(part) > 1 && part[0] == '0' {
			return version{}, fmt.Errorf("invalid stable release version %q", value)
		}
		for _, c := range part {
			if c < '0' || c > '9' {
				return version{}, fmt.Errorf("invalid stable release version %q", value)
			}
		}
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return version{}, fmt.Errorf("invalid stable release version %q", value)
		}
		numbers[i] = number
	}
	return version{numbers[0], numbers[1], numbers[2]}, nil
}

func (v version) compare(other version) int {
	a, b := [3]int{v.major, v.minor, v.patch}, [3]int{other.major, other.minor, other.patch}
	for i := range a {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

func New(opts Options) (*Manager, error) {
	current, err := parseVersion(opts.CurrentVersion)
	if err != nil {
		return nil, err
	}
	if opts.Component != "client" && opts.Component != "server" {
		return nil, errors.New("update component must be client or server")
	}
	if opts.SourceURL == "" {
		opts.SourceURL = DefaultSourceURL
	}
	base, err := url.Parse(strings.TrimRight(opts.SourceURL, "/") + "/")
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || base.RawPath != "" || path.Clean(base.Path)+"/" != base.Path && base.Path != "/" {
		return nil, errors.New("update source must be a canonical HTTPS URL without credentials, query, or fragment")
	}
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.GOARCH == "" {
		opts.GOARCH = runtime.GOARCH
	}
	supported := opts.GOOS == "linux" && (opts.GOARCH == "amd64" || opts.GOARCH == "arm64") || opts.GOOS == "darwin" && (opts.GOARCH == "amd64" || opts.GOARCH == "arm64") || opts.GOOS == "windows" && opts.GOARCH == "amd64" || opts.GOOS == "android" && opts.GOARCH == "arm64" && opts.Component == "client"
	if !supported {
		return nil, fmt.Errorf("unsupported update platform %s/%s", opts.GOOS, opts.GOARCH)
	}
	if opts.ProtocolMajor == 0 {
		opts.ProtocolMajor = current.major
	}
	if opts.ProtocolMajor < 0 {
		return nil, errors.New("invalid update protocol major")
	}
	if opts.TargetPath == "" {
		return nil, errors.New("update target path is required")
	}
	opts.TargetPath, err = filepath.Abs(opts.TargetPath)
	if err != nil {
		return nil, err
	}
	if err = rejectSpecialPath(opts.TargetPath, false); err != nil {
		return nil, err
	}
	if opts.StateDir == "" {
		opts.StateDir = filepath.Join(filepath.Dir(opts.TargetPath), ".proxvn-update-"+opts.Component)
	}
	opts.StateDir, err = filepath.Abs(opts.StateDir)
	if err != nil {
		return nil, err
	}
	if opts.StateDir == filepath.Dir(opts.TargetPath) || opts.StateDir == opts.TargetPath {
		return nil, errors.New("update state needs its own private directory")
	}
	if err = rejectSpecialPath(opts.StateDir, true); err != nil {
		return nil, err
	}
	opts.SourceURL = strings.TrimRight(base.String(), "/")
	client := http.Client{Timeout: 3 * time.Minute}
	if opts.HTTPClient != nil {
		client = *opts.HTTPClient
		if client.Timeout <= 0 || client.Timeout > 3*time.Minute {
			client.Timeout = 3 * time.Minute
		}
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 || !sameOrigin(base, req.URL) || req.URL.User != nil {
			return errors.New("unsafe update redirect")
		}
		return nil
	}
	name := "proxvn-"
	if opts.Component == "server" {
		name += "server-"
	}
	name += opts.GOOS + "-" + opts.GOARCH
	if opts.GOOS == "windows" {
		name += ".exe"
	}
	return &Manager{opts: opts, base: base, client: &client, current: current, name: name}, nil
}

func sameOrigin(a, b *url.URL) bool {
	return b.Scheme == "https" && strings.EqualFold(a.Host, b.Host)
}

func rejectSpecialPath(name string, directory bool) error {
	info, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || directory && !info.IsDir() || !directory && !info.Mode().IsRegular() {
		return fmt.Errorf("unsafe update path %s: expected a regular %s", name, map[bool]string{true: "directory", false: "file"}[directory])
	}
	return nil
}

func (m *Manager) assetURL(releaseVersion, name, component string) *url.URL {
	return m.base.ResolveReference(&url.URL{Path: "releases/" + releaseVersion + "/" + component + "/" + name})
}

func (m *Manager) validateAsset(releaseVersion, name, component string, asset Asset) (Asset, error) {
	expected := m.assetURL(releaseVersion, name, component)
	u, err := url.Parse(asset.URL)
	if err != nil {
		return Asset{}, fmt.Errorf("invalid asset URL: %w", err)
	}
	u = m.base.ResolveReference(u)
	if !sameOrigin(m.base, u) || u.String() != expected.String() || u.User != nil || asset.Size <= 0 || asset.Size > maxBinarySize {
		return Asset{}, fmt.Errorf("unsafe release asset %q", name)
	}
	decoded, err := hex.DecodeString(asset.SHA256)
	if err != nil || len(decoded) != sha256.Size || strings.ToLower(asset.SHA256) != asset.SHA256 {
		return Asset{}, fmt.Errorf("invalid SHA-256 for asset %q", name)
	}
	asset.Name, asset.URL = name, expected.String()
	return asset, nil
}

func (m *Manager) validateRelease(release *Release) (version, error) {
	v, err := parseVersion(release.Version)
	if err != nil {
		return version{}, err
	}
	if v.major != m.current.major || release.ProtocolMajor != m.opts.ProtocolMajor {
		return version{}, fmt.Errorf("%w: release %s protocol %d; installed %s protocol %d", ErrIncompatible, release.Version, release.ProtocolMajor, m.opts.CurrentVersion, m.opts.ProtocolMajor)
	}
	if release.PublishedAt.IsZero() {
		return version{}, errors.New("release publication date is required")
	}
	asset, ok := release.Assets[m.name]
	if !ok {
		return version{}, fmt.Errorf("release has no asset for %s", m.name)
	}
	asset, err = m.validateAsset(release.Version, m.name, m.opts.Component, asset)
	if err != nil {
		return version{}, err
	}
	release.Asset = asset
	release.Assets[m.name] = asset
	if web, exists := release.Assets["proxvn-web.tar.gz"]; exists && m.opts.Component == "server" {
		web, err = m.validateAsset(release.Version, "proxvn-web.tar.gz", "server", web)
		if err != nil {
			return version{}, err
		}
		release.Assets["proxvn-web.tar.gz"] = web
	}
	return v, nil
}

// Check reads the stable release manifest. A missing newer compatible release is
// represented by (nil, nil); incompatible major/protocol releases are errors.
func (m *Manager) Check(ctx context.Context) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	u := m.base.ResolveReference(&url.URL{Path: "releases/stable.json"})
	resp, err := m.request(ctx, u.String())
	if err != nil {
		return nil, err
	}
	defer closeQuietly(resp.Body)
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxManifestSize {
		return nil, errors.New("release manifest is too large")
	}
	var manifest struct {
		Schema        int              `json:"schema"`
		Version       string           `json:"version"`
		ProtocolMajor int              `json:"protocol_major"`
		PublishedAt   time.Time        `json:"published_at"`
		Assets        map[string]Asset `json:"assets"`
	}
	if err = decodeJSON(data, &manifest); err != nil {
		return nil, fmt.Errorf("invalid release manifest: %w", err)
	}
	if manifest.Schema != 1 {
		return nil, errors.New("unsupported release manifest schema")
	}
	release := &Release{Version: manifest.Version, ProtocolMajor: manifest.ProtocolMajor, PublishedAt: manifest.PublishedAt, Assets: manifest.Assets}
	v, err := m.validateRelease(release)
	if err != nil {
		return nil, err
	}
	if v.compare(m.current) <= 0 {
		return nil, nil
	}
	return release, nil
}

func (m *Manager) request(ctx context.Context, resource string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resource, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "ProxVN-Updater/"+m.opts.CurrentVersion)
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		closeQuietly(resp.Body)
		return nil, fmt.Errorf("update request returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func decodeJSON(data []byte, result any) error {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(result); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after JSON document")
	}
	return nil
}

type savedPending struct {
	Schema     int     `json:"schema"`
	SourceURL  string  `json:"source_url"`
	TargetPath string  `json:"target_path"`
	Component  string  `json:"component"`
	GOOS       string  `json:"goos"`
	GOARCH     string  `json:"goarch"`
	Pending    Pending `json:"pending"`
}

func candidateName(releaseVersion string) string { return "candidate-" + releaseVersion }

func (m *Manager) readPending(root *os.Root) (*Pending, error) {
	data, err := readRegular(root, pendingName, maxManifestSize)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var saved savedPending
	if err = decodeJSON(data, &saved); err != nil {
		return nil, fmt.Errorf("invalid pending update: %w", err)
	}
	if saved.Schema != 1 || saved.SourceURL != m.opts.SourceURL || saved.TargetPath != m.opts.TargetPath || saved.Component != m.opts.Component || saved.GOOS != m.opts.GOOS || saved.GOARCH != m.opts.GOARCH || saved.Pending.StagedAt.IsZero() {
		return nil, errors.New("pending update belongs to a different target or source")
	}
	if _, err = m.validateRelease(&saved.Pending.Release); err != nil {
		return nil, err
	}
	saved.Pending.PayloadPath = filepath.Join(m.opts.StateDir, candidateName(saved.Pending.Release.Version))
	return &saved.Pending, nil
}

// Status returns durable staged metadata, or nil when no release is staged.
func (m *Manager) Status() (*Pending, error) {
	root, unlock, err := m.lockState()
	if err != nil {
		return nil, err
	}
	defer unlock()
	return m.readPending(root)
}

// Stage never replaces the installed executable or signals a running process.
func (m *Manager) Stage(ctx context.Context) (*Release, error) {
	root, unlock, err := m.lockState()
	if err != nil {
		return nil, err
	}
	defer unlock()
	release, err := m.Check(ctx)
	if err != nil || release == nil {
		return release, err
	}
	pending, err := m.readPending(root)
	if err != nil {
		return nil, err
	}
	if pending != nil {
		staged, parseErr := parseVersion(pending.Release.Version)
		if parseErr != nil {
			return nil, parseErr
		}
		incoming, parseErr := parseVersion(release.Version)
		if parseErr != nil {
			return nil, parseErr
		}
		if staged.compare(incoming) > 0 {
			return nil, errors.New("refusing to downgrade an already staged release")
		}
		if pending.Release.Version == release.Version && pending.Release.Asset.SHA256 != release.Asset.SHA256 {
			return nil, fmt.Errorf("%w: immutable release checksum changed", ErrIntegrity)
		}
	}
	name := candidateName(release.Version)
	if err = m.download(ctx, root, name, release.Asset); err != nil {
		return nil, err
	}
	saved := savedPending{Schema: 1, SourceURL: m.opts.SourceURL, TargetPath: m.opts.TargetPath, Component: m.opts.Component, GOOS: m.opts.GOOS, GOARCH: m.opts.GOARCH, Pending: Pending{Release: *release, StagedAt: time.Now().UTC()}}
	if err = writeJSON(root, pendingName, saved); err != nil {
		return nil, err
	}
	if pending != nil && pending.Release.Version != release.Version {
		_ = root.Remove(candidateName(pending.Release.Version))
	}
	return release, nil
}

// StageAsset stages the matching server frontend archive with the same URL,
// size and digest checks as the binary. The caller owns frontend activation.
func (m *Manager) StageAsset(ctx context.Context, release *Release, name string) (string, error) {
	if release == nil || m.opts.Component != "server" || name != "proxvn-web.tar.gz" {
		return "", errors.New("only the server frontend archive can be staged separately")
	}
	// Copy the map because validation canonicalizes entries.
	copyRelease := *release
	copyRelease.Assets = make(map[string]Asset, len(release.Assets))
	for key, value := range release.Assets {
		copyRelease.Assets[key] = value
	}
	v, err := m.validateRelease(&copyRelease)
	if err != nil {
		return "", err
	}
	if v.compare(m.current) <= 0 {
		return "", errors.New("refusing to stage an old frontend release")
	}
	asset, ok := copyRelease.Assets[name]
	if !ok {
		return "", errors.New("release has no matching frontend archive")
	}
	root, unlock, err := m.lockState()
	if err != nil {
		return "", err
	}
	defer unlock()
	filename := "asset-" + release.Version + "-" + name
	if err = m.download(ctx, root, filename, asset); err != nil {
		return "", err
	}
	return filepath.Join(m.opts.StateDir, filename), nil
}

func (m *Manager) download(ctx context.Context, root *os.Root, name string, asset Asset) error {
	if err := verifyFile(root, name, asset); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, ErrIntegrity) {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	resp, err := m.request(ctx, asset.URL)
	if err != nil {
		return err
	}
	defer closeQuietly(resp.Body)
	if resp.ContentLength > asset.Size {
		return fmt.Errorf("%w: response is larger than declared asset", ErrIntegrity)
	}
	nameTemp, file, err := createTemp(root, ".download-")
	if err != nil {
		return err
	}
	defer func() { closeQuietly(file); _ = root.Remove(nameTemp) }()
	hash := sha256.New()
	count, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, asset.Size+1))
	if err != nil {
		return err
	}
	if count != asset.Size || hex.EncodeToString(hash.Sum(nil)) != asset.SHA256 {
		return fmt.Errorf("%w: downloaded asset size or SHA-256 mismatch", ErrIntegrity)
	}
	if err = file.Sync(); err != nil {
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if err = rejectRootSpecial(root, name); err != nil {
		return err
	}
	if err = root.Rename(nameTemp, name); err != nil {
		return err
	}
	return syncDirectory(root)
}

func closeQuietly(closer io.Closer) { _ = closer.Close() }

func rejectRootSpecial(root *os.Root, name string) error {
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("unsafe update file %s", name)
	}
	return nil
}

func openRegular(root *os.Root, name string) (*os.File, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("unsafe update file %s", name)
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		closeQuietly(file)
		return nil, fmt.Errorf("update file changed while opening %s", name)
	}
	return file, nil
}

func readRegular(root *os.Root, name string, limit int64) ([]byte, error) {
	file, err := openRegular(root, name)
	if err != nil {
		return nil, err
	}
	defer closeQuietly(file)
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("update metadata is too large")
	}
	return data, err
}

func createTemp(root *os.Root, prefix string) (string, *os.File, error) {
	name := prefix + rand.Text()
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	return name, file, err
}

func writeJSON(root *os.Root, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	temp, file, err := createTemp(root, ".metadata-")
	if err != nil {
		return err
	}
	defer func() { closeQuietly(file); _ = root.Remove(temp) }()
	if _, err = file.Write(data); err != nil {
		return err
	}
	if err = file.Sync(); err != nil {
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if err = rejectRootSpecial(root, name); err != nil {
		return err
	}
	if err = root.Rename(temp, name); err != nil {
		return err
	}
	return syncDirectory(root)
}

func verifyFile(root *os.Root, name string, asset Asset) error {
	file, err := openRegular(root, name)
	if err != nil {
		return err
	}
	defer closeQuietly(file)
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() != asset.Size {
		return fmt.Errorf("%w: staged asset size mismatch", ErrIntegrity)
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, io.LimitReader(file, asset.Size+1)); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != asset.SHA256 {
		return fmt.Errorf("%w: staged asset SHA-256 mismatch", ErrIntegrity)
	}
	return nil
}
