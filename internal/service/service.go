// Package service
package service

import (
	"net/mail"
	"strings"
)

const (
	kindEmail = iota
	kindPhone
	kindNil
)

func classifyLogin(unq string) (uint8, string) {
	if strings.Contains(unq, "@") {
		email := canonicalizeEmail(unq)
		if email == "" {
			return kindNil, ""
		}
		return kindEmail, email
	}

	phone := canonicalizePhone(unq)
	if phone == "" {
		return kindNil, ""
	}

	return kindPhone, phone
}

func canonicalizeEmail(email string) string {
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return ""
	}

	return strings.ToLower(strings.TrimSpace(addr.Address))
}

func canonicalizePhone(phone string) string {
	phone = strings.NewReplacer("(", "", ")", "", "-", "", " ", "").
		Replace(strings.TrimSpace(phone))

	if len(phone) < 10 {
		return ""
	}

	return phone
}
