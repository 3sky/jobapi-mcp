package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

type Company struct {
	Name string  `json:"name"`
	URL  *string `json:"url"`
}

type Salary struct {
	Min      int    `json:"min"`
	Max      int    `json:"max"`
	Currency string `json:"currency"`
	Period   string `json:"period"`
}

type Job struct {
	ID                            string   `json:"id"`
	Company                       Company  `json:"company"`
	Title                         string   `json:"title"`
	Description                   string   `json:"description"`
	Requirements                  []string `json:"requirements"`
	Responsibilities              []string `json:"responsibilities"`
	Salary                        Salary   `json:"salary"`
	WorkMode                      string   `json:"workMode"`
	Country                       *string  `json:"country"`
	City                          *string  `json:"city"`
	Status                        string   `json:"status"`
	ExpiresAt                     string   `json:"expiresAt"`
	ExpiredAt                     *string  `json:"expiredAt"`
	CreatedAt                     string   `json:"createdAt"`
	ApplyURL                      *string  `json:"applyUrl"`
	Body                          *string  `json:"body"`
	EmploymentType                *string  `json:"employmentType"`
	ApplicantLocationRequirements []string `json:"applicantLocationRequirements"`
}

type Pagination struct {
	NextCursor *string `json:"nextCursor"`
	HasMore    bool    `json:"hasMore"`
}

type JobsResponse struct {
	Data       []Job      `json:"data"`
	Pagination Pagination `json:"pagination"`
}

type TechResponse struct {
	Data []string `json:"data"`
}

type SearchParams struct {
	Query        string
	Technologies []string
	Company      string
	Limit        int
	Cursor       string
}

func (c *Client) SearchJobs(ctx context.Context, p SearchParams) (*JobsResponse, error) {
	q := url.Values{}
	if p.Query != "" {
		q.Set("s", p.Query)
	}
	if len(p.Technologies) > 0 {
		q.Set("req", strings.Join(p.Technologies, ","))
	}
	if p.Company != "" {
		q.Set("company", p.Company)
	}
	if p.Limit > 0 {
		q.Set("limit", fmt.Sprintf("%d", p.Limit))
	}
	if p.Cursor != "" {
		q.Set("cursor", p.Cursor)
	}

	rawURL := c.baseURL + "/jobs"
	if len(q) > 0 {
		rawURL += "?" + q.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error: status %d", resp.StatusCode)
	}

	var result JobsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetJob(ctx context.Context, id string) (*Job, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/jobs/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error: status %d", resp.StatusCode)
	}

	var job Job
	if err := json.NewDecoder(resp.Body).Decode(&job); err != nil {
		return nil, err
	}
	return &job, nil
}

// CreateJobRequest is the body for POST /v1/jobs. Its JSON shape must match the
// server's createJobRequest exactly. Company fields are never sent — the server
// fills them from the API key.
type CreateJobRequest struct {
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	Requirements     []string `json:"requirements"`
	Responsibilities []string `json:"responsibilities"`
	Salary           Salary   `json:"salary"`
	WorkMode         string   `json:"workMode"`
	Country          *string  `json:"country,omitempty"`
	City             *string  `json:"city,omitempty"`
	ApplyURL         string   `json:"applyUrl"`
	Body             string   `json:"body"`
	EmploymentType   *string  `json:"employmentType,omitempty"`
	// ApplicantLocationRequirements is remote-only; the server 422s it otherwise.
	ApplicantLocationRequirements []string `json:"applicantLocationRequirements,omitempty"`
}

// ProblemDetail is the RFC 9457 error body the server returns on 4xx.
type ProblemDetail struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Status int    `json:"status"`
}

// CreateJob POSTs a job with Authorization: Bearer <apiKey>.
// It returns (*Job, nil, nil) on 201, (nil, *ProblemDetail, nil) on a handled
// 4xx, or (nil, nil, err) on a transport/decoding failure.
func (c *Client) CreateJob(ctx context.Context, apiKey string, jobReq CreateJobRequest) (*Job, *ProblemDetail, error) {
	body, err := json.Marshal(jobReq)
	if err != nil {
		return nil, nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/jobs", bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusCreated {
		var job Job
		if err := json.NewDecoder(resp.Body).Decode(&job); err != nil {
			return nil, nil, err
		}
		return &job, nil, nil
	}

	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		var pd ProblemDetail
		if err := json.NewDecoder(resp.Body).Decode(&pd); err != nil {
			return nil, nil, fmt.Errorf("API error: status %d (failed to parse problem details: %w)", resp.StatusCode, err)
		}
		if pd.Status == 0 {
			pd.Status = resp.StatusCode
		}
		return nil, &pd, nil
	}

	return nil, nil, fmt.Errorf("API error: status %d", resp.StatusCode)
}

func (c *Client) ListTechnologies(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/technologies", nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error: status %d", resp.StatusCode)
	}

	var result TechResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	sort.Strings(result.Data)
	return result.Data, nil
}
