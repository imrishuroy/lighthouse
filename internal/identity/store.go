// Package identity is Lighthouse's identity service: organizations today, users and roles soon.
package identity

import (
	"context"
	"errors"
	"sync"
	"time"
	"uuid"

	"github.com/imrishuroy/lighthouse/internal/platform/tenant"
)

// An Organization is a tenant: one customer account, and the owner of everything in it.
type Organization struct {
	ID        uuid.UUID
	Name      string
	Slug      string
	CreatedAt time.Time
}

// What a Store can say went wrong.
var (
	ErrNotFound  = errors.New("organization not found")
	ErrSlugTaken = errors.New("slug is already taken")
)

// A Store keeps organizations. The handler doesn't know where.
type Store interface {
	Create(ctx context.Context, org Organization) error
	Get(ctx context.Context, id uuid.UUID) (Organization, error)
}

// MemoryStore is a Store and a MemberStore in maps, behind a mutex. A restart forgets everything.
type MemoryStore struct {
	mu      sync.Mutex
	orgs    map[uuid.UUID]Organization
	slugs   map[string]bool
	members map[uuid.UUID][]Member // keyed by org (tenant) ID
	emails  map[string]bool        // "orgID:email" pairs already used
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		orgs:    map[uuid.UUID]Organization{},
		slugs:   map[string]bool{},
		members: map[uuid.UUID][]Member{},
		emails:  map[string]bool{},
	}
}

// Create adds org, or returns ErrSlugTaken.
func (s *MemoryStore) Create(ctx context.Context, org Organization) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.slugs[org.Slug] {
		return ErrSlugTaken
	}
	s.orgs[org.ID], s.slugs[org.Slug] = org, true
	return nil
}

// Get returns the organization with this ID, or ErrNotFound.
func (s *MemoryStore) Get(ctx context.Context, id uuid.UUID) (Organization, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	org, ok := s.orgs[id]
	if !ok {
		return Organization{}, ErrNotFound
	}
	return org, nil
}

// AddMember adds a member to the org in ctx, or returns ErrNotFound / ErrMemberExists.
func (s *MemoryStore) AddMember(ctx context.Context, email, role string) (Member, error) {
	org, ok := tenant.From(ctx)
	if !ok {
		return Member{}, tenant.ErrNoTenant
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.orgs[org]; !exists {
		return Member{}, ErrNotFound
	}
	key := org.String() + ":" + email
	if s.emails[key] {
		return Member{}, ErrMemberExists
	}
	m := Member{ID: uuid.NewV7(), TenantID: org, Email: email, Role: role, CreatedAt: time.Now().UTC()}
	s.members[org] = append(s.members[org], m)
	s.emails[key] = true
	return m, nil
}

// ListMembers returns the members of the org in ctx, in insertion order.
func (s *MemoryStore) ListMembers(ctx context.Context) ([]Member, error) {
	org, ok := tenant.From(ctx)
	if !ok {
		return nil, tenant.ErrNoTenant
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Member{}, s.members[org]...), nil
}
