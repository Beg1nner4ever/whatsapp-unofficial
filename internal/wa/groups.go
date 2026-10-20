package wa

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"go.mau.fi/whatsmeow/types"

	"github.com/Beg1nner4ever/whatsapp-unofficial/internal/api"
)

// GroupParticipants returns the members of a group the account belongs to.
// It is a single read-only group-info query: no messages are read or sent.
func (c *Client) GroupParticipants(ctx context.Context, chatJID string) (api.GroupParticipantsResponse, error) {
	if !c.cli.IsConnected() || !c.cli.IsLoggedIn() {
		return api.GroupParticipantsResponse{}, errors.New("not connected to WhatsApp")
	}
	jid, err := parseGroupJID(chatJID)
	if err != nil {
		return api.GroupParticipantsResponse{}, err
	}
	info, err := c.cli.GetGroupInfo(ctx, jid)
	if err != nil {
		return api.GroupParticipantsResponse{}, fmt.Errorf("get group info (are you still a member?): %w", err)
	}
	return buildParticipants(info, c.pnForLID, c.contactNames), nil
}

func parseGroupJID(s string) (types.JID, error) {
	jid, err := types.ParseJID(strings.TrimSpace(s))
	if err != nil || jid.Server != types.GroupServer || jid.User == "" {
		return types.JID{}, fmt.Errorf("%q is not a group JID; group JIDs end in @g.us (see list_chats)", s)
	}
	return jid, nil
}

func (c *Client) pnForLID(lid types.JID) types.JID {
	pn, err := c.cli.Store.LIDs.GetPNForLID(context.Background(), lid)
	if err != nil {
		return types.JID{}
	}
	return pn
}

// contactNames returns the address-book name and the member's own push name.
func (c *Client) contactNames(jid types.JID) (string, string) {
	contact, err := c.cli.Store.Contacts.GetContact(context.Background(), jid)
	if err != nil || !contact.Found {
		return "", ""
	}
	saved := contact.FullName
	if saved == "" {
		saved = contact.FirstName
	}
	push := contact.PushName
	if push == "" {
		push = contact.BusinessName
	}
	return saved, push
}

// buildParticipants converts group info into the API shape: it resolves phone
// numbers for LID-addressed members, attaches names, and sorts admins first,
// then saved contacts, then by name.
func buildParticipants(info *types.GroupInfo, pnForLID func(types.JID) types.JID, names func(types.JID) (string, string)) api.GroupParticipantsResponse {
	out := make([]api.GroupParticipant, 0, len(info.Participants))
	for _, p := range info.Participants {
		pn := p.PhoneNumber
		if pn.IsEmpty() && p.JID.Server == types.DefaultUserServer {
			pn = p.JID
		}
		lid := p.LID
		if lid.IsEmpty() && p.JID.Server == types.HiddenUserServer {
			lid = p.JID
		}
		if pn.IsEmpty() && !lid.IsEmpty() {
			pn = pnForLID(lid)
		}

		member := api.GroupParticipant{
			JID:          p.JID.ToNonAD().String(),
			IsAdmin:      p.IsAdmin || p.IsSuperAdmin,
			IsSuperAdmin: p.IsSuperAdmin,
		}
		if !pn.IsEmpty() {
			member.PhoneNumber = pn.User
			member.ContactName, member.PushName = names(pn.ToNonAD())
		}
		if !lid.IsEmpty() {
			member.LID = lid.ToNonAD().String()
			if member.ContactName == "" && member.PushName == "" {
				member.ContactName, member.PushName = names(lid.ToNonAD())
			}
		}
		if member.PushName == "" {
			member.PushName = p.DisplayName // anonymous members of announcement groups
		}
		out = append(out, member)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsAdmin != out[j].IsAdmin {
			return out[i].IsAdmin
		}
		// Members saved in the address book before strangers.
		if (out[i].ContactName != "") != (out[j].ContactName != "") {
			return out[i].ContactName != ""
		}
		return sortKey(out[i]) < sortKey(out[j])
	})
	return api.GroupParticipantsResponse{
		ChatJID:      info.JID.String(),
		Name:         info.Name,
		Count:        len(out),
		Participants: out,
	}
}

func sortKey(p api.GroupParticipant) string {
	for _, s := range []string{p.ContactName, p.PushName, p.PhoneNumber, p.JID} {
		if s != "" {
			return strings.ToLower(s)
		}
	}
	return ""
}
