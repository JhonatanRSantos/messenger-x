package chatroom

import (
	"context"
	"time"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/JhonatanRSantos/messenger-x/internal/types"
	"github.com/georgysavva/scany/v2/pgxscan"
)

const (
	readTimeout  = 10 * time.Second
	writeTimeout = 10 * time.Second
)

type Repository struct {
	db *types.SQLDB
}

func NewRepository(db *types.SQLDB) *Repository {
	return &Repository{
		db: db,
	}
}

func (r *Repository) Create(ctx context.Context, chatroom *models.ChatroomModel) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	_, err := r.db.Exec(
		ctx,
		`INSERT INTO chatrooms 
			(id, name, user_id, created_at, updated_at)
		 VALUES 
		 	($1, $2, $3, $4, $5)
		`,
		chatroom.ID,
		chatroom.Name,
		chatroom.UserID,
		chatroom.CreatedAt,
		chatroom.UpdatedAt,
	)
	return err
}

func (r *Repository) List(ctx context.Context) (*[]models.ChatroomModel, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	var chatrooms []models.ChatroomModel
	if err := pgxscan.Select(ctx, r.db, &chatrooms, `
		SELECT id, name, user_id, created_at, updated_at, deleted_at FROM chatrooms WHERE deleted_at IS NULL ORDER BY created_at DESC
	`); err != nil {
		return nil, err
	}
	return &chatrooms, nil
}
