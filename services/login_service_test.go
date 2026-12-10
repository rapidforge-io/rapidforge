package services

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/rapidforge-io/rapidforge/config"
	"github.com/rapidforge-io/rapidforge/models"
)

func signClaims(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(config.Get().JWTSecretKey())
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestJWTRoundTrip(t *testing.T) {
	token, err := generateJWT(&models.User{ID: 42})
	if err != nil {
		t.Fatalf("generateJWT() error = %v", err)
	}

	userID, err := verifyJWT(token)
	if err != nil {
		t.Fatalf("verifyJWT() error = %v", err)
	}
	if userID != 42 {
		t.Fatalf("verifyJWT() = %d, want 42", userID)
	}

	if _, err := verifyJWT(token + "x"); err == nil {
		t.Fatal("tampered token was accepted")
	}
}

func TestVerifyJWTRejectsBadExpiry(t *testing.T) {
	expired := signClaims(t, jwt.MapClaims{
		"user_id": float64(1),
		"exp":     time.Now().Add(-time.Hour).Unix(),
	})
	if _, err := verifyJWT(expired); err == nil {
		t.Fatal("expired token was accepted")
	}

	noExpiry := signClaims(t, jwt.MapClaims{"user_id": float64(1)})
	if _, err := verifyJWT(noExpiry); err == nil {
		t.Fatal("token without exp was accepted")
	}
}

func TestVerifyJWTRejectsWrongAlgorithm(t *testing.T) {
	// "none" must not be accepted just because the key function is bypassed.
	unsigned := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"user_id": float64(1),
		"exp":     time.Now().Add(time.Hour).Unix(),
	})
	token, err := unsigned.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyJWT(token); err == nil {
		t.Fatal("alg=none token was accepted")
	}
}
