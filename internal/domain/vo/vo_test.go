package vo_test

import (
	"errors"
	"testing"

	"cupones-app/internal/domain/vo"
)

func TestNewCurrency(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    vo.Currency
		wantErr error
	}{
		{name: "valid MXN", input: "MXN", want: vo.Currency("MXN")},
		{name: "lowercase normalized", input: " usd ", want: vo.Currency("USD")},
		{name: "empty", input: "", wantErr: vo.ErrInvalidCurrency},
		{name: "too short", input: "MX", wantErr: vo.ErrInvalidCurrency},
		{name: "too long", input: "MXNN", wantErr: vo.ErrInvalidCurrency},
		{name: "contains digits", input: "MX1", wantErr: vo.ErrInvalidCurrency},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := vo.NewCurrency(tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("got = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNewMoney(t *testing.T) {
	t.Parallel()

	mxn := vo.Currency("MXN")

	tests := []struct {
		name     string
		amount   int64
		currency vo.Currency
		wantErr  error
	}{
		{name: "zero amount", amount: 0, currency: mxn},
		{name: "positive amount", amount: 15050, currency: mxn},
		{name: "negative amount", amount: -1, currency: mxn, wantErr: vo.ErrNegativeMoney},
		{name: "invalid currency", amount: 100, currency: vo.Currency("XX"), wantErr: vo.ErrInvalidCurrency},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := vo.NewMoney(tc.amount, tc.currency)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil {
				if got.Amount() != tc.amount || got.Currency() != tc.currency {
					t.Fatalf("got = (%d, %q), want (%d, %q)", got.Amount(), got.Currency(), tc.amount, tc.currency)
				}
			}
		})
	}
}

func TestNewPhone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    vo.Phone
		wantErr error
	}{
		{name: "valid E.164", input: "+529991234567", want: vo.Phone("+529991234567")},
		{name: "formatted with spaces and dashes", input: " +52 (999) 123-4567 ", want: vo.Phone("+529991234567")},
		{name: "missing plus", input: "529991234567", wantErr: vo.ErrInvalidPhone},
		{name: "leading zero after plus", input: "+0529991234567", wantErr: vo.ErrInvalidPhone},
		{name: "too short", input: "+1234567", wantErr: vo.ErrInvalidPhone},
		{name: "too long", input: "+1234567890123456", wantErr: vo.ErrInvalidPhone},
		{name: "letters inside", input: "+52999abc4567", wantErr: vo.ErrInvalidPhone},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := vo.NewPhone(tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("got = %q, want %q", got, tc.want)
			}
		})
	}
}
