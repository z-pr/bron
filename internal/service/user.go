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

func (s *UserService) GetUserByIDPurge(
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

	return s.r.GetUserByIDPurge(ctx, uID)
}

func (s *UserService) GetUserByEmailPurge(
	ctx context.Context,
	email string,
) (domain.UserSafe, error) {
	email, err := canonicalizeEmail(email)
	if err != nil {
		return domain.UserSafe{}, err
	}

	return s.r.GetUserByEmailPurge(ctx, email)
}

func (s *UserService) GetUserByPhonePurge(
	ctx context.Context,
	phone string,
) (domain.UserSafe, error) {
	phone, err := canonicalizePhone(phone)
	if err != nil {
		return domain.UserSafe{}, err
	}

	return s.r.GetUserByPhonePurge(ctx, phone)
}

func (s *UserService) GetUsers(
	ctx context.Context,
	offset, limit uint,
) ([]domain.UserSafe, error) {
	return s.r.GetUsers(ctx, offset, limit)
}

func (s *UserService) UpdateUser(
	ctx context.Context,
	userID string,
	u domain.UserUpdate,
) error {
	uID, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf(
			"%w: %v",
			ErrInvalidUUIDFormat,
			err,
		)
	}

	return s.r.UpdateUser(ctx, uID, u)
}

func (s *UserService) UpdateUserPurge(
	ctx context.Context,
	userID string,
	u domain.UserUpdate,
) error {
	uID, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf(
			"%w: %v",
			ErrInvalidUUIDFormat,
			err,
		)
	}

	return s.r.UpdateUserPurge(ctx, uID, u)
}

func (s *UserService) DeleteUser(ctx context.Context, userID string) error {
	uID, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf(
			"%w: %v",
			ErrInvalidUUIDFormat,
			err,
		)
	}

	return s.r.DeleteUser(ctx, uID)
}

func (s *UserService) DeleteUserPurge(
	ctx context.Context,
	userID string,
) error {
	uID, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf(
			"%w: %v",
			ErrInvalidUUIDFormat,
			err,
		)
	}

	return s.r.DeleteUserPurge(ctx, uID)
}
