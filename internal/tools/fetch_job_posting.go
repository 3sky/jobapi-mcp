package tools

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"golang.org/x/net/html"
)

// maxFetchBytes caps how much of a fetched page we read into memory.
const maxFetchBytes = 512 * 1024

// blockPrivateHost guards against fetching internal hosts. It is a package var so
// tests can point the fetcher at a loopback httptest server.
var blockPrivateHost = isPrivateHost

var fetchClient = &http.Client{
	Timeout: 10 * time.Second,
	// Re-validate every redirect hop so a public URL can't bounce us onto a
	// private/loopback/metadata host (a redirect-based SSRF).
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		if blockPrivateHost(req.URL.Hostname()) {
			return fmt.Errorf("refusing to follow redirect to a private, loopback, or link-local host")
		}
		return nil
	},
}

func FetchJobPostingTool() (mcp.Tool, func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)) {
	tool := mcp.NewTool("fetch_job_posting",
		mcp.WithDescription("Fetch a job-posting URL and return its readable plain text (HTML tags, scripts, and styles stripped). Use this to read an existing job ad before drafting a create_job payload."),
		mcp.WithReadOnlyHintAnnotation(true),
		// destructiveHint defaults to true in the MCP spec; override it so this
		// read-only fetch isn't flagged destructive. It does reach arbitrary
		// external hosts, so openWorldHint stays true.
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithString("url",
			mcp.Required(),
			mcp.Description("The URL of the job posting to fetch, e.g. 'https://acme.com/careers/senior-go'"),
		),
	)

	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		rawURL, _ := req.GetArguments()["url"].(string)
		rawURL = strings.TrimSpace(rawURL)
		if rawURL == "" {
			return mcp.NewToolResultError("url is required"), nil
		}

		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return mcp.NewToolResultError("url must be a valid http or https URL"), nil
		}
		if blockPrivateHost(u.Hostname()) {
			return mcp.NewToolResultError("refusing to fetch a private, loopback, or link-local host"), nil
		}

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("User-Agent", "jobapi-mcp/1.0 (+https://jobapi.in)")

		resp, err := fetchClient.Do(httpReq)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("failed to fetch URL: %v", err)), nil
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return mcp.NewToolResultError(fmt.Sprintf("failed to fetch URL: HTTP %d", resp.StatusCode)), nil
		}

		limited := io.LimitReader(resp.Body, maxFetchBytes)
		text := htmlToText(limited)
		if text == "" {
			return mcp.NewToolResultText("(page contained no readable text)"), nil
		}

		return mcp.NewToolResultText(text), nil
	}

	return tool, handler
}

// htmlToText tokenizes HTML and returns readable text, dropping the contents of
// <script> and <style> elements and collapsing runs of whitespace.
func htmlToText(r io.Reader) string {
	z := html.NewTokenizer(r)
	var sb strings.Builder
	skipDepth := 0 // >0 while inside a <script>/<style> subtree

	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			// EOF or a read error (e.g. the size cap cutting a tag mid-stream).
			// Either way, return the readable text gathered so far.
			return collapseWhitespace(sb.String())
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if tag == "script" || tag == "style" {
				if tt == html.StartTagToken {
					skipDepth++
				}
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if (tag == "script" || tag == "style") && skipDepth > 0 {
				skipDepth--
			}
		case html.TextToken:
			if skipDepth == 0 {
				sb.Write(z.Text())
				sb.WriteByte(' ')
			}
		}
	}
}

// collapseWhitespace trims and collapses all runs of whitespace to a single space.
func collapseWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// isPrivateHost reports whether the host is loopback, private, link-local, or an
// obvious internal name — a light SSRF guard for a tool that runs on the user's
// own machine.
func isPrivateHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
	}
	return false
}
