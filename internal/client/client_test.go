package client_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
		Company:      "Enterploy",
		Limit:        10,
		Cursor:       "abc",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/jobs" {
		t.Errorf("path = %q, want /jobs", gotPath)
	}
	// url.Values.Encode sorts keys alphabetically: company, cursor, limit, req, s
	want := "company=Enterploy&cursor=abc&limit=10&req=Go%2CKubernetes&s=go"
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

func sampleCreateReq() client.CreateJobRequest {
	return client.CreateJobRequest{
		Title:            "Senior Go Engineer",
		Description:      "Build the jobapi platform",
		Requirements:     []string{"Go", "Kubernetes"},
		Responsibilities: []string{"Ship features"},
		Salary:           client.Salary{Min: 20000, Max: 30000, Currency: "PLN", Period: "monthly"},
		WorkMode:         "remote",
		ApplyURL:         "https://acme.com/apply",
		Body:             "We are hiring a senior engineer.",
	}
}

func TestCreateJobSuccess(t *testing.T) {
	var gotAuth, gotMethod, gotPath string
	var gotBody map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotMethod = r.Method
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &gotBody)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(client.Job{ID: "01HQNEW", Title: "Senior Go Engineer"})
	}))
	defer ts.Close()

	c := client.New(ts.URL)
	job, problem, err := c.CreateJob(t.Context(), "secret-key", sampleCreateReq())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if problem != nil {
		t.Fatalf("expected no problem, got %+v", problem)
	}
	if job == nil || job.ID != "01HQNEW" {
		t.Fatalf("expected created job 01HQNEW, got %v", job)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/jobs" {
		t.Errorf("path = %q, want /jobs", gotPath)
	}
	if gotAuth != "Bearer secret-key" {
		t.Errorf("auth = %q, want 'Bearer secret-key'", gotAuth)
	}
	// Company fields must never be sent — the server fills them from the key.
	if _, ok := gotBody["company"]; ok {
		t.Errorf("payload must not contain company field, got %v", gotBody)
	}
	// Optional nil pointers must be omitted, not sent as null.
	if _, ok := gotBody["country"]; ok {
		t.Errorf("payload must omit nil country, got %v", gotBody)
	}
	// body is required by the server, so it is always sent.
	if gotBody["body"] != "We are hiring a senior engineer." {
		t.Errorf("payload must carry body, got %v", gotBody["body"])
	}
	// The new posting fields are optional and must be omitted when unset,
	// not sent as null — the server 422s an empty ALR on a non-remote role.
	if _, ok := gotBody["employmentType"]; ok {
		t.Errorf("payload must omit unset employmentType, got %v", gotBody)
	}
	if _, ok := gotBody["applicantLocationRequirements"]; ok {
		t.Errorf("payload must omit unset applicantLocationRequirements, got %v", gotBody)
	}
	// Nested salary object shape.
	salary, ok := gotBody["salary"].(map[string]any)
	if !ok {
		t.Fatalf("salary must be a nested object, got %v", gotBody["salary"])
	}
	if salary["currency"] != "PLN" {
		t.Errorf("salary.currency = %v, want PLN", salary["currency"])
	}
	if _, ok := gotBody["applyUrl"]; !ok {
		t.Errorf("payload must contain applyUrl, got %v", gotBody)
	}
}

func TestCreateJobReturnsProblemDetailOn4xx(t *testing.T) {
	cases := []struct {
		name   string
		status int
	}{
		{"validation 400", http.StatusBadRequest},
		{"business rule 422", http.StatusUnprocessableEntity},
		{"unauthorized 401", http.StatusUnauthorized},
		{"no credits 402", http.StatusPaymentRequired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(tc.status)
				json.NewEncoder(w).Encode(client.ProblemDetail{
					Type:   "https://jobapi.in/problems/x",
					Title:  "Some Title",
					Detail: "some detail",
					Status: tc.status,
				})
			}))
			defer ts.Close()

			c := client.New(ts.URL)
			job, problem, err := c.CreateJob(t.Context(), "key", sampleCreateReq())
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if job != nil {
				t.Errorf("expected nil job on %d, got %v", tc.status, job)
			}
			if problem == nil {
				t.Fatalf("expected problem detail on %d, got nil", tc.status)
			}
			if problem.Status != tc.status {
				t.Errorf("problem.Status = %d, want %d", problem.Status, tc.status)
			}
			if problem.Detail != "some detail" {
				t.Errorf("problem.Detail = %q, want 'some detail'", problem.Detail)
			}
		})
	}
}

func TestCreateJobProblemStatusFallsBackToHTTPStatus(t *testing.T) {
	// Server returns a problem body without an explicit "status" field.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"title":"Validation Error","detail":"title is required"}`)
	}))
	defer ts.Close()

	c := client.New(ts.URL)
	_, problem, err := c.CreateJob(t.Context(), "key", sampleCreateReq())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if problem == nil || problem.Status != http.StatusBadRequest {
		t.Fatalf("expected problem with status 400, got %+v", problem)
	}
}

func TestCreateJobReturnsErrorOn5xx(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	c := client.New(ts.URL)
	job, problem, err := c.CreateJob(t.Context(), "key", sampleCreateReq())
	if err == nil {
		t.Fatal("expected transport-level error on 500")
	}
	if job != nil || problem != nil {
		t.Errorf("expected nil job and problem on 500, got job=%v problem=%v", job, problem)
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error should mention status 500, got %v", err)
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
