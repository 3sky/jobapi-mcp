package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/3sky/jobapi-mcp/internal/client"
	"github.com/mark3labs/mcp-go/mcp"
)

func GetJobTool(c *client.Client) (mcp.Tool, func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)) {
	tool := mcp.NewTool("get_job",
		mcp.WithDescription("Get full details of a specific job listing by ID."),
		mcp.WithString("id",
			mcp.Required(),
			mcp.Description("Job ULID, e.g. '01HQ...'"),
		),
	)

	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, _ := req.GetArguments()["id"].(string)
		if id == "" {
			return nil, fmt.Errorf("id is required")
		}

		job, err := c.GetJob(ctx, id)
		if err != nil {
			return nil, err
		}
		if job == nil {
			return mcp.NewToolResultText(fmt.Sprintf("Job %s not found or has expired.", id)), nil
		}

		return mcp.NewToolResultText(formatJob(job)), nil
	}

	return tool, handler
}

func formatJob(j *client.Job) string {
	var sb strings.Builder

	companyURL := ""
	if j.Company.URL != nil {
		companyURL = " (" + *j.Company.URL + ")"
	}
	fmt.Fprintf(&sb, "%s @ %s%s\n", j.Title, j.Company.Name, companyURL)
	fmt.Fprintf(&sb, "ID: %s\n", j.ID)
	fmt.Fprintf(&sb, "Status: %s\n", j.Status)
	createdDate := j.CreatedAt
	if len(createdDate) >= 10 {
		createdDate = createdDate[:10]
	}
	fmt.Fprintf(&sb, "Posted: %s · Expires: %s\n", createdDate, j.ExpiresAt)
	sb.WriteString("\n")
	fmt.Fprintf(&sb, "Salary: %d–%d %s/%s\n", j.Salary.Min, j.Salary.Max, j.Salary.Currency, j.Salary.Period)
	fmt.Fprintf(&sb, "Work mode: %s\n", j.WorkMode)

	if j.Country != nil || j.City != nil {
		var parts []string
		if j.City != nil {
			parts = append(parts, *j.City)
		}
		if j.Country != nil {
			parts = append(parts, *j.Country)
		}
		fmt.Fprintf(&sb, "Location: %s\n", strings.Join(parts, ", "))
	}

	if j.ApplyURL != nil {
		fmt.Fprintf(&sb, "Apply: %s\n", *j.ApplyURL)
	}

	sb.WriteString("\nDescription:\n")
	sb.WriteString(j.Description)
	sb.WriteString("\n")

	if j.Body != nil && *j.Body != "" {
		sb.WriteString("\n")
		sb.WriteString(*j.Body)
		sb.WriteString("\n")
	}

	if len(j.Requirements) > 0 {
		fmt.Fprintf(&sb, "\nRequirements: %s\n", strings.Join(j.Requirements, ", "))
	}

	if len(j.Responsibilities) > 0 {
		sb.WriteString("\nResponsibilities:\n")
		for _, r := range j.Responsibilities {
			fmt.Fprintf(&sb, "- %s\n", r)
		}
	}

	return sb.String()
}
