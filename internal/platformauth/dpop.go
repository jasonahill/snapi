package platformauth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"
)

type DPoPKey struct{ private *ecdsa.PrivateKey }

func NewDPoPKey() (*DPoPKey, error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &DPoPKey{private: private}, nil
}

func ParseDPoPKey(encoded string) (*DPoPKey, error) {
	der, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode DPoP private key: %w", err)
	}
	private, err := x509.ParseECPrivateKey(der)
	if err != nil || private.Curve != elliptic.P256() {
		return nil, fmt.Errorf("stored DPoP private key is invalid")
	}
	return &DPoPKey{private: private}, nil
}

func (k *DPoPKey) Encode() (string, error) {
	der, err := x509.MarshalECPrivateKey(k.private)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(der), nil
}

func (k *DPoPKey) Proof(method, targetURL, accessToken string) (string, error) {
	target, err := url.Parse(targetURL)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return "", fmt.Errorf("DPoP target must be absolute")
	}
	target.RawQuery, target.Fragment, target.ForceQuery = "", "", false
	x, y := make([]byte, 32), make([]byte, 32)
	k.private.X.FillBytes(x)
	k.private.Y.FillBytes(y)
	header, _ := json.Marshal(map[string]any{
		"typ": "dpop+jwt", "alg": "ES256",
		"jwk": map[string]string{"kty": "EC", "crv": "P-256", "x": encode(x), "y": encode(y)},
	})
	jti := make([]byte, 16)
	if _, err := rand.Read(jti); err != nil {
		return "", err
	}
	claims := map[string]any{"jti": encode(jti), "htm": strings.ToUpper(method), "htu": target.String(), "iat": time.Now().UTC().Unix()}
	if accessToken != "" {
		sum := sha256.Sum256([]byte(accessToken))
		claims["ath"] = encode(sum[:])
	}
	payload, _ := json.Marshal(claims)
	input := encode(header) + "." + encode(payload)
	digest := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, k.private, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	fill(r, signature[:32])
	fill(s, signature[32:])
	return input + "." + encode(signature), nil
}

func fill(value *big.Int, destination []byte) { value.FillBytes(destination) }

func encode(value []byte) string { return base64.RawURLEncoding.EncodeToString(value) }
