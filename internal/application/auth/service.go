// Package auth implementa los casos de uso de registro de negocios, cuentas de personal y sesiones.
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cupones-app/internal/application"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/clock"
)

var (
	// ErrEmailAlreadyExists indica que el correo de personal ya está registrado.
	ErrEmailAlreadyExists = errors.New("email already exists")
	// ErrWeakPassword indica que la contraseña no cumple la longitud permitida (8..128 bytes).
	ErrWeakPassword = errors.New("password must be between 8 and 128 characters")
	// ErrStaffNotFound indica que el usuario de personal no existe en el negocio.
	ErrStaffNotFound = errors.New("staff user not found")
)

// PasswordHasher abstrae el hash y verificación criptográfica de contraseñas (Argon2id).
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encodedHash string) (bool, error)
}

// BusinessCreator persiste un nuevo negocio.
type BusinessCreator interface {
	Create(ctx context.Context, b *business.Business) error
}

// StaffRepository persiste y consulta cuentas de personal (ADMIN / RECEPTION).
type StaffRepository interface {
	Create(ctx context.Context, u *domainauth.StaffUser) error
	GetByID(ctx context.Context, businessID, staffID string) (*domainauth.StaffUser, error)
	ListByBusiness(ctx context.Context, businessID string) ([]*domainauth.StaffUser, error)
	UpdateStatus(ctx context.Context, businessID, staffID string, status domainauth.StaffStatus) error
}

// RefreshTokenRevoker revoca los refresh tokens activos de un usuario.
type RefreshTokenRevoker interface {
	RevokeAllForUser(ctx context.Context, userID, userType string) error
}

// Service orquesta los casos de uso de registro de negocios y gestión de personal.
type Service struct {
	tx         application.TxManager
	businesses BusinessCreator
	staff      StaffRepository
	revoker    RefreshTokenRevoker
	hasher     PasswordHasher
	clk        clock.Clock
	ids        clock.IDGenerator
}

// NewService construye el servicio de aplicación de autenticación y personal.
func NewService(
	tx application.TxManager,
	businesses BusinessCreator,
	staff StaffRepository,
	revoker RefreshTokenRevoker,
	hasher PasswordHasher,
	clk clock.Clock,
	ids clock.IDGenerator,
) *Service {
	return &Service{
		tx:         tx,
		businesses: businesses,
		staff:      staff,
		revoker:    revoker,
		hasher:     hasher,
		clk:        clk,
		ids:        ids,
	}
}

// RegisterBusinessInput contiene los datos de alta autoservicio de negocio + Admin (RF01).
type RegisterBusinessInput struct {
	BusinessName string
	Currency     string
	Timezone     string
	AdminName    string
	AdminEmail   string
	Password     string
}

// RegisterBusinessOutput devuelve el negocio y el usuario administrador creados.
type RegisterBusinessOutput struct {
	Business *business.Business
	Admin    *domainauth.StaffUser
}

// RegisterBusiness crea de forma atómica un negocio multi-tenant y su cuenta inicial ADMIN (RF01).
func (s *Service) RegisterBusiness(ctx context.Context, in RegisterBusinessInput) (RegisterBusinessOutput, error) {
	if len(in.Password) < 8 || len(in.Password) > 128 {
		return RegisterBusinessOutput{}, ErrWeakPassword
	}

	bizID, err := s.ids.NewID()
	if err != nil {
		return RegisterBusinessOutput{}, fmt.Errorf("generate business id: %w", err)
	}
	adminID, err := s.ids.NewID()
	if err != nil {
		return RegisterBusinessOutput{}, fmt.Errorf("generate admin id: %w", err)
	}

	now := s.clk.Now().UTC()
	biz, err := business.New(bizID, in.BusinessName, in.Currency, in.Timezone, now)
	if err != nil {
		return RegisterBusinessOutput{}, err
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return RegisterBusinessOutput{}, fmt.Errorf("hash admin password: %w", err)
	}

	admin, err := domainauth.NewStaffUser(adminID, biz.ID, in.AdminName, in.AdminEmail, hash, domainauth.RoleAdmin, now)
	if err != nil {
		return RegisterBusinessOutput{}, err
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.businesses.Create(txCtx, biz); err != nil {
			return fmt.Errorf("create business: %w", err)
		}
		if err := s.staff.Create(txCtx, admin); err != nil {
			return fmt.Errorf("create admin staff: %w", err)
		}
		return nil
	})
	if err != nil {
		return RegisterBusinessOutput{}, err
	}

	return RegisterBusinessOutput{Business: biz, Admin: admin}, nil
}

// CreateReceptionInput contiene los datos para que un ADMIN cree una cuenta de Recepción (RF03).
type CreateReceptionInput struct {
	BusinessID string
	Name       string
	Email      string
	Password   string
}

// CreateReception crea una cuenta activa con rol RECEPTION aislada al negocio del Administrador.
func (s *Service) CreateReception(ctx context.Context, in CreateReceptionInput) (*domainauth.StaffUser, error) {
	if len(in.Password) < 8 || len(in.Password) > 128 {
		return nil, ErrWeakPassword
	}

	id, err := s.ids.NewID()
	if err != nil {
		return nil, fmt.Errorf("generate reception id: %w", err)
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return nil, fmt.Errorf("hash reception password: %w", err)
	}

	user, err := domainauth.NewStaffUser(id, in.BusinessID, in.Name, in.Email, hash, domainauth.RoleReception, s.clk.Now().UTC())
	if err != nil {
		return nil, err
	}
	if err := s.staff.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("persist reception staff: %w", err)
	}
	return user, nil
}

// ListReception lista las cuentas de personal del negocio autenticado.
func (s *Service) ListReception(ctx context.Context, businessID string) ([]*domainauth.StaffUser, error) {
	if strings.TrimSpace(businessID) == "" {
		return nil, domainauth.ErrForbidden
	}
	return s.staff.ListByBusiness(ctx, businessID)
}

// SetReceptionStatus activa o desactiva una cuenta de Recepción del negocio, revocando sus sesiones al desactivar (RF03).
func (s *Service) SetReceptionStatus(ctx context.Context, businessID, staffID string, active bool) (*domainauth.StaffUser, error) {
	u, err := s.staff.GetByID(ctx, businessID, staffID)
	if err != nil {
		return nil, err
	}
	if u.Role != domainauth.RoleReception {
		return nil, domainauth.ErrForbidden
	}

	if active {
		u.Activate()
	} else {
		u.Deactivate()
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.staff.UpdateStatus(txCtx, businessID, staffID, u.Status); err != nil {
			return fmt.Errorf("update staff status: %w", err)
		}
		if !active {
			if err := s.revoker.RevokeAllForUser(txCtx, staffID, "STAFF"); err != nil {
				return fmt.Errorf("revoke staff tokens: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return u, nil
}
