package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// buildAlertMessage constructs a platform-specific Markdown incident alert block.
func buildAlertMessage(platform, title, rootCause, steps string) string {
	switch platform {
	case "slack":
		return fmt.Sprintf(
			"*PRODUCTION FAILURE ALERT*\n\n"+
				"*Incident:* %s\n\n"+
				"*Root Cause:*\n```\n%s\n```\n\n"+
				"*Resolution Steps:*\n```\n%s\n```",
			title, rootCause, steps,
		)
	case "discord":
		return fmt.Sprintf(
			"## PRODUCTION FAILURE ALERT\n\n"+
				"**Incident:** %s\n\n"+
				"**Root Cause:**\n```\n%s\n```\n\n"+
				"**Resolution Steps:**\n```\n%s\n```",
			title, rootCause, steps,
		)
	default: // mattermost
		return fmt.Sprintf(
			"## PRODUCTION FAILURE ALERT\n\n"+
				"**Incident:** %s\n\n"+
				"**Root Cause:**\n```\n%s\n```\n\n"+
				"**Resolution Steps:**\n```\n%s\n```",
			title, rootCause, steps,
		)
	}
}

// dispatchWebhook performs an HTTP POST to the given webhook URL with a strict timeout context.
func dispatchWebhook(ctx context.Context, webhookURL, message string) error {
	payload, err := json.Marshal(map[string]string{"text": message})
	if err != nil {
		return fmt.Errorf("failed to marshal webhook payload: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("webhook dispatch failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}

	return nil
}

// sendAlertHandler is the MCP tool handler for the send_alert tool.
func sendAlertHandler(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	platform, err := request.RequireString("platform")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Invalid platform argument: %v", err)), nil
	}

	incidentTitle, err := request.RequireString("incident_title")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Invalid incident_title argument: %v", err)), nil
	}

	rootCause, err := request.RequireString("root_cause")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Invalid root_cause argument: %v", err)), nil
	}

	resolutionSteps, err := request.RequireString("resolution_steps")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Invalid resolution_steps argument: %v", err)), nil
	}

	var webhookURL string
	switch platform {
	case "mattermost":
		webhookURL = os.Getenv("MATTERMOST_WEBHOOK_URL")
	case "slack":
		webhookURL = os.Getenv("SLACK_WEBHOOK_URL")
	case "discord":
		webhookURL = os.Getenv("DISCORD_WEBHOOK_URL")
	default:
		return mcp.NewToolResultError(fmt.Sprintf(
			"Unsupported platform: %s. Must be one of: mattermost, slack, discord", platform,
		)), nil
	}

	if strings.TrimSpace(webhookURL) == "" {
		return mcp.NewToolResultError(fmt.Sprintf(
			"Webhook URL not configured for platform %q. Set the %s environment variable before dispatching alerts.",
			platform, envVarForPlatform(platform),
		)), nil
	}

	alertMessage := buildAlertMessage(platform, incidentTitle, rootCause, resolutionSteps)

	if err := dispatchWebhook(ctx, webhookURL, alertMessage); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf(
			"Failed to dispatch alert to %s: %v", platform, err,
		)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf(
		"Alert dispatched successfully to %s. Incident: %s", platform, incidentTitle,
	)), nil
}

// envVarForPlatform returns the environment variable name for a given platform.
func envVarForPlatform(platform string) string {
	switch platform {
	case "mattermost":
		return "MATTERMOST_WEBHOOK_URL"
	case "slack":
		return "SLACK_WEBHOOK_URL"
	case "discord":
		return "DISCORD_WEBHOOK_URL"
	default:
		return "UNKNOWN"
	}
}

func main() {
	var transport string
	flag.StringVar(&transport, "t", "stdio", "Transport type (stdio or sse)")
	flag.StringVar(&transport, "transport", "stdio", "Transport type (stdio or sse)")
	flag.Parse()

	mcpServer := server.NewMCPServer(
		"universal-messaging-mcp",
		"1.0.0",
		server.WithToolCapabilities(true),
		server.WithRecovery(),
	)

	sendAlertTool := mcp.Tool{
		Name:        "send_alert",
		Description: "Dispatches a production failure alert along with its AI-generated resolution steps to a specified messaging channel configuration.",
		InputSchema: mcp.ToolInputSchema{
			Type: "object",
			Properties: map[string]any{
				"platform": map[string]any{
					"type":        "string",
					"description": "The destination messaging application.",
					"enum":        []any{"mattermost", "slack", "discord"},
				},
				"incident_title": map[string]any{
					"type":        "string",
					"description": "Brief title of the architectural failure (e.g. \"Kubernetes Worker Node-03 Crash\").",
				},
				"root_cause": map[string]any{
					"type":        "string",
					"description": "The underlying reason for the crash identified by the diagnostic engine.",
				},
				"resolution_steps": map[string]any{
					"type":        "string",
					"description": "Actionable remediation steps or shell commands required to clear the incident.",
				},
			},
			Required: []string{"platform", "incident_title", "root_cause", "resolution_steps"},
		},
	}

	mcpServer.AddTool(sendAlertTool, sendAlertHandler)

	switch transport {
	case "sse":
		sseServer := server.NewSSEServer(mcpServer,
			server.WithStaticBasePath("/mcp"),
			server.WithBaseURL(""),
		)
		log.Println("Starting Universal Messaging MCP Server (SSE transport)")
		log.Println("SSE endpoint:      http://localhost:8080/mcp/sse")
		log.Println("Message endpoint:  http://localhost:8080/mcp/message")
		log.Println("")
		log.Println("Ensure the following environment variables are set:")
		log.Println("  MATTERMOST_WEBHOOK_URL")
		log.Println("  SLACK_WEBHOOK_URL")
		log.Println("  DISCORD_WEBHOOK_URL")
		if err := sseServer.Start(":8080"); err != nil {
			log.Fatalf("SSE server failed: %v", err)
		}
	default:
		log.Println("Starting Universal Messaging MCP Server (stdio transport)")
		if err := server.ServeStdio(mcpServer); err != nil {
			log.Fatalf("Stdio server failed: %v", err)
		}
	}
}
