package service

import (
	"crypto/rand"
	"encoding/base64"
)

func RandomToken(l uint8) (string, error) {
	b := make([]byte, l)

	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}
