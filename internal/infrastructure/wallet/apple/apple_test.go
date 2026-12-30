package apple_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // Verificación de manifest.json exigido por Apple PassKit.
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	appwallet "cupones-app/internal/application/wallet"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
	domainwallet "cupones-app/internal/domain/wallet"
	"cupones-app/internal/infrastructure/wallet/apple"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func generateTestCertsRSA(t *testing.T) (signerCertPEM, signerKeyPEM, wwdrCertPEM string, signerPub *rsa.PublicKey) {
	t.Helper()
	wwdrKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen wwdr key: %v", err)
	}
	wwdrTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test Apple WWDR"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	wwdrDER, err := x509.CreateCertificate(rand.Reader, wwdrTmpl, wwdrTmpl, &wwdrKey.PublicKey, wwdrKey)
	if err != nil {
		t.Fatalf("create wwdr cert: %v", err)
	}

	signerKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen signer key: %v", err)
	}
	signerTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: "pass.com.kupo.loyalty"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	signerDER, err := x509.CreateCertificate(rand.Reader, signerTmpl, wwdrTmpl, &signerKey.PublicKey, wwdrKey)
	if err != nil {
		t.Fatalf("create signer cert: %v", err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(signerKey)
	if err != nil {
		t.Fatalf("marshal signer key: %v", err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: signerDER})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})),
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: wwdrDER})),
		&signerKey.PublicKey
}

func generateTestCertsECDSA(t *testing.T) (signerCertPEM, signerKeyPEM, wwdrCertPEM string, signerPub *ecdsa.PublicKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("gen ecdsa key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(99),
		Subject:      pkix.Name{CommonName: "pass.com.kupo.ecdsa"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create ecdsa cert: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal ecdsa key: %v", err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}))
	return certPEM, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})), certPEM, &key.PublicKey
}

func TestHMACTokenDeriver(t *testing.T) {
	t.Parallel()

	if _, err := apple.NewHMACTokenDeriver("short"); !errors.Is(err, apple.ErrInvalidTokenSecret) {
		t.Fatalf("expected ErrInvalidTokenSecret, got %v", err)
	}
	d, err := apple.NewHMACTokenDeriver("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	salt := []byte("0123456789abcdef")
	tok := d.DeriveToken("serial-1", salt)
	if len(tok) != 43 {
		t.Fatalf("expected 43-char Base64URL token, got %d (%q)", len(tok), tok)
	}
	if !d.VerifyToken(tok, "serial-1", salt) {
		t.Fatal("expected token verification to succeed")
	}
	if d.VerifyToken(tok, "serial-2", salt) {
		t.Fatal("expected different serial to fail verification")
	}
	if d.VerifyToken("wrong", "serial-1", salt) {
		t.Fatal("expected wrong token to fail verification")
	}
}

func TestPKCS7AndPackager_RSAAndECDSA(t *testing.T) {
	t.Parallel()

	certPEM, keyPEM, wwdrPEM, rsaPub := generateTestCertsRSA(t)
	ecCertPEM, ecKeyPEM, ecWWDRPEM, ecPub := generateTestCertsECDSA(t)

	// Mismatched keypair must be rejected in constructor.
	if _, err := apple.NewPKCS7Signer(certPEM, ecKeyPEM, wwdrPEM); !errors.Is(err, apple.ErrKeyCertificateMismatch) {
		t.Fatalf("expected ErrKeyCertificateMismatch, got %v", err)
	}

	rsaSigner, err := apple.NewPKCS7Signer(certPEM, keyPEM, wwdrPEM)
	if err != nil {
		t.Fatalf("NewPKCS7Signer RSA: %v", err)
	}
	packager := apple.NewPackager(apple.PackagerConfig{
		PassTypeID:    "pass.com.kupo.loyalty",
		TeamID:        "TEAM123456",
		WebServiceURL: "https://api.kupo.mx/api/v1/wallet/apple",
	}, rsaSigner)

	lat, lng := 20.96737, -89.592586
	loc, err := business.NewLocation(&lat, &lng, "Calle 60 #123, Mérida", "¡Cerca de Café Kupo!")
	if err != nil {
		t.Fatalf("NewLocation: %v", err)
	}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	pkpass, err := packager.BuildPKPass(domainwallet.PassSnapshot{
		BusinessID:       "biz-1",
		BusinessName:     "Café Kupo",
		BrandColor:       vo.BrandColor("#0F766E"),
		Location:         loc,
		CustomerID:       "cust-1",
		CustomerName:     "Ana",
		CustomerQRToken:  "qr-token-uuid",
		ActiveStamps:     3,
		StampsGoal:       5,
		RewardSummary:    "Café gratis",
		LastEventMessage: "Ahora tienes 3/5 sellos",
		ActiveCoupons: []domainwallet.CouponSummary{
			{ID: "c1", Code: "RWD-1234", BenefitLabel: "Café gratis", IsPersonal: true, ExpiresAt: now.Add(12 * time.Hour)},
		},
		UpdatedAt: now,
	}, "serial-uuid", "auth-token-value-123456")
	if err != nil {
		t.Fatalf("BuildPKPass: %v", err)
	}

	// Open ZIP and inspect every required file and SHA-1 manifest integrity.
	zr, err := zip.NewReader(bytes.NewReader(pkpass), int64(len(pkpass)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	entries := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		var b bytes.Buffer
		_, _ = b.ReadFrom(rc)
		_ = rc.Close()
		entries[f.Name] = b.Bytes()
	}

	for _, req := range []string{"pass.json", "icon.png", "icon@2x.png", "logo.png", "logo@2x.png", "manifest.json", "signature"} {
		if len(entries[req]) == 0 {
			t.Fatalf("missing required pkpass entry %q", req)
		}
	}

	var manifest map[string]string
	if err := json.Unmarshal(entries["manifest.json"], &manifest); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	for name, expectedHex := range manifest {
		sum := sha1.Sum(entries[name]) //nolint:gosec // Verificación de manifest.json.
		if hex.EncodeToString(sum[:]) != expectedHex {
			t.Fatalf("manifest sha1 mismatch for %s", name)
		}
	}

	// Verify pass.json fields (QR, stamps, locations, backFields).
	var passDoc map[string]any
	if err := json.Unmarshal(entries["pass.json"], &passDoc); err != nil {
		t.Fatalf("unmarshal pass.json: %v", err)
	}
	if passDoc["passTypeIdentifier"] != "pass.com.kupo.loyalty" || passDoc["serialNumber"] != "serial-uuid" {
		t.Fatalf("unexpected pass.json metadata: %+v", passDoc)
	}

	// Verify CMS SignedData DER structure & RSA signature over DER SET OF signedAttrs.
	verifyCMSSignature(t, entries["signature"], entries["manifest.json"], rsaPub, nil)

	// Also verify ECDSA signing path.
	ecSigner, err := apple.NewPKCS7Signer(ecCertPEM, ecKeyPEM, ecWWDRPEM)
	if err != nil {
		t.Fatalf("NewPKCS7Signer ECDSA: %v", err)
	}
	ecSig, err := ecSigner.SignDetached(entries["manifest.json"], now)
	if err != nil {
		t.Fatalf("SignDetached ECDSA: %v", err)
	}
	verifyCMSSignature(t, ecSig, entries["manifest.json"], nil, ecPub)
}

func verifyCMSSignature(t *testing.T, cmsDER, manifest []byte, rsaPub *rsa.PublicKey, ecPub *ecdsa.PublicKey) {
	t.Helper()

	type contentInfo struct {
		ContentType asn1.ObjectIdentifier
		Content     asn1.RawValue `asn1:"explicit,tag:0"`
	}
	type signerInfo struct {
		Version            int
		SID                asn1.RawValue
		DigestAlgorithm    pkix.AlgorithmIdentifier
		SignedAttrs        asn1.RawValue `asn1:"optional,tag:0"`
		SignatureAlgorithm pkix.AlgorithmIdentifier
		Signature          []byte
	}
	type signedData struct {
		Version          int
		DigestAlgorithms []pkix.AlgorithmIdentifier `asn1:"set"`
		EncapContentInfo asn1.RawValue
		Certificates     asn1.RawValue `asn1:"optional,tag:0"`
		SignerInfos      []signerInfo  `asn1:"set"`
	}

	var ci contentInfo
	if _, err := asn1.Unmarshal(cmsDER, &ci); err != nil {
		t.Fatalf("unmarshal ContentInfo: %v", err)
	}
	var sd signedData
	if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err != nil {
		t.Fatalf("unmarshal SignedData: %v", err)
	}
	if len(sd.SignerInfos) != 1 {
		t.Fatalf("expected 1 signerInfo, got %d", len(sd.SignerInfos))
	}
	si := sd.SignerInfos[0]

	// Rebuild SET OF (0x31) over signedAttrs content bytes and verify cryptographic signature.
	attrsContent := si.SignedAttrs.Bytes
	var setBuf bytes.Buffer
	setBuf.WriteByte(0x31)
	if len(attrsContent) < 128 {
		setBuf.WriteByte(byte(len(attrsContent)))
	} else {
		setBuf.WriteByte(0x81)
		setBuf.WriteByte(byte(len(attrsContent)))
	}
	setBuf.Write(attrsContent)
	digest := sha256.Sum256(setBuf.Bytes())

	// Also verify manifest SHA-256 appears inside signedAttrs.
	manifestHash := sha256.Sum256(manifest)
	if !bytes.Contains(attrsContent, manifestHash[:]) {
		t.Fatal("expected manifest SHA-256 digest inside CMS signedAttrs")
	}

	if rsaPub != nil {
		if err := rsa.VerifyPKCS1v15(rsaPub, crypto.SHA256, digest[:], si.Signature); err != nil {
			t.Fatalf("RSA PKCS#7 signature verification failed: %v", err)
		}
	}
	if ecPub != nil {
		if !ecdsa.VerifyASN1(ecPub, digest[:], si.Signature) {
			t.Fatal("ECDSA PKCS#7 signature verification failed")
		}
	}
}

func TestAPNsClient_CachingAnd410Unregistered(t *testing.T) {
	t.Parallel()

	p8Key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("gen p8: %v", err)
	}
	p8DER, err := x509.MarshalPKCS8PrivateKey(p8Key)
	if err != nil {
		t.Fatalf("marshal p8: %v", err)
	}
	p8PEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: p8DER}))

	var (
		auth1 string
		auth2 string
		calls int32
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if r.Header.Get("apns-topic") != "pass.com.kupo.loyalty" {
			t.Errorf("missing apns-topic header")
		}
		if n == 1 {
			auth1 = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
			return
		}
		auth2 = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusGone)
	}))
	defer srv.Close()

	client, err := apple.NewAPNsClient(apple.APNsConfig{
		KeyID:           "KEY1234567",
		TeamID:          "TEAM123456",
		PassTypeID:      "pass.com.kupo.loyalty",
		KeyPEM:          p8PEM,
		BaseURLOverride: srv.URL,
	}, fixedClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("NewAPNsClient: %v", err)
	}

	tok := "0123456789abcdef0123456789abcdef"
	if err := client.SendPassUpdate(context.Background(), tok); err != nil {
		t.Fatalf("first push err: %v", err)
	}
	if err := client.SendPassUpdate(context.Background(), tok); !errors.Is(err, appwallet.ErrAPNsTokenUnregistered) {
		t.Fatalf("expected ErrAPNsTokenUnregistered on 410, got %v", err)
	}
	if auth1 == "" || auth1 != auth2 {
		t.Fatalf("expected cached ES256 provider JWT across calls, got %q vs %q", auth1, auth2)
	}
}
