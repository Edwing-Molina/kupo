package auth_test

import (
	"errors"
	"testing"
	"time"

	"cupones-app/internal/domain/auth"
)

func TestNewStaffUserAndLifecycle(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		id           string
		businessID   string
		fullName     string
		email        string
		passwordHash string
		role         auth.Role
		wantErr      error
	}{
		{
			name:         "valid admin",
			id:           "stf-1",
			businessID:   "biz-1",
			fullName:     "Edwing Molina",
			email:        "Admin@Kupo.mx",
			passwordHash: "$argon2id$hash",
			role:         auth.RoleAdmin,
		},
		{
			name:         "valid reception",
			id:           "stf-2",
			businessID:   "biz-1",
			fullName:     "Ana Caja",
			email:        "ana@kupo.mx",
			passwordHash: "$argon2id$hash",
			role:         auth.RoleReception,
		},
		{
			name:         "customer role not allowed for staff",
			id:           "stf-3",
			businessID:   "biz-1",
			fullName:     "Cliente",
			email:        "c@kupo.mx",
			passwordHash: "$argon2id$hash",
			role:         auth.RoleCustomer,
			wantErr:      auth.ErrInvalidRole,
		},
		{
			name:         "invalid email",
			id:           "stf-4",
			businessID:   "biz-1",
			fullName:     "Ana",
			email:        "not-an-email",
			passwordHash: "$argon2id$hash",
			role:         auth.RoleReception,
			wantErr:      auth.ErrInvalidEmail,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			u, err := auth.NewStaffUser(tc.id, tc.businessID, tc.fullName, tc.email, tc.passwordHash, tc.role, now)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil {
				if !u.IsActive() {
					t.Fatalf("expected active staff user")
				}
				u.Deactivate()
				if u.IsActive() || u.Status != auth.StaffStatusInactive {
					t.Fatalf("expected inactive after Deactivate")
				}
				u.Activate()
				if !u.IsActive() {
					t.Fatalf("expected active after Activate")
				}
			}
		})
	}
}
