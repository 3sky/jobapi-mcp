package client_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/3sky/jobapi-mcp/internal/client"
)

func TestSearchJobsBuildsQueryString(t *testing.T) {
	var gotPath, gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.JobsResponse{
			Data:       []client.Job{{ID: "01HQ", Title: "Go Dev"}},
			Pagination: client.Pagination{HasMore: false},
		})
	}))
	defer ts.Close()

	c := client.New(ts.URL)
	resp, err := c.SearchJobs(t.Context(), client.SearchParams{
		Query:        "go",
		Technologies: []string{"Go", "Kubernetes"},
		Limit:        10,
		Cursor:       "abc",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/jobs" {
		t.Errorf("path = %q, want /jobs", gotPath)
	}
	// url.Values.Encode sorts keys alphabetically: cursor, limit, req, s
	want := "cursor=abc&limit=10&req=Go%2CKubernetes&s=go"
	if gotQuery != want {
		t.Errorf("query = %q, want %q", gotQuery, want)
	}
	if len(resp.Data) != 1 {
		t.Errorf("data len = %d, want 1", len(resp.Data))
	}
}

func TestSearchJobsOmitsEmptyParams(t *testing.T) {
	var gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.JobsResponse{})
	}))
	defer ts.Close()

	c := client.New(ts.URL)
	c.SearchJobs(t.Context(), client.SearchParams{Limit: 20})

	if gotQuery != "limit=20" {
		t.Errorf("query = %q, want %q", gotQuery, "limit=20")
	}
}

func TestGetJobReturnsNilOn404(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	c := client.New(ts.URL)
	job, err := c.GetJob(t.Context(), "notexist")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if job != nil {
		t.Errorf("expected nil job on 404, got %+v", job)
	}
}

func TestGetJobReturnsJob(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.Job{ID: "01HQ", Title: "Go Dev"})
	}))
	defer ts.Close()

	c := client.New(ts.URL)
	job, err := c.GetJob(t.Context(), "01HQ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if job == nil || job.ID != "01HQ" {
		t.Errorf("expected job with ID 01HQ, got %v", job)
	}
}

func TestListTechnologiesReturnsSortedSlice(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(client.TechResponse{
			Data: []string{"Kubernetes", "Go", "AWS", "Docker"},
		})
	}))
	defer ts.Close()

	c := client.New(ts.URL)
	techs, err := c.ListTechnologies(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(techs) != 4 {
		t.Fatalf("len = %d, want 4", len(techs))
	}
	expected := []string{"AWS", "Docker", "Go", "Kubernetes"}
	for i, want := range expected {
		if techs[i] != want {
			t.Errorf("techs[%d] = %q, want %q", i, techs[i], want)
		}
	}
}
