package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/3sky/jobapi-mcp/internal/client"
	"github.com/3sky/jobapi-mcp/internal/tools"
	"github.com/mark3labs/mcp-go/server"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	apiURL := flag.String("api-url", "https://jobapi.in/v1", "jobapi.in API base URL")
	staging := flag.Bool("staging", false, "use staging.jobapi.in/v1 as the API base URL")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("jobapi-mcp %s (%s, %s)\n", version, commit, date)
		os.Exit(0)
	}

	baseURL := *apiURL
	// --staging is overridden by an explicit --api-url
	if *staging {
		apiURLExplicit := false
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "api-url" {
				apiURLExplicit = true
			}
		})
		if !apiURLExplicit {
			baseURL = "https://staging.jobapi.in/v1"
		}
	}

	c := client.New(baseURL)

	s := server.NewMCPServer("jobapi", version,
		server.WithToolCapabilities(false),
	)

	tool, handler := tools.SearchJobsTool(c)
	s.AddTool(tool, handler)

	tool, handler = tools.GetJobTool(c)
	s.AddTool(tool, handler)

	tool, handler = tools.ListTechnologiesTool(c)
	s.AddTool(tool, handler)

	tool, handler = tools.FetchJobPostingTool()
	s.AddTool(tool, handler)

	tool, handler = tools.CreateJobTool(c)
	s.AddTool(tool, handler)

	if err := server.ServeStdio(s); err != nil {
		log.Fatal(err)
	}
}
