// Package http implementa los adaptadores de transporte HTTP de Kupo sobre net/http.
package http

import "net/http"

// NewRouter construye el enrutador HTTP principal usando net/http (Go 1.23+).
func NewRouter() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	return mux
}

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
