// Package customer implementa el alta global de clientes (autoservicio/mostrador) y su búsqueda por QR o teléfono.
package customer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cupones-app/internal/application"
	"cupones-app/internal/domain/clock"
	domaincustomer "cupones-app/internal/domain/customer"
	"cupones-app/internal/domain/vo"
)

// ErrWeakPassword indica que la contraseña del cliente no cumple la longitud permitida (8..128 bytes).
var ErrWeakPassword = errors.New("password must be between 8 and 128 characters")

// PasswordHasher abstrae el hash de contraseñas.
type PasswordHasher interface {
	Hash(password string) (string, error)
}

// Repository persiste y consulta clientes por QR o teléfono E.164.
type Repository interface {
	Create(ctx context.Context, c *domaincustomer.Customer) error
	GetByQRToken(ctx context.Context, qrToken string) (*domaincustomer.Customer, error)
	GetByPhone(ctx context.Context, phone vo.Phone) (*domaincustomer.Customer, error)
}

// BusinessLinker vincula un cliente con un negocio en business_customers (idempotente).
type BusinessLinker interface {
	LinkCustomer(ctx context.Context, businessID, customerID string) error
}

// Service orquesta los casos de uso de clientes (RF04).
type Service struct {
	tx     application.TxManager
	repo   Repository
	linker BusinessLinker
	hasher PasswordHasher
	clk    clock.Clock
	ids    clock.IDGenerator
}

// NewService construye el servicio de aplicación de clientes.
func NewService(
	tx application.TxManager,
	repo Repository,
	linker BusinessLinker,
	hasher PasswordHasher,
	clk clock.Clock,
	ids clock.IDGenerator,
) *Service {
	return &Service{tx: tx, repo: repo, linker: linker, hasher: hasher, clk: clk, ids: ids}
}

// RegisterInput encapsula el alta de un cliente por autoservicio o mostrador (si BusinessID != "").
type RegisterInput struct {
	Name       string
	Phone      string
	Email      string
	Password   string
	BusinessID string // opcional: presente cuando Recepción da de alta al cliente en mostrador
}

// Register crea un cliente global con QR opaco único y, si proviene de mostrador, lo vincula al negocio.
func (s *Service) Register(ctx context.Context, in RegisterInput) (*domaincustomer.Customer, error) {
	if len(in.Password) < 8 || len(in.Password) > 128 {
		return nil, ErrWeakPassword
	}

	id, err := s.ids.NewID()
	if err != nil {
		return nil, fmt.Errorf("generate customer id: %w", err)
	}
	qrToken, err := s.ids.NewID()
	if err != nil {
		return nil, fmt.Errorf("generate qr token: %w", err)
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return nil, fmt.Errorf("hash customer password: %w", err)
	}

	c, err := domaincustomer.New(id, in.Name, in.Phone, in.Email, hash, qrToken, s.clk.Now().UTC())
	if err != nil {
		return nil, err
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.Create(txCtx, c); err != nil {
			return fmt.Errorf("create customer: %w", err)
		}
		if bizID := strings.TrimSpace(in.BusinessID); bizID != "" {
			if err := s.linker.LinkCustomer(txCtx, bizID, c.ID); err != nil {
				return fmt.Errorf("link customer to business: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return c, nil
}

// Lookup busca un cliente por token QR opaco o por teléfono normalizado E.164 (RF04).
func (s *Service) Lookup(ctx context.Context, qrToken, phoneRaw string) (*domaincustomer.Customer, error) {
	if qr := strings.TrimSpace(qrToken); qr != "" {
		return s.repo.GetByQRToken(ctx, qr)
	}
	phone, err := vo.NewPhone(phoneRaw)
	if err != nil {
		return nil, err
	}
	return s.repo.GetByPhone(ctx, phone)
}
