package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Beg1nner4ever/whatsapp-unofficial/internal/config"
)

// Exercise the real command dispatch and stdio framing in an isolated child.
// Only discovery/rejected calls run: no linked account or daemon is needed.
func TestRemoteStdioCommand(t *testing.T) {
	if os.Getenv("WHATSAPP_TEST_REMOTE_PROCESS") == "1" {
		os.Args = []string{os.Args[0], "serve-remote"}
		main()
		os.Exit(0)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	home := t.TempDir()
	t.Setenv(config.EnvHome, home)
	t.Setenv(config.EnvAllowSend, "true")
	t.Setenv(config.EnvIdleMinutes, "15")
	t.Setenv("WHATSAPP_TEST_REMOTE_PROCESS", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestRemoteStdioCommand$")
	cmd.Env = os.Environ()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "stdio-test", Version: "1"}, nil).Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) != 9 {
		t.Fatalf("got %d tools", len(list.Tools))
	}
	for _, tool := range list.Tools {
		if !tool.Annotations.ReadOnlyHint {
			t.Fatalf("write tool %s", tool.Name)
		}
	}
	for _, name := range []string{"send_message", "pair_with_phone", "download_media"} {
		result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		if !result.IsError {
			t.Fatalf("%s unexpectedly succeeded", name)
		}
	}
	if err := cs.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"messages.db", "whatsapp.db", "daemon.log", "daemon.lock", "daemon.sock"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatalf("discovery/rejected calls touched %s: %v", name, err)
		}
	}
	if !cmd.ProcessState.Success() {
		t.Fatalf("remote process did not shut down cleanly: %v", cmd.ProcessState)
	}
}
