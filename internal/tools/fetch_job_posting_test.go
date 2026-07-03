package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

// allowLoopback lets a test point the fetcher at a loopback httptest server by
// disabling the private-host guard, restoring it when the test ends.
func allowLoopback(t *testing.T) {
	t.Helper()
	prev := blockPrivateHost
	blockPrivateHost = func(string) bool { return false }
	t.Cleanup(func() { blockPrivateHost = prev })
}

func fetchText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if result == nil || len(result.Content) == 0 {
		t.Fatal("result has no content")
	}
	tc, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] is %T, want mcp.TextContent", result.Content[0])
	}
	return tc.Text
}

func doFetch(t *testing.T, url string) (*mcp.CallToolResult, error) {
	t.Helper()
	_, handler := FetchJobPostingTool()
	var req mcp.CallToolRequest
	req.Params.Arguments = map[string]any{"url": url}
	return handler(context.Background(), req)
}

func TestFetchStripsTagsScriptStyle(t *testing.T) {
	allowLoopback(t)

	const page = `<!DOCTYPE html>
<html>
<head>
  <style>body { color: red; }</style>
  <script>console.log("tracking pixel");</script>
  <title>Ignore me title</title>
</head>
<body>
  <h1>Senior Go Engineer</h1>
  <p>We need someone who knows <b>Kubernetes</b> and Go.</p>
  <script>var secret = "should-not-appear";</script>
  <div>Salary: 20000 PLN monthly</div>
</body>
</html>`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(page))
	}))
	defer ts.Close()

	result, err := doFetch(t, ts.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected error result: %s", fetchText(t, result))
	}
	text := fetchText(t, result)

	for _, want := range []string{"Senior Go Engineer", "Kubernetes", "Salary: 20000 PLN monthly"} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
	for _, bad := range []string{"console.log", "tracking pixel", "should-not-appear", "color: red", "<h1>", "<b>", "<script"} {
		if strings.Contains(text, bad) {
			t.Errorf("output should not contain %q:\n%s", bad, text)
		}
	}
}

func TestFetchCollapsesWhitespace(t *testing.T) {
	allowLoopback(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<p>hello</p>\n\n\n   <p>world</p>"))
	}))
	defer ts.Close()

	result, err := doFetch(t, ts.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := fetchText(t, result)
	if text != "hello world" {
		t.Errorf("whitespace not collapsed: %q", text)
	}
}

func TestFetchSizeCapEnforced(t *testing.T) {
	allowLoopback(t)

	// The server tries to send ~1 MB of visible text; the reader caps raw HTML
	// at maxFetchBytes, so the extracted text must stay under that bound.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<body>"))
		chunk := strings.Repeat("spam ", 1024) // 5 KB
		for i := 0; i < 200; i++ {             // ~1 MB total
			w.Write([]byte(chunk))
		}
		w.Write([]byte("</body>"))
	}))
	defer ts.Close()

	result, err := doFetch(t, ts.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := fetchText(t, result)
	if len(text) == 0 {
		t.Fatal("expected some text")
	}
	if len(text) > maxFetchBytes {
		t.Errorf("text length %d exceeds cap %d — size cap not enforced", len(text), maxFetchBytes)
	}
}

func TestFetchRejectsNonHTTPScheme(t *testing.T) {
	result, err := doFetch(t, "ftp://example.com/file")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Errorf("expected error result for non-http scheme")
	}
}

func TestFetchRejectsPrivateHost(t *testing.T) {
	// Uses the real guard (no allowLoopback).
	for _, host := range []string{
		"http://localhost:8080/x",
		"http://127.0.0.1/x",
		"http://192.168.1.10/x",
		"http://10.0.0.5/x",
		"http://169.254.1.1/x",
	} {
		result, err := doFetch(t, host)
		if err != nil {
			t.Fatalf("unexpected error for %s: %v", host, err)
		}
		if !result.IsError {
			t.Errorf("expected error result for private host %s", host)
		}
	}
}

func TestFetchBlocksRedirectToPrivateHost(t *testing.T) {
	// Allow the loopback test server itself, but treat "evil.internal" as private
	// so we exercise the redirect guard specifically.
	prev := blockPrivateHost
	blockPrivateHost = func(host string) bool { return host == "evil.internal" }
	t.Cleanup(func() { blockPrivateHost = prev })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://evil.internal/metadata", http.StatusFound)
	}))
	defer ts.Close()

	result, err := doFetch(t, ts.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Errorf("expected error result when redirect targets a private host, got: %s", fetchText(t, result))
	}
}

func TestFetchEmptyURL(t *testing.T) {
	result, err := doFetch(t, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Errorf("expected error result for empty url")
	}
}

func TestFetchNon200(t *testing.T) {
	allowLoopback(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	result, err := doFetch(t, ts.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Errorf("expected error result for HTTP 404")
	}
}

func TestFetchAnnotationsAreReadOnlyNotDestructive(t *testing.T) {
	tool, _ := FetchJobPostingTool()
	a := tool.Annotations
	if a.ReadOnlyHint == nil || !*a.ReadOnlyHint {
		t.Errorf("fetch_job_posting must be readOnlyHint=true, got %v", a.ReadOnlyHint)
	}
	// mcp-go defaults destructiveHint to true; a read-only tool must not inherit that.
	if a.DestructiveHint == nil || *a.DestructiveHint {
		t.Errorf("fetch_job_posting must be destructiveHint=false, got %v", a.DestructiveHint)
	}
}

func TestIsPrivateHost(t *testing.T) {
	private := []string{"localhost", "127.0.0.1", "10.1.2.3", "192.168.0.1", "172.16.5.5", "169.254.1.1", "::1", "", "0.0.0.0"}
	for _, h := range private {
		if !isPrivateHost(h) {
			t.Errorf("isPrivateHost(%q) = false, want true", h)
		}
	}
	public := []string{"jobapi.in", "acme.com", "8.8.8.8", "example.org"}
	for _, h := range public {
		if isPrivateHost(h) {
			t.Errorf("isPrivateHost(%q) = true, want false", h)
		}
	}
}
