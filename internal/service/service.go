// Package service
package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

const (
	kindEmail = iota
	kindPhone
	kindNil
)

var (
	ErrWrongEmailFormat  = errors.New("wrong email format")
	ErrPhoneNumberLength = errors.New("phone number should be 10 chars long")
	ErrPhoneHasNonDigit  = errors.New("phone number should contain only digits")
)

type UserRepository interface {
	GetCredentialsByEmail(
		context.Context,
		string,
	) (domain.UserCredentials, error)

	GetCredentialsByPhone(
		context.Context,
		string,
	) (domain.UserCredentials, error)

	CreateUserWithSession(
		context.Context,
		domain.UserCreateDB,
		string,
	) (uuid.UUID, error)

	GetUserByID(context.Context, uuid.UUID) (domain.UserSafe, error)
	GetUserByEmail(context.Context, string) (domain.UserSafe, error)
	GetUserByPhone(context.Context, string) (domain.UserSafe, error)
	GetUserByIDPurge(context.Context, uuid.UUID) (domain.UserSafe, error)
	GetUserByEmailPurge(context.Context, string) (domain.UserSafe, error)
	GetUserByPhonePurge(context.Context, string) (domain.UserSafe, error)
	GetUsers(context.Context, uint, uint) ([]domain.UserSafe, error)
	UpdateUser(context.Context, uuid.UUID, domain.UserUpdate) error
	UpdateUserPurge(context.Context, uuid.UUID, domain.UserUpdate) error
	DeleteUser(context.Context, uuid.UUID) error
	DeleteUserPurge(context.Context, uuid.UUID) error

	CreateSession(context.Context, uuid.UUID, string) error
	RefreshSession(context.Context, string, string) (uuid.UUID, error)
	RevokeSessionByTokenHash(context.Context, uuid.UUID, string) error
}

func classifyLogin(unq string) (uint8, string, error) {
	if strings.Contains(unq, "@") {
		email, err := canonicalizeEmail(unq)
		if err != nil {
			return kindNil, "", err
		}
		return kindEmail, email, nil
	}

	phone, err := canonicalizePhone(unq)
	if err != nil {
		return kindNil, "", err
	}

	return kindPhone, phone, nil
}

func canonicalizeEmail(email string) (string, error) {
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrWrongEmailFormat, err)
	}

	return strings.ToLower(strings.TrimSpace(addr.Address)), nil
}

func canonicalizePhone(phone string) (string, error) {
	phone = strings.NewReplacer("(", "", ")", "", "-", "", " ", "").
		Replace(strings.TrimSpace(phone))

	if len(phone) != 10 {
		return "", ErrPhoneNumberLength
	}

	if strings.ContainsFunc(
		phone,
		func(r rune) bool { return r < '0' || r > '9' },
	) {
		return "", ErrPhoneHasNonDigit
	}

	return phone, nil
}
