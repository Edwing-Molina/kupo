package postgres

import (
	"context"
	"errors"
	"strings"

	"cupones-app/internal/domain/customer"
	"cupones-app/internal/domain/vo"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CustomerRepo persiste y consulta clientes globales y su membresía business_customers.
type CustomerRepo struct {
	pool *pgxpool.Pool
}

// NewCustomerRepo crea el repositorio PostgreSQL de clientes.
func NewCustomerRepo(pool *pgxpool.Pool) *CustomerRepo { return &CustomerRepo{pool: pool} }

// Create inserta un cliente global validando unicidad de teléfono/correo.
func (r *CustomerRepo) Create(ctx context.Context, c *customer.Customer) error {
	const q = `
		INSERT INTO customers (id, name, phone, email, password_hash, qr_token, created_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7)`
	_, err := querier(ctx, r.pool).Exec(ctx, q,
		c.ID, c.Name, string(c.Phone), c.Email, c.PasswordHash, c.QRToken, c.CreatedAt.UTC(),
	)
	if isUniqueViolation(err, "") {
		return customer.ErrPhoneAlreadyExists
	}
	return err
}

// GetByID busca un cliente por su UUID.
func (r *CustomerRepo) GetByID(ctx context.Context, customerID string) (*customer.Customer, error) {
	const q = `
		SELECT id, name, phone, COALESCE(email, ''), password_hash, qr_token::text, created_at
		FROM customers
		WHERE id = $1::uuid`
	return scanCustomer(querier(ctx, r.pool).QueryRow(ctx, q, strings.TrimSpace(customerID)))
}

// GetByQRToken busca un cliente por su token QR opaco (UUID).
func (r *CustomerRepo) GetByQRToken(ctx context.Context, qrToken string) (*customer.Customer, error) {
	const q = `
		SELECT id, name, phone, COALESCE(email, ''), password_hash, qr_token::text, created_at
		FROM customers
		WHERE qr_token = $1::uuid`
	return scanCustomer(querier(ctx, r.pool).QueryRow(ctx, q, strings.TrimSpace(qrToken)))
}

// GetByPhone busca un cliente por su teléfono E.164 exacto.
func (r *CustomerRepo) GetByPhone(ctx context.Context, phone vo.Phone) (*customer.Customer, error) {
	const q = `
		SELECT id, name, phone, COALESCE(email, ''), password_hash, qr_token::text, created_at
		FROM customers
		WHERE phone = $1`
	return scanCustomer(querier(ctx, r.pool).QueryRow(ctx, q, string(phone)))
}

// GetByEmail busca un cliente por su correo electrónico normalizado.
func (r *CustomerRepo) GetByEmail(ctx context.Context, email string) (*customer.Customer, error) {
	const q = `
		SELECT id, name, phone, COALESCE(email, ''), password_hash, qr_token::text, created_at
		FROM customers
		WHERE LOWER(TRIM(email)) = $1`
	return scanCustomer(querier(ctx, r.pool).QueryRow(ctx, q, strings.ToLower(strings.TrimSpace(email))))
}

// LinkCustomer registra de forma idempotente la membresía del cliente en un negocio.
func (r *CustomerRepo) LinkCustomer(ctx context.Context, businessID, customerID string) error {
	const q = `
		INSERT INTO business_customers (business_id, customer_id)
		VALUES ($1, $2)
		ON CONFLICT (business_id, customer_id) DO NOTHING`
	_, err := querier(ctx, r.pool).Exec(ctx, q, businessID, customerID)
	return err
}

// UpdatePasswordHash actualiza el hash Argon2id de la contraseña de un cliente.
func (r *CustomerRepo) UpdatePasswordHash(ctx context.Context, customerID, passwordHash string) error {
	const q = `UPDATE customers SET password_hash = $2 WHERE id = $1`
	tag, err := querier(ctx, r.pool).Exec(ctx, q, customerID, passwordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customer.ErrCustomerNotFound
	}
	return nil
}

func scanCustomer(row scanner) (*customer.Customer, error) {
	var c customer.Customer
	var phone string
	err := row.Scan(&c.ID, &c.Name, &phone, &c.Email, &c.PasswordHash, &c.QRToken, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, customer.ErrCustomerNotFound
	}
	if err != nil {
		return nil, err
	}
	c.Phone = vo.Phone(phone)
	c.CreatedAt = c.CreatedAt.UTC()
	return &c, nil
}
