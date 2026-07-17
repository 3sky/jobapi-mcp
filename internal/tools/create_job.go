package tools

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/3sky/jobapi-mcp/internal/client"
	"github.com/mark3labs/mcp-go/mcp"
)

// jobCreator is the subset of *client.Client that create_job needs, so the
// handler can be tested with a mock.
type jobCreator interface {
	CreateJob(ctx context.Context, apiKey string, req client.CreateJobRequest) (*client.Job, *client.ProblemDetail, error)
}

const createJobDescription = `Post a new job listing to jobapi.in. Credit-spending, non-reversible.

Before calling this tool you MUST:
1. Present the complete draft (title, description, body, requirements, responsibilities, salary, work mode, location, apply URL) to the user and get their explicit approval. Never post without it.
2. Ask the user for a salary range if the source ad omits one — never invent salary figures.
3. Validate requirement tags against list_technologies; each requirement must be a canonical tag from that list.

Company name and URL are filled by the server from the API key — never ask the employer for them and never send them.

Authentication uses the JOBAPI_API_KEY environment variable, read at call time. If it is unset the call returns an error and no credit is spent.

The server validates the payload for free: a 4xx returns the problem title and detail so you can fix the offending field and retry at no cost. A credit is only spent on a successful 201.`

func CreateJobTool(c jobCreator) (mcp.Tool, func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)) {
	tool := mcp.NewTool("create_job",
		mcp.WithDescription(createJobDescription),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithString("title",
			mcp.Required(),
			mcp.Description("Job title, e.g. 'Senior Go Engineer'"),
		),
		mcp.WithString("description",
			mcp.Required(),
			mcp.MaxLength(100),
			mcp.Description("Short one-line summary of the role (max 100 characters)"),
		),
		mcp.WithArray("requirements",
			mcp.Required(),
			mcp.MinItems(1),
			mcp.Description("Required technology tags. Each MUST be a canonical tag from list_technologies, e.g. ['Go', 'Kubernetes']."),
			mcp.WithStringItems(),
		),
		mcp.WithArray("responsibilities",
			mcp.Required(),
			mcp.MinItems(1),
			mcp.Description("What the person will do, one item per responsibility."),
			mcp.WithStringItems(),
		),
		mcp.WithObject("salary",
			// NOTE: mcp.Required() is intentionally omitted here — it and the
			// nested "required" list below both write schema["required"], and the
			// builder only hoists a bool flag. "salary" is added to the top-level
			// required list after construction instead (see below).
			mcp.Description("Salary range. Mandatory — ask the user for a range if the source ad omits one; never invent it."),
			mcp.Properties(map[string]any{
				"min": map[string]any{
					"type":        "integer",
					"minimum":     1,
					"description": "Minimum salary, positive integer.",
				},
				"max": map[string]any{
					"type":        "integer",
					"minimum":     1,
					"description": "Maximum salary, positive integer, must be >= min.",
				},
				"currency": map[string]any{
					"type":        "string",
					"enum":        []string{"PLN", "EUR", "USD", "GBP"},
					"description": "Salary currency.",
				},
				"period": map[string]any{
					"type":        "string",
					"enum":        []string{"monthly", "yearly"},
					"description": "Salary period.",
				},
			}),
			// All four salary fields are mandatory — a draft cannot be posted
			// without them.
			func(schema map[string]any) {
				schema["required"] = []string{"min", "max", "currency", "period"}
			},
		),
		mcp.WithString("workMode",
			mcp.Required(),
			mcp.Enum("remote", "hybrid", "onsite"),
			mcp.Description("Work arrangement."),
		),
		mcp.WithString("country",
			mcp.Description("Country. Required when workMode is 'hybrid' or 'onsite'."),
		),
		mcp.WithString("city",
			mcp.Description("City. Required when workMode is 'hybrid' or 'onsite'."),
		),
		mcp.WithString("applyUrl",
			mcp.Required(),
			mcp.Description("URL where candidates apply. Default to the source job posting URL."),
		),
		mcp.WithString("body",
			mcp.Required(),
			mcp.MaxLength(500),
			mcp.Description("Full job description as PLAIN TEXT (max 500 characters). Required. Not Markdown or HTML — line breaks are kept, any markup is escaped and shown literally to readers. Summarise the source ad in prose; do not invent details it does not state."),
		),
		mcp.WithString("employmentType",
			mcp.Enum("FULL_TIME", "PART_TIME", "CONTRACTOR", "TEMPORARY", "INTERN"),
			mcp.Description("Employment type. Optional but recommended — it feeds the structured data search engines read. Take it from the source ad; do not guess."),
		),
		mcp.WithArray("applicantLocationRequirements",
			mcp.Description("Countries the role may hire from, e.g. ['Poland', 'Germany']. ONLY valid when workMode is 'remote' — sending it otherwise is rejected. Recommended for remote roles: without it, search engines will not surface the listing as remote. Take it from the source ad; do not guess."),
			mcp.WithStringItems(),
		),
	)

	// salary is required, but marked here (not via mcp.Required) to avoid
	// colliding with the salary object's own nested "required" list.
	tool.InputSchema.Required = append(tool.InputSchema.Required, "salary")

	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		apiKey := strings.TrimSpace(os.Getenv("JOBAPI_API_KEY"))
		if apiKey == "" {
			return mcp.NewToolResultError("JOBAPI_API_KEY is not set. Set it to your jobapi.in API key to post jobs. Read-only tools work without it."), nil
		}

		args := req.GetArguments()

		title, _ := args["title"].(string)
		description, _ := args["description"].(string)
		workMode, _ := args["workMode"].(string)
		applyURL, _ := args["applyUrl"].(string)

		requirements := req.GetStringSlice("requirements", nil)
		responsibilities := req.GetStringSlice("responsibilities", nil)

		salaryArg, ok := args["salary"].(map[string]any)
		if !ok {
			return mcp.NewToolResultError("salary is required (min, max, currency, period)"), nil
		}
		salary := client.Salary{
			Currency: asString(salaryArg["currency"]),
			Period:   asString(salaryArg["period"]),
			Min:      asInt(salaryArg["min"]),
			Max:      asInt(salaryArg["max"]),
		}

		body, _ := args["body"].(string)

		createReq := client.CreateJobRequest{
			Title:                         title,
			Description:                   description,
			Requirements:                  requirements,
			Responsibilities:              responsibilities,
			Salary:                        salary,
			WorkMode:                      workMode,
			Country:                       optionalString(args["country"]),
			City:                          optionalString(args["city"]),
			ApplyURL:                      applyURL,
			Body:                          body,
			EmploymentType:                optionalString(args["employmentType"]),
			ApplicantLocationRequirements: req.GetStringSlice("applicantLocationRequirements", nil),
		}

		job, problem, err := c.CreateJob(ctx, apiKey, createReq)
		if err != nil {
			return nil, err
		}
		if problem != nil {
			return mcp.NewToolResultError(fmt.Sprintf(
				"Job not posted (HTTP %d) — no credit was spent.\n%s: %s\nFix the offending field and try again.",
				problem.Status, problem.Title, problem.Detail,
			)), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf(
			"Job posted successfully — 1 credit spent.\n\n%s",
			formatJob(job),
		)), nil
	}

	return tool, handler
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

// asInt handles JSON numbers (always float64 after decoding) and the occasional
// int a host may pass.
func asInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	}
	return 0
}

// optionalString returns a pointer to a trimmed non-empty string, or nil.
func optionalString(v any) *string {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}
