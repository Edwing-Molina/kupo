// Package buildinfo expone los metadatos de compilación inyectados vía -ldflags.
package buildinfo

// Variables inyectadas en tiempo de compilación mediante -ldflags "-X ...".
var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

// Info representa la información de versión del binario en ejecución.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
}

// Current devuelve una copia inmutable de los metadatos de compilación actuales.
func Current() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		BuildDate: BuildDate,
	}
}
