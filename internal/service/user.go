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

// UpdateUserPurge passes the update through as it arrived: which fields are
// present, and whether their values are well-formed, is decided at the edge.
// A nil pointer means "leave this column alone", which COALESCE in the
// repository honours.
func (s *UserService) UpdateUserPurge(
	ctx context.Context,
	userID uuid.UUID,
	u domain.UserUpdate,
) error {
	return s.r.UpdateUserPurge(ctx, userID, u)
}

// UpdatePassword also expires every live session of the account, so a stolen
// refresh token stops working the moment the password is changed. The access
// token of the caller keeps working until its own expiry: it is a stateless
// JWT with no reference to a session row, which is why this cannot revoke it.
func (s *UserService) UpdatePassword(
	ctx context.Context,
	id uuid.UUID,
	pass string,
) error {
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
	return s.r.GetUserSessionsPurge(ctx, id, offset, limit)
}

func (s *UserService) GetUsers(
	ctx context.Context,
	offset, limit uint64,
) ([]domain.UserSafe, error) {
	return s.r.GetUsers(ctx, offset, limit)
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
	return s.r.GetAccounts(ctx, offset, limit)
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
	return s.r.GetTopUpsByUserID(ctx, userID, offset, limit)
}

func (s *UserService) GetTopUpsByAccountID(
	ctx context.Context,
	accountID uuid.UUID,
	offset, limit uint64,
) ([]domain.TopUp, error) {
	return s.r.GetTopUpsByAccountID(ctx, accountID, offset, limit)
}
