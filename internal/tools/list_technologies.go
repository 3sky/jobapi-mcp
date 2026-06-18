package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/3sky/jobapi-mcp/internal/client"
	"github.com/mark3labs/mcp-go/mcp"
)

func ListTechnologiesTool(c *client.Client) (mcp.Tool, func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)) {
	tool := mcp.NewTool("list_technologies",
		mcp.WithDescription("Get the complete list of technology tags available for filtering jobs."),
	)

	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		techs, err := c.ListTechnologies(ctx)
		if err != nil {
			return nil, err
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "Available technologies (%d):\n\n", len(techs))

		const perLine = 8
		for i, t := range techs {
			sb.WriteString(t)
			if i < len(techs)-1 {
				if (i+1)%perLine == 0 {
					sb.WriteString(",\n")
				} else {
					sb.WriteString(", ")
				}
			}
		}
		sb.WriteString("\n\nUse these exact values in the technologies parameter of search_jobs.")

		return mcp.NewToolResultText(sb.String()), nil
	}

	return tool, handler
}
