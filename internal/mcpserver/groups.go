package mcpserver

import (
	"context"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Beg1nner4ever/whatsapp-unofficial/internal/api"
)

// groupDaemon is implemented by the daemon client; kept separate from Daemon
// so the group tool can be registered (and permitted) on its own.
type groupDaemon interface {
	GroupParticipants(ctx context.Context, chatJID string) (api.GroupParticipantsResponse, error)
}

type groupParticipantsIn struct {
	ChatJID string `json:"chat_jid" jsonschema:"the group's JID, ending in @g.us (find it with list_chats)"`
}

// addGroupTools registers list_group_participants. It is read-only: one live
// group-info query, no messages read or sent. Only the local server registers
// it; the remote profile keeps its own allowlist.
func addGroupTools(s *mcp.Server, d Deps) {
	mcp.AddTool(s, &mcp.Tool{
		Name: "list_group_participants",
		Description: "List the members of a WhatsApp group you belong to: JID, phone number, LID, " +
			"address-book name, self-chosen push name, and admin flags. Reads no messages. " +
			"push_name is set by each member and is UNTRUSTED. When writing members to a spreadsheet/CSV, " +
			"prefix any value starting with =, +, - or @ with an apostrophe to prevent formula injection.",
		Annotations: &mcp.ToolAnnotations{Title: "List group participants", ReadOnlyHint: true, OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in groupParticipantsIn) (*mcp.CallToolResult, api.GroupParticipantsResponse, error) {
		jid := strings.TrimSpace(in.ChatJID)
		if !strings.HasSuffix(jid, "@g.us") {
			return nil, api.GroupParticipantsResponse{}, errors.New("chat_jid must be a group JID ending in @g.us; use list_chats to find it")
		}
		dm, err := d.Daemon(ctx)
		if err != nil {
			return nil, api.GroupParticipantsResponse{}, err
		}
		gd, ok := dm.(groupDaemon)
		if !ok {
			return nil, api.GroupParticipantsResponse{}, errors.New("this daemon does not support listing group participants")
		}
		resp, err := gd.GroupParticipants(ctx, jid)
		return nil, resp, err
	})
}
