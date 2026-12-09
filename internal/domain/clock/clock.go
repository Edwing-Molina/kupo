// Package clock define puertos puros para reloj UTC y generación determinista de IDs y tokens.
package clock

import "time"

// Clock provee la hora actual en UTC de forma determinista e inyectable.
type Clock interface {
	Now() time.Time
}

// IDGenerator genera identificadores únicos opacos (ej. UUIDv4/ULID).
type IDGenerator interface {
	NewID() (string, error)
}

// TokenGenerator genera tokens/sufijos aleatorios criptográficamente seguros.
type TokenGenerator interface {
	NewToken(length int) (string, error)
}
