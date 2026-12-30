package biz

import (
	"context"
	"time"
)

// User is a User model.
type User struct {
	ID        int64
	Username  string
	Password  string // Password is used for registration, not for storage.
	Email     string
	Role      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// UserRepo is a user repo.
type UserRepo interface {
	Register(ctx context.Context, u *User) error
	Login(ctx context.Context, username, password string) (string, error)
	GetUserInfo(ctx context.Context, id int64) (*User, error)
	UpdateUserInfo(ctx context.Context, u *User) error
	DeleteUser(ctx context.Context, id int64) error
	GetUserList(ctx context.Context, offset, limit int32) ([]*User, int64, error)
}

// UserUsecase is a User usecase.
type UserUsecase struct {
	repo UserRepo
}

// NewUserUsecase new a User usecase.
func NewUserUsecase(repo UserRepo) *UserUsecase {
	return &UserUsecase{
		repo: repo,
	}
}

func (uc *UserUsecase) Register(ctx context.Context, u *User) error {
	if u.Role != Customer && u.Role != Merchant {
		return ErrForbidden
	}
	return uc.repo.Register(ctx, u)
}
func (uc *UserUsecase) Login(ctx context.Context, name, password string) (string, error) {
	return uc.repo.Login(ctx, name, password)
}
func owner(ctx context.Context, id int64) error {
	u, err := userFromContext(ctx)
	if err != nil {
		return err
	}
	if u.UserID != id {
		return ErrForbidden
	}
	return nil
}
func (uc *UserUsecase) GetUserInfo(ctx context.Context, id int64) (*User, error) {
	if err := owner(ctx, id); err != nil {
		return nil, err
	}
	return uc.repo.GetUserInfo(ctx, id)
}
func (uc *UserUsecase) UpdateUserInfo(ctx context.Context, u *User) error {
	if err := owner(ctx, u.ID); err != nil {
		return err
	}
	return uc.repo.UpdateUserInfo(ctx, u)
}
func (uc *UserUsecase) DeleteUser(ctx context.Context, id int64) error {
	if err := owner(ctx, id); err != nil {
		return err
	}
	return uc.repo.DeleteUser(ctx, id)
}
func (uc *UserUsecase) GetUserList(ctx context.Context, offset, limit int32) ([]*User, int64, error) {
	if _, err := RequireRole(ctx, Reviewer); err != nil {
		return nil, 0, err
	}
	return uc.repo.GetUserList(ctx, offset, limit)
}
