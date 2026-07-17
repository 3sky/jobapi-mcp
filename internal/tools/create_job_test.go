package tools_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/3sky/jobapi-mcp/internal/client"
	"github.com/3sky/jobapi-mcp/internal/tools"
	"github.com/mark3labs/mcp-go/mcp"
)

type mockCreator struct {
	gotAPIKey string
	gotReq    client.CreateJobRequest
	job       *client.Job
	problem   *client.ProblemDetail
	err       error
	called    bool
}

func (m *mockCreator) CreateJob(ctx context.Context, apiKey string, req client.CreateJobRequest) (*client.Job, *client.ProblemDetail, error) {
	m.called = true
	m.gotAPIKey = apiKey
	m.gotReq = req
	return m.job, m.problem, m.err
}

func validCreateArgs() map[string]any {
	return map[string]any{
		"title":            "Senior Go Engineer",
		"description":      "Build the platform",
		"requirements":     []any{"Go", "Kubernetes"},
		"responsibilities": []any{"Ship features"},
		"salary": map[string]any{
			"min":      float64(20000),
			"max":      float64(30000),
			"currency": "PLN",
			"period":   "monthly",
		},
		"workMode": "remote",
		"applyUrl": "https://acme.com/apply",
		"body":     "We are hiring a senior engineer.",
	}
}

func callCreateJob(t *testing.T, m *mockCreator, args map[string]any) (*mcp.CallToolResult, error) {
	t.Helper()
	_, handler := tools.CreateJobTool(m)
	var req mcp.CallToolRequest
	req.Params.Arguments = args
	return handler(context.Background(), req)
}

func TestCreateJobSchemaEncodesConstraints(t *testing.T) {
	tool, _ := tools.CreateJobTool(&mockCreator{})
	raw, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	schema := string(raw)

	// Salary is a nested object whose four fields are all required.
	for _, want := range []string{
		`"salary"`, `"min"`, `"max"`, `"currency"`, `"period"`,
		"PLN", "EUR", "USD", "GBP", "monthly", "yearly",
		"remote", "hybrid", "onsite",
	} {
		if !strings.Contains(schema, want) {
			t.Errorf("schema missing %q:\n%s", want, schema)
		}
	}

	// Company fields must never appear in the input contract.
	for _, bad := range []string{`"company"`, `"companyName"`, `"companyUrl"`} {
		if strings.Contains(schema, bad) {
			t.Errorf("schema must not contain %q:\n%s", bad, schema)
		}
	}

	// Top-level required fields.
	var parsed struct {
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	wantRequired := map[string]bool{
		"title": true, "description": true, "requirements": true,
		"responsibilities": true, "salary": true, "workMode": true, "applyUrl": true,
	}
	for _, r := range parsed.Required {
		delete(wantRequired, r)
	}
	if len(wantRequired) != 0 {
		t.Errorf("schema missing required fields: %v (required=%v)", wantRequired, parsed.Required)
	}
}

func TestCreateJobAnnotationsAreDestructive(t *testing.T) {
	tool, _ := tools.CreateJobTool(&mockCreator{})
	a := tool.Annotations
	if a.ReadOnlyHint == nil || *a.ReadOnlyHint {
		t.Errorf("create_job must be readOnlyHint=false, got %v", a.ReadOnlyHint)
	}
	if a.DestructiveHint == nil || !*a.DestructiveHint {
		t.Errorf("create_job must be destructiveHint=true, got %v", a.DestructiveHint)
	}
}

func TestCreateJobMissingKeyReturnsError(t *testing.T) {
	t.Setenv("JOBAPI_API_KEY", "")

	m := &mockCreator{}
	result, err := callCreateJob(t, m, validCreateArgs())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Errorf("expected an error result when key is unset")
	}
	if m.called {
		t.Errorf("client must not be called when JOBAPI_API_KEY is unset")
	}
	text := extractText(t, result)
	if !strings.Contains(text, "JOBAPI_API_KEY") {
		t.Errorf("error should mention JOBAPI_API_KEY, got: %s", text)
	}
}

func TestCreateJobSuccess(t *testing.T) {
	t.Setenv("JOBAPI_API_KEY", "secret-key")

	m := &mockCreator{job: &client.Job{ID: "01HQNEW", Title: "Senior Go Engineer", Company: client.Company{Name: "Acme"}}}
	result, err := callCreateJob(t, m, validCreateArgs())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected error result: %s", extractText(t, result))
	}
	if m.gotAPIKey != "secret-key" {
		t.Errorf("apiKey = %q, want secret-key", m.gotAPIKey)
	}
	// Arguments mapped into the request correctly.
	if m.gotReq.Title != "Senior Go Engineer" {
		t.Errorf("title = %q", m.gotReq.Title)
	}
	if m.gotReq.Salary.Min != 20000 || m.gotReq.Salary.Max != 30000 {
		t.Errorf("salary = %+v, want min 20000 max 30000", m.gotReq.Salary)
	}
	if m.gotReq.Salary.Currency != "PLN" || m.gotReq.Salary.Period != "monthly" {
		t.Errorf("salary currency/period = %+v", m.gotReq.Salary)
	}
	if len(m.gotReq.Requirements) != 2 {
		t.Errorf("requirements = %v, want 2 items", m.gotReq.Requirements)
	}
	// Optional unset fields stay nil.
	if m.gotReq.Country != nil || m.gotReq.City != nil {
		t.Errorf("expected nil country/city, got %v %v", m.gotReq.Country, m.gotReq.City)
	}
	if m.gotReq.EmploymentType != nil || m.gotReq.ApplicantLocationRequirements != nil {
		t.Errorf("expected nil employmentType/ALR, got %v %v",
			m.gotReq.EmploymentType, m.gotReq.ApplicantLocationRequirements)
	}
	text := extractText(t, result)
	if !strings.Contains(text, "01HQNEW") || !strings.Contains(text, "credit spent") {
		t.Errorf("success output missing job id or credit note: %s", text)
	}
}

func TestCreateJobPassesOptionalFields(t *testing.T) {
	t.Setenv("JOBAPI_API_KEY", "k")

	args := validCreateArgs()
	args["workMode"] = "onsite"
	args["country"] = "Poland"
	args["city"] = "Warsaw"
	args["body"] = "A longer description."

	m := &mockCreator{job: &client.Job{ID: "01HQ"}}
	if _, err := callCreateJob(t, m, args); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.gotReq.Country == nil || *m.gotReq.Country != "Poland" {
		t.Errorf("country = %v, want Poland", m.gotReq.Country)
	}
	if m.gotReq.City == nil || *m.gotReq.City != "Warsaw" {
		t.Errorf("city = %v, want Warsaw", m.gotReq.City)
	}
	if m.gotReq.Body != "A longer description." {
		t.Errorf("body = %v", m.gotReq.Body)
	}
}

func TestCreateJobPassesJobPostingFields(t *testing.T) {
	t.Setenv("JOBAPI_API_KEY", "k")

	args := validCreateArgs()
	args["employmentType"] = "CONTRACTOR"
	args["applicantLocationRequirements"] = []any{"Poland", "Germany"}

	m := &mockCreator{job: &client.Job{ID: "01HQ"}}
	if _, err := callCreateJob(t, m, args); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.gotReq.EmploymentType == nil || *m.gotReq.EmploymentType != "CONTRACTOR" {
		t.Errorf("employmentType = %v, want CONTRACTOR", m.gotReq.EmploymentType)
	}
	alr := m.gotReq.ApplicantLocationRequirements
	if len(alr) != 2 || alr[0] != "Poland" || alr[1] != "Germany" {
		t.Errorf("applicantLocationRequirements = %v, want [Poland Germany]", alr)
	}
}

func TestCreateJobPassesThroughProblemDetail(t *testing.T) {
	t.Setenv("JOBAPI_API_KEY", "k")

	m := &mockCreator{problem: &client.ProblemDetail{
		Status: 422,
		Title:  "Business Rule Violation",
		Detail: "Unsupported technology: 'Cobol'",
	}}
	result, err := callCreateJob(t, m, validCreateArgs())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Errorf("expected error result for a problem detail")
	}
	text := extractText(t, result)
	for _, want := range []string{"422", "Business Rule Violation", "Unsupported technology: 'Cobol'", "no credit"} {
		if !strings.Contains(text, want) {
			t.Errorf("problem passthrough missing %q, got: %s", want, text)
		}
	}
}

func TestCreateJobMissingSalary(t *testing.T) {
	t.Setenv("JOBAPI_API_KEY", "k")

	args := validCreateArgs()
	delete(args, "salary")

	m := &mockCreator{}
	result, err := callCreateJob(t, m, args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Errorf("expected error result when salary is absent")
	}
	if m.called {
		t.Errorf("client must not be called without salary")
	}
}
