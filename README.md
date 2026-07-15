<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go" alt="Go 1.26">
  <img src="https://img.shields.io/badge/MCP-2025--11--25-4A90D9?style=flat-square" alt="MCP Protocol">
  <img src="https://img.shields.io/badge/License-MIT-FFD43B?style=flat-square" alt="MIT License">
  <img src="https://img.shields.io/badge/Tests-8%2F8%20Passing-4CAF50?style=flat-square" alt="8/8 Tests Passing">
  <img src="https://img.shields.io/badge/SDK-mcp--go%20v0.56.0-7B61FF?style=flat-square" alt="mcp-go v0.56.0">
</p>

<h1 align="center">Universal Messaging MCP Server</h1>

<p align="center">
  <em>One binary. Three platforms. Every incident — delivered.</em>
</p>

<p align="center">
  A production-grade <a href="https://modelcontextprotocol.io">Model Context Protocol</a> server written in Go that enables AI agents to dispatch structured failure alerts and automated resolutions to Mattermost, Slack, or Discord channels via a single unified tool.
</p>

---

## Architecture & Design Core

### System Architecture

The Universal Messaging MCP Server operates as a three-layer decoupled system:

**Layer 1 — The AI Agent (Brain).** An LLM-powered agent (e.g., a coding assistant, a DevOps copilot, or an autonomous incident responder) detects or reasons about a production failure. It determines that a human team needs to be notified and invokes the `send_alert` tool with structured incident data. The agent never touches HTTP clients, webhook APIs, or platform-specific formatting — it only speaks the MCP protocol.

**Layer 2 — The Go Binary (Execution Adapter).** The `universal-messaging-mcp` binary acts as a bridge between the AI agent's MCP tool call and the external messaging infrastructure. It receives the structured `tools/call` request, validates every argument against the JSON Schema, resolves the correct webhook URL from environment variables, formats the alert message using platform-native Markdown syntax, and dispatches an HTTP POST with a strict 10-second timeout. If any step fails, it returns a structured error result that the agent can interpret and act upon.

**Layer 3 — Chat Webhooks (Termination Points).** The final destination is an incoming webhook on Mattermost, Slack, or Discord. These webhooks receive the formatted JSON payload (`{"text": "..."}`) and render the alert in the designated channel, giving the on-call team immediate visibility into the incident and its resolution steps.

This separation ensures the AI agent remains platform-agnostic, the Go binary remains stateless and horizontally scalable, and the webhook endpoints remain standard and unmodified.

### Dual-Transport Execution Flow

The server supports two transport modes, selected via the `-transport` command-line flag:

**stdio (default).** The binary reads JSON-RPC messages from standard input and writes responses to standard output. This mode is designed for local execution inside AI editor ecosystems (Cursor, VS Code, Windsurf) where the editor spawns the binary as a child process and communicates via pipe. No network ports are opened.

```bash
# Local stdio mode (default)
./universal-messaging-mcp
# or explicitly
./universal-messaging-mcp -transport stdio
```

**SSE (Server-Sent Events).** The binary starts an HTTP server on port `8080` and exposes two endpoints: `/mcp/sse` for the SSE event stream and `/mcp/message` for incoming JSON-RPC POST requests. This mode is designed for persistent background hosting on a remote Linux VPS, where multiple AI agents can connect over the network.

```bash
# Persistent SSE mode
./universal-messaging-mcp -transport sse
# Endpoints:
#   SSE:     http://localhost:8080/mcp/sse
#   Message: http://localhost:8080/mcp/message
```

### Data Flow Diagram

The following diagram illustrates the complete lifetime of a notification payload, from infrastructure failure detection to final chat delivery:

```
┌─────────────────────────┐
│  Infrastructure Failure  │
│  (Pod Crash, OOM Kill,  │
│   Daemon Crash, etc.)   │
└────────────┬────────────┘
             │
             ▼
┌─────────────────────────┐
│   Monitoring System     │
│   (Prometheus, Docker   │
│    Healthcheck, CI/CD)  │
└────────────┬────────────┘
             │
             ▼
┌─────────────────────────┐
│      AI Agent           │
│  Detects incident,      │
│  reasons about cause,   │
│  generates resolution   │
│  steps, decides to      │
│  invoke send_alert      │
└────────────┬────────────┘
             │
             │  MCP Protocol (JSON-RPC 2.0)
             │  tools/call: send_alert
             │  { platform, incident_title,
             │    root_cause, resolution_steps }
             ▼
┌─────────────────────────┐
│  universal-messaging-mcp │
│                          │
│  1. Validate arguments   │
│  2. Resolve webhook URL  │
│     from env var         │
│  3. Format platform-     │
│     specific Markdown    │
│  4. HTTP POST with       │
│     10s timeout          │
└────────────┬────────────┘
             │
             │  POST {"text": "..."}
             │  Content-Type: application/json
             │
     ┌───────┼───────┐
     ▼       ▼       ▼
┌─────────┐ ┌─────────┐ ┌─────────┐
│Mattermost│ │  Slack  │ │Discord  │
│ Channel  │ │ Channel │ │ Channel │
└─────────┘ └─────────┘ └─────────┘
```

---

## Technical Tool Specifications

### Tool Overview

The server exposes a single tool named `send_alert`.

**Description:** *Dispatches a production failure alert along with its AI-generated resolution steps to a specified messaging channel configuration.*

### Input Schema

The tool accepts a JSON Schema object with four required string properties:

```json
{
  "type": "object",
  "properties": {
    "platform": {
      "type": "string",
      "description": "The destination messaging application.",
      "enum": ["mattermost", "slack", "discord"]
    },
    "incident_title": {
      "type": "string",
      "description": "Brief title of the architectural failure (e.g. \"Kubernetes Worker Node-03 Crash\")."
    },
    "root_cause": {
      "type": "string",
      "description": "The underlying reason for the crash identified by the diagnostic engine."
    },
    "resolution_steps": {
      "type": "string",
      "description": "Actionable remediation steps or shell commands required to clear the incident."
    }
  },
  "required": ["platform", "incident_title", "root_cause", "resolution_steps"]
}
```

### Field Reference

| Field | Type | Required | Description | Real-World Example |
|---|---|---|---|---|
| `platform` | `string` (enum) | **Yes** | The destination messaging application. Must be one of `mattermost`, `slack`, or `discord`. | `"slack"` |
| `incident_title` | `string` | **Yes** | Brief title of the architectural failure. Should be concise and immediately recognizable. | `"Kubernetes Worker Node-03 Crash"` |
| `root_cause` | `string` | **Yes** | The underlying reason for the crash as identified by the diagnostic engine or AI reasoning. | `"Container OOM killed due to excessive memory consumption from unhandled connection spikes"` |
| `resolution_steps` | `string` | **Yes** | Actionable remediation steps, shell commands, or runbook links required to clear the incident. | `"1. kubectl logs <pod> --previous\n2. kubectl delete pod <pod>\n3. Scale up replicas"` |

### Platform-Specific Formatting

Each platform receives a Markdown-formatted alert block tailored to its native renderer:

**Mattermost** — Uses `##` headers and `**bold**` syntax:

```
## PRODUCTION FAILURE ALERT

**Incident:** Kubernetes Worker Node-03 Crash

**Root Cause:**
```
Container OOM killed due to excessive memory consumption
```

**Resolution Steps:**
```
1. kubectl logs <pod> --previous
2. kubectl delete pod <pod>
```
```

**Slack** — Uses `*bold*` syntax (Slack mrkdwn), no `##` headers:

```
*PRODUCTION FAILURE ALERT*

*Incident:* Kubernetes Worker Node-03 Crash

*Root Cause:*
```
Container OOM killed due to excessive memory consumption
```

*Resolution Steps:*
```
1. kubectl logs <pod> --previous
2. kubectl delete pod <pod>
```
```

**Discord** — Uses `##` headers and `**bold**` syntax (same as Mattermost):

```
## PRODUCTION FAILURE ALERT

**Incident:** Kubernetes Worker Node-03 Crash

**Root Cause:**
```
Container OOM killed due to excessive memory consumption
```

**Resolution Steps:**
```
1. kubectl logs <pod> --previous
2. kubectl delete pod <pod>
```
```

### Error Handling

The server returns structured error results inside `mcp.CallToolResult` (with `IsError: true`) for the following failure scenarios. The AI agent receives these errors and can self-correct or retry.

**Missing Webhook URL** — The environment variable for the requested platform is empty or unset:

```
Webhook URL not configured for platform "slack". Set the SLACK_WEBHOOK_URL
environment variable before dispatching alerts.
```

**Unsupported Platform** — The `platform` argument is not one of the three supported values:

```
Unsupported platform: twitter. Must be one of: mattermost, slack, discord
```

**Network Failure** — The HTTP POST to the webhook URL failed (timeout, DNS error, non-2xx response):

```
Failed to dispatch alert to mattermost: webhook returned HTTP 503
```

---

## Production Deployment & Configuration Blueprint

### Prerequisites

- **Go 1.26.0** or later (for building from source)
- At least one messaging platform webhook URL (Mattermost, Slack, or Discord)
- Linux VPS with systemd (for persistent SSE deployment)

### Build from Source

```bash
git clone https://github.com/darshan192004/messaging-mcp.git
cd messaging-mcp
go build -o universal-messaging-mcp .
```

This produces a single self-contained binary (~12 MB) with no external dependencies at runtime.

### Local Client Mounting (mcp.json)

For local development, mount the server inside your AI editor using the `mcp.json` configuration file. Place this file in your editor's MCP configuration directory (e.g., `~/.cursor/mcp.json` or `~/.config/Code/User/globalStorage/mcp.json`):

```json
{
  "mcpServers": {
    "universal-messaging": {
      "command": "go",
      "args": ["run", "."],
      "cwd": "/path/to/messaging-mcp",
      "env": {
        "MATTERMOST_WEBHOOK_URL": "https://your-mattermost.example.com/hooks/xxx",
        "SLACK_WEBHOOK_URL": "https://hooks.slack.com/services/T00/B00/xxx",
        "DISCORD_WEBHOOK_URL": "https://discord.com/api/webhooks/123/abc"
      }
    }
  }
}
```

The `env` block securely passes webhook URLs to the server process without hardcoding them in source code. For production use, replace the placeholder URLs with your actual incoming webhook URLs.

**Testing with webhook.site.** A `test-mcp.json` file is included with placeholder UUIDs pointing to [webhook.site](https://webhook.site) for safe visual testing without real chat notifications:

```bash
# Use the test config to verify webhook delivery visually
# Open your webhook.site UUID page in a browser, then trigger a tool call
```

### Environment Variables

The server reads webhook URLs dynamically at tool-call time via `os.Getenv()`. Set these in your shell, your `mcp.json` `env` block, or your systemd `EnvironmentFile`:

| Variable | Platform | Description | Example |
|---|---|---|---|
| `MATTERMOST_WEBHOOK_URL` | Mattermost | Incoming webhook URL from **Integrations → Webhooks → Incoming Webhooks** | `https://your-mattermost.example.com/hooks/xxxxxxxxxxxxxxxxxxxx` |
| `SLACK_WEBHOOK_URL` | Slack | Slack App incoming webhook URL from **Features → Incoming Webhooks** | `https://hooks.slack.com/services/YOUR-APP/YOUR-CHANNEL/YOUR-TOKEN` |
| `DISCORD_WEBHOOK_URL` | Discord | Webhook URL from **Channel Settings → Integrations → Webhooks** | `https://discord.com/api/webhooks/1234567890/abcdefghijklmnopqrstuvwxyz` |

Only the environment variables for platforms you intend to use need to be set. If a tool call references a platform whose webhook URL is empty, the server returns a structured error immediately.

### SSE Daemon Deployment (systemd)

For persistent 24/7 hosting on a remote Linux VPS, deploy the binary as a systemd service running in SSE mode.

**Step 1: Create the system user.**

```bash
sudo useradd -r -s /bin/false mcp
```

**Step 2: Deploy the binary and create the working directory.**

```bash
sudo mkdir -p /opt/universal-messaging-mcp
sudo cp universal-messaging-mcp /opt/universal-messaging-mcp/
sudo chmod +x /opt/universal-messaging-mcp/universal-messaging-mcp
```

**Step 3: Create the environment file with your webhook URLs.**

```bash
sudo tee /opt/universal-messaging-mcp/.env << 'EOF'
MATTERMOST_WEBHOOK_URL=https://your-mattermost.example.com/hooks/xxx
SLACK_WEBHOOK_URL=https://hooks.slack.com/services/T00/B00/xxx
DISCORD_WEBHOOK_URL=https://discord.com/api/webhooks/123/abc
EOF

sudo chmod 600 /opt/universal-messaging-mcp/.env
```

**Step 4: Install the systemd service unit.**

```ini
# /etc/systemd/system/universal-messaging-mcp.service

[Unit]
Description=Universal Messaging MCP Server
Documentation=https://github.com/darshan192004/messaging-mcp
After=network.target

[Service]
Type=simple
User=mcp
Group=mcp
WorkingDirectory=/opt/universal-messaging-mcp
ExecStart=/opt/universal-messaging-mcp/universal-messaging-mcp -transport sse
Restart=on-failure
RestartSec=5
EnvironmentFile=/opt/universal-messaging-mcp/.env

NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/universal-messaging-mcp

[Install]
WantedBy=multi-user.target
```

**Step 5: Enable and start the service.**

```bash
sudo systemctl daemon-reload
sudo systemctl enable universal-messaging-mcp
sudo systemctl start universal-messaging-mcp
```

**Step 6: Verify the deployment.**

```bash
# Check service status
sudo systemctl status universal-messaging-mcp

# Check logs
sudo journalctl -u universal-messaging-mcp -f

# Verify the SSE endpoint is reachable
curl -N http://localhost:8080/mcp/sse
```

---

## Universal Integration Ecosystem Matrix

The following matrix details how various infrastructure components interact with this MCP hub through an AI agent intermediary:

### Kubernetes Orchestration

| Aspect | Details |
|---|---|
| **Trigger Events** | `CrashLoopBackOff`, `OOMKilled`, `NodeNotReady`, `ReadinessProbeFailed`, `ImagePullBackOff` |
| **Detection Source** | Prometheus Alertmanager → webhook → AI Agent, or native Kubernetes event watcher |
| **MCP Tool Call** | `send_alert(platform="mattermost", incident_title="Pod CrashLoopBackOff: api-server-7d8f9", root_cause="Container failed readiness probe 5 consecutive times — application returning HTTP 503 on /healthz due to database connection pool exhaustion", resolution_steps="1. kubectl describe pod api-server-7d8f9 -n production\n2. kubectl logs api-server-7d8f9 -n production --previous\n3. kubectl scale deployment api-server --replicas=5 -n production\n4. Verify recovery: kubectl get pods -n production -w\n5. If OOMKilled: kubectl set resources deployment/api-server --limits=memory=1Gi -n production")` |
| **Chat Output** | Formatted alert in `#k8s-incidents` Mattermost channel with full resolution runbook |

### Docker & Container Daemons

| Aspect | Details |
|---|---|
| **Trigger Events** | Container daemon crash, overlay2 network driver fault, health-check failure, volume mount error, Docker daemon OOM |
| **Detection Source** | Docker healthcheck failure event → cAdvisor / Prometheus → AI Agent |
| **MCP Tool Call** | `send_alert(platform="slack", incident_title="Docker Daemon Unhealthy: prod-web-01", root_cause="overlay2 network driver fault causing container isolation failure — bridge network unreachable from host namespace", resolution_steps="1. docker info --format '{{.Driver}}' on prod-web-01\n2. systemctl restart docker && sleep 10\n3. docker network ls && docker network inspect bridge\n4. Verify containers: docker ps -a --filter status=exited\n5. Recreate affected containers: docker compose up -d --force-recreate")` |
| **Chat Output** | Alert in `#docker-alerts` Slack channel with daemon diagnostics and restart commands |

### CI/CD Execution (GitHub Actions / GitLab CI / Forgejo)

| Aspect | Details |
|---|---|
| **Trigger Events** | Runner dropped mid-job, staging build exception, deployment rollback triggered, secrets drift detected, Docker build cache poisoned |
| **Detection Source** | GitHub Actions workflow failure → repository webhook → AI Agent, or GitLab CI pipeline failure webhook |
| **MCP Tool Call** | `send_alert(platform="discord", incident_title="CI Pipeline Failed: deploy-staging", root_cause="Uncaught exception in database migration step — schema drift detected between staging and production: column 'retry_count' missing from users table", resolution_steps="1. Check workflow run: gh run view <run-id>\n2. Inspect migration logs for the specific failing step\n3. Revert the last migration: python manage.py migrate app_name 000X\n4. Re-run pipeline: gh run rerun <run-id>\n5. If secrets drift: verify GitHub Secrets in repo settings → Actions → Secrets")` |
| **Chat Output** | Alert in `#ci-cd-alerts` Discord channel with pipeline link and remediation steps |

---

## Testing

### Running the Test Suite

```bash
go test -v ./...
```

The test suite contains 8 tests (4 unit, 4 integration) using `httptest.NewServer` to mock webhook endpoints without triggering real HTTP calls to external services.

### Test Results

| Test | Type | Duration | What It Validates |
|---|---|---|---|
| `TestBuildAlertMessage_Mattermost` | Unit | <1ms | Mattermost uses `##` headers and `**bold**` syntax |
| `TestBuildAlertMessage_Slack` | Unit | <1ms | Slack uses `*bold*` syntax and omits `##` headers |
| `TestBuildAlertMessage_Discord` | Unit | <1ms | Discord uses `##` headers and `**bold**` syntax |
| `TestEnvVarForPlatform` | Unit | <1ms | Returns correct env var name for all 3 platforms plus unknown |
| `TestSendAlertHandler_Success` | Integration | <1ms | Full dispatch to mock HTTP server with correct JSON body |
| `TestSendAlertHandler_MissingWebhookURL` | Integration | <1ms | Returns `IsError=true` with env var name in error message |
| `TestSendAlertHandler_UnsupportedPlatform` | Integration | <1ms | Returns `IsError=true` for invalid platform values |
| `TestSendAlertHandler_NetworkTimeout` | Integration | ~11s | 10-second timeout gracefully aborts slow webhook and returns error |

### Expected Output

```
=== RUN   TestBuildAlertMessage_Mattermost
--- PASS: TestBuildAlertMessage_Mattermost (0.00s)
=== RUN   TestBuildAlertMessage_Slack
--- PASS: TestBuildAlertMessage_Slack (0.00s)
=== RUN   TestBuildAlertMessage_Discord
--- PASS: TestBuildAlertMessage_Discord (0.00s)
=== RUN   TestEnvVarForPlatform
--- PASS: TestEnvVarForPlatform (0.00s)
=== RUN   TestSendAlertHandler_Success
--- PASS: TestSendAlertHandler_Success (0.00s)
=== RUN   TestSendAlertHandler_MissingWebhookURL
--- PASS: TestSendAlertHandler_MissingWebhookURL (0.00s)
=== RUN   TestSendAlertHandler_UnsupportedPlatform
--- PASS: TestSendAlertHandler_UnsupportedPlatform (0.00s)
=== RUN   TestSendAlertHandler_NetworkTimeout
--- PASS: TestSendAlertHandler_NetworkTimeout (11.00s)
PASS
ok      github.com/darshan192004/messaging-mcp    11.012s
```

---

## Project Structure

```
universal-messaging-mcp/
├── main.go                            # MCP server entry point, tool handler, webhook dispatch
├── main_test.go                       # 8 tests (unit + integration with httptest mock servers)
├── go.mod                             # Module: github.com/darshan192004/messaging-mcp
├── go.sum                             # Dependency checksums
├── mcp.json                           # Production client config (real webhook URLs)
├── test-mcp.json                      # Testing client config (webhook.site placeholder URLs)
├── universal-messaging-mcp            # Compiled binary (~12 MB, self-contained)
├── universal-messaging-mcp.service    # systemd unit template for SSE daemon deployment
└── README.md                          # This file
```

---

## License

MIT — see [LICENSE](LICENSE) for details.
