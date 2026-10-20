package wa

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestBuildParticipants(t *testing.T) {
	pn := func(u string) types.JID { return types.NewJID(u, types.DefaultUserServer) }
	lid := func(u string) types.JID { return types.NewJID(u, types.HiddenUserServer) }

	info := &types.GroupInfo{
		JID:       types.NewJID("120363000000000001", types.GroupServer),
		GroupName: types.GroupName{Name: "Studio clients"},
		Participants: []types.GroupParticipant{
			// LID-addressed member with the phone number supplied by WhatsApp.
			{JID: lid("900000000001"), LID: lid("900000000001"), PhoneNumber: pn("33611111111")},
			// LID-only member: phone number must come from the LID map.
			{JID: lid("900000000002"), LID: lid("900000000002")},
			// Phone-number member who is a super admin.
			{JID: pn("33633333333"), IsSuperAdmin: true},
			// LID member with no known phone number and an announcement-group display name.
			{JID: lid("900000000004"), DisplayName: "+33 6** ** ** 44"},
		},
	}
	lidMap := map[string]string{"900000000002": "33622222222"}
	names := map[string][2]string{
		"33611111111@s.whatsapp.net": {"Alice Martin", "ali"},
		"33622222222@s.whatsapp.net": {"", "=HYPERLINK(\"x\")"},
		"33633333333@s.whatsapp.net": {"Studio Owner", "owner"},
	}
	got := buildParticipants(info,
		func(l types.JID) types.JID {
			if u, ok := lidMap[l.User]; ok {
				return pn(u)
			}
			return types.JID{}
		},
		func(j types.JID) (string, string) { n := names[j.String()]; return n[0], n[1] },
	)

	if got.Name != "Studio clients" || got.Count != 4 || got.ChatJID != "120363000000000001@g.us" {
		t.Fatalf("header = %+v", got)
	}
	// Admins first, then saved contacts, then everyone else by name / number.
	order := []string{"33633333333", "33611111111", "", "33622222222"}
	for i, want := range order {
		if got.Participants[i].PhoneNumber != want {
			t.Fatalf("position %d: phone %q, want %q (all: %+v)", i, got.Participants[i].PhoneNumber, want, got.Participants)
		}
	}
	owner, alice, anon, lidOnly := got.Participants[0], got.Participants[1], got.Participants[2], got.Participants[3]
	if !owner.IsAdmin || !owner.IsSuperAdmin || owner.ContactName != "Studio Owner" {
		t.Errorf("super admin = %+v", owner)
	}
	if alice.ContactName != "Alice Martin" || alice.PushName != "ali" || alice.LID != "900000000001@lid" || alice.IsAdmin {
		t.Errorf("alice = %+v", alice)
	}
	if lidOnly.PhoneNumber != "33622222222" || lidOnly.JID != "900000000002@lid" {
		t.Errorf("LID map not used: %+v", lidOnly)
	}
	if anon.PushName != "+33 6** ** ** 44" || anon.PhoneNumber != "" {
		t.Errorf("anonymous member = %+v", anon)
	}
}

func TestParseGroupJID(t *testing.T) {
	if _, err := parseGroupJID("120363000000000001@g.us"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "33611111111@s.whatsapp.net", "@g.us", "not a jid"} {
		if _, err := parseGroupJID(bad); err == nil {
			t.Errorf("parseGroupJID(%q) accepted", bad)
		}
	}
}
