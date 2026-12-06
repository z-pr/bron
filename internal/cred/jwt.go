// Package cred
package cred

import (
	"errors"
	"time"
	"unsafe"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	"github.com/z-pr/bron/internal/domain"
)

var ErrInvalidToken = errors.New("invalid token")

// Claims carries the role next to the standard registered claims so
// router.RequireRole can authorise a request without touching the database.
//
// Tokens issued before the role existed verify fine with Role empty: nothing
// routes on a role yet, and Subject is what the existing handlers read.
type Claims struct {
	Role domain.Role `json:"role,omitempty"`

	jwt.RegisteredClaims
}

func GenerateToken(
	id uuid.UUID,
	role domain.Role,
	ttl time.Duration,
	secret string,
) (string, error) {
	now := time.Now()

	claims := Claims{
		Role:      role,
		Subject:   id.String(),
		ID:        uuid.NewV7().String(),
		ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		NotBefore: jwt.NewNumericDate(now),
		IssuedAt:  jwt.NewNumericDate(now),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	return token.SignedString(
		unsafe.Slice(unsafe.StringData(secret), len(secret)),
	)
}

func VerifyToken(tokenString, secret string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(
		tokenString,
		&Claims{},
		func(t *jwt.Token) (any, error) {
			if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, jwt.ErrTokenSignatureInvalid
			}

			return unsafe.Slice(unsafe.StringData(secret), len(secret)), nil
		},
	)
	if err != nil {
		return nil, err
	}

	if !token.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, ErrInvalidToken
	}

	return claims, nil
}
