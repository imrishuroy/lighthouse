package identity

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/imrishuroy/lighthouse/internal/identity/migrations"
	"github.com/imrishuroy/lighthouse/internal/platform/postgres/pgtest"
	"github.com/imrishuroy/lighthouse/internal/platform/tenant"
	"github.com/imrishuroy/lighthouse/internal/platform/tenant/tenanttest"
)

// slug returns a unique slug safe for repeated test runs against a persistent database.
// It uses the last 12 chars of a UUIDv7, which are purely random bits.
func slug(prefix string) string {
	s := uuid.NewV7().String()
	return prefix + s[len(s)-12:]
}

func TestPostgresStore(t *testing.T) {
	db := pgtest.Open(t, "identity", migrations.FS)
	store := NewPostgresStore(db)

	t.Run("create and get", func(t *testing.T) {
		org := Organization{ID: uuid.NewV7(), Name: "Acme Inc", Slug: slug("pg-acme-"), CreatedAt: time.Now().UTC()}
		if err := store.Create(t.Context(), org); err != nil {
			t.Fatal(err)
		}
		got, err := store.Get(t.Context(), org.ID)
		if err != nil || got.Slug != org.Slug {
			t.Fatalf("got %v, %v", got, err)
		}
	})

	t.Run("duplicate slug", func(t *testing.T) {
		s := slug("pg-dup-")
		a := Organization{ID: uuid.NewV7(), Name: "A", Slug: s, CreatedAt: time.Now().UTC()}
		b := Organization{ID: uuid.NewV7(), Name: "B", Slug: s, CreatedAt: time.Now().UTC()}
		if err := store.Create(t.Context(), a); err != nil {
			t.Fatal(err)
		}
		if err := store.Create(t.Context(), b); !errors.Is(err, ErrSlugTaken) {
			t.Fatalf("got %v, want ErrSlugTaken", err)
		}
	})

	t.Run("get not found", func(t *testing.T) {
		_, err := store.Get(t.Context(), uuid.NewV7())
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("got %v, want ErrNotFound", err)
		}
	})

	t.Run("add and list members", func(t *testing.T) {
		org := Organization{ID: uuid.NewV7(), Name: "Acme", Slug: slug("pg-mem-"), CreatedAt: time.Now().UTC()}
		if err := store.Create(t.Context(), org); err != nil {
			t.Fatal(err)
		}
		ctx := tenant.With(t.Context(), org.ID)
		m, err := store.AddMember(ctx, "ada@acme.test", "owner")
		if err != nil || m.Email != "ada@acme.test" {
			t.Fatalf("add member: %v, %v", m, err)
		}
		members, err := store.ListMembers(ctx)
		if err != nil || len(members) != 1 || members[0].Email != "ada@acme.test" {
			t.Fatalf("list members: %v, %v", members, err)
		}
	})

	t.Run("duplicate member", func(t *testing.T) {
		org := Organization{ID: uuid.NewV7(), Name: "Dup", Slug: slug("pg-dupm-"), CreatedAt: time.Now().UTC()}
		if err := store.Create(t.Context(), org); err != nil {
			t.Fatal(err)
		}
		ctx := tenant.With(t.Context(), org.ID)
		if _, err := store.AddMember(ctx, "dup@test.test", "owner"); err != nil {
			t.Fatal(err)
		}
		if _, err := store.AddMember(ctx, "dup@test.test", "admin"); !errors.Is(err, ErrMemberExists) {
			t.Fatalf("got %v, want ErrMemberExists", err)
		}
	})

	t.Run("member org not found", func(t *testing.T) {
		ctx := tenant.With(t.Context(), uuid.NewV7()) // org that doesn't exist
		if _, err := store.AddMember(ctx, "ghost@test.test", "member"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("got %v, want ErrNotFound", err)
		}
	})
}

// TestMembersRLS proves that the row-level security policy on members keeps tenants apart.
func TestMembersRLS(t *testing.T) {
	db := pgtest.Open(t, "identity", migrations.FS)
	store := NewPostgresStore(db)

	a := Organization{ID: uuid.NewV7(), Name: "Org A", Slug: slug("rls-a-"), CreatedAt: time.Now().UTC()}
	b := Organization{ID: uuid.NewV7(), Name: "Org B", Slug: slug("rls-b-"), CreatedAt: time.Now().UTC()}
	for _, org := range []Organization{a, b} {
		if err := store.Create(t.Context(), org); err != nil {
			t.Fatal(err)
		}
	}

	tenanttest.NoLeak(t, db, "members",
		"INSERT INTO members (tenant_id, email, role) VALUES ($1, 'rls@test.test', 'member') RETURNING id",
		a.ID, b.ID,
	)
}
