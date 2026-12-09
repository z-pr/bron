package service

import (
	"context"
	"errors"
	"unsafe"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/repository"
)

type AdminRepository interface {
	GetStaffCredentials(
		context.Context,
		string,
	) (domain.StaffCredentials, error)

	CreateAdmin(context.Context, domain.StaffCreate) (uuid.UUID, error)
}

func EnsureAdmin(
	ctx context.Context,
	r AdminRepository,
	login, password string,
) (bool, error) {
	if login == "" || password == "" {
		return false, nil
	}

	_, err := r.GetStaffCredentials(ctx, login)
	switch {
	case errors.Is(err, repository.ErrStaffNotFound):
		hash, err := cred.GenerateHash(password, &cred.DefaultParams)
		if err != nil {
			return false, err
		}

		if _, err := r.CreateAdmin(ctx, domain.StaffCreate{
			Login:        login,
			FirstName:    "Admin",
			PasswordHash: unsafe.String(unsafe.SliceData(hash), len(hash)),
		}); err != nil {
			return false, err
		}

		return true, nil

	case err != nil:
		return false, err
	}

	return false, nil
}
