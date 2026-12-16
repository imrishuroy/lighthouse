package identity

import (
	"strings"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	identityv1 "github.com/imrishuroy/lighthouse/gen/lighthouse/identity/v1"
)

// newStoreWithOrg creates a MemoryStore and pre-creates one organization, returning both.
func newStoreWithOrg(t *testing.T) (*MemoryStore, string) {
	t.Helper()
	store := NewMemoryStore()
	res, err := NewHandler(store).CreateOrganization(t.Context(), &identityv1.CreateOrganizationRequest{
		Name: "Acme Inc", Slug: "acme",
	})
	if err != nil {
		t.Fatal(err)
	}
	return store, res.GetOrganization().GetId()
}

func TestCreateOrganization(t *testing.T) {
	const ok = connect.Code(0)
	tests := []struct {
		name, orgName, slug string
		want                connect.Code
	}{
		{"a good one", "Acme Inc", "acme", ok},
		{"dashes inside", "Acme Europe", "acme-eu-2", ok},
		{"the same slug again", "Another Acme", "acme", connect.CodeAlreadyExists},
		{"no name", "   ", "nameless", connect.CodeInvalidArgument},
		{"a name that's too long", strings.Repeat("a", 101), "long-name", connect.CodeInvalidArgument},
		{"a slug that's too short", "Short", "ab", connect.CodeInvalidArgument},
		{"capitals in the slug", "Capitals", "Acme", connect.CodeInvalidArgument},
		{"spaces in the slug", "Spaces", "acme inc", connect.CodeInvalidArgument},
		{"a dash at the end", "Dash", "acme-", connect.CodeInvalidArgument},
		{"two dashes in a row", "Dashes", "acme--eu", connect.CodeInvalidArgument},
	}
	h := NewHandler(NewMemoryStore()) // one store for every case, so the third one collides
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &identityv1.CreateOrganizationRequest{Name: tt.orgName, Slug: tt.slug}
			res, err := h.CreateOrganization(t.Context(), req)
			if tt.want != ok {
				if connect.CodeOf(err) != tt.want {
					t.Fatalf("got %v, want %s", err, tt.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			id, err := uuid.Parse(res.GetOrganization().GetId())
			if err != nil || id[6]>>4 != 7 { // the version is the high half of byte 6
				t.Fatalf("id %q isn't a UUIDv7", res.GetOrganization().GetId())
			}
		})
	}
}

func TestGetOrganization(t *testing.T) {
	h := NewHandler(NewMemoryStore())
	req := &identityv1.CreateOrganizationRequest{Name: "Acme Inc", Slug: "acme"}
	created, err := h.CreateOrganization(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, id string
		want     connect.Code
	}{
		{"the one we made", created.GetOrganization().GetId(), 0},
		{"an ID nobody has", uuid.NewV7().String(), connect.CodeNotFound},
		{"not a UUID", "acme", connect.CodeInvalidArgument},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := h.GetOrganization(t.Context(), &identityv1.GetOrganizationRequest{Id: tt.id})
			if tt.want != 0 {
				if connect.CodeOf(err) != tt.want {
					t.Fatalf("got %v, want %s", err, tt.want)
				}
				return
			}
			if err != nil || res.GetOrganization().GetSlug() != "acme" {
				t.Fatalf("got %v, %v", res, err)
			}
		})
	}
}

func TestAddMember(t *testing.T) {
	const ok = connect.Code(0)
	store, orgID := newStoreWithOrg(t)
	h := NewMemberHandler(store)
	tests := []struct {
		name, orgID, email, role string
		want                     connect.Code
	}{
		// one store across all cases: the duplicate runs after the first add
		{"good add", orgID, "ada@acme.test", "owner", ok},
		{"duplicate email", orgID, "ada@acme.test", "admin", connect.CodeAlreadyExists},
		{"bad org ID", "not-a-uuid", "bob@acme.test", "member", connect.CodeInvalidArgument},
		{"bad email", orgID, "not-an-email", "member", connect.CodeInvalidArgument},
		{"email with display name", orgID, "Ada <ada@acme.test>", "member", connect.CodeInvalidArgument},
		{"bad role", orgID, "carol@acme.test", "superuser", connect.CodeInvalidArgument},
		{"org not found", uuid.NewV7().String(), "dan@acme.test", "member", connect.CodeNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &identityv1.AddMemberRequest{OrganizationId: tt.orgID, Email: tt.email, Role: tt.role}
			res, err := h.AddMember(t.Context(), req)
			if tt.want != ok {
				if connect.CodeOf(err) != tt.want {
					t.Fatalf("got %v, want %s", err, tt.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if res.GetMember().GetEmail() != tt.email {
				t.Fatalf("got email %q, want %q", res.GetMember().GetEmail(), tt.email)
			}
		})
	}
}

func TestListMembers(t *testing.T) {
	store, orgID := newStoreWithOrg(t)
	h := NewMemberHandler(store)

	t.Run("empty", func(t *testing.T) {
		res, err := h.ListMembers(t.Context(), &identityv1.ListMembersRequest{OrganizationId: orgID})
		if err != nil || len(res.GetMembers()) != 0 {
			t.Fatalf("got %d members, %v", len(res.GetMembers()), err)
		}
	})

	t.Run("bad org ID", func(t *testing.T) {
		_, err := h.ListMembers(t.Context(), &identityv1.ListMembersRequest{OrganizationId: "not-a-uuid"})
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("got %v, want CodeInvalidArgument", err)
		}
	})

	if _, err := h.AddMember(t.Context(), &identityv1.AddMemberRequest{
		OrganizationId: orgID, Email: "ada@acme.test", Role: "owner",
	}); err != nil {
		t.Fatal(err)
	}

	t.Run("one member", func(t *testing.T) {
		res, err := h.ListMembers(t.Context(), &identityv1.ListMembersRequest{OrganizationId: orgID})
		if err != nil || len(res.GetMembers()) != 1 {
			t.Fatalf("got %d members, %v", len(res.GetMembers()), err)
		}
		if got := res.GetMembers()[0].GetEmail(); got != "ada@acme.test" {
			t.Fatalf("got email %q, want ada@acme.test", got)
		}
	})
}
