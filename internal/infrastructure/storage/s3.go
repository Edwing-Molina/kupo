// Package storage implementa un cliente S3 Signature Version 4 en Go stdlib puro
// compatible con Cloudflare R2, Neon Object Storage, AWS S3 y GCS S3-interop (ADR 0009).
package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"cupones-app/internal/domain/clock"
)

const (
	s3HTTPTimeout   = 10 * time.Second
	awsServiceS3    = "s3"
	aws4RequestTerm = "aws4_request"
)

var (
	// ErrInvalidS3Config indica parámetros incompletos o inválidos para inicializar el cliente S3/R2.
	ErrInvalidS3Config = errors.New("invalid S3 object storage configuration")
	// ErrInvalidObjectKey indica una clave de objeto con path traversal o caracteres prohibidos.
	ErrInvalidObjectKey = errors.New("invalid S3 object key")
)

// S3Config agrupa las credenciales y URLs de acceso del bucket S3/Cloudflare R2.
type S3Config struct {
	Endpoint      string
	Region        string
	Bucket        string
	AccessKeyID   string
	SecretKey     string
	PublicBaseURL string
}

// S3Client ejecuta PutObject y DeleteObject autenticados con AWS Signature Version 4 (path-style).
type S3Client struct {
	endpoint      *url.URL
	region        string
	bucket        string
	accessKeyID   string
	secretKey     string
	publicBaseURL string
	httpClient    *http.Client
	clk           clock.Clock
}

// NewS3Client valida la configuración y construye un cliente S3 SigV4 sin redirecciones ni deps externas.
func NewS3Client(cfg S3Config, clk clock.Clock) (*S3Client, error) {
	rawEndpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	rawPublic := strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/")
	bucket := strings.TrimSpace(cfg.Bucket)
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "auto"
	}
	if rawEndpoint == "" || rawPublic == "" || bucket == "" ||
		strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, ErrInvalidS3Config
	}

	parsedEndpoint, err := url.Parse(rawEndpoint)
	if err != nil || parsedEndpoint.Host == "" ||
		(!strings.EqualFold(parsedEndpoint.Scheme, "https") && !strings.EqualFold(parsedEndpoint.Scheme, "http")) {
		return nil, ErrInvalidS3Config
	}

	// Tolerar endpoints S3/Cloudflare R2 copiados con el sufijo "/<bucket>" al final
	// para evitar duplicar "/<bucket>/<bucket>/<key>" en peticiones path-style.
	trimmedPath := strings.TrimRight(parsedEndpoint.Path, "/")
	if trimmedPath == "/"+bucket {
		parsedEndpoint.Path = ""
	} else if strings.HasSuffix(trimmedPath, "/"+bucket) {
		parsedEndpoint.Path = strings.TrimSuffix(trimmedPath, "/"+bucket)
	}

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
	}

	return &S3Client{
		endpoint:      parsedEndpoint,
		region:        region,
		bucket:        bucket,
		accessKeyID:   strings.TrimSpace(cfg.AccessKeyID),
		secretKey:     strings.TrimSpace(cfg.SecretKey),
		publicBaseURL: rawPublic,
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   s3HTTPTimeout,
			// Prohibir redirecciones automáticas para nunca filtrar firmas Authorization SigV4 (ADR 0009).
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		clk: clk,
	}, nil
}

// PutObject sube un objeto con firma SigV4 completa (x-amz-content-sha256) y devuelve su URL pública.
func (c *S3Client) PutObject(ctx context.Context, key, contentType, cacheControl string, data []byte) (string, error) {
	if err := validateObjectKey(key); err != nil {
		return "", err
	}
	headers := map[string]string{
		"content-type":  contentType,
		"cache-control": cacheControl,
	}
	status, err := c.doSignedRequest(ctx, http.MethodPut, key, headers, data)
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("s3 put object returned status %d", status)
	}
	return c.publicBaseURL + "/" + key, nil
}

// DeleteObject elimina de forma idempotente un objeto del bucket (200, 204 y 404 se consideran éxito).
func (c *S3Client) DeleteObject(ctx context.Context, key string) error {
	if err := validateObjectKey(key); err != nil {
		return err
	}
	status, err := c.doSignedRequest(ctx, http.MethodDelete, key, nil, nil)
	if err != nil {
		return err
	}
	if status == http.StatusOK || status == http.StatusNoContent || status == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("s3 delete object returned status %d", status)
}

func (c *S3Client) doSignedRequest(ctx context.Context, method, key string, extraHeaders map[string]string, payload []byte) (int, error) {
	now := time.Now().UTC()
	if c.clk != nil {
		now = c.clk.Now().UTC()
	}

	canonicalURI := buildCanonicalURI(c.endpoint.Path, c.bucket, key)
	targetURL := fmt.Sprintf("%s://%s%s", c.endpoint.Scheme, c.endpoint.Host, canonicalURI)

	payloadSum := sha256.Sum256(payload)
	payloadHash := hex.EncodeToString(payloadSum[:])
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	var bodyReader io.Reader
	if len(payload) > 0 {
		bodyReader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return 0, err
	}
	req.Host = c.endpoint.Host
	if len(payload) > 0 {
		req.ContentLength = int64(len(payload))
	}

	headersToSign := map[string]string{
		"host":                 c.endpoint.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	for k, v := range extraHeaders {
		lk := strings.ToLower(strings.TrimSpace(k))
		tv := strings.TrimSpace(v)
		if lk != "" && tv != "" {
			headersToSign[lk] = tv
			req.Header.Set(lk, tv)
		}
	}
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("x-amz-date", amzDate)

	authHeader := c.signV4(method, canonicalURI, headersToSign, payloadHash, amzDate, dateStamp)
	req.Header.Set("Authorization", authHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	return resp.StatusCode, nil
}

func (c *S3Client) signV4(method, canonicalURI string, headers map[string]string, payloadHash, amzDate, dateStamp string) string {
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var canonicalHeaders strings.Builder
	for _, k := range keys {
		canonicalHeaders.WriteString(k)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(headers[k])
		canonicalHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(keys, ";")

	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI,
		"", // canonical query string vacía
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	crSum := sha256.Sum256([]byte(canonicalRequest))
	scope := fmt.Sprintf("%s/%s/%s/%s", dateStamp, c.region, awsServiceS3, aws4RequestTerm)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(crSum[:]),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+c.secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, c.region)
	kService := hmacSHA256(kRegion, awsServiceS3)
	kSigning := hmacSHA256(kService, aws4RequestTerm)
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	return fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		c.accessKeyID, scope, signedHeaders, signature)
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func validateObjectKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "..") || strings.Contains(key, "//") || strings.ContainsAny(key, "\r\n\x00\\") {
		return ErrInvalidObjectKey
	}
	return nil
}

func buildCanonicalURI(basePath, bucket, key string) string {
	var segs []string
	for _, part := range strings.Split(strings.Trim(basePath, "/"), "/") {
		if part != "" {
			segs = append(segs, encodeRFC3986(part))
		}
	}
	segs = append(segs, encodeRFC3986(bucket))
	for _, part := range strings.Split(key, "/") {
		segs = append(segs, encodeRFC3986(part))
	}
	return "/" + strings.Join(segs, "/")
}

func encodeRFC3986(s string) string {
	var b strings.Builder
	for i := range len(s) {
		ch := s[i]
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '_' || ch == '.' || ch == '~' {
			b.WriteByte(ch)
		} else {
			fmt.Fprintf(&b, "%%%02X", ch)
		}
	}
	return b.String()
}
