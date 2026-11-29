package service

import (
	"time"
	"unsafe"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

func GenerateToken(
	id uuid.UUID,
	ttl time.Duration,
	secret string,
) (string, error) {
	now := time.Now()

	claims := jwt.RegisteredClaims{
		Subject:   id.String(),
		ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		NotBefore: jwt.NewNumericDate(now),
		IssuedAt:  jwt.NewNumericDate(now),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	return token.SignedString(secret)
}

func VerifyToken(tokenString, secret string) (string, error) {
	token, err := jwt.ParseWithClaims(
		tokenString,
		&jwt.RegisteredClaims{},
		func(t *jwt.Token) (any, error) {
			if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, jwt.ErrTokenSignatureInvalid
			}

			return unsafe.Slice(unsafe.StringData(secret), len(secret)), nil
		},
	)
	if err != nil {
		return "", err
	}

	return token.Claims.GetSubject()
}
