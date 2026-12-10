package service

import (
	"context"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

type UserService struct {
	r UserRepository
}

func NewUserService(r UserRepository) UserService {
	return UserService{r}
}

func (s *UserService) GetUserByIDPurge(
	ctx context.Context,
	userID uuid.UUID,
) (domain.UserSafe, error) {
	return s.r.GetUserByIDPurge(ctx, userID)
}

func (s *UserService) UpdateUserPurge(
	ctx context.Context,
	userID uuid.UUID,
	u domain.UserUpdate,
) error {
	if !u.Email.Valid && !u.Phone.Valid && !u.Name.Valid {
		return invalidFields(FieldError{Field: "body", Code: CodeEmptyUpdate})
	}

	var fields []FieldError

	if u.Email.Valid {
		if email, fe := validEmail("email", u.Email.Val); fe != nil {
			fields = append(fields, *fe)
		} else {
			u.Email = domain.Some(email)
		}
	}

	if u.Phone.Valid {
		if phone, fe := validPhone("phone_number", u.Phone.Val); fe != nil {
			fields = append(fields, *fe)
		} else {
			u.Phone = domain.Some(phone)
		}
	}

	if u.Name.Valid {
		if name, fe := validNameField("name", u.Name.Val); fe != nil {
			fields = append(fields, *fe)
		} else {
			u.Name = domain.Some(name)
		}
	}

	if len(fields) > 0 {
		return invalidFields(fields...)
	}

	return s.r.UpdateUserPurge(ctx, userID, u)
}

func (s *UserService) UpdatePassword(
	ctx context.Context,
	id uuid.UUID,
	pass string,
) error {
	if fe := validPassword("new_password", pass); fe != nil {
		return invalidFields(*fe)
	}

	passHash, err := cred.GenerateHash(pass, &cred.DefaultParams)
	if err != nil {
		return err
	}

	return s.r.UpdatePasswordAndRevokeSessions(ctx, id, string(passHash))
}

func (s *UserService) DeleteUserPurge(
	ctx context.Context,
	userID uuid.UUID,
) error {
	return s.r.DeleteUserPurge(ctx, userID)
}

func (s *UserService) GetSession(
	ctx context.Context,
	id uuid.UUID,
	principalID uuid.UUID,
) (domain.SessionList, error) {
	sf, err := s.r.GetSessionSafe(ctx, id, principalID)
	if err != nil {
		return domain.SessionList{}, err
	}

	return domain.SessionList{
		CreatedAt: sf.CreatedAt,
		ExpiresAt: sf.ExpiresAt,
		IP:        sf.IP,
		ID:        sf.ID,
	}, nil
}

func (s *UserService) GetUserSessionsPurge(
	ctx context.Context,
	id uuid.UUID,
	offset, limit uint64,
) ([]domain.SessionList, error) {
	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		return nil, invalidFields(*fe)
	}

	return s.r.GetUserSessionsPurge(ctx, id, offset, limit)
}

func (s *UserService) GetUsers(
	ctx context.Context,
	offset, limit uint64,
) ([]domain.UserSafe, error) {
	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		return nil, invalidFields(*fe)
	}

	return s.r.GetUsers(ctx, offset, limit)
}

func (s *UserService) GetUserAccount(
	ctx context.Context,
	userID uuid.UUID,
) (domain.AccountSafe, error) {
	return s.r.GetUserAccount(ctx, userID)
}

func (s *UserService) TopUpAccountBalanceByUserID(
	ctx context.Context,
	userID uuid.UUID,
	amount float64,
) error {
	switch {
	case amount <= 0:
		return invalidFields(FieldError{Field: "amount", Code: CodeTooSmall})
	case amount > MaxTopUpAmount:
		return invalidFields(FieldError{Field: "amount", Code: CodeTooLarge})
	}

	return s.r.TopUpAccountBalanceByUserID(ctx, userID, amount)
}

func (s *UserService) GetAccountBalanceByUserID(
	ctx context.Context,
	id uuid.UUID,
) (float64, error) {
	return s.r.GetAccountBalanceByUserID(ctx, id)
}

func (s *UserService) GetAccounts(
	ctx context.Context,
	offset, limit uint64,
) ([]domain.Account, error) {
	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		return nil, invalidFields(*fe)
	}

	return s.r.GetAccounts(ctx, offset, limit)
}

func (s *UserService) GetUserTopUp(
	ctx context.Context,
	id, userID uuid.UUID,
) (domain.TopUp, error) {
	return s.r.GetUserTopUp(ctx, id, userID)
}

func (s *UserService) GetTopUp(
	ctx context.Context,
	id uuid.UUID,
) (domain.TopUp, error) {
	return s.r.GetTopUp(ctx, id)
}

func (s *UserService) GetTopUpsByUserID(
	ctx context.Context,
	userID uuid.UUID,
	offset, limit uint64,
) ([]domain.TopUp, error) {
	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		return nil, invalidFields(*fe)
	}

	return s.r.GetTopUpsByUserID(ctx, userID, offset, limit)
}

func (s *UserService) GetTopUpsByAccountID(
	ctx context.Context,
	accountID uuid.UUID,
	offset, limit uint64,
) ([]domain.TopUp, error) {
	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		return nil, invalidFields(*fe)
	}

	return s.r.GetTopUpsByAccountID(ctx, accountID, offset, limit)
}
