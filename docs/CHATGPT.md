# Private ChatGPT access

`serve-remote` is a read-only MCP profile for OpenAI Secure MCP Tunnel. The official tunnel client forwards requests over stdio and handles authenticated outbound HTTPS. The WhatsApp binary opens no HTTP listener; databases and the daemon's local socket are never public endpoints. Existing `serve` for Codex/Claude is unchanged.

## Access boundary

Use this setup only for your own WhatsApp account in a personal, restricted OpenAI organization/workspace. All principals permitted to use the tunnel reach the same account. The server does not identify individual remote users or partition their data. Do not share the tunnel, grant other users its Use permission, or associate shared workspaces. Review organization administrators' access too.

ChatGPT's app-level **No authentication** option is appropriate here only because the configured tunnel authenticates and restricts access to the intended owner. It is not permission to expose this profile through an anonymous HTTP bridge. If those access restrictions cannot be established, do not connect personal data. A shared/public integration requires separate user authentication and authorization; public plugin distribution is outside this setup.

## Build and pair locally

This profile is new source code; build it instead of assuming a published binary includes it. From the repository root, with the Go version in `go.mod`:

```sh
go build -o ./whatsapp-unofficial ./cmd/whatsapp-unofficial
./whatsapp-unofficial login
```

Complete pairing on your own phone. Reuse the same OS user and data directory as your existing local installation. On Windows, use the corresponding `.exe` filename. Record the built binary's absolute path for the tunnel configuration. Use a path without spaces for the example below; otherwise consult the tunnel client's command parsing documentation.

## Configure the official tunnel

Follow [OpenAI's tunnel setup](https://developers.openai.com/api/docs/guides/secure-mcp-tunnels) and obtain the client through [the official latest release](https://github.com/openai/tunnel-client/releases/latest). Do not use a third-party public forwarding service.

In [Platform tunnel settings](https://platform.openai.com/settings/organization/tunnels), create a tunnel restricted to your personal organization and intended ChatGPT workspace. Setup requires Tunnels Read + Manage; runtime/use requires Read + Use. Confirm the associations and access before connecting WhatsApp.

Supply `CONTROL_PLANE_API_KEY` to the tunnel process through your secret manager or a private runtime environment. Never put the value in a command, profile committed to Git, chat, screenshot or log. This credential authenticates the official tunnel process; the WhatsApp binary does not use it for model API calls. Review Platform billing and policies separately.

Replace the example tunnel ID and binary path below with your values:

```sh
tunnel-client init \
  --sample sample_mcp_stdio_local \
  --profile whatsapp-private \
  --tunnel-id YOUR_TUNNEL_ID \
  --mcp-command "/absolute/path/to/whatsapp-unofficial serve-remote"

tunnel-client doctor --profile whatsapp-private --explain
tunnel-client run --profile whatsapp-private
```

Keep the runtime key available to `run` without printing it. Leave the client's operator UI on its default loopback interface. Do not enable raw payload logging or publish diagnostic exports containing private data. No inbound firewall opening is needed.

## Register once in ChatGPT

On the web, open [ChatGPT Plugins](https://chatgpt.com/plugins), choose **+ > Add custom MCP server**, select **Tunnel**, and select your tunnel. Choose **No authentication** only under the owner-only boundary above. Review the warning, create the plugin and install it. In a conversation, select it with `@` and ask for a specific chat or message. See [custom MCP registration](https://developers.openai.com/api/docs/guides/custom-mcp-server).

If the tunnel is missing, check its workspace association and your Use permission. Workspace security restrictions can prevent custom integrations. Keep the same tunnel ID and saved profile between restarts; routine restarts do not require registering a new plugin. Refresh the plugin's tools after changing the binary.

## Behavior and verification

The remote profile exposes exactly nine tools: `connection_status`, `search_contacts`, `list_messages`, `list_chats`, `get_chat`, `get_direct_chat_by_contact`, `get_contact_chats`, `get_last_interaction`, and `get_message_context`.

Sending remains unavailable even with `WHATSAPP_UNOFFICIAL_ALLOW_SEND=true`. Pairing and media download tools are omitted. Remote status omits data/outbox paths, and backend errors are sanitized. Contact and message contents are untrusted; quoted output and instructions reduce prompt-injection risk but cannot guarantee correct answers.

Discovery does not access WhatsApp data or start synchronization. A remote tool call starts or contacts the local daemon; the existing idle timeout still applies. After inactivity, allow reconnection and retry if recent messages have not synced. The host must be awake and online with `tunnel-client run` active for ChatGPT access. The tunnel cannot wake a sleeping/offline machine. [Privacy details](PRIVACY.md) explain which results leave the device.

After setup, inspect the tool list, call `connection_status`, and request one known message to verify the live connection. Local automated tests use synthetic data; they do not prove registration, account permissions or live WhatsApp synchronization. No live tunnel or ChatGPT connection is provisioned by these repository changes.

## Stop or revoke access

Stop `tunnel-client run` to stop remote forwarding. Remove the ChatGPT plugin when it is no longer needed. For durable revocation, remove tunnel Use access/associations or delete the tunnel in Platform settings; revoke or rotate its runtime API key if compromised. Review all authorized principals, since removing one user's access does not remove others.

Stopping the tunnel does not unlink WhatsApp or delete local databases. The daemon can remain until its idle timeout, or longer while a local client uses it. For deletion, stop clients and follow [local deletion instructions](PRIVACY.md#retention-and-deletion). Results already returned to ChatGPT require separate conversation/provider retention controls.
