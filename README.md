# jobapi-mcp

MCP server for [jobapi.in](https://jobapi.in) — exposes IT job listings to AI assistants (Claude, Cursor, Cline, etc.) via the [Model Context Protocol](https://modelcontextprotocol.io).

## Tools

| Tool | Description |
|------|-------------|
| `search_jobs` | Search listings by keyword, tech stack, work mode, salary, currency |
| `get_job` | Get full details for a specific job by ID |
| `list_technologies` | List all available technology filter tags |

## Install

**Homebrew (macOS / Linux):**
```bash
brew install 3sky/tap/jobapi-mcp
```

**One-liner (Linux / macOS):**
```bash
curl -fsSL https://jobapi.in/install.sh | sh
```

**Go install:**
```bash
go install github.com/3sky/jobapi-mcp/cmd/jobapi-mcp@latest
```

**Manual:** download a pre-built binary from [GitHub Releases](https://github.com/3sky/jobapi-mcp/releases/latest).

## Configuration

### Claude Desktop

`~/Library/Application Support/Claude/claude_desktop_config.json`
```json
{
  "mcpServers": {
    "jobapi": {
      "command": "jobapi-mcp"
    }
  }
}
```

### Claude Code

```bash
claude mcp add jobapi -- jobapi-mcp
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

## Example prompts

```
Find me remote Go developer jobs with minimum 20k PLN salary
What Go jobs are available?
Give me details on job 01HQ...
What technologies can I filter by?
Show me hybrid TypeScript jobs in Warsaw paying at least 15000 PLN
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
