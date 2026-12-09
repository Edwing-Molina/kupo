// Package auth define roles, claims puros y el ciclo de vida de cuentas de personal (Admin y Recepción).
package auth

import (
	"errors"
	"net/mail"
	"strings"
	"time"
)

var (
	// ErrUnauthorized indica ausencia o invalidez de credenciales/sesión.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrForbidden indica que el usuario no tiene permisos para la operación.
	ErrForbidden = errors.New("forbidden")
	// ErrStaffInactive indica que la cuenta de personal fue desactivada.
	ErrStaffInactive = errors.New("staff account is inactive")
	// ErrInvalidRole indica un rol no permitido para la entidad.
	ErrInvalidRole = errors.New("invalid role")
	// ErrInvalidEmail indica un correo electrónico malformado.
	ErrInvalidEmail = errors.New("invalid email")
	// ErrInvalidStaffData indica campos obligatorios faltantes en StaffUser.
	ErrInvalidStaffData = errors.New("invalid staff user data")
)

// Role define los tres roles cerrados de Kupo.
type Role string

// Roles cerrados permitidos en Kupo.
const (
	RoleAdmin     Role = "ADMIN"
	RoleReception Role = "RECEPTION"
	RoleCustomer  Role = "CUSTOMER"
)

// StaffStatus define el estado operativo de una cuenta de Administrador o Recepción.
type StaffStatus string

// Estados posibles para cuentas de personal.
const (
	StaffStatusActive   StaffStatus = "ACTIVE"
	StaffStatusInactive StaffStatus = "INACTIVE"
)

// Claims representa la identidad autenticada en dominio puro (sin tags JSON ni deps JWT).
type Claims struct {
	UserID     string
	Role       Role
	BusinessID string
}

// StaffUser representa una cuenta de Administrador o Recepción perteneciente a un negocio.
type StaffUser struct {
	ID           string
	BusinessID   string
	Name         string
	Email        string
	PasswordHash string
	Role         Role
	Status       StaffStatus
	CreatedAt    time.Time
}

// NewStaffUser construye un usuario de personal (ADMIN o RECEPTION) en estado ACTIVE.
func NewStaffUser(id, businessID, name, email, passwordHash string, role Role, now time.Time) (*StaffUser, error) {
	if role != RoleAdmin && role != RoleReception {
		return nil, ErrInvalidRole
	}
	id = strings.TrimSpace(id)
	businessID = strings.TrimSpace(businessID)
	name = strings.TrimSpace(name)
	passwordHash = strings.TrimSpace(passwordHash)
	if id == "" || businessID == "" || name == "" || passwordHash == "" {
		return nil, ErrInvalidStaffData
	}

	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(normalizedEmail)
	if err != nil || addr.Address != normalizedEmail {
		return nil, ErrInvalidEmail
	}

	return &StaffUser{
		ID:           id,
		BusinessID:   businessID,
		Name:         name,
		Email:        normalizedEmail,
		PasswordHash: passwordHash,
		Role:         role,
		Status:       StaffStatusActive,
		CreatedAt:    now.UTC(),
	}, nil
}

// IsActive indica si el usuario de personal puede operar.
func (s *StaffUser) IsActive() bool {
	return s.Status == StaffStatusActive
}

// Deactivate desactiva la cuenta de personal impidiendo operaciones futuras.
func (s *StaffUser) Deactivate() {
	s.Status = StaffStatusInactive
}

// Activate reactiva la cuenta de personal.
func (s *StaffUser) Activate() {
	s.Status = StaffStatusActive
}
