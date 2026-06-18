package tools_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3sky/jobapi-mcp/internal/client"
	"github.com/3sky/jobapi-mcp/internal/tools"
	"github.com/mark3labs/mcp-go/mcp"
)

func callSearchJobs(t *testing.T, c *client.Client, args map[string]any) (*mcp.CallToolResult, error) {
	t.Helper()
	_, handler := tools.SearchJobsTool(c)
	var req mcp.CallToolRequest
	req.Params.Arguments = args
	return handler(context.Background(), req)
}

func TestSearchJobsToolNoFilterPassesCursor(t *testing.T) {
	callCount := 0
	var gotCursor string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		gotCursor = r.URL.Query().Get("cursor")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.JobsResponse{
			Data: []client.Job{{
				ID:       "01HQ",
				Title:    "Go Dev",
				WorkMode: "remote",
				Salary:   client.Salary{Min: 10000, Max: 20000, Currency: "PLN", Period: "monthly"},
			}},
			Pagination: client.Pagination{HasMore: false},
		})
	}))
	defer ts.Close()

	result, err := callSearchJobs(t, client.New(ts.URL), map[string]any{
		"cursor": "mycursor",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if callCount != 1 {
		t.Errorf("callCount = %d, want 1 (cursor mode must not paginate)", callCount)
	}
	if gotCursor != "mycursor" {
		t.Errorf("cursor forwarded = %q, want %q", gotCursor, "mycursor")
	}
	if result == nil {
		t.Fatal("result is nil")
	}
}

func TestSearchJobsToolNoFilterReturnsNextCursor(t *testing.T) {
	next := "nextpage"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.JobsResponse{
			Data: []client.Job{{ID: "01HQ", Title: "Go Dev", WorkMode: "remote",
				Salary: client.Salary{Currency: "PLN", Period: "monthly"}}},
			Pagination: client.Pagination{HasMore: true, NextCursor: &next},
		})
	}))
	defer ts.Close()

	result, err := callSearchJobs(t, client.New(ts.URL), map[string]any{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := extractText(t, result)
	if !strings.Contains(text, "nextpage") {
		t.Errorf("result should contain next cursor, got:\n%s", text)
	}
}

func TestSearchJobsToolClientSideFilterFetchesAllPages(t *testing.T) {
	pageCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageCount++
		w.Header().Set("Content-Type", "application/json")

		jobs := make([]client.Job, 100)
		for i := range jobs {
			jobs[i] = client.Job{
				ID:       fmt.Sprintf("job%d-%d", pageCount, i),
				Title:    "Go Dev",
				WorkMode: "remote",
				Salary:   client.Salary{Min: 25000, Max: 30000, Currency: "PLN", Period: "monthly"},
			}
		}

		var resp client.JobsResponse
		resp.Data = jobs
		if pageCount < 2 {
			next := "cursor2"
			resp.Pagination = client.Pagination{HasMore: true, NextCursor: &next}
		} else {
			resp.Pagination = client.Pagination{HasMore: false}
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	result, err := callSearchJobs(t, client.New(ts.URL), map[string]any{
		"work_mode":  "remote",
		"salary_min": float64(20000),
		"currency":   "PLN",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pageCount != 2 {
		t.Errorf("pageCount = %d, want 2 (should paginate through all results)", pageCount)
	}
	text := extractText(t, result)
	if !strings.Contains(text, "client-side") {
		t.Errorf("result should contain client-side note, got:\n%s", text)
	}
}

func TestSearchJobsToolClientSideHardCap(t *testing.T) {
	pageCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageCount++
		w.Header().Set("Content-Type", "application/json")

		jobs := make([]client.Job, 100)
		for i := range jobs {
			jobs[i] = client.Job{
				ID:       fmt.Sprintf("job%d-%d", pageCount, i),
				Title:    "Go Dev",
				WorkMode: "remote",
				Salary:   client.Salary{Min: 5000, Max: 10000, Currency: "PLN", Period: "monthly"},
			}
		}

		next := fmt.Sprintf("cursor%d", pageCount+1)
		json.NewEncoder(w).Encode(client.JobsResponse{
			Data:       jobs,
			Pagination: client.Pagination{HasMore: true, NextCursor: &next},
		})
	}))
	defer ts.Close()

	// salary_min filter triggers client-side path; server always returns more pages
	result, err := callSearchJobs(t, client.New(ts.URL), map[string]any{
		"work_mode": "remote",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 500 cap / 100 per page = 5 pages max
	if pageCount > 5 {
		t.Errorf("pageCount = %d, should stop at hard cap of 500 jobs (5 pages × 100)", pageCount)
	}
	_ = result
}

func TestSearchJobsToolClientSideFiltersApplied(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.JobsResponse{
			Data: []client.Job{
				{ID: "A", Title: "Go Dev", WorkMode: "remote", Salary: client.Salary{Min: 25000, Max: 30000, Currency: "PLN", Period: "monthly"}},
				{ID: "B", Title: "Java Dev", WorkMode: "onsite", Salary: client.Salary{Min: 25000, Max: 30000, Currency: "PLN", Period: "monthly"}},
				{ID: "C", Title: "PM", WorkMode: "remote", Salary: client.Salary{Min: 5000, Max: 10000, Currency: "PLN", Period: "monthly"}},
			},
			Pagination: client.Pagination{HasMore: false},
		})
	}))
	defer ts.Close()

	result, err := callSearchJobs(t, client.New(ts.URL), map[string]any{
		"work_mode":  "remote",
		"salary_min": float64(20000),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := extractText(t, result)
	if !strings.Contains(text, "Job A") && !strings.Contains(text, "Go Dev") {
		t.Errorf("expected job A (remote, 25k) in results, got:\n%s", text)
	}
	if strings.Contains(text, "Java Dev") {
		t.Errorf("job B (onsite) should be filtered out, got:\n%s", text)
	}
	if strings.Contains(text, "PM") {
		t.Errorf("job C (salary too low) should be filtered out, got:\n%s", text)
	}
}

func TestSearchJobsToolTechnologiesForwarded(t *testing.T) {
	var gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.JobsResponse{
			Data: []client.Job{{ID: "01HQ", Title: "Go Dev", WorkMode: "remote",
				Salary: client.Salary{Currency: "PLN", Period: "monthly"}}},
			Pagination: client.Pagination{HasMore: false},
		})
	}))
	defer ts.Close()

	// Pass technologies as []interface{} to simulate the JSON-decoded production path.
	// In real MCP dispatch, json.Unmarshal always produces []interface{}, not []string.
	result, err := callSearchJobs(t, client.New(ts.URL), map[string]any{
		"technologies": []any{"Go", "Kubernetes"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(gotQuery, "req=Go") {
		t.Errorf("technologies not forwarded to API, got query: %q", gotQuery)
	}
	_ = result
}

func TestSearchJobsToolNoResults(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.JobsResponse{
			Data:       []client.Job{},
			Pagination: client.Pagination{HasMore: false},
		})
	}))
	defer ts.Close()

	result, err := callSearchJobs(t, client.New(ts.URL), map[string]any{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := extractText(t, result)
	if !strings.Contains(text, "No active job") {
		t.Errorf("expected empty-state message, got:\n%s", text)
	}
}

func extractText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if result == nil {
		t.Fatal("result is nil")
	}
	if len(result.Content) == 0 {
		t.Fatal("result has no content")
	}
	tc, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] is %T, want mcp.TextContent", result.Content[0])
	}
	return tc.Text
}
