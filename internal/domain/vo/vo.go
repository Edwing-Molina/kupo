// Package vo define Value Objects compartidos del dominio (moneda, dinero entero y teléfono E.164).
package vo

import (
	"errors"
	"regexp"
	"strings"
)

var (
	// ErrInvalidCurrency indica un código de moneda ISO 4217 inválido.
	ErrInvalidCurrency = errors.New("invalid ISO 4217 currency code")
	// ErrNegativeMoney indica un monto monetario negativo.
	ErrNegativeMoney = errors.New("money amount cannot be negative")
	// ErrInvalidPhone indica un teléfono fuera del estándar E.164.
	ErrInvalidPhone = errors.New("invalid E.164 phone number")
)

var (
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	phonePattern    = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)
	phoneStripper   = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
)

// Currency representa un código de moneda ISO 4217 de 3 letras en mayúsculas.
type Currency string

// NewCurrency valida y normaliza un código de moneda ISO 4217.
func NewCurrency(raw string) (Currency, error) {
	normalized := strings.ToUpper(strings.TrimSpace(raw))
	if !currencyPattern.MatchString(normalized) {
		return "", ErrInvalidCurrency
	}
	return Currency(normalized), nil
}

// Money representa un monto monetario no negativo en unidades mínimas enteras (centavos).
type Money struct {
	amount   int64
	currency Currency
}

// NewMoney construye un valor monetario válido sin punto flotante.
func NewMoney(amount int64, currency Currency) (Money, error) {
	if amount < 0 {
		return Money{}, ErrNegativeMoney
	}
	c, err := NewCurrency(string(currency))
	if err != nil {
		return Money{}, err
	}
	return Money{amount: amount, currency: c}, nil
}

// Amount retorna el monto en unidades mínimas enteras (centavos).
func (m Money) Amount() int64 { return m.amount }

// Currency retorna el código de moneda ISO 4217.
func (m Money) Currency() Currency { return m.currency }

// Phone representa un número telefónico normalizado en formato E.164.
type Phone string

// NewPhone limpia espacios/guiones/paréntesis y valida el formato E.164.
func NewPhone(raw string) (Phone, error) {
	cleaned := phoneStripper.Replace(strings.TrimSpace(raw))
	if !phonePattern.MatchString(cleaned) {
		return "", ErrInvalidPhone
	}
	return Phone(cleaned), nil
}
