package tools_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3sky/jobapi-mcp/internal/client"
	"github.com/3sky/jobapi-mcp/internal/tools"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestListTechnologiesToolSortedWithCount(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.TechResponse{
			Data: []string{"Kubernetes", "Go", "AWS", "Docker", "Python", "React", "Node.js", "PostgreSQL"},
		})
	}))
	defer ts.Close()

	_, handler := tools.ListTechnologiesTool(client.New(ts.URL))
	var req mcp.CallToolRequest
	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	text := extractText(t, result)

	if !strings.Contains(text, "(8)") {
		t.Errorf("output should contain count (8), got:\n%s", text)
	}
	// AWS should appear before Go alphabetically
	awsIdx := strings.Index(text, "AWS")
	goIdx := strings.Index(text, "Go")
	if awsIdx == -1 || goIdx == -1 || awsIdx > goIdx {
		t.Errorf("technologies not sorted alphabetically (AWS before Go), got:\n%s", text)
	}
	if !strings.Contains(text, "search_jobs") {
		t.Errorf("output should mention search_jobs usage hint, got:\n%s", text)
	}
}

func TestListTechnologiesToolEmpty(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.TechResponse{Data: []string{}})
	}))
	defer ts.Close()

	_, handler := tools.ListTechnologiesTool(client.New(ts.URL))
	var req mcp.CallToolRequest
	result, err := handler(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := extractText(t, result)
	if !strings.Contains(text, "(0)") {
		t.Errorf("should show count 0, got:\n%s", text)
	}
}
