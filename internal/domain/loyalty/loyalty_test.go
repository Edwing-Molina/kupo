package loyalty_test

import (
	"errors"
	"testing"
	"time"

	"cupones-app/internal/domain/loyalty"
	"cupones-app/internal/domain/vo"
)

func TestStampExpirationCalculateExpiresAt(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		value   int
		unit    loyalty.ExpirationUnit
		want    time.Time
		wantErr error
	}{
		{name: "10 days", value: 10, unit: loyalty.UnitDays, want: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)},
		{name: "2 weeks", value: 2, unit: loyalty.UnitWeeks, want: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)},
		{name: "3 months", value: 3, unit: loyalty.UnitMonths, want: time.Date(2027, 3, 8, 12, 0, 0, 0, time.UTC)},
		{name: "1 year", value: 1, unit: loyalty.UnitYears, want: time.Date(2027, 12, 8, 12, 0, 0, 0, time.UTC)},
		{name: "zero value", value: 0, unit: loyalty.UnitDays, wantErr: loyalty.ErrInvalidStampExpiration},
		{name: "invalid unit", value: 5, unit: loyalty.ExpirationUnit("HOURS"), wantErr: loyalty.ErrInvalidStampExpiration},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			exp, err := loyalty.NewStampExpiration(tc.value, tc.unit)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil {
				got := exp.CalculateExpiresAt(base)
				if !got.Equal(tc.want) || got.Location() != time.UTC {
					t.Fatalf("got = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestNewLoyaltyProgram(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	maxPerDay := 1
	zero := 0
	exp, _ := loyalty.NewStampExpiration(3, loyalty.UnitMonths)

	tests := []struct {
		name    string
		params  loyalty.ProgramParams
		wantErr error
	}{
		{
			name: "valid free reward program",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      8,
				RewardType:      loyalty.RewardFree,
				RewardTitle:     "Café americano gratis",
				RewardValidDays: 30,
				StampExpiration: &exp,
				MaxStampsPerDay: &maxPerDay,
			},
		},
		{
			name: "valid percentage reward program",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      5,
				RewardType:      loyalty.RewardPercentage,
				RewardValue:     25,
				RewardValidDays: 15,
			},
		},
		{
			name: "valid fixed amount reward program",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      10,
				RewardType:      loyalty.RewardFixedAmount,
				RewardValue:     5000,
				RewardCurrency:  vo.Currency("MXN"),
				RewardValidDays: 60,
			},
		},
		{
			name: "zero stamps goal",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      0,
				RewardType:      loyalty.RewardFree,
				RewardTitle:     "Gratis",
				RewardValidDays: 30,
			},
			wantErr: loyalty.ErrInvalidStampsGoal,
		},
		{
			name: "invalid percentage over 100",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      5,
				RewardType:      loyalty.RewardPercentage,
				RewardValue:     101,
				RewardValidDays: 30,
			},
			wantErr: loyalty.ErrInvalidRewardConfig,
		},
		{
			name: "invalid max stamps per day zero",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      5,
				RewardType:      loyalty.RewardFree,
				RewardTitle:     "Gratis",
				RewardValidDays: 30,
				MaxStampsPerDay: &zero,
			},
			wantErr: loyalty.ErrInvalidDailyLimit,
		},
		{
			name: "invalid reward valid days",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      5,
				RewardType:      loyalty.RewardFree,
				RewardTitle:     "Gratis",
				RewardValidDays: 0,
			},
			wantErr: loyalty.ErrInvalidRewardConfig,
		},
		{
			name: "invalid fixed amount zero",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      5,
				RewardType:      loyalty.RewardFixedAmount,
				RewardValue:     0,
				RewardCurrency:  vo.Currency("MXN"),
				RewardValidDays: 30,
			},
			wantErr: loyalty.ErrInvalidRewardConfig,
		},
		{
			name: "invalid fixed amount currency",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      5,
				RewardType:      loyalty.RewardFixedAmount,
				RewardValue:     500,
				RewardCurrency:  vo.Currency("12"),
				RewardValidDays: 30,
			},
			wantErr: loyalty.ErrInvalidRewardConfig,
		},
		{
			name: "empty free reward title",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      5,
				RewardType:      loyalty.RewardFree,
				RewardTitle:     "  ",
				RewardValidDays: 30,
			},
			wantErr: loyalty.ErrInvalidRewardConfig,
		},
		{
			name: "unknown reward type",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      5,
				RewardType:      loyalty.RewardType("POINTS"),
				RewardValidDays: 30,
			},
			wantErr: loyalty.ErrInvalidRewardConfig,
		},
		{
			name: "invalid stamp expiration inside program",
			params: loyalty.ProgramParams{
				BusinessID:      "biz-1",
				StampsGoal:      5,
				RewardType:      loyalty.RewardFree,
				RewardTitle:     "Gratis",
				RewardValidDays: 30,
				StampExpiration: &loyalty.StampExpiration{Value: -1, Unit: loyalty.UnitDays},
			},
			wantErr: loyalty.ErrInvalidStampExpiration,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := loyalty.NewProgram(tc.params, now)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestSelectStampsForRewardFEFOAndExcess(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	past := now.Add(-1 * time.Hour)
	soon := now.Add(24 * time.Hour)
	later := now.Add(72 * time.Hour)
	consumedAt := now.Add(-2 * time.Hour)

	stamps := []loyalty.Stamp{
		{ID: "expired", CreatedAt: now.Add(-48 * time.Hour), ExpiresAt: &past},
		{ID: "already-consumed", CreatedAt: now.Add(-40 * time.Hour), ConsumedAt: &consumedAt},
		{ID: "no-exp-old", CreatedAt: now.Add(-30 * time.Hour), ExpiresAt: nil},
		{ID: "exp-later", CreatedAt: now.Add(-20 * time.Hour), ExpiresAt: &later},
		{ID: "exp-soon", CreatedAt: now.Add(-10 * time.Hour), ExpiresAt: &soon},
		{ID: "no-exp-new", CreatedAt: now.Add(-5 * time.Hour), ExpiresAt: nil},
	}

	// 4 sellos vigentes; meta = 3 -> consume exp-soon, exp-later, no-exp-old; conserva no-exp-new como excedente
	consumed, remaining, reached := loyalty.SelectStampsForReward(stamps, 3, now)
	if !reached {
		t.Fatalf("expected goal reached")
	}
	if len(consumed) != 3 || len(remaining) != 1 {
		t.Fatalf("got consumed=%d remaining=%d, want 3 and 1", len(consumed), len(remaining))
	}
	if consumed[0].ID != "exp-soon" || consumed[1].ID != "exp-later" || consumed[2].ID != "no-exp-old" {
		t.Fatalf("unexpected FEFO order: %+v", consumed)
	}
	if remaining[0].ID != "no-exp-new" {
		t.Fatalf("unexpected remaining stamp: %+v", remaining[0])
	}

	// Si meta = 5 y solo hay 4 vigentes -> no alcanza
	consumed2, remaining2, reached2 := loyalty.SelectStampsForReward(stamps, 5, now)
	if reached2 || len(consumed2) != 0 || len(remaining2) != 4 {
		t.Fatalf("expected not reached with 4 remaining, got reached=%v consumed=%d remaining=%d", reached2, len(consumed2), len(remaining2))
	}
}
