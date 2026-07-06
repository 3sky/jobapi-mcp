package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/3sky/jobapi-mcp/internal/client"
	"github.com/mark3labs/mcp-go/mcp"
)

func SearchJobsTool(c *client.Client) (mcp.Tool, func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)) {
	tool := mcp.NewTool("search_jobs",
		mcp.WithDescription("Search for IT job listings. Filter by keyword, technology stack, work mode, or salary range."),
		mcp.WithString("query",
			mcp.Description("Full-text search query over title/description/body, e.g. 'golang microservices'. Does NOT match company names — use the company filter for those."),
		),
		mcp.WithString("company",
			mcp.Description("Filter by company name (case-insensitive substring match), e.g. 'Enterploy'."),
		),
		mcp.WithArray("technologies",
			mcp.Description("Required technology tags, e.g. ['Go', 'Kubernetes']. Use list_technologies to see valid values."),
			mcp.WithStringItems(),
		),
		mcp.WithString("work_mode",
			mcp.Description("Work arrangement filter (applied client-side)"),
			mcp.Enum("remote", "hybrid", "onsite"),
		),
		mcp.WithString("currency",
			mcp.Description("Salary currency filter (applied client-side)"),
			mcp.Enum("PLN", "EUR", "USD", "GBP"),
		),
		mcp.WithNumber("salary_min",
			mcp.Description("Minimum salary of the listing (applied client-side, inclusive)"),
		),
		mcp.WithNumber("limit",
			mcp.Description("Max results to return (1–100, default 20)"),
		),
		mcp.WithString("cursor",
			mcp.Description("Pagination cursor returned by a previous search_jobs call"),
		),
	)

	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()

		query, _ := args["query"].(string)
		company, _ := args["company"].(string)
		workMode, _ := args["work_mode"].(string)
		currency, _ := args["currency"].(string)
		cursor, _ := args["cursor"].(string)

		salaryMin := 0
		if v, ok := args["salary_min"].(float64); ok {
			salaryMin = int(v)
		}
		limit := 20
		if v, ok := args["limit"].(float64); ok && int(v) > 0 {
			limit = min(int(v), 100)
		}

		techs := req.GetStringSlice("technologies", nil)

		hasClientFilters := workMode != "" || currency != "" || salaryMin > 0

		if !hasClientFilters {
			resp, err := c.SearchJobs(ctx, client.SearchParams{
				Query:        query,
				Technologies: techs,
				Company:      company,
				Limit:        limit,
				Cursor:       cursor,
			})
			if err != nil {
				return nil, err
			}
			return mcp.NewToolResultText(formatJobList(resp.Data, resp.Pagination.NextCursor)), nil
		}

		// Path B: client-side filtering — fetch all pages up to the hard cap
		const hardCap = 500
		var allJobs []client.Job
		nextCursor := ""
		for {
			resp, err := c.SearchJobs(ctx, client.SearchParams{
				Query:        query,
				Technologies: techs,
				Company:      company,
				Limit:        100,
				Cursor:       nextCursor,
			})
			if err != nil {
				return nil, err
			}
			allJobs = append(allJobs, resp.Data...)
			if len(allJobs) > hardCap {
				allJobs = allJobs[:hardCap]
			}
			if !resp.Pagination.HasMore || len(allJobs) >= hardCap {
				break
			}
			if resp.Pagination.NextCursor == nil {
				break
			}
			nextCursor = *resp.Pagination.NextCursor
		}

		totalFetched := len(allJobs)

		var filtered []client.Job
		for _, j := range allJobs {
			if workMode != "" && j.WorkMode != workMode {
				continue
			}
			if currency != "" && j.Salary.Currency != currency {
				continue
			}
			if salaryMin > 0 && j.Salary.Min > 0 && j.Salary.Min < salaryMin {
				continue
			}
			filtered = append(filtered, j)
		}

		if len(filtered) > limit {
			filtered = filtered[:limit]
		}

		prefix := fmt.Sprintf(
			"Note: work_mode/currency/salary_min filters are applied client-side.\nResults reflect the most recent %d active listings.\n\n",
			totalFetched,
		)
		return mcp.NewToolResultText(prefix + formatJobList(filtered, nil)), nil
	}

	return tool, handler
}

func formatJobList(jobs []client.Job, nextCursor *string) string {
	if len(jobs) == 0 {
		return "No active job listings match your query."
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Found %d job(s):\n", len(jobs))
	if nextCursor != nil {
		fmt.Fprintf(&sb, "Next page cursor: %s\n", *nextCursor)
	}
	sb.WriteString("\n")

	for i, j := range jobs {
		fmt.Fprintf(&sb, "[%d] %s @ %s\n", i+1, j.Title, j.Company.Name)
		fmt.Fprintf(&sb, "    ID: %s\n", j.ID)
		fmt.Fprintf(&sb, "    Salary: %d–%d %s/%s\n", j.Salary.Min, j.Salary.Max, j.Salary.Currency, j.Salary.Period)
		fmt.Fprintf(&sb, "    Mode: %s\n", j.WorkMode)
		if len(j.Requirements) > 0 {
			fmt.Fprintf(&sb, "    Requirements: %s\n", strings.Join(j.Requirements, ", "))
		}
		createdDate := j.CreatedAt
		if len(createdDate) >= 10 {
			createdDate = createdDate[:10]
		}
		fmt.Fprintf(&sb, "    Posted: %s · Expires: %s\n", createdDate, j.ExpiresAt)
		fmt.Fprintf(&sb, "    Details: /v1/jobs/%s\n", j.ID)
		if i < len(jobs)-1 {
			sb.WriteString("\n")
		}
	}

	return sb.String()
}
