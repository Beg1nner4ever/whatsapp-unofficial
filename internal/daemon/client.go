package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/Beg1nner4ever/whatsapp-unofficial/internal/api"
	"github.com/Beg1nner4ever/whatsapp-unofficial/internal/config"
)

// ErrNotRunning means nothing is listening on the control socket.
var ErrNotRunning = errors.New("daemon is not running")

// ErrOutdatedDaemon means the running daemon predates the requested endpoint.
var ErrOutdatedDaemon = errors.New("the running whatsapp-unofficial daemon is older than this version and does not support this request")

// Client talks to the daemon over its Unix socket.
type Client struct {
	socket string
	http   *http.Client
}

func NewClient(socket string) *Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
		Proxy: nil, // never route the control socket through a proxy
	}
	return &Client{socket: socket, http: &http.Client{Transport: transport, Timeout: 6 * time.Minute}}
}

func (c *Client) call(ctx context.Context, path string, req, resp any) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://daemon"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		var opErr *net.OpError
		if errors.As(err, &opErr) && opErr.Op == "dial" {
			return ErrNotRunning
		}
		return err
	}
	defer httpResp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(httpResp.Body, 4<<20))
	if err != nil {
		return err
	}
	if httpResp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w (%s); it is replaced automatically once older agent sessions close, or restart them to upgrade now", ErrOutdatedDaemon, path)
	}
	if httpResp.StatusCode != http.StatusOK {
		var e api.ErrorResponse
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("daemon returned HTTP %d", httpResp.StatusCode)
	}
	if resp == nil {
		return nil
	}
	return json.Unmarshal(data, resp)
}

func (c *Client) Ping(ctx context.Context) (api.Status, error) {
	var st api.Status
	err := c.call(ctx, "/ping", struct{}{}, &st)
	return st, err
}

func (c *Client) Status(ctx context.Context) (api.Status, error) {
	var st api.Status
	err := c.call(ctx, "/status", struct{}{}, &st)
	return st, err
}

func (c *Client) Pair(ctx context.Context, phone string) (api.PairResponse, error) {
	var resp api.PairResponse
	err := c.call(ctx, "/pair", api.PairRequest{Phone: phone}, &resp)
	return resp, err
}

func (c *Client) Send(ctx context.Context, req api.SendRequest) (string, error) {
	var resp api.SendResponse
	err := c.call(ctx, "/send", req, &resp)
	return resp.Message, err
}

func (c *Client) Download(ctx context.Context, messageID, chatJID string) (api.DownloadResponse, error) {
	var resp api.DownloadResponse
	err := c.call(ctx, "/download", api.DownloadRequest{MessageID: messageID, ChatJID: chatJID}, &resp)
	return resp, err
}

func (c *Client) GroupParticipants(ctx context.Context, chatJID string) (api.GroupParticipantsResponse, error) {
	var resp api.GroupParticipantsResponse
	err := c.call(ctx, "/group_participants", api.GroupParticipantsRequest{ChatJID: chatJID}, &resp)
	return resp, err
}

// Shutdown asks the daemon to exit (daemons before 0.1.3 lack this).
func (c *Client) Shutdown(ctx context.Context) error {
	return c.call(ctx, "/shutdown", struct{}{}, nil)
}

func (c *Client) Logout(ctx context.Context) error {
	return c.call(ctx, "/logout", struct{}{}, nil)
}

// ExpectedVersion is this binary's version. When set, EnsureRunning replaces
// a running daemon that is older (see isOlder); it never replaces a newer
// one, since newer daemons serve every endpoint older servers use.
var ExpectedVersion string

// spawnDaemon starts a daemon in the background; replaced in tests.
var spawnDaemon = spawn

const (
	startTimeout = 20 * time.Second
	stopTimeout  = 10 * time.Second
)

// EnsureRunning returns a client for a running daemon, starting one in the
// background if needed and replacing an older one after an upgrade.
// Concurrent callers are safe: the daemon itself takes an exclusive lock, so
// extra instances exit immediately.
func EnsureRunning(ctx context.Context, cfg config.Config) (*Client, error) {
	c := NewClient(cfg.Socket)
	// A few rounds: an agent session still running the old version may
	// restart the old daemon between our shutdown request and our spawn.
	for attempt := 0; attempt < 3; attempt++ {
		st, err := c.Ping(ctx)
		if err == nil {
			if !isOlder(st.Version, ExpectedVersion) {
				return c, nil
			}
			slog.Info("replacing older daemon", "running", st.Version, "this", ExpectedVersion)
			if err := c.Shutdown(ctx); err != nil {
				// Daemons before 0.1.3 can't be asked to stop; keep using it.
				return c, nil
			}
			if err := waitStopped(ctx, c, cfg); err != nil {
				return c, nil
			}
		}
		if err := spawnDaemon(cfg); err != nil {
			return nil, err
		}
		if err := waitStarted(ctx, c); err != nil {
			return nil, fmt.Errorf("daemon did not start; see %s", cfg.LogFile)
		}
	}
	return c, nil
}

func waitStarted(ctx context.Context, c *Client) error {
	deadline := time.Now().Add(startTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
		if _, err := c.Ping(ctx); err == nil {
			return nil
		}
	}
	return errors.New("timed out")
}

// waitStopped waits until the old daemon stops answering and has released
// its lock, so the new one can take the lock.
func waitStopped(ctx context.Context, c *Client, cfg config.Config) error {
	deadline := time.Now().Add(stopTimeout)
	for time.Now().Before(deadline) {
		if _, err := c.Ping(ctx); errors.Is(err, ErrNotRunning) {
			if l, err := Lock(cfg.LockFile); err == nil {
				l.Close()
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return errors.New("older daemon did not stop")
}

// spawn starts "<this executable> daemon" detached from the caller, with
// output appended to the daemon log.
func spawn(cfg config.Config) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}
	if err := cfg.EnsureDirs(); err != nil {
		return err
	}
	logFile, err := os.OpenFile(cfg.LogFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open daemon log: %w", err)
	}
	defer logFile.Close()

	cmd := exec.Command(exe, "daemon")
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = os.Environ()
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}
	// Don't wait: the daemon outlives this process. Release resources.
	return cmd.Process.Release()
}
