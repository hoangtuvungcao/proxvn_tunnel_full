package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"proxvn/backend/internal/config"
	"proxvn/backend/internal/tunnel"
	"proxvn/backend/internal/update"
)

const (
	serverActivationFile = "server-activation.json"
	serverPreviousFile   = "server-previous.json"
	serverWebFile        = "server-web.json"
	serverFailedFile     = "server-failed.json"
)

// Health checks must not confirm a release while only its dashboard is up.
// All configured serving paths have to bind successfully first.
type serverUpdateReadiness struct {
	tunnel           atomic.Bool
	udp              atomic.Bool
	https            atomic.Bool
	plainHTTP        atomic.Bool
	requireHTTPS     bool
	requirePlainHTTP bool
}

func (r *serverUpdateReadiness) ready() bool {
	return r == nil || r.tunnel.Load() && r.udp.Load() &&
		(!r.requireHTTPS || r.https.Load()) && (!r.requirePlainHTTP || r.plainHTTP.Load())
}

func newServerUpdateReadiness(cfg *config.Config) *serverUpdateReadiness {
	requireHTTPS := strings.Trim(strings.ToLower(cfg.Server.HTTPDomain), ". ") != ""
	plainAddr := strings.TrimSpace(cfg.Server.HTTPPlainAddr)
	return &serverUpdateReadiness{
		requireHTTPS:     requireHTTPS,
		requirePlainHTTP: requireHTTPS && plainAddr != "" && plainAddr != "off" && plainAddr != "0",
	}
}

type serverUpdateManager interface {
	Check(context.Context) (*update.Release, error)
	Stage(context.Context) (*update.Release, error)
	StageAsset(context.Context, *update.Release, string) (string, error)
	Status() (*update.Pending, error)
	Activate(context.Context, func(context.Context, string, string) error) (bool, error)
	Rollback() error
}

type serverUpdateController struct {
	cfg        *config.Config
	manager    serverUpdateManager
	stateDir   string
	targetPath string
	healthURL  string
	out        io.Writer
	client     *http.Client
}

type serverWebStage struct {
	Version string       `json:"version"`
	Path    string       `json:"path"`
	Asset   update.Asset `json:"asset"`
}

type serverActivation struct {
	Version   string                  `json:"version"`
	OldHash   string                  `json:"old_hash"`
	NewHash   string                  `json:"new_hash"`
	Target    string                  `json:"target"`
	Database  *updateDatabaseSnapshot `json:"database"`
	Web       *updateWebSnapshot      `json:"web"`
	Confirmed bool                    `json:"confirmed"`
}

func serverAutoUpdateEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("PROXVN_AUTO_UPDATE"))) {
	case "false", "0", "no", "off":
		return false
	default:
		return true
	}
}

func serverUpdateStateDir(cfg *config.Config) string {
	if value := strings.TrimSpace(os.Getenv("PROXVN_UPDATE_STATE_DIR")); value != "" {
		return value
	}
	return filepath.Join(cfg.Server.DataDir, "updates", "server")
}

func newServerUpdateController(cfg *config.Config, stateDir, source string, dashboardPort int, out io.Writer) (*serverUpdateController, error) {
	targetPath, err := os.Executable()
	if err != nil {
		return nil, err
	}
	// Resolving the running executable is safe; arbitrary update targets are not
	// accepted by the CLI. This also supports launchers that use a symlink.
	targetPath, err = filepath.EvalSymlinks(targetPath)
	if err != nil {
		return nil, err
	}
	stateDir, err = filepath.Abs(stateDir)
	if err != nil {
		return nil, err
	}
	manager, err := update.New(update.Options{
		SourceURL: source, CurrentVersion: tunnel.Version, Component: "server",
		TargetPath: targetPath, StateDir: stateDir,
	})
	if err != nil {
		return nil, err
	}
	host := strings.TrimSpace(cfg.Server.DashboardBind)
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		// Confirmation only trusts the local dashboard, never a public proxy.
		host = "127.0.0.1"
	}
	return &serverUpdateController{
		cfg: cfg, manager: manager, stateDir: stateDir, targetPath: targetPath, out: out,
		healthURL: "http://" + net.JoinHostPort(host, strconv.Itoa(dashboardPort)) + "/health",
		client:    &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func runServerUpdate(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("proxvn-server update", flag.ContinueOnError)
	flags.SetOutput(out)
	check := flags.Bool("check", false, "Check the release manifest without installing")
	status := flags.Bool("status", false, "Show the locally staged release")
	stage := flags.Bool("stage", false, "Download and verify the server and matching website; keep serving")
	apply := flags.Bool("apply", false, "Activate an already staged release only when the server is stopped")
	rollback := flags.Bool("rollback", false, "Restore the previous server, website and matching database snapshot offline")
	confirm := flags.Bool("confirm", false, "Confirm an activated release after its local health check succeeds")
	recoverUpdate := flags.Bool("recover", false, "Restore an unconfirmed update after the server has stopped")
	automatic := flags.Bool("automatic", false, "Respect PROXVN_AUTO_UPDATE for scheduled staging")
	state := flags.String("state-dir", "", "Private updater state directory")
	source := flags.String("source", os.Getenv("PROXVN_UPDATE_SOURCE"), "HTTPS release source (default https://proxvn.io.vn/bin)")
	port := flags.Int("port", defaultListenPort, "Local dashboard port for confirmation")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected update argument %q", flags.Arg(0))
	}
	operations := 0
	for _, value := range []bool{*check, *status, *stage, *apply, *rollback, *confirm, *recoverUpdate} {
		if value {
			operations++
		}
	}
	if operations != 1 {
		return fmt.Errorf("choose one of --check, --status, --stage, --apply, --rollback, --confirm or --recover")
	}
	if *automatic && !*stage {
		return fmt.Errorf("--automatic is only valid with --stage")
	}
	if *port < 1 || *port > 65535 {
		return fmt.Errorf("invalid dashboard port")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// Load .env before this check, but do not create state or make requests when
	// an operator disables automatic updates in that file.
	if *automatic && !serverAutoUpdateEnabled() {
		fmt.Fprintln(out, "Automatic updates are disabled.")
		return nil
	}
	if *source == "" {
		*source = os.Getenv("PROXVN_UPDATE_SOURCE")
	}
	if *state == "" {
		*state = serverUpdateStateDir(cfg)
	}
	controller, err := newServerUpdateController(cfg, *state, *source, *port, out)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if *check {
		release, err := controller.manager.Check(ctx)
		if err != nil {
			return err
		}
		if release == nil {
			fmt.Fprintln(out, "Server is up to date.")
		} else {
			fmt.Fprintf(out, "Release %s is available.\n", release.Version)
		}
		return nil
	}
	if *status {
		pending, err := controller.manager.Status()
		if err != nil {
			return err
		}
		if pending == nil {
			fmt.Fprintln(out, "No staged server update.")
		} else {
			fmt.Fprintf(out, "Server %s is staged; activation waits until the service is stopped.\n", pending.Release.Version)
		}
		return nil
	}
	return controller.withStateLock(func() error {
		switch {
		case *stage:
			return controller.stage(ctx)
		case *confirm:
			confirmCtx, stop := context.WithTimeout(ctx, 30*time.Second)
			defer stop()
			return controller.confirm(confirmCtx)
		case *apply:
			return controller.offline(func() error { return controller.apply(ctx) })
		case *rollback:
			return controller.offline(controller.rollback)
		default:
			return controller.offline(controller.recover)
		}
	})
}

func (c *serverUpdateController) withStateLock(action func() error) error {
	if info, err := os.Lstat(c.stateDir); err == nil { // #nosec G703 -- stateDir comes only from local operator configuration and is rejected here if it is a link or non-directory.
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("updater state must be a real private directory")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(c.stateDir, 0o700); err != nil { // #nosec G703 -- create the operator-configured updater directory, never a path from a release or HTTP request.
		return err
	}
	if err := os.Chmod(c.stateDir, 0o700); err != nil { // #nosec G302,G703 -- stateDir is a validated operator-configured directory; 0700 keeps its contents private while allowing directory traversal by its owner.
		return err
	}
	lock, err := acquireServerUpdateLock(c.stateDir)
	if err != nil {
		return fmt.Errorf("updater state is busy or inaccessible: %w", err)
	}
	defer lock.Close()
	return action()
}

func (c *serverUpdateController) offline(action func() error) error {
	lock, err := acquireServerUpdateLock(c.cfg.Server.DataDir)
	if err != nil {
		return fmt.Errorf("server must be stopped before changing its binary, website or database: %w", err)
	}
	defer lock.Close()
	return action()
}

func (c *serverUpdateController) stage(ctx context.Context) error {
	release, err := c.manager.Check(ctx)
	if err != nil || release == nil {
		if err == nil {
			fmt.Fprintln(c.out, "Server is up to date.")
		}
		return err
	}
	var failed struct {
		Version string `json:"version"`
	}
	if err := c.readState(serverFailedFile, &failed); err != nil && !os.IsNotExist(err) {
		return err
	}
	if failed.Version == release.Version {
		fmt.Fprintf(c.out, "Release %s previously failed activation and is quarantined; waiting for a newer release.\n", release.Version)
		return nil
	}
	release, err = c.manager.Stage(ctx)
	if err != nil || release == nil {
		return err
	}
	archive, err := c.manager.StageAsset(ctx, release, "proxvn-web.tar.gz")
	if err != nil {
		return err
	}
	web := serverWebStage{Version: release.Version, Path: archive, Asset: release.Assets["proxvn-web.tar.gz"]}
	if err := c.writeState(serverWebFile, &web); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "Verified server and website %s are staged. Active tunnels keep running; activation waits until the service is stopped.\n", release.Version)
	return nil
}

func (c *serverUpdateController) apply(ctx context.Context) error {
	var unfinished serverActivation
	if err := c.readState(serverActivationFile, &unfinished); err == nil {
		return fmt.Errorf("an unconfirmed update exists; run update --recover before starting the server")
	} else if !os.IsNotExist(err) {
		return err
	}
	pending, err := c.manager.Status()
	if err != nil {
		return c.deferApply(err)
	}
	if pending == nil {
		return nil
	}
	var failed struct {
		Version string `json:"version"`
	}
	if err := c.readState(serverFailedFile, &failed); err != nil && !os.IsNotExist(err) {
		return c.deferApply(err)
	}
	if failed.Version == pending.Release.Version {
		return c.deferApply(fmt.Errorf("release %s is quarantined after failed activation", failed.Version))
	}
	var web serverWebStage
	if err := c.readState(serverWebFile, &web); err != nil {
		return c.deferApply(fmt.Errorf("matching website is not staged: %w", err))
	}
	if web.Version != pending.Release.Version || web.Asset.SHA256 != pending.Release.Assets["proxvn-web.tar.gz"].SHA256 {
		return c.deferApply(fmt.Errorf("staged website does not match server release %s", pending.Release.Version))
	}
	oldHash, err := updateFileHash(c.targetPath)
	if err != nil {
		return c.deferApply(err)
	}
	newHash, err := updateFileHash(pending.PayloadPath)
	if err != nil || newHash != pending.Release.Asset.SHA256 {
		return c.deferApply(fmt.Errorf("staged server checksum does not match the release: %v", err))
	}
	webSnapshot, err := prepareUpdateWeb(c.cfg, &web)
	if err != nil {
		return c.deferApply(err)
	}
	dbSnapshot, err := snapshotUpdateDatabase(c.cfg.GetDatabaseDSN(), c.stateDir)
	if err != nil {
		return c.deferApply(err)
	}
	activation := &serverActivation{Version: pending.Release.Version, Target: c.targetPath, OldHash: oldHash, NewHash: newHash, Database: dbSnapshot, Web: webSnapshot}
	if err := c.writeState(serverActivationFile, activation); err != nil {
		return c.deferApply(err)
	}
	activated, activationErr := c.manager.Activate(ctx, probeServerUpdateBinary)
	if activationErr != nil || !activated {
		// Manager guarantees that an activation error leaves the target intact.
		if err := c.finishRecovery(activation); err != nil {
			return err
		}
		if activationErr == nil {
			activationErr = fmt.Errorf("pending release disappeared before activation")
		}
		return c.deferApply(activationErr)
	}
	if err := activateUpdateWeb(webSnapshot); err != nil {
		if restoreErr := c.restore(activation); restoreErr != nil {
			return fmt.Errorf("website activation failed (%v), rollback also failed: %w", err, restoreErr)
		}
		if err := c.finishRecovery(activation); err != nil {
			return err
		}
		return c.deferApply(err)
	}
	fmt.Fprintf(c.out, "Activated server and website %s; awaiting local health confirmation.\n", activation.Version)
	return nil
}

func (c *serverUpdateController) deferApply(err error) error {
	fmt.Fprintf(c.out, "[update] activation deferred; keeping the installed server: %v\n", err)
	return nil
}

func probeServerUpdateBinary(ctx context.Context, path, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Candidate path is supplied by the verified updater, never by a shell or
	// command-line target override. Only its side-effect-free version CLI runs.
	cmd := exec.CommandContext(ctx, path, "version") // #nosec G204 -- executes only the checksum-verified staged server to validate its version.
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("candidate version probe failed: %w", err)
	}
	if strings.TrimSpace(string(output)) != version {
		return fmt.Errorf("candidate reports version %q, expected %s", strings.TrimSpace(string(output)), version)
	}
	return nil
}

func (c *serverUpdateController) confirm(ctx context.Context) error {
	var activation serverActivation
	if err := c.readState(serverActivationFile, &activation); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if activation.Confirmed {
		return c.archiveConfirmation(&activation)
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for {
		lastErr = c.healthVersion(ctx, activation.Version)
		if lastErr == nil {
			currentHash, err := updateFileHash(c.targetPath)
			if err != nil || currentHash != activation.NewHash {
				return fmt.Errorf("installed server changed before confirmation: %v", err)
			}
			activation.Confirmed = true
			if err := c.writeState(serverActivationFile, &activation); err != nil {
				return err
			}
			if err := c.archiveConfirmation(&activation); err != nil {
				return err
			}
			fmt.Fprintf(c.out, "Server %s passed its local health check; update confirmed.\n", activation.Version)
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("updated server did not become healthy: %v: %w", lastErr, ctx.Err())
		case <-ticker.C:
		}
	}
}

func (c *serverUpdateController) healthVersion(ctx context.Context, version string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.healthURL, nil) // #nosec G704 -- constructor builds this URL only from a loopback IP and local dashboard port, never from a release or request.
	if err != nil {
		return err
	}
	resp, err := c.client.Do(req) // #nosec G704 -- the destination is the constructor's loopback health URL and this client refuses all redirects.
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health endpoint returned %s", resp.Status)
	}
	var health struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&health); err != nil {
		return err
	}
	if health.Status != "ok" || health.Version != version {
		return fmt.Errorf("health reports status %q, version %q; expected ok, %s", health.Status, health.Version, version)
	}
	return nil
}

func (c *serverUpdateController) archiveConfirmation(activation *serverActivation) error {
	if err := c.writeState(serverPreviousFile, activation); err != nil {
		return err
	}
	return c.removeState(serverActivationFile)
}

func (c *serverUpdateController) restore(activation *serverActivation) error {
	if activation.Target != c.targetPath {
		return fmt.Errorf("update recovery belongs to a different executable")
	}
	if err := validateUpdateDatabaseSnapshot(activation.Database); err != nil {
		return err
	}
	currentHash, err := updateFileHash(c.targetPath)
	if err != nil {
		return err
	}
	if currentHash != activation.NewHash && currentHash != activation.OldHash {
		return fmt.Errorf("installed executable differs from both sides of the update; refusing unsafe rollback")
	}
	if currentHash == activation.NewHash {
		if err := c.manager.Rollback(); err != nil {
			return err
		}
		hash, err := updateFileHash(c.targetPath)
		if err != nil || hash != activation.OldHash {
			return fmt.Errorf("rollback did not restore the expected executable: %v", err)
		}
	}
	if err := restoreUpdateWeb(activation.Web); err != nil {
		return err
	}
	return restoreUpdateDatabase(activation.Database)
}

func (c *serverUpdateController) finishRecovery(activation *serverActivation) error {
	if err := c.writeState(serverFailedFile, struct {
		Version string `json:"version"`
	}{activation.Version}); err != nil {
		return err
	}
	return c.removeState(serverActivationFile)
}

func (c *serverUpdateController) recover() error {
	var activation serverActivation
	if err := c.readState(serverActivationFile, &activation); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if activation.Confirmed {
		// Confirmation is durable before archival. A crash in between must never
		// turn a healthy, confirmed release into an automatic rollback.
		return c.archiveConfirmation(&activation)
	}
	if err := c.restore(&activation); err != nil {
		return err
	}
	if err := c.finishRecovery(&activation); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "Recovered the previous server, website and database after unconfirmed release %s.\n", activation.Version)
	return nil
}

func (c *serverUpdateController) rollback() error {
	var unfinished serverActivation
	if err := c.readState(serverActivationFile, &unfinished); err == nil {
		return c.recover()
	} else if !os.IsNotExist(err) {
		return err
	}
	var activation serverActivation
	if err := c.readState(serverPreviousFile, &activation); err != nil {
		return err
	}
	if err := c.restore(&activation); err != nil {
		return err
	}
	if err := c.writeState(serverFailedFile, struct {
		Version string `json:"version"`
	}{activation.Version}); err != nil {
		return err
	}
	if err := c.removeState(serverPreviousFile); err != nil {
		return err
	}
	fmt.Fprintln(c.out, "Restored the previous server and website with their pre-update database snapshot.")
	return nil
}

func (c *serverUpdateController) readState(name string, value any) error {
	path := filepath.Join(c.stateDir, name)
	if _, err := updateRegularFile(path); err != nil {
		return err
	}
	file, err := os.Open(path) // #nosec G304,G703 -- fixed metadata filename under the operator-configured private updater directory, validated regular above.
	if err != nil {
		return err
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 1<<20))
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func (c *serverUpdateController) writeState(name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(c.stateDir, ".server-state-")
	if err != nil {
		return err
	}
	temp := file.Name()
	defer os.Remove(temp)
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	target := filepath.Join(c.stateDir, name)
	if _, err := updateRegularFile(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(temp, target); err != nil { // #nosec G703 -- both paths stay in the private updater directory; target uses only a fixed metadata filename and is validated above.
		return err
	}
	return syncUpdateDirectory(c.stateDir)
}

func (c *serverUpdateController) removeState(name string) error {
	if err := os.Remove(filepath.Join(c.stateDir, name)); err != nil && !os.IsNotExist(err) { // #nosec G703 -- callers supply only fixed metadata names inside the operator-configured private updater directory.
		return err
	}
	return syncUpdateDirectory(c.stateDir)
}

func syncUpdateDirectory(path string) error {
	if runtime.GOOS == "windows" {
		return nil // Windows does not support syncing a directory handle this way.
	}
	file, err := os.Open(path) // #nosec G304,G703 -- caller supplies the locally configured update, frontend, or database directory; this opens it only to sync, never from a request.
	if err != nil {
		return err
	}
	defer file.Close()
	return file.Sync()
}

// Standalone processes download verified releases in the background. They do
// not restart, replace an active executable, or migrate a live database. The
// managed systemd lifecycle handles offline activation and crash recovery.
func startServerAutoUpdater(cfg *config.Config, dashboardPort int) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	if !serverAutoUpdateEnabled() || strings.EqualFold(strings.TrimSpace(os.Getenv("PROXVN_UPDATE_MANAGED")), "true") {
		return cancel
	}
	interval := 6 * time.Hour
	if value, err := time.ParseDuration(os.Getenv("PROXVN_UPDATE_INTERVAL")); err == nil && value >= time.Minute {
		interval = value
	}
	go func() {
		controller, err := newServerUpdateController(cfg, serverUpdateStateDir(cfg), os.Getenv("PROXVN_UPDATE_SOURCE"), dashboardPort, os.Stderr)
		if err != nil {
			log.Printf("[update] background staging unavailable: %v", err)
			return
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			stageCtx, stop := context.WithTimeout(ctx, 5*time.Minute)
			err := controller.withStateLock(func() error { return controller.stage(stageCtx) })
			stop()
			if err != nil && ctx.Err() == nil {
				log.Printf("[update] background staging deferred: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return cancel
}
