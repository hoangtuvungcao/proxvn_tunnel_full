package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestActivateAndDurableRollback(t *testing.T) {
	f := newFixture(t, "client")
	if _, err := f.manager.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	probed := false
	changed, err := f.manager.Activate(context.Background(), func(ctx context.Context, candidate, expected string) error {
		if candidate == f.opts.TargetPath {
			return successfulProbe(ctx, candidate, expected)
		}
		probed = true
		assertOriginal(t, f)
		if filepath.Dir(candidate) != filepath.Dir(f.opts.TargetPath) || readFile(t, candidate) != "new client binary" {
			t.Fatalf("probe did not get target-directory candidate: %s", candidate)
		}
		return successfulProbe(ctx, candidate, expected)
	})
	if err != nil || !changed || !probed {
		t.Fatalf("Activate changed=%t probed=%t err=%v", changed, probed, err)
	}
	if actual := readFile(t, f.opts.TargetPath); actual != "new client binary" {
		t.Fatalf("not installed: %q", actual)
	}
	if pending, err := f.manager.Status(); err != nil || pending != nil {
		t.Fatalf("pending retained after activation: %+v %v", pending, err)
	}
	opts := f.opts
	opts.CurrentVersion = "9.1.0"
	restarted, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := restarted.Rollback(); err != nil {
		t.Fatalf("durable rollback: %v", err)
	}
	assertOriginal(t, f)
	if err := restarted.Rollback(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("second rollback should have no journal: %v", err)
	}
}

func TestActivationFailurePreservesOldBinary(t *testing.T) {
	for _, kind := range []string{"nil probe", "failed probe", "tampered payload", "tampered probe candidate", "cancelled", "changed installed binary"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, "client")
			if _, err := f.manager.Stage(context.Background()); err != nil {
				t.Fatal(err)
			}
			probe := successfulProbe
			switch kind {
			case "nil probe":
				probe = nil
			case "failed probe":
				probe = func(context.Context, string, string) error { return errors.New("candidate crashed") }
			case "tampered payload":
				if err := os.WriteFile(filepath.Join(f.opts.StateDir, candidateName("9.1.0")), []byte("tampered binary"), 0600); err != nil {
					t.Fatal(err)
				}
			case "tampered probe candidate":
				probe = func(_ context.Context, candidate, _ string) error {
					if candidate == f.opts.TargetPath {
						return nil
					}
					return os.WriteFile(candidate, []byte("tampered by probe"), 0700)
				}
			case "changed installed binary":
				probe = func(context.Context, string, string) error {
					return os.WriteFile(f.opts.TargetPath, []byte("external replacement"), 0700)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancelled" {
				cancel()
			}
			if changed, err := f.manager.Activate(ctx, probe); changed || err == nil {
				t.Fatalf("unsafe activation succeeded: changed=%t err=%v", changed, err)
			}
			if kind == "changed installed binary" {
				if actual := readFile(t, f.opts.TargetPath); actual != "external replacement" {
					t.Fatalf("concurrent external modification overwritten: %q", actual)
				}
			} else {
				assertOriginal(t, f)
			}
			if pending, err := f.manager.Status(); err != nil || pending == nil {
				t.Fatalf("failed activation lost stage: %+v %v", pending, err)
			}
		})
	}
}

func TestRollbackRejectsTamperedBackupAndExternalChanges(t *testing.T) {
	for _, kind := range []string{"backup", "target", "metadata"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, "client")
			if _, err := f.manager.Stage(context.Background()); err != nil {
				t.Fatal(err)
			}
			if changed, err := f.manager.Activate(context.Background(), successfulProbe); err != nil || !changed {
				t.Fatalf("activate %t %v", changed, err)
			}
			state, unlock, err := f.manager.lockState()
			if err != nil {
				t.Fatal(err)
			}
			journal, err := f.manager.loadActivation(state, activationName)
			unlock()
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(filepath.Dir(f.opts.TargetPath), journal.BackupName)
			if kind == "target" {
				path = f.opts.TargetPath
			} else if kind == "metadata" {
				path = filepath.Join(f.opts.StateDir, activationName)
			}
			if err := os.WriteFile(path, []byte("unrelated bytes"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := f.manager.Rollback(); err == nil {
				t.Fatal("unsafe rollback succeeded")
			}
			want := "new client binary"
			if kind == "target" {
				want = "unrelated bytes"
			}
			if actual := readFile(t, f.opts.TargetPath); actual != want {
				t.Fatalf("failed rollback changed installation: %q", actual)
			}
		})
	}
}

func TestActivationCannotInstallSameOrOlderVersion(t *testing.T) {
	for _, current := range []string{"9.1.0", "9.2.0"} {
		t.Run(current, func(t *testing.T) {
			f := newFixture(t, "client")
			if _, err := f.manager.Stage(context.Background()); err != nil {
				t.Fatal(err)
			}
			opts := f.opts
			opts.CurrentVersion = current
			manager, err := New(opts)
			if err != nil {
				t.Fatal(err)
			}
			if changed, _ := manager.Activate(context.Background(), successfulProbe); changed {
				t.Fatal("old release installed")
			}
			assertOriginal(t, f)
		})
	}
}

func TestActivationRejectsOnDiskVersionChangedSinceManagerStarted(t *testing.T) {
	f := newFixture(t, "client")
	if _, err := f.manager.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.opts.TargetPath, []byte("newer 9.2.0 installed externally"), 0700); err != nil {
		t.Fatal(err)
	}
	probeCalls := 0
	changed, err := f.manager.Activate(context.Background(), func(_ context.Context, path, version string) error {
		probeCalls++
		if path != f.opts.TargetPath {
			t.Fatal("candidate was probed before the current binary version was checked")
		}
		return fmt.Errorf("on-disk binary reports 9.2.0, expected %s", version)
	})
	if changed || err == nil || probeCalls != 1 {
		t.Fatalf("stale updater did not stop before candidate probe: changed=%t calls=%d err=%v", changed, probeCalls, err)
	}
	if actual := readFile(t, f.opts.TargetPath); actual != "newer 9.2.0 installed externally" {
		t.Fatalf("stale update overwrote newer binary: %q", actual)
	}
}

func TestFailedSecondUpdatePreservesConfirmedRollbackPoint(t *testing.T) {
	f := newFixture(t, "client")
	if _, err := f.manager.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if changed, err := f.manager.Activate(context.Background(), successfulProbe); err != nil || !changed {
		t.Fatalf("first activation changed=%t err=%v", changed, err)
	}
	secondOpts := f.opts
	secondOpts.CurrentVersion = "9.1.0"
	secondManager, err := New(secondOpts)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.data.Version = "9.2.0"
	f.setAsset("proxvn-linux-amd64", "client", []byte("third client binary"))
	f.mu.Unlock()
	if _, err = secondManager.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	failedProbe := func(_ context.Context, _ string, version string) error {
		if version == "9.1.0" {
			return nil
		}
		return errors.New("third version failed validation")
	}
	if changed, err := secondManager.Activate(context.Background(), failedProbe); changed || err == nil {
		t.Fatalf("failed second update changed=%t err=%v", changed, err)
	}
	if actual := readFile(t, f.opts.TargetPath); actual != "new client binary" {
		t.Fatalf("failed second update changed installed binary: %q", actual)
	}
	if err := secondManager.Rollback(); err != nil {
		t.Fatalf("previous confirmed rollback point was lost: %v", err)
	}
	assertOriginal(t, f)
}

func TestRollbackChainSurvivesFailedHealthAndRestoresPriorRollback(t *testing.T) {
	f := newFixture(t, "client")
	if _, err := f.manager.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if changed, err := f.manager.Activate(context.Background(), successfulProbe); err != nil || !changed {
		t.Fatalf("first activation changed=%t err=%v", changed, err)
	}
	secondOpts := f.opts
	secondOpts.CurrentVersion = "9.1.0"
	secondManager, err := New(secondOpts)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.data.Version = "9.2.0"
	f.setAsset("proxvn-linux-amd64", "client", []byte("third client binary"))
	f.mu.Unlock()
	if _, err = secondManager.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	passedProbe := func(_ context.Context, _ string, version string) error {
		if version != "9.1.0" && version != "9.2.0" {
			return fmt.Errorf("unexpected probe version %s", version)
		}
		return nil
	}
	if changed, err := secondManager.Activate(context.Background(), passedProbe); err != nil || !changed {
		t.Fatalf("second activation changed=%t err=%v", changed, err)
	}
	if err := secondManager.Rollback(); err != nil {
		t.Fatalf("rollback third to second: %v", err)
	}
	if actual := readFile(t, f.opts.TargetPath); actual != "new client binary" {
		t.Fatalf("wrong second version restored: %q", actual)
	}
	if err := secondManager.Rollback(); err != nil {
		t.Fatalf("earlier rollback point was not restored: %v", err)
	}
	assertOriginal(t, f)
}

func TestTargetLockSerializesDifferentStateDirectories(t *testing.T) {
	f := newFixture(t, "client")
	if _, err := f.manager.Stage(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, unlock, err := f.manager.lockTarget()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if changed, err := f.manager.Activate(context.Background(), successfulProbe); changed || !errors.Is(err, ErrBusy) {
		t.Fatalf("target lock ignored: changed=%t err=%v", changed, err)
	}
	assertOriginal(t, f)
}
