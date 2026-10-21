package daemon

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Beg1nner4ever/whatsapp-unofficial/internal/api"
	"github.com/Beg1nner4ever/whatsapp-unofficial/internal/config"
)

func TestIsOlder(t *testing.T) {
	cases := []struct {
		running, this string
		want          bool
	}{
		{"0.1.2", "0.1.3", true},
		{"0.1.9", "0.2.0", true},
		{"v0.1.2", "0.1.10", true},
		{"0.1.3", "0.1.3", false},
		{"0.2.0", "0.1.3", false}, // never replace a newer daemon
		{"dev", "0.1.3", false},   // development builds are left alone
		{"0.1.3", "dev", false},
		{"0.1.0-dev", "0.1.3", false},
		{"", "0.1.3", false},
		{"0.1", "0.1.3", false},
	}
	for _, c := range cases {
		if got := isOlder(c.running, c.this); got != c.want {
			t.Errorf("isOlder(%q, %q) = %v, want %v", c.running, c.this, got, c.want)
		}
	}
}

// versionBackend is a fakeBackend that reports a configurable version.
type versionBackend struct {
	fakeBackend
	version string
}

func (v *versionBackend) Status() api.Status {
	st := v.fakeBackend.Status()
	st.Version = v.version
	return st
}

// runDaemon starts a fake daemon that, like the real one, holds the lock
// while serving. handler wraps the routes (nil = all routes).
func runFakeDaemon(t *testing.T, cfg config.Config, version string, handler func(http.Handler) http.Handler) (*Server, chan struct{}) {
	t.Helper()
	lock, err := Lock(cfg.LockFile)
	if err != nil {
		t.Fatalf("lock: %v", err)
	}
	ln, err := Listen(cfg.Socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(&versionBackend{version: version}, time.Hour)
	h := srv.Handler()
	if handler != nil {
		h = handler(h)
	}
	done := make(chan struct{})
	httpSrv := &http.Server{Handler: h}
	go func() {
		go httpSrv.Serve(ln)
		select {
		case <-srv.Done():
		case <-time.After(30 * time.Second):
		}
		httpSrv.Close()
		lock.Close()
		close(done)
	}()
	t.Cleanup(func() { srv.stop(); <-done })
	return srv, done
}

func testCfg(t *testing.T) config.Config {
	dir := shortTempDir(t)
	return config.Config{Home: dir, Socket: filepath.Join(dir, "d.sock"), LockFile: filepath.Join(dir, "d.lock"), LogFile: filepath.Join(dir, "d.log")}
}

func setHandoff(t *testing.T, expected string, spawnFn func(config.Config) error) {
	t.Helper()
	oldExpected, oldSpawn := ExpectedVersion, spawnDaemon
	ExpectedVersion, spawnDaemon = expected, spawnFn
	t.Cleanup(func() { ExpectedVersion, spawnDaemon = oldExpected, oldSpawn })
}

func TestEnsureRunningReplacesOlderDaemon(t *testing.T) {
	cfg := testCfg(t)
	_, oldDone := runFakeDaemon(t, cfg, "0.1.3", nil)

	var spawns atomic.Int32
	setHandoff(t, "0.1.4", func(cfg config.Config) error {
		spawns.Add(1)
		runFakeDaemon(t, cfg, "0.1.4", nil)
		return nil
	})

	c, err := EnsureRunning(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-oldDone:
	case <-time.After(5 * time.Second):
		t.Fatal("older daemon was not shut down")
	}
	st, err := c.Ping(context.Background())
	if err != nil || st.Version != "0.1.4" {
		t.Fatalf("running daemon = %+v, %v; want 0.1.4", st, err)
	}
	if spawns.Load() != 1 {
		t.Fatalf("spawned %d daemons, want 1", spawns.Load())
	}
}

func TestEnsureRunningKeepsNewerDaemon(t *testing.T) {
	cfg := testCfg(t)
	_, done := runFakeDaemon(t, cfg, "0.2.0", nil)
	setHandoff(t, "0.1.4", func(config.Config) error {
		t.Fatal("must not spawn while a newer daemon runs")
		return nil
	})
	if _, err := EnsureRunning(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
		t.Fatal("newer daemon was shut down")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestEnsureRunningKeepsPreShutdownDaemon(t *testing.T) {
	cfg := testCfg(t)
	// A 0.1.2 daemon: no /shutdown endpoint.
	_, done := runFakeDaemon(t, cfg, "0.1.2", func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/shutdown" {
				http.NotFound(w, r)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	setHandoff(t, "0.1.3", func(config.Config) error {
		t.Fatal("must not spawn when the old daemon cannot be stopped")
		return nil
	})
	c, err := EnsureRunning(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := c.Ping(context.Background()); err != nil || st.Version != "0.1.2" {
		t.Fatalf("expected to keep using the old daemon, got %+v, %v", st, err)
	}
	select {
	case <-done:
		t.Fatal("old daemon stopped unexpectedly")
	default:
	}
}

func TestOutdatedDaemonErrorIsActionable(t *testing.T) {
	cfg := testCfg(t)
	runFakeDaemon(t, cfg, "0.1.1", func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/group_participants" {
				http.NotFound(w, r)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	_, err := NewClient(cfg.Socket).GroupParticipants(context.Background(), "1@g.us")
	if !errors.Is(err, ErrOutdatedDaemon) || !strings.Contains(err.Error(), "restart") {
		t.Fatalf("err = %v, want an actionable outdated-daemon error", err)
	}
}

func TestShutdownEndpointStopsDaemon(t *testing.T) {
	_, c, _, done := startServer(t, &fakeBackend{}, time.Hour)
	if err := c.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("daemon kept running after /shutdown")
	}
}
