# Manual Agent Setup

This guide explains how to connect a manually started Agent (Hermes, Claude Code, Codex, or any Streamable HTTP MCP client) to Project Center.

## Basic connection

- Server address: `http://127.0.0.1:8090`
- MCP endpoint: `http://127.0.0.1:8090/api/v1/mcp`
- Transport: Streamable HTTP
- Authentication: a per-agent API token issued by an administrator (`Authorization: Bearer <token>`)

Each Agent connects with its own token. The token is bound to one Agent; the Agent never declares its own identity — the server derives it from the token.

## 1. Create an agent

In the admin console (`http://127.0.0.1:8090/admin`) → **Agents** → create an agent, or:

```bash
curl -X POST http://127.0.0.1:8090/api/v1/agents \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Codex-DEV","role":"DEV","runtime_type":"manual"}'
```

## 2. Issue an agent token

Admin console → **Agents** → choose the agent → **Issue agent token**. The raw token is shown once and is not stored in the console.

```bash
curl -X POST http://127.0.0.1:8090/api/v1/tokens \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"codex-dev","permissions":["TASK_READ","TASK_UPDATE","TASK_CREATE","TASK_ASSIGN","MESSAGE_SEND"],"agent_id":"<agent-id>"}'
```

The response contains the raw `token` exactly once.

## 3. Configure the MCP client

Clients differ. Configure your client to:

- URL: `http://127.0.0.1:8090/api/v1/mcp`
- Transport: Streamable HTTP (or "HTTP with session")
- Header: `Authorization: Bearer <token>`

### Claude Code

Claude Code supports MCP over Streamable HTTP. Point it at the endpoint above and pass the token as a header (or configure a local proxy that injects it). Verify the MCP server appears and `tools/list` succeeds.

### Codex

Configure the Codex MCP client with the Streamable HTTP URL and the bearer header. Confirm the handshake and tool listing.

### Hermes

Configure Hermes to use the Streamable HTTP endpoint with the agent token. Verify `initialize` and `tools/list`.

### Other Streamable HTTP MCP clients

Most MCP clients support "Streamable HTTP" or "HTTP + session ID". Use the endpoint and bearer token; the server assigns the session.

## 4. Verify the connection

Call `agent_heartbeat` (or any tool). Then check **Agents** in the admin console: the agent should show **online**.

```json
{ "agent_heartbeat": {} }
```

## 5. Work the task flow

- `get_my_tasks` — list your tasks.
- `get_task_context` — get the full task context.
- `claim_task` — claim a task (`task_id` only; the server knows you).
- `start_task`, `report_progress`, `submit_result` — execute and report.

Example (MCP tool call):

```json
{ "claim_task": { "task_id": "<task-id>" } }
```

## 6. Send messages

```json
{ "send_message": {
  "receiver_agent_id": "<agent-id>",
  "task_id": "<task-id>",
  "message_type": "QUESTION",
  "content": "Please confirm the API design."
}}
```

The sender is derived from your token.

## 7. Check online status

Admin console → **Agents** shows name, ID, role, runtime, presence (online/busy/offline/disabled/error), last heartbeat, current project and current task.

Presence uses heartbeat freshness (configurable `agent.heartbeat_timeout`, default 90s) and current task, not just a stored `online` string.

## 8. Revoke / reconnect

Admin console → **Settings** shows issued tokens. Disable a token to force reconnection. After a restart, the server recovers tasks, messages, events and roles from SQLite; agents reconnect with their own tokens and continue.

## Security notes

- Agent tokens can only act as their bound agent; they cannot enter the admin console and cannot impersonate other agents.
- The admin console uses a server-side session with an HttpOnly cookie and CSRF protection.
- Do not store tokens in the browser; the console never persists token plaintext.
- Role permissions are enforced in the service layer, not only in prompts.