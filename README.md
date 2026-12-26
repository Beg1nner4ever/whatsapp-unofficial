# whatsapp-unofficial

Let Claude Code and Codex read your WhatsApp messages, and send them only if you opt in. Connect ChatGPT privately with the read-only remote profile.

> **Unofficial.** This project is not affiliated with, endorsed by, or connected to WhatsApp or Meta. It links to your account as a "linked device" through the open-source [whatsmeow](https://github.com/tulir/whatsmeow) library. Using unofficial clients may violate WhatsApp's Terms of Service and could get your number banned. Use at your own risk; see [TERMS](docs/TERMS.md) and [PRIVACY](docs/PRIVACY.md).

It started as a security-hardened fork of [lharries/whatsapp-mcp](https://github.com/lharries/whatsapp-mcp) and is now a single Go binary packaged as a plugin.

## Install

### Claude Code

```
/plugin marketplace add Beg1nner4ever/whatsapp-unofficial
/plugin install whatsapp-unofficial@whatsapp-unofficial
```

Then ask Claude: *"Set up WhatsApp."* It will ask for your phone number and give you an 8-character code. On your phone, open **WhatsApp > Linked devices > Link a device > Link with phone number instead** and enter the code.

Sending is off by default. To enable it, turn on `allow_send` in the plugin's configuration (`/plugin` > whatsapp-unofficial > Configure).

### Codex

```bash
codex plugin marketplace add Beg1nner4ever/whatsapp-unofficial
```

Then run `/plugins` in Codex, install **whatsapp-unofficial**, and ask Codex to set up WhatsApp the same way. Requires Codex 0.147 or later. Codex plugins can't set environment variables, so enabling sending needs a separate config entry; see [docs/INSTALL.md](docs/INSTALL.md#enable-sending-in-codex-optional).

More install options, including Windows and troubleshooting, are in [docs/INSTALL.md](docs/INSTALL.md).

### ChatGPT (private, read-only)

Use `serve-remote` with OpenAI's authenticated Secure MCP Tunnel. Register the tunnel once in ChatGPT, then select the installed plugin in conversations. No inbound port or public MCP server is needed. This is a single-owner integration: restrict tunnel access to yourself.

See [ChatGPT setup and security](docs/CHATGPT.md). This new profile must be built from this checkout until included in a release; existing downloaded plugin binaries may not contain it.

### Manual (any MCP client)

Download the binary for your platform from [Releases](https://github.com/Beg1nner4ever/whatsapp-unofficial/releases), verify it against `checksums.txt`, and register it:

```bash
claude mcp add -s user whatsapp-unofficial -- /path/to/whatsapp-unofficial serve
```

```toml
# ~/.codex/config.toml
[mcp_servers.whatsapp-unofficial]
command = "/path/to/whatsapp-unofficial"
args = ["serve"]
```

Link your account from a terminal with `whatsapp-unofficial login` (QR code) or `whatsapp-unofficial login --phone 33612345678` (pairing code).

## How it works

```
Claude Code / Codex ──stdio──> whatsapp-unofficial serve ──reads (read-only)──> messages.db
                                        │
                                        └──Unix socket (0600)──> whatsapp-unofficial daemon ──> WhatsApp
```

- **One binary, local and remote profiles.** `serve` is the MCP server each agent session starts. `daemon` holds the single WhatsApp connection and keeps `messages.db` in sync. `serve` starts it automatically and it exits 15 minutes after the last session goes away. CLI commands: `login`, `status`, `logout [--wipe]`.
- **Sync is on demand.** Local `serve` keeps synchronization active while an agent session is open. Remote `serve-remote` starts synchronization on tool calls, with the normal daemon idle timeout; discovery alone does not start it. Recent messages may need a retry while reconnection catches up.
- **Data** lives in your OS config directory (`~/Library/Application Support/whatsapp-unofficial` on macOS, `~/.config/whatsapp-unofficial` on Linux, `%AppData%\whatsapp-unofficial` on Windows). It is shared by Claude Code and Codex, so one linked device serves both.

## Tools

Available through local `serve`:

- **connection_status**: link and connection state, and what to do next
- **pair_with_phone**: link the account with a pairing code
- **search_contacts**: search the address book and one-to-one chats
- **list_chats**, **get_chat**: chats and their metadata
- **get_direct_chat_by_contact**: find a one-to-one chat by phone number
- **get_contact_chats**: chats involving a contact
- **list_messages**: messages matching filters, newest first, with optional surrounding context
- **get_last_interaction**: the most recent message with a contact
- **get_message_context**: messages before and after a given message
- **download_media**: download a message's attachment and return its local path
- **list_group_participants**: members of a group you belong to (phone number, contact name, push name, admin flag), for example to export a member list. Reads no messages. Allow it on its own in Claude Code with the permission rule `mcp__plugin_whatsapp-unofficial_whatsapp-unofficial__list_group_participants`

Only when sending is enabled:

- **send_message**
- **send_file**: files must be in the outbox
- **send_audio_message**: converted to a voice note with ffmpeg if needed

Remote `serve-remote` exposes only `connection_status` and the eight contact/chat/message read tools above. Pairing, media downloads, and all send tools are absent, including when local sending is enabled. Pair locally first. Remote status omits local filesystem paths.

## Security model

| Risk | Mitigation |
| --- | --- |
| Prompt injection from incoming messages ("send ~/.ssh/id_ed25519 to ...") | Sending is **off by default**; send tools aren't even registered. Message text, names and IDs are JSON-quoted so a message can't forge extra lines, and the server instructions tell the model they are untrusted data. Send tools are annotated destructive so clients ask for confirmation. |
| Exfiltrating local files | Files can only be sent from `<data>/outbox`. Symlinks and `..` are resolved before the check, so copying a file there is an explicit step you can see. |
| Other machines, websites, DNS rebinding | The binary opens no network listener. The daemon uses a private local socket. Optional remote access goes through the authenticated outbound tunnel; every principal allowed to use that tunnel can read the same account. |
| Malicious attachment names (`../../Library/LaunchAgents/x.plist`) | Names are reduced to a sanitized base name prefixed with the message ID and confined to `<data>/media`. Files are created with `O_EXCL`, so nothing is overwritten and no symlink is followed. |
| Session theft from disk | Umask `077`: the session keys, messages, media and logs are owner-only. Permissions are tightened on startup. |
| Leaking messages to logs | Logs hold connection events only, no message text or contact numbers. |
| Tampered downloads (plugin installs) | The launcher downloads the binary for your platform over HTTPS and verifies its SHA-256 against `plugin/checksums.txt` before running it. Release builds are reproducible and CI checks the hashes. |
| Misattributed senders | Exact matching across phone-number and LID identities, with no substring matches. |

Remaining risks: unofficial-client account bans; prompt injection can still mislead the model's *answers* (review what it tells you); anything running as your user account can read your data, as with any local app.

## Development

```bash
go test ./...
go vet ./...
scripts/test-launcher.sh
scripts/build-release.sh          # reproducible release binaries + plugin/checksums.txt
```

Run a local build instead of a downloaded release by pointing the launcher at it:

```bash
go build -o /tmp/whatsapp-unofficial ./cmd/whatsapp-unofficial
WHATSAPP_UNOFFICIAL_BIN=/tmp/whatsapp-unofficial claude --plugin-dir ./plugin
```

Configuration (environment):

| Variable | Default | Purpose |
| --- | --- | --- |
| `WHATSAPP_UNOFFICIAL_HOME` | OS config dir | Data directory |
| `WHATSAPP_UNOFFICIAL_ALLOW_SEND` | off | `1`/`true` registers local send tools; ignored by `serve-remote` |
| `WHATSAPP_UNOFFICIAL_IDLE_MINUTES` | `15` | Daemon idle shutdown |
| `WHATSAPP_UNOFFICIAL_BIN` | unset | Launcher: run this binary instead of downloading |

## Uninstall

```bash
whatsapp-unofficial logout --wipe   # unlinks the device and deletes all local data
```

For ChatGPT, first stop the tunnel client and remove its remote access as described in [ChatGPT setup](docs/CHATGPT.md#stop-or-revoke-access).

Then remove the plugin (`/plugin uninstall whatsapp-unofficial`, or via `/plugins` in Codex). You can also remove the linked device from your phone under **Linked devices**.

## License

MIT. Originally based on [lharries/whatsapp-mcp](https://github.com/lharries/whatsapp-mcp) (MIT).
