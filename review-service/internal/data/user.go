package data

import (
	"context"
	"errors"
	kerr "github.com/go-kratos/kratos/v3/errors"
	"github.com/golang-jwt/jwt/v5"
	"github.com/lalallahua/ecommerce-review/review-service/internal/biz"
	"github.com/lalallahua/ecommerce-review/review-service/internal/data/model"
	"github.com/lalallahua/ecommerce-review/review-service/pkg/snowflake"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"time"
)

type userRepo struct {
	data *Data
	key  []byte
}

func NewUserRepo(d *Data, key []byte) biz.UserRepo { return &userRepo{d, key} }
func (r *userRepo) Register(ctx context.Context, u *biz.User) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := model.User{ID: snowflake.GenID(), Username: u.Username, Email: u.Email, PasswordHash: string(hash), Role: u.Role}
		err := tx.Create(&row).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return kerr.Conflict("USERNAME_TAKEN", "用户名已存在")
		}
		if err != nil {
			return err
		}
		if u.Role == biz.Merchant {
			return tx.Create(&model.Store{StoreID: snowflake.GenID(), UserID: row.ID, Name: u.Username + " 的店铺"}).Error
		}
		return nil
	})
}

func (r *userRepo) Login(ctx context.Context, name, password string) (string, error) {
	db := r.data.db.WithContext(ctx)
	var u model.User
	err := db.Where("username = ?", name).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", biz.ErrCredentials
	}
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return "", biz.ErrCredentials
	}
	c := &biz.Claims{UserID: u.ID, Username: u.Username, Role: u.Role}
	c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(24 * time.Hour))
	if u.Role == biz.Merchant {
		var store model.Store
		if err := db.Where("user_id = ?", u.ID).First(&store).Error; err != nil {
			return "", err
		}
		c.StoreID = store.StoreID
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(r.key)
}

func toUser(u model.User) *biz.User {
	return &biz.User{ID: u.ID, Username: u.Username, Email: u.Email, Role: u.Role, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt}
}
func (r *userRepo) GetUserInfo(ctx context.Context, id int64) (*biz.User, error) {
	var u model.User
	err := r.data.db.WithContext(ctx).First(&u, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, kerr.NotFound("USER_NOT_FOUND", "账户不存在")
	}
	return toUser(u), err
}
func (r *userRepo) UpdateUserInfo(ctx context.Context, u *biz.User) error {
	err := r.data.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", u.ID).Updates(map[string]any{"username": u.Username, "email": u.Email}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return kerr.Conflict("USERNAME_TAKEN", "用户名已存在")
	}
	return err
}
func (r *userRepo) DeleteUser(ctx context.Context, id int64) error {
	return r.data.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&model.Store{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.User{}, id).Error
	})
}
func (r *userRepo) GetUserList(ctx context.Context, offset, limit int32) ([]*biz.User, int64, error) {
	var total int64
	db := r.data.db.WithContext(ctx).Model(&model.User{})
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.User
	if err := db.Order("id").Offset(int(offset)).Limit(int(limit)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	users := make([]*biz.User, len(rows))
	for i, u := range rows {
		users[i] = toUser(u)
	}
	return users, total, nil
}
