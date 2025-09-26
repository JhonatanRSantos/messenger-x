package user

import (
	"context"
	"time"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/JhonatanRSantos/messenger-x/internal/types"
)

const (
	readTimeout  = 10 * time.Second
	writeTimeout = 10 * time.Second
)

type Repository struct {
	db *types.SQLDB
}

func NewRepository(db *types.SQLDB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, user *models.UserModel) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	_, err := r.db.Exec(
		ctx,
		`INSERT INTO users 
			(id, name, email, password, is_bot, created_at, updated_at)
		 VALUES 
		 	($1, $2, $3, $4, $5, $6, $7)
		`,
		user.ID,
		user.Name,
		user.Email,
		user.Password,
		user.IsBot,
		user.CreatedAt,
		user.UpdatedAt,
	)
	return err
}

func (r *Repository) FindByEmail(ctx context.Context, email string) (*models.UserModel, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	var user models.UserModel
	if err := r.db.QueryRow(
		ctx,
		`SELECT id, name, email, password, is_bot, created_at, updated_at, deleted_at 
		 FROM users 
		 WHERE email=$1 AND deleted_at IS NULL`,
		email,
	).Scan(
		&user.ID,
		&user.Name,
		&user.Email,
		&user.Password,
		&user.IsBot,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.DeletedAt,
	); err != nil {
		return nil, err
	}
	return &user, nil
}
