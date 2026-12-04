// Package auth handles password hashing and JWT access tokens.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// TokenTTL is how long an access token stays valid.
const TokenTTL = 7 * 24 * time.Hour

const issuer = "nihongo-sora-api"

var (
	secretOnce sync.Once
	secret     []byte
)

// jwtSecret returns JWT_SECRET from the environment. When it is not set, a random
// secret is generated for this process only (tokens stop working after a restart).
func jwtSecret() []byte {
	secretOnce.Do(func() {
		if s := os.Getenv("JWT_SECRET"); len(s) >= 32 {
			secret = []byte(s)
			return
		} else if s != "" {
			log.Println("⚠️ JWT_SECRET terlalu pendek (minimal 32 karakter); memakai secret acak sementara.")
		} else {
			log.Println("⚠️ JWT_SECRET belum diatur; memakai secret acak sementara (semua login hilang saat server restart).")
		}
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			log.Fatalf("❌ Gagal membuat JWT secret: %v", err)
		}
		secret = []byte(hex.EncodeToString(buf))
	})
	return secret
}

// HashPassword hashes a plain-text password with bcrypt.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckPassword reports whether password matches the stored bcrypt hash.
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// GenerateToken issues a signed HS256 access token for the given user.
func GenerateToken(userID uint) (string, time.Time, error) {
	expiresAt := time.Now().Add(TokenTTL)
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatUint(uint64(userID), 10),
		Issuer:    issuer,
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(jwtSecret())
	return token, expiresAt, err
}

// ErrInvalidToken is returned for any malformed, expired or forged token.
var ErrInvalidToken = errors.New("token tidak valid atau sudah kedaluwarsa")

// ParseToken validates a token and returns the user ID it was issued for.
func ParseToken(tokenString string) (uint, error) {
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
		return jwtSecret(), nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return 0, ErrInvalidToken
	}
	id, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil || id == 0 {
		return 0, ErrInvalidToken
	}
	return uint(id), nil
}
