package apple

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"time"
)

var (
	oidSignedData               = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidData                     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidDigestAlgorithmSHA256    = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidSignatureRSAWithSHA256   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 11}
	oidSignatureECDSAWithSHA256 = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}
	oidAttributeContentType     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidAttributeSigningTime     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 5}
	oidAttributeMessageDigest   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
)

var (
	// ErrInvalidCertificatePEM indica que el certificado X.509 PEM es inválido.
	ErrInvalidCertificatePEM = errors.New("invalid X.509 certificate PEM")
	// ErrInvalidPrivateKeyPEM indica que la clave privada PEM es inválida o no soportada.
	ErrInvalidPrivateKeyPEM = errors.New("invalid or unsupported private key PEM")
	// ErrKeyCertificateMismatch indica que la clave privada no corresponde a la clave pública del certificado.
	ErrKeyCertificateMismatch = errors.New("private key does not match signer certificate public key")
)

type cmsContentInfo struct {
	ContentType asn1.ObjectIdentifier
	Content     asn1.RawValue `asn1:"explicit,tag:0"`
}

type cmsSignedData struct {
	Version          int
	DigestAlgorithms []pkix.AlgorithmIdentifier `asn1:"set"`
	EncapContentInfo cmsEncapsulatedContentInfo
	Certificates     asn1.RawValue   `asn1:"optional,tag:0"`
	SignerInfos      []cmsSignerInfo `asn1:"set"`
}

type cmsEncapsulatedContentInfo struct {
	ContentType asn1.ObjectIdentifier
}

type cmsIssuerAndSerial struct {
	IssuerName   asn1.RawValue
	SerialNumber *big.Int
}

type cmsAttribute struct {
	Type   asn1.ObjectIdentifier
	Values asn1.RawValue `asn1:"set"`
}

type cmsSignerInfo struct {
	Version            int
	SID                cmsIssuerAndSerial
	DigestAlgorithm    pkix.AlgorithmIdentifier
	SignedAttrs        asn1.RawValue `asn1:"optional,tag:0"`
	SignatureAlgorithm pkix.AlgorithmIdentifier
	Signature          []byte
}

// PKCS7Signer produce firmas CMS/PKCS#7 desacopladas (RFC 5652) en Go stdlib puro (ADR 0007).
type PKCS7Signer struct {
	signerCert *x509.Certificate
	wwdrCert   *x509.Certificate
	privKey    crypto.Signer
	sigAlgOID  asn1.ObjectIdentifier
}

// NewPKCS7Signer parsea certificados y llave privada 100% en memoria y valida correspondencia de par de llaves.
func NewPKCS7Signer(signerCertPEM, signerKeyPEM, wwdrCertPEM string) (*PKCS7Signer, error) {
	signerCert, err := parseCertificatePEM(signerCertPEM)
	if err != nil {
		return nil, fmt.Errorf("parse signer cert: %w", err)
	}
	wwdrCert, err := parseCertificatePEM(wwdrCertPEM)
	if err != nil {
		return nil, fmt.Errorf("parse wwdr cert: %w", err)
	}
	privKey, sigAlgOID, err := parseSignerPrivateKeyPEM(signerKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse signer private key: %w", err)
	}

	if !publicKeysEqual(signerCert.PublicKey, privKey.Public()) {
		return nil, ErrKeyCertificateMismatch
	}

	return &PKCS7Signer{
		signerCert: signerCert,
		wwdrCert:   wwdrCert,
		privKey:    privKey,
		sigAlgOID:  sigAlgOID,
	}, nil
}

// SignDetached genera la firma PKCS#7 DER desacoplada sobre manifest.json conforme a RFC 5652 §5.4 y X.690 §11.6.
func (s *PKCS7Signer) SignDetached(data []byte, signingTime time.Time) ([]byte, error) {
	digest := sha256.Sum256(data)

	// 1. Construir atributos autenticados requeridos (contentType, signingTime, messageDigest).
	ctAttr, err := encodeCMSAttribute(oidAttributeContentType, oidData)
	if err != nil {
		return nil, err
	}
	stAttr, err := encodeCMSAttribute(oidAttributeSigningTime, signingTime.UTC().Truncate(time.Second))
	if err != nil {
		return nil, err
	}
	mdAttr, err := encodeCMSAttribute(oidAttributeMessageDigest, digest[:])
	if err != nil {
		return nil, err
	}

	// 2. Ordenamiento DER SET OF obligatorio (X.690 §11.6) por bytes.Compare.
	encodedAttrs := [][]byte{ctAttr, stAttr, mdAttr}
	slices.SortFunc(encodedAttrs, bytes.Compare)

	var attrsConcat bytes.Buffer
	for _, a := range encodedAttrs {
		attrsConcat.Write(a)
	}
	attrsContent := attrsConcat.Bytes()

	// 3. Calcular SHA-256 sobre SET OF (etiqueta 0x31) según RFC 5652 §5.4 antes de re-etiquetar a [0] IMPLICIT (0xA0).
	setOfDER := wrapDER(0x31, attrsContent)
	attrsDigest := sha256.Sum256(setOfDER)

	var sigBytes []byte
	switch key := s.privKey.(type) {
	case *rsa.PrivateKey:
		sigBytes, err = rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, attrsDigest[:])
	case *ecdsa.PrivateKey:
		sigBytes, err = ecdsa.SignASN1(rand.Reader, key, attrsDigest[:])
	default:
		return nil, ErrInvalidPrivateKeyPEM
	}
	if err != nil {
		return nil, fmt.Errorf("sign cms signedAttrs: %w", err)
	}

	// 4. Incrustar cadena [signerCert, wwdrCert] ordenada DER SET OF (X.690 §11.6) bajo [0] IMPLICIT (tag 0xA0).
	certsDER := [][]byte{s.signerCert.Raw, s.wwdrCert.Raw}
	slices.SortFunc(certsDER, bytes.Compare)
	var certConcat bytes.Buffer
	for _, c := range certsDER {
		certConcat.Write(c)
	}

	sha256Alg := pkix.AlgorithmIdentifier{
		Algorithm:  oidDigestAlgorithmSHA256,
		Parameters: asn1.NullRawValue,
	}
	sigAlg := pkix.AlgorithmIdentifier{Algorithm: s.sigAlgOID}
	if s.sigAlgOID.Equal(oidSignatureRSAWithSHA256) {
		sigAlg.Parameters = asn1.NullRawValue
	}

	sd := cmsSignedData{
		Version:          1,
		DigestAlgorithms: []pkix.AlgorithmIdentifier{sha256Alg},
		EncapContentInfo: cmsEncapsulatedContentInfo{ContentType: oidData},
		Certificates: asn1.RawValue{
			Class:      asn1.ClassContextSpecific,
			Tag:        0,
			IsCompound: true,
			Bytes:      certConcat.Bytes(),
		},
		SignerInfos: []cmsSignerInfo{
			{
				Version: 1,
				SID: cmsIssuerAndSerial{
					IssuerName:   asn1.RawValue{FullBytes: s.signerCert.RawIssuer},
					SerialNumber: s.signerCert.SerialNumber,
				},
				DigestAlgorithm: sha256Alg,
				SignedAttrs: asn1.RawValue{
					Class:      asn1.ClassContextSpecific,
					Tag:        0,
					IsCompound: true,
					Bytes:      attrsContent,
				},
				SignatureAlgorithm: sigAlg,
				Signature:          sigBytes,
			},
		},
	}

	sdDER, err := asn1.Marshal(sd)
	if err != nil {
		return nil, fmt.Errorf("marshal cms signedData: %w", err)
	}

	ci := cmsContentInfo{
		ContentType: oidSignedData,
		Content: asn1.RawValue{
			Class:      asn1.ClassContextSpecific,
			Tag:        0,
			IsCompound: true,
			Bytes:      sdDER,
		},
	}
	return asn1.Marshal(ci)
}

func encodeCMSAttribute(oid asn1.ObjectIdentifier, val any) ([]byte, error) {
	valDER, err := asn1.Marshal(val)
	if err != nil {
		return nil, err
	}
	attr := cmsAttribute{
		Type: oid,
		Values: asn1.RawValue{
			Class:      asn1.ClassUniversal,
			Tag:        asn1.TagSet,
			IsCompound: true,
			Bytes:      valDER,
		},
	}
	return asn1.Marshal(attr)
}

func wrapDER(tag byte, content []byte) []byte {
	var buf bytes.Buffer
	buf.WriteByte(tag)
	n := len(content)
	switch {
	case n < 128:
		buf.WriteByte(byte(n))
	case n < 256:
		buf.WriteByte(0x81)
		buf.WriteByte(byte(n))
	case n < 65536:
		buf.WriteByte(0x82)
		buf.WriteByte(byte(n >> 8))
		buf.WriteByte(byte(n))
	default:
		buf.WriteByte(0x83)
		buf.WriteByte(byte(n >> 16))
		buf.WriteByte(byte(n >> 8))
		buf.WriteByte(byte(n))
	}
	buf.Write(content)
	return buf.Bytes()
}

func parseCertificatePEM(pemStr string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, ErrInvalidCertificatePEM
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, ErrInvalidCertificatePEM
	}
	return cert, nil
}

func parseSignerPrivateKeyPEM(pemStr string) (crypto.Signer, asn1.ObjectIdentifier, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, nil, ErrInvalidPrivateKeyPEM
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		return extractSupportedSigner(key)
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, oidSignatureRSAWithSHA256, nil
	}
	if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return key, oidSignatureECDSAWithSHA256, nil
	}
	return nil, nil, ErrInvalidPrivateKeyPEM
}

func extractSupportedSigner(key any) (crypto.Signer, asn1.ObjectIdentifier, error) {
	switch k := key.(type) {
	case *rsa.PrivateKey:
		return k, oidSignatureRSAWithSHA256, nil
	case *ecdsa.PrivateKey:
		return k, oidSignatureECDSAWithSHA256, nil
	default:
		return nil, nil, ErrInvalidPrivateKeyPEM
	}
}

func publicKeysEqual(a, b crypto.PublicKey) bool {
	type equaler interface {
		Equal(crypto.PublicKey) bool
	}
	eq, ok := a.(equaler)
	if !ok {
		return false
	}
	return eq.Equal(b)
}
