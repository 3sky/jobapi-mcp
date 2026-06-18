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

func callGetJob(t *testing.T, c *client.Client, id string) (*mcp.CallToolResult, error) {
	t.Helper()
	_, handler := tools.GetJobTool(c)
	var req mcp.CallToolRequest
	req.Params.Arguments = map[string]any{"id": id}
	return handler(context.Background(), req)
}

func TestGetJobToolFound(t *testing.T) {
	applyURL := "https://acme.example.com/apply"
	body := "Full job description here."
	country := "Poland"
	city := "Warsaw"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.Job{
			ID:               "01HQ",
			Title:            "Senior Go Developer",
			Status:           "active",
			Description:      "Build cloud-native APIs",
			Responsibilities: []string{"Design microservices", "Code review"},
			Requirements:     []string{"Go", "Kubernetes"},
			Salary:           client.Salary{Min: 20000, Max: 28000, Currency: "PLN", Period: "monthly"},
			WorkMode:         "remote",
			Country:          &country,
			City:             &city,
			CreatedAt:        "2026-05-16T10:00:00Z",
			ExpiresAt:        "2026-06-15",
			ApplyURL:         &applyURL,
			Body:             &body,
			Company:          client.Company{Name: "Acme Corp"},
		})
	}))
	defer ts.Close()

	result, err := callGetJob(t, client.New(ts.URL), "01HQ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := extractText(t, result)

	checks := []string{
		"Senior Go Developer", "Acme Corp", "01HQ", "active",
		"20000", "28000", "PLN", "remote",
		"Warsaw", "Poland",
		"Design microservices", "Code review",
		"Go, Kubernetes",
		applyURL, body,
	}
	for _, want := range checks {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
}

func TestGetJobToolNotFound(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	result, err := callGetJob(t, client.New(ts.URL), "MISSING")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := extractText(t, result)
	if !strings.Contains(text, "MISSING") || !strings.Contains(text, "not found") {
		t.Errorf("expected not-found message for MISSING, got:\n%s", text)
	}
}

func TestGetJobToolMissingID(t *testing.T) {
	_, handler := tools.GetJobTool(nil)
	var req mcp.CallToolRequest
	req.Params.Arguments = map[string]any{}
	_, err := handler(context.Background(), req)
	if err == nil {
		t.Error("expected error when id is empty, got nil")
	}
}
