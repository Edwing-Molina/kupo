package customer_test

import (
	"errors"
	"testing"
	"time"

	"cupones-app/internal/domain/customer"
	"cupones-app/internal/domain/vo"
)

func TestNewCustomer(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		id           string
		fullName     string
		phone        string
		email        string
		passwordHash string
		qrToken      string
		wantErr      error
	}{
		{
			name:         "valid with phone and email",
			id:           "cus-1",
			fullName:     "Carlos Pérez",
			phone:        "+52 999 123 4567",
			email:        "Carlos@Example.com",
			passwordHash: "$argon2id$hash",
			qrToken:      "01JEX5K8W9ABC123",
		},
		{
			name:         "valid with phone only",
			id:           "cus-2",
			fullName:     "María López",
			phone:        "+529991234568",
			email:        "",
			passwordHash: "$argon2id$hash",
			qrToken:      "01JEX5K8W9ABC124",
		},
		{
			name:         "invalid phone",
			id:           "cus-3",
			fullName:     "María",
			phone:        "9991234567",
			passwordHash: "$argon2id$hash",
			qrToken:      "01JEX5K8W9ABC125",
			wantErr:      vo.ErrInvalidPhone,
		},
		{
			name:         "empty qr token",
			id:           "cus-4",
			fullName:     "María",
			phone:        "+529991234568",
			passwordHash: "$argon2id$hash",
			qrToken:      "  ",
			wantErr:      customer.ErrInvalidQRToken,
		},
		{
			name:         "invalid optional email",
			id:           "cus-5",
			fullName:     "María",
			phone:        "+529991234568",
			email:        "bad-email",
			passwordHash: "$argon2id$hash",
			qrToken:      "01JEX5K8W9ABC126",
			wantErr:      customer.ErrInvalidEmail,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := customer.New(tc.id, tc.fullName, tc.phone, tc.email, tc.passwordHash, tc.qrToken, now)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil {
				if c.Phone != vo.Phone("+529991234567") && c.Phone != vo.Phone("+529991234568") {
					t.Fatalf("unexpected phone = %q", c.Phone)
				}
			}
		})
	}
}
