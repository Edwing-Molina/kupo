package storage_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cupones-app/internal/infrastructure/storage"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func TestS3Client_PutDelete_SigV4AndNoRedirect(t *testing.T) {
	t.Parallel()

	var (
		gotMethod       string
		gotPath         string
		gotAuth         string
		gotCacheControl string
		gotPayloadHash  string
		gotBody         []byte
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotCacheControl = r.Header.Get("Cache-Control")
		gotPayloadHash = r.Header.Get("x-amz-content-sha256")
		gotBody, _ = io.ReadAll(r.Body)

		if strings.Contains(r.URL.Path, "redirect-test") {
			http.Redirect(w, r, "https://evil.example.com", http.StatusFound)
			return
		}
		if r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "missing") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client, err := storage.NewS3Client(storage.S3Config{
		Endpoint:      srv.URL,
		Region:        "auto",
		Bucket:        "kupo-media",
		AccessKeyID:   "AKIAEXAMPLE123",
		SecretKey:     "secret-key-example-456",
		PublicBaseURL: "https://pub-demo.r2.dev",
	}, fixedClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("NewS3Client: %v", err)
	}

	payload := []byte("optimized-jpeg-bytes")
	expectedHash := sha256.Sum256(payload)
	key := "businesses/biz-1/logo-abcdef123456.jpg"

	pubURL, err := client.PutObject(context.Background(), key, "image/jpeg", "public, max-age=31536000, immutable", payload)
	if err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	if pubURL != "https://pub-demo.r2.dev/"+key {
		t.Fatalf("unexpected public url: %q", pubURL)
	}
	if gotMethod != http.MethodPut || gotPath != "/kupo-media/"+key {
		t.Fatalf("unexpected method/path: %s %s", gotMethod, gotPath)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE123/20261228/auto/s3/aws4_request,") {
		t.Fatalf("unexpected sigv4 auth header: %q", gotAuth)
	}
	if gotCacheControl != "public, max-age=31536000, immutable" {
		t.Fatalf("unexpected Cache-Control: %q", gotCacheControl)
	}
	if gotPayloadHash != hex.EncodeToString(expectedHash[:]) {
		t.Fatalf("unexpected payload hash: %q", gotPayloadHash)
	}
	if string(gotBody) != string(payload) {
		t.Fatalf("unexpected body: %q", string(gotBody))
	}

	// Redirect must NOT be followed (returns error for 302).
	if _, err := client.PutObject(context.Background(), "businesses/biz-1/redirect-test.jpg", "image/jpeg", "immutable", payload); err == nil {
		t.Fatal("expected error when S3 endpoint attempts 302 redirect")
	}

	// DeleteObject handles 204 and 404 idempotently.
	if err := client.DeleteObject(context.Background(), key); err != nil {
		t.Fatalf("DeleteObject 204: %v", err)
	}
	if err := client.DeleteObject(context.Background(), "businesses/biz-1/missing.jpg"); err != nil {
		t.Fatalf("DeleteObject 404 should be idempotent: %v", err)
	}

	// Path traversal key rejected.
	if _, err := client.PutObject(context.Background(), "../escape.jpg", "image/jpeg", "immutable", payload); !errors.Is(err, storage.ErrInvalidObjectKey) {
		t.Fatalf("expected ErrInvalidObjectKey, got %v", err)
	}

	// Cloudflare R2 endpoint copied with trailing "/<bucket>" must NOT duplicate bucket in canonical URI.
	clientWithBucketPath, err := storage.NewS3Client(storage.S3Config{
		Endpoint:      srv.URL + "/kupo-media",
		Region:        "auto",
		Bucket:        "kupo-media",
		AccessKeyID:   "AKIAEXAMPLE123",
		SecretKey:     "secret-key-example-456",
		PublicBaseURL: "https://pub-demo.r2.dev",
	}, fixedClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("NewS3Client with bucket suffix: %v", err)
	}
	if _, err := clientWithBucketPath.PutObject(context.Background(), key, "image/jpeg", "immutable", payload); err != nil {
		t.Fatalf("PutObject with bucket suffix: %v", err)
	}
	if gotPath != "/kupo-media/"+key {
		t.Fatalf("expected normalized path /kupo-media/%s, got %s", key, gotPath)
	}
}
