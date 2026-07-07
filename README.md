# jobapi-mcp

MCP server for [jobapi.in](https://jobapi.in) — exposes IT job listings to AI assistants (Claude, Cursor, Cline, etc.) via the [Model Context Protocol](https://modelcontextprotocol.io).

## Tools

| Tool | Description |
|------|-------------|
| `search_jobs` | Search listings by keyword, tech stack, work mode, salary, currency |
| `get_job` | Get full details for a specific job by ID |
| `list_technologies` | List all available technology filter tags |
| `fetch_job_posting` | Fetch a URL and return its readable text (HTML/script/style stripped) |
| `create_job` | Post a new job listing (requires `JOBAPI_API_KEY`, spends 1 credit) |

The read-only tools work with no configuration. `create_job` is the only tool
that writes and the only one that needs an API key — see
[Posting jobs](#posting-jobs).

## Install

**One-liner (Linux / macOS):**
```bash
curl -fsSL https://jobapi.in/install.sh | sh
```

**Go install:**
```bash
go install github.com/3sky/jobapi-mcp/cmd/jobapi-mcp@latest
```

**Manual:** download a pre-built binary from [GitHub Releases](https://github.com/3sky/jobapi-mcp/releases/latest).

> **Homebrew** (`brew install 3sky/tap/jobapi-mcp`) is coming soon.

## Verifying releases

`checksums.txt` is signed with [Sigstore Cosign](https://docs.sigstore.dev/)
using keyless OIDC — no public key to manage. Each release attaches
`checksums.txt`, `checksums.txt.sig` (signature), and `checksums.txt.pem`
(signing certificate).

```bash
VERSION=v0.1.0   # the release tag you downloaded

base="https://github.com/3sky/jobapi-mcp/releases/download/${VERSION}"
curl -fsSLO "${base}/checksums.txt"
curl -fsSLO "${base}/checksums.txt.sig"
curl -fsSLO "${base}/checksums.txt.pem"

cosign verify-blob \
  --certificate checksums.txt.pem \
  --signature checksums.txt.sig \
  --certificate-identity "https://github.com/3sky/jobapi-mcp/.github/workflows/release.yml@refs/tags/${VERSION}" \
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com" \
  checksums.txt

# Then check your archive against the verified checksums:
sha256sum --check --ignore-missing checksums.txt
```

Each archive also ships a matching CycloneDX SBOM
(`jobapi-mcp_<os>_<arch>.tar.gz.sbom.json`) listing its dependencies. Every tag
is additionally scanned with [Grype](https://github.com/anchore/grype); a release
is blocked if any dependency has a HIGH-or-worse CVE. Inspect an SBOM with:

```bash
grype sbom:./jobapi-mcp_linux_amd64.tar.gz.sbom.json
```

## Configuration

### Claude Desktop

`~/Library/Application Support/Claude/claude_desktop_config.json`
```json
{
  "mcpServers": {
    "jobapi": {
      "command": "jobapi-mcp",
      "env": { "JOBAPI_API_KEY": "your-key-from-jobapi.in" }
    }
  }
}
```

`JOBAPI_API_KEY` is only needed to **post** jobs. Omit it entirely to use the
read-only tools (`search_jobs`, `get_job`, `list_technologies`, `fetch_job_posting`).

### Claude Code

```bash
claude mcp add jobapi --env JOBAPI_API_KEY=your-key-from-jobapi.in -- jobapi-mcp
```

### Cursor / VS Code (Cline)

```json
{
  "mcpServers": {
    "jobapi": {
      "command": "/usr/local/bin/jobapi-mcp"
    }
  }
}
```

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--api-url <url>` | `https://jobapi.in/v1` | Override the API base URL |
| `--staging` | off | Use `https://staging.jobapi.in/v1` (ignored if `--api-url` is also set) |
| `--version` | — | Print version and exit |

## Posting jobs

Post a listing straight from an existing job ad. The assistant fetches the page,
drafts a listing in the jobapi.in schema, shows it to you for review, and only
posts it once you approve — spending exactly one credit on a successful post.

1. Set `JOBAPI_API_KEY` in the server's `env` (see [Configuration](#configuration)).
   Get a key and credits from [jobapi.in](https://jobapi.in).
2. Ask the assistant to post a job from a URL:

   ```
   Post this job: https://acme.com/careers/senior-go
   ```

3. Review the draft the assistant presents. Company name and URL come from your
   API key — you're never asked for them. If the source ad has no salary, the
   assistant asks you for a range (salary is mandatory and never guessed).
4. Approve the `create_job` tool call. The full payload is shown in your host's
   approval dialog; a credit is spent only after you approve.

Validation is free: if the server rejects a field (e.g. an unknown technology
tag), the assistant sees the reason, fixes it, and retries at no cost until the
post succeeds.

## Example prompts

```
Find me remote Go developer jobs with minimum 20k PLN salary
What Go jobs are available?
Give me details on job 01HQ...
What technologies can I filter by?
Show me hybrid TypeScript jobs in Warsaw paying at least 15000 PLN
Post this job: https://acme.com/careers/senior-go
```

## Development

```bash
go test ./...
go build ./cmd/jobapi-mcp
```

### Local / staging API

```json
{
  "mcpServers": {
    "jobapi": {
      "command": "jobapi-mcp",
      "args": ["--staging"]
    }
  }
}
```

Or point at a local server:
```json
{
  "mcpServers": {
    "jobapi": {
      "command": "jobapi-mcp",
      "args": ["--api-url", "http://localhost:8080/v1"]
    }
  }
}
```
