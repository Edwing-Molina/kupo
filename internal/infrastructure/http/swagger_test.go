package http_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	infrahttp "cupones-app/internal/infrastructure/http"
)

func TestSwaggerDisabledByDefault(t *testing.T) {
	t.Parallel()

	router := infrahttp.NewRouter(infrahttp.RouterDeps{EnableSwagger: false})

	for _, path := range []string{"/docs", "/docs/", "/docs/openapi.yaml"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("path %s status = %d, want 404 when Swagger disabled", path, rec.Code)
		}
	}
}

func TestSwaggerEnabledServesUIv5AndOpenAPI31(t *testing.T) {
	t.Parallel()

	router := infrahttp.NewRouter(infrahttp.RouterDeps{EnableSwagger: true})

	// GET /docs redirects to /docs/
	redirReq := httptest.NewRequest(http.MethodGet, "/docs", nil)
	redirRec := httptest.NewRecorder()
	router.ServeHTTP(redirRec, redirReq)
	if redirRec.Code != http.StatusMovedPermanently || redirRec.Header().Get("Location") != "/docs/" {
		t.Fatalf("/docs redirect got status=%d location=%q", redirRec.Code, redirRec.Header().Get("Location"))
	}

	// GET /docs/ returns Swagger UI v5 HTML with cookie credentials interceptor and custom CSP
	uiReq := httptest.NewRequest(http.MethodGet, "/docs/", nil)
	uiRec := httptest.NewRecorder()
	router.ServeHTTP(uiRec, uiReq)
	if uiRec.Code != http.StatusOK {
		t.Fatalf("/docs/ status = %d, want 200", uiRec.Code)
	}
	body := uiRec.Body.String()
	if !strings.Contains(body, "swagger-ui-dist@5") || !strings.Contains(body, "req.credentials = 'include'") {
		t.Fatalf("unexpected Swagger UI HTML: %s", body)
	}
	if !strings.Contains(uiRec.Header().Get("Content-Security-Policy"), "https://unpkg.com") {
		t.Fatalf("expected Swagger CSP allowing unpkg.com, got %q", uiRec.Header().Get("Content-Security-Policy"))
	}

	// GET /docs/openapi.yaml returns valid OpenAPI 3.1.0 spec
	specReq := httptest.NewRequest(http.MethodGet, "/docs/openapi.yaml", nil)
	specRec := httptest.NewRecorder()
	router.ServeHTTP(specRec, specReq)
	if specRec.Code != http.StatusOK {
		t.Fatalf("/docs/openapi.yaml status = %d, want 200", specRec.Code)
	}
	spec := specRec.Body.String()
	if !strings.HasPrefix(spec, "openapi: 3.1.0") || !strings.Contains(spec, "/api/v1/reception/coupons/redeem:") {
		t.Fatalf("unexpected OpenAPI spec prefix/content")
	}
}
