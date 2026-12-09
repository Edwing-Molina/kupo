package business_test

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata"

	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
)

func TestNewBusiness(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		id       string
		bizName  string
		currency string
		timezone string
		wantErr  error
	}{
		{
			name:     "valid business",
			id:       "biz-1",
			bizName:  "Café Montejo",
			currency: "MXN",
			timezone: "America/Merida",
		},
		{
			name:     "empty id",
			id:       "",
			bizName:  "Café Montejo",
			currency: "MXN",
			timezone: "America/Merida",
			wantErr:  business.ErrInvalidBusinessID,
		},
		{
			name:     "empty name",
			id:       "biz-1",
			bizName:  "   ",
			currency: "MXN",
			timezone: "America/Merida",
			wantErr:  business.ErrInvalidBusinessName,
		},
		{
			name:     "invalid currency",
			id:       "biz-1",
			bizName:  "Café Montejo",
			currency: "123",
			timezone: "America/Merida",
			wantErr:  vo.ErrInvalidCurrency,
		},
		{
			name:     "invalid timezone",
			id:       "biz-1",
			bizName:  "Café Montejo",
			currency: "MXN",
			timezone: "Invalid/Zone",
			wantErr:  business.ErrInvalidTimezone,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := business.New(tc.id, tc.bizName, tc.currency, tc.timezone, now)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil {
				if got.Currency != vo.Currency("MXN") || got.CreatedAt.Location() != time.UTC {
					t.Fatalf("unexpected business = %+v", got)
				}
			}
		})
	}
}

func TestBusinessLocalDayRangeUTC(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 2, 30, 0, 0, time.UTC) // 20:30 del 7 dic en America/Merida (UTC-6)
	b, err := business.New("biz-1", "Café Montejo", "MXN", "America/Merida", now)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	startUTC, endUTC, err := b.LocalDayRangeUTC(now)
	if err != nil {
		t.Fatalf("LocalDayRangeUTC err: %v", err)
	}

	wantStart := time.Date(2026, 12, 7, 6, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)

	if !startUTC.Equal(wantStart) || !endUTC.Equal(wantEnd) {
		t.Fatalf("got [%v, %v), want [%v, %v)", startUTC, endUTC, wantStart, wantEnd)
	}
}
