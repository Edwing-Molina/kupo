// Package customer modela la cuenta global única del cliente y su token QR opaco.
package customer

import (
	"errors"
	"net/mail"
	"strings"
	"time"

	"cupones-app/internal/domain/vo"
)

var (
	// ErrCustomerNotFound indica que el cliente no existe.
	ErrCustomerNotFound = errors.New("customer not found")
	// ErrPhoneAlreadyExists indica que el teléfono E.164 ya está registrado.
	ErrPhoneAlreadyExists = errors.New("phone already exists")
	// ErrInvalidCustomerData indica campos obligatorios faltantes en el cliente.
	ErrInvalidCustomerData = errors.New("invalid customer data")
	// ErrInvalidQRToken indica un token QR opaco vacío.
	ErrInvalidQRToken = errors.New("invalid qr token")
	// ErrInvalidEmail indica un correo electrónico opcional malformado.
	ErrInvalidEmail = errors.New("invalid email")
)

// Customer representa la cuenta global única de un cliente en Kupo.
type Customer struct {
	ID           string
	Name         string
	Phone        vo.Phone
	Email        string
	PasswordHash string
	QRToken      string
	CreatedAt    time.Time
}

// New construye un cliente global validando teléfono E.164, token QR opaco y correo opcional.
func New(id, name, phoneRaw, emailRaw, passwordHash, qrToken string, now time.Time) (*Customer, error) {
	id = strings.TrimSpace(id)
	name = strings.TrimSpace(name)
	passwordHash = strings.TrimSpace(passwordHash)
	if id == "" || name == "" || passwordHash == "" {
		return nil, ErrInvalidCustomerData
	}

	phone, err := vo.NewPhone(phoneRaw)
	if err != nil {
		return nil, err
	}

	qrToken = strings.TrimSpace(qrToken)
	if qrToken == "" {
		return nil, ErrInvalidQRToken
	}

	normalizedEmail := strings.ToLower(strings.TrimSpace(emailRaw))
	if normalizedEmail != "" {
		addr, err := mail.ParseAddress(normalizedEmail)
		if err != nil || addr.Address != normalizedEmail {
			return nil, ErrInvalidEmail
		}
	}

	return &Customer{
		ID:           id,
		Name:         name,
		Phone:        phone,
		Email:        normalizedEmail,
		PasswordHash: passwordHash,
		QRToken:      qrToken,
		CreatedAt:    now.UTC(),
	}, nil
}
