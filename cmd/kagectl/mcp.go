package main

import (
	"bytes"
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/kagebit/kage/internal/config"
	"github.com/kagebit/kage/internal/ui"
)

// newMCPServer offers an agent one tool, scan. Nothing that changes the machine is exposed:
// closing a port stays a `kagectl fix` that a person runs and confirms.
func newMCPServer(d deps) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "kage", Version: d.version}, nil)
	type args struct {
		Files []string `json:"files,omitempty" jsonschema:"compose files to check; leave empty to check the running containers"`
	}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "scan",
		Description: "Find Docker ports that are reachable although the firewall seems to block them. Read-only: returns the JSON report of `kagectl scan --json`.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in args) (*mcp.CallToolResult, any, error) {
		report, set, _, err := d.report(ctx, in.Files, func(config.Config) string { return "en" })
		if err != nil {
			return nil, nil, err
		}
		var out bytes.Buffer
		if err := ui.Render(&out, report, set, ui.Options{JSON: true, Lang: "en"}); err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: out.String()}}}, nil, nil
	})
	return server
}

func addMCPCommand(root *cobra.Command, d deps) {
	root.AddCommand(&cobra.Command{
		Use:   "mcp",
		Short: "Serve a read-only scan tool to AI agents (MCP over stdio)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return newMCPServer(d).Run(cmd.Context(), &mcp.StdioTransport{})
		},
	})
}
