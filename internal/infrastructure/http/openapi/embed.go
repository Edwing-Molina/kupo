// Package openapi embebe la especificación OpenAPI 3.1.0 de Kupo para servirla en Swagger UI v5.
package openapi

// Necesario para habilitar la directiva //go:embed.
import _ "embed"

// SpecYAML contiene el documento OpenAPI 3.1.0 completo de Kupo.
//
//go:embed openapi.yaml
var SpecYAML []byte
