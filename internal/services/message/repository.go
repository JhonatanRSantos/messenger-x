package message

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

func (r *Repository) Create(ctx context.Context, message *models.MessageModel) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	_, err := r.db.Exec(
		ctx,
		`INSERT INTO messages 
			(id, content, user_id, chatroom_id, created_at)
		 VALUES 
		 	($1, $2, $3, $4, $5)
		`,
		message.ID,
		message.Content,
		message.UserID,
		message.ChatroomID,
		message.CreatedAt,
	)
	return err
}

func (r *Repository) ListByChatroomID(ctx context.Context, chatroomID string) (*[]models.MessageModel, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	var messages []models.MessageModel
	if err := pgxscan.Select(
		ctx,
		r.db,
		&messages,
		`SELECT all_messages.* FROM (
			SELECT
				id, content, user_id, chatroom_id, created_at
			FROM messages
			WHERE
				chatroom_id=$1
			ORDER BY created_at DESC
			LIMIT 50
		) AS all_messages ORDER BY all_messages.created_at ASC;		
		`,
		chatroomID,
	); err != nil {
		return nil, err
	}
	return &messages, nil
}
