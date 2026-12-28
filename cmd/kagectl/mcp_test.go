package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kagebit/kage/internal/scan"
)

// An agent gets the same report `scan --json` prints, and has no tool that changes anything.
func TestMCPScanIsReadOnly(t *testing.T) {
	file := filepath.Join(t.TempDir(), "compose.yaml")
	if err := os.WriteFile(file, []byte("services:\n  db:\n    image: postgres:17\n    ports: [\"5432:5432\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	server := newMCPServer(deps{out: io.Discard, version: "test", getenv: func(string) string { return "" }, readFile: scan.ReadRegular})
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 1 || tools.Tools[0].Name != "scan" || !tools.Tools[0].Annotations.ReadOnlyHint {
		t.Fatalf("want exactly one read-only tool named scan, got %+v", tools.Tools)
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "scan", Arguments: map[string]any{"files": []string{file}}})
	if err != nil || res.IsError {
		t.Fatalf("scan: %v %+v", err, res)
	}
	if text := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, `"R1"`) || !strings.Contains(text, "5432") {
		t.Fatalf("report does not name the open database port:\n%s", text)
	}
}
