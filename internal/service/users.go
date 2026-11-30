package service

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

var ErrInvalidUUIDFormat = errors.New("invalid UUID format")

type UserService struct {
	r UserRepository
}

func NewUserService(r UserRepository) UserService {
	return UserService{r}
}

func (s *UserService) GetUserByID(
	ctx context.Context,
	userID string,
) (domain.UserSafe, error) {
	uID, err := uuid.Parse(userID)
	if err != nil {
		return domain.UserSafe{}, fmt.Errorf(
			"%w: %v",
			ErrInvalidUUIDFormat,
			err,
		)
	}

	return s.r.GetUserByID(ctx, uID)
}

func (s *UserService) GetUserByEmail(
	ctx context.Context,
	email string,
) (domain.UserSafe, error) {
	email, err := canonicalizeEmail(email)
	if err != nil {
		return domain.UserSafe{}, err
	}

	return s.r.GetUserByEmail(ctx, email)
}

func (s *UserService) GetUserByPhone(
	ctx context.Context,
	phone string,
) (domain.UserSafe, error) {
	phone, err := canonicalizePhone(phone)
	if err != nil {
		return domain.UserSafe{}, err
	}

	return s.r.GetUserByPhone(ctx, phone)
}

func (s *UserService) GetUsers(
	ctx context.Context,
	offset, limit uint,
) ([]domain.UserSafe, error) {
	return s.r.GetUsers(ctx, offset, limit)
}
