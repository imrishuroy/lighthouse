package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	identityv1 "github.com/imrishuroy/lighthouse/gen/lighthouse/identity/v1"
	"github.com/imrishuroy/lighthouse/gen/lighthouse/identity/v1/identityv1connect"
	"github.com/imrishuroy/lighthouse/internal/platform/rpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// orgStub is an OrganizationServiceClient whose methods do whatever the test says.
type orgStub struct {
	identityv1connect.OrganizationServiceClient
	create func(context.Context, *identityv1.CreateOrganizationRequest) (*identityv1.CreateOrganizationResponse, error)
	get    func(context.Context, *identityv1.GetOrganizationRequest) (*identityv1.GetOrganizationResponse, error)
}

func (s *orgStub) CreateOrganization(ctx context.Context, req *identityv1.CreateOrganizationRequest) (*identityv1.CreateOrganizationResponse, error) {
	return s.create(ctx, req)
}

func (s *orgStub) GetOrganization(ctx context.Context, req *identityv1.GetOrganizationRequest) (*identityv1.GetOrganizationResponse, error) {
	return s.get(ctx, req)
}

var quiet = slog.New(slog.DiscardHandler)

// newAPI returns an API with controllable create and get functions.
func newAPI(
	create func(context.Context, *identityv1.CreateOrganizationRequest) (*identityv1.CreateOrganizationResponse, error),
	get func(context.Context, *identityv1.GetOrganizationRequest) (*identityv1.GetOrganizationResponse, error),
) *API {
	return New(quiet, &orgStub{create: create, get: get})
}

func sampleOrg() *identityv1.Organization {
	return &identityv1.Organization{
		Id:        "0193f1b0-aaaa-7000-b000-000000000001",
		Name:      "Acme Inc",
		Slug:      "acme",
		CreatedAt: timestamppb.New(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)),
	}
}

func TestCreateOrganization(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		createErr  error
		wantStatus int
		wantCode   string
		wantSlug   string
	}{
		{
			name:       "success",
			body:       `{"name":"Acme Inc","slug":"acme"}`,
			wantStatus: http.StatusCreated,
			wantSlug:   "acme",
		},
		{
			name:       "malformed JSON",
			body:       `{"name":`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_argument",
		},
		{
			name:       "unknown field",
			body:       `{"name":"Acme","slug":"acme","extra":"field"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_argument",
		},
		{
			name:       "trailing data",
			body:       `{"name":"Acme","slug":"acme"}{}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_argument",
		},
		{
			name:       "validation error from identity",
			body:       `{"name":"","slug":"acme"}`,
			createErr:  connect.NewError(connect.CodeInvalidArgument, errors.New("name must be 1 to 100 characters")),
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_argument",
		},
		{
			name:       "slug already taken",
			body:       `{"name":"Acme Inc","slug":"acme"}`,
			createErr:  connect.NewError(connect.CodeAlreadyExists, errors.New("slug is already taken")),
			wantStatus: http.StatusConflict,
			wantCode:   "already_exists",
		},
		{
			name:       "internal error hidden from caller",
			body:       `{"name":"Acme Inc","slug":"acme"}`,
			createErr:  errors.New("pq: connection refused"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			create := func(_ context.Context, req *identityv1.CreateOrganizationRequest) (*identityv1.CreateOrganizationResponse, error) {
				if tt.createErr != nil {
					return nil, tt.createErr
				}
				return &identityv1.CreateOrganizationResponse{Organization: sampleOrg()}, nil
			}
			api := newAPI(create, nil)
			rec := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/v1/organizations", strings.NewReader(tt.body))
			api.Handler().ServeHTTP(rec, r)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.wantCode != "" {
				var p problem
				if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
					t.Fatalf("decode problem: %v", err)
				}
				if p.Code != tt.wantCode {
					t.Fatalf("got code %q, want %q", p.Code, tt.wantCode)
				}
			}
			if tt.wantSlug != "" {
				var org organization
				if err := json.NewDecoder(rec.Body).Decode(&org); err != nil {
					t.Fatalf("decode org: %v", err)
				}
				if org.Slug != tt.wantSlug {
					t.Fatalf("got slug %q, want %q", org.Slug, tt.wantSlug)
				}
				if loc := rec.Header().Get("Location"); !strings.HasSuffix(loc, org.ID) {
					t.Fatalf("Location header %q doesn't end with id %q", loc, org.ID)
				}
			}
		})
	}
}

func TestGetOrganization(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		getErr     error
		wantStatus int
		wantCode   string
		wantSlug   string
	}{
		{
			name:       "success",
			id:         "0193f1b0-aaaa-7000-b000-000000000001",
			wantStatus: http.StatusOK,
			wantSlug:   "acme",
		},
		{
			name:       "not found",
			id:         "0193f1b0-aaaa-7000-b000-000000000002",
			getErr:     connect.NewError(connect.CodeNotFound, errors.New("organization not found")),
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
		},
		{
			name:       "invalid id",
			id:         "not-a-uuid",
			getErr:     connect.NewError(connect.CodeInvalidArgument, errors.New("id must be a UUID")),
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_argument",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			get := func(_ context.Context, req *identityv1.GetOrganizationRequest) (*identityv1.GetOrganizationResponse, error) {
				if tt.getErr != nil {
					return nil, tt.getErr
				}
				return &identityv1.GetOrganizationResponse{Organization: sampleOrg()}, nil
			}
			api := newAPI(nil, get)
			rec := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/organizations/"+tt.id, nil)
			api.Handler().ServeHTTP(rec, r)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.wantCode != "" {
				var p problem
				if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
					t.Fatalf("decode problem: %v", err)
				}
				if p.Code != tt.wantCode {
					t.Fatalf("got code %q, want %q", p.Code, tt.wantCode)
				}
			}
			if tt.wantSlug != "" {
				var org organization
				if err := json.NewDecoder(rec.Body).Decode(&org); err != nil {
					t.Fatalf("decode org: %v", err)
				}
				if org.Slug != tt.wantSlug {
					t.Fatalf("got slug %q, want %q", org.Slug, tt.wantSlug)
				}
			}
		})
	}
}

func TestErrorCodeMapping(t *testing.T) {
	tests := []struct {
		code       connect.Code
		wantStatus int
	}{
		{connect.CodeInvalidArgument, http.StatusBadRequest},
		{connect.CodeNotFound, http.StatusNotFound},
		{connect.CodeAlreadyExists, http.StatusConflict},
		{connect.CodeUnavailable, http.StatusServiceUnavailable},
		{connect.CodeDeadlineExceeded, http.StatusGatewayTimeout},
		{connect.CodeInternal, http.StatusInternalServerError},
		{connect.CodeUnknown, http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.code.String(), func(t *testing.T) {
			get := func(_ context.Context, _ *identityv1.GetOrganizationRequest) (*identityv1.GetOrganizationResponse, error) {
				return nil, connect.NewError(tt.code, errors.New("some error"))
			}
			api := newAPI(nil, get)
			rec := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/organizations/abc", nil)
			api.Handler().ServeHTTP(rec, r)

			if rec.Code != tt.wantStatus {
				t.Fatalf("code %s: got status %d, want %d", tt.code, rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestObserve(t *testing.T) {
	get := func(_ context.Context, _ *identityv1.GetOrganizationRequest) (*identityv1.GetOrganizationResponse, error) {
		return &identityv1.GetOrganizationResponse{Organization: sampleOrg()}, nil
	}
	api := newAPI(nil, get)
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/v1/organizations/0193f1b0-aaaa-7000-b000-000000000001", nil)
	api.Handler().ServeHTTP(rec, r)

	id := rec.Header().Get(rpc.HeaderRequestID)
	if len(id) != 26 {
		t.Fatalf("expected a 26-char request ID in %s header, got %q", rpc.HeaderRequestID, id)
	}
}

func TestFiveXXHidesMessage(t *testing.T) {
	get := func(_ context.Context, _ *identityv1.GetOrganizationRequest) (*identityv1.GetOrganizationResponse, error) {
		return nil, errors.New("internal DB password in error")
	}
	api := newAPI(nil, get)
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/v1/organizations/abc", nil)
	api.Handler().ServeHTTP(rec, r)

	var p problem
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if strings.Contains(p.Message, "password") {
		t.Fatalf("5xx leaked internal message: %q", p.Message)
	}
	if p.Message != http.StatusText(http.StatusInternalServerError) {
		t.Fatalf("5xx message should be %q, got %q", http.StatusText(http.StatusInternalServerError), p.Message)
	}
}
