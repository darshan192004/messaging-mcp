package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

// buildTestRequest constructs a mcp.CallToolRequest with the given arguments.
func buildTestRequest(platform, title, rootCause, steps string) mcp.CallToolRequest {
	return mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "send_alert",
			Arguments: map[string]any{
				"platform":          platform,
				"incident_title":    title,
				"root_cause":        rootCause,
				"resolution_steps":  steps,
			},
		},
	}
}

// setEnv saves the current value of an env var, sets it to a new value, and
// returns a cleanup function that restores the original state.
func setEnv(t *testing.T, key, value string) {
	t.Helper()
	orig, existed := os.LookupEnv(key)
	if value == "" {
		os.Unsetenv(key)
	} else {
		os.Setenv(key, value)
	}
	t.Cleanup(func() {
		if existed {
			os.Setenv(key, orig)
		} else {
			os.Unsetenv(key)
		}
	})
}

// --- Unit Tests: buildAlertMessage ---

func TestBuildAlertMessage_Mattermost(t *testing.T) {
	msg := buildAlertMessage("mattermost", "K8s Crash", "OOM", "Restart Pod")

	if !strings.Contains(msg, "## PRODUCTION FAILURE ALERT") {
		t.Error("mattermost message missing header")
	}
	if !strings.Contains(msg, "**Incident:** K8s Crash") {
		t.Error("mattermost message missing incident title")
	}
	if !strings.Contains(msg, "**Root Cause:**") {
		t.Error("mattermost message missing root cause section")
	}
	if !strings.Contains(msg, "OOM") {
		t.Error("mattermost message missing root cause content")
	}
	if !strings.Contains(msg, "Restart Pod") {
		t.Error("mattermost message missing resolution steps")
	}
}

func TestBuildAlertMessage_Slack(t *testing.T) {
	msg := buildAlertMessage("slack", "DB Outage", "Deadlock", "Kill queries")

	// Slack uses *bold* not **bold**
	if !strings.Contains(msg, "*PRODUCTION FAILURE ALERT*") {
		t.Error("slack message missing header")
	}
	if !strings.Contains(msg, "*Incident:* DB Outage") {
		t.Error("slack message missing incident title")
	}
	if !strings.Contains(msg, "Deadlock") {
		t.Error("slack message missing root cause content")
	}
	if !strings.Contains(msg, "Kill queries") {
		t.Error("slack message missing resolution steps")
	}
	// Slack should NOT use ## headers
	if strings.Contains(msg, "## ") {
		t.Error("slack message should not use ## markdown headers")
	}
}

func TestBuildAlertMessage_Discord(t *testing.T) {
	msg := buildAlertMessage("discord", "API Timeout", "Latency spike", "Scale up")

	if !strings.Contains(msg, "## PRODUCTION FAILURE ALERT") {
		t.Error("discord message missing header")
	}
	if !strings.Contains(msg, "**Incident:** API Timeout") {
		t.Error("discord message missing incident title")
	}
	if !strings.Contains(msg, "Latency spike") {
		t.Error("discord message missing root cause content")
	}
	if !strings.Contains(msg, "Scale up") {
		t.Error("discord message missing resolution steps")
	}
}

// --- Unit Test: envVarForPlatform ---

func TestEnvVarForPlatform(t *testing.T) {
	tests := []struct {
		platform string
		want     string
	}{
		{"mattermost", "MATTERMOST_WEBHOOK_URL"},
		{"slack", "SLACK_WEBHOOK_URL"},
		{"discord", "DISCORD_WEBHOOK_URL"},
		{"twitter", "UNKNOWN"},
		{"", "UNKNOWN"},
	}

	for _, tt := range tests {
		got := envVarForPlatform(tt.platform)
		if got != tt.want {
			t.Errorf("envVarForPlatform(%q) = %q, want %q", tt.platform, got, tt.want)
		}
	}
}

// --- Integration Tests: sendAlertHandler ---

func TestSendAlertHandler_Success(t *testing.T) {
	// Track the request received by the mock server.
	var receivedBody []byte
	var receivedContentType string

	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedContentType = r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		receivedBody = body
		w.WriteHeader(http.StatusOK)
	}))
	defer mockServer.Close()

	setEnv(t, "MATTERMOST_WEBHOOK_URL", mockServer.URL)

	request := buildTestRequest("mattermost", "Database Outage", "OOM Killed", "Restart Pod")
	result, err := sendAlertHandler(context.Background(), request)

	if err != nil {
		t.Fatalf("handler returned unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("handler returned error result: %v", result.Content)
	}

	// Verify success text
	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("result content is not TextContent")
	}
	if !strings.Contains(textContent.Text, "Alert dispatched successfully") {
		t.Errorf("success message missing 'Alert dispatched successfully': %s", textContent.Text)
	}
	if !strings.Contains(textContent.Text, "mattermost") {
		t.Errorf("success message missing platform name: %s", textContent.Text)
	}

	// Verify mock server received the request
	if receivedContentType != "application/json" {
		t.Errorf("mock server received Content-Type %q, want application/json", receivedContentType)
	}

	var payload map[string]string
	if err := json.Unmarshal(receivedBody, &payload); err != nil {
		t.Fatalf("failed to unmarshal mock server body: %v", err)
	}
	if payload["text"] == "" {
		t.Error("mock server received empty text payload")
	}
	if !strings.Contains(payload["text"], "Database Outage") {
		t.Error("webhook payload missing incident title")
	}
	if !strings.Contains(payload["text"], "OOM Killed") {
		t.Error("webhook payload missing root cause")
	}
	if !strings.Contains(payload["text"], "Restart Pod") {
		t.Error("webhook payload missing resolution steps")
	}
}

func TestSendAlertHandler_MissingWebhookURL(t *testing.T) {
	setEnv(t, "SLACK_WEBHOOK_URL", "")

	request := buildTestRequest("slack", "API Down", "DNS failure", "Restart coreDNS")
	result, err := sendAlertHandler(context.Background(), request)

	if err != nil {
		t.Fatalf("handler returned unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("handler should have returned IsError=true for missing webhook URL")
	}

	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("result content is not TextContent")
	}
	if !strings.Contains(textContent.Text, "Webhook URL not configured") {
		t.Errorf("error message should mention 'Webhook URL not configured': %s", textContent.Text)
	}
	if !strings.Contains(textContent.Text, "SLACK_WEBHOOK_URL") {
		t.Errorf("error message should mention the env var name: %s", textContent.Text)
	}
}

func TestSendAlertHandler_UnsupportedPlatform(t *testing.T) {
	request := buildTestRequest("twitter", "test", "test", "test")
	result, err := sendAlertHandler(context.Background(), request)

	if err != nil {
		t.Fatalf("handler returned unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("handler should have returned IsError=true for unsupported platform")
	}

	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("result content is not TextContent")
	}
	if !strings.Contains(textContent.Text, "Unsupported platform") {
		t.Errorf("error message should mention 'Unsupported platform': %s", textContent.Text)
	}
}

func TestSendAlertHandler_NetworkTimeout(t *testing.T) {
	// Mock server that sleeps longer than the 10s timeout in dispatchWebhook.
	slowServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(11 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer slowServer.Close()

	setEnv(t, "DISCORD_WEBHOOK_URL", slowServer.URL)

	request := buildTestRequest("discord", "Redis Crash", "AOF corruption", "Restore from backup")
	result, err := sendAlertHandler(context.Background(), request)

	if err != nil {
		t.Fatalf("handler returned unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("handler should have returned IsError=true for timeout")
	}

	textContent, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatal("result content is not TextContent")
	}
	if !strings.Contains(textContent.Text, "Failed to dispatch alert") {
		t.Errorf("error message should mention 'Failed to dispatch alert': %s", textContent.Text)
	}
	if !strings.Contains(textContent.Text, "discord") {
		t.Errorf("error message should mention the platform: %s", textContent.Text)
	}
}
