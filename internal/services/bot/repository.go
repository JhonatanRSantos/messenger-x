package bot

import (
	"context"
	"time"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/JhonatanRSantos/messenger-x/internal/types"
	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/jackc/pgx/v5"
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

func (r *Repository) BeginTx(ctx context.Context) (pgx.Tx, error) {
	return r.db.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:       pgx.ReadCommitted,
		AccessMode:     pgx.ReadWrite,
		DeferrableMode: pgx.NotDeferrable,
	})
}

func (r *Repository) CreateCommand(ctx context.Context, command *models.BotCommandModel) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	_, err := r.db.Exec(
		ctx, `
		INSERT INTO bot_commands (
			id, command, message_id, chatroom_id, requesting_user_id, target_bot_id,
			status, started_at, completed_at, error_message, response_message_id,
			retry_count, max_retries, next_retry_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
	`, command.ID,
		command.Command,
		command.MessageID,
		command.ChatroomID,
		command.RequestingUserID,
		command.TargetBotID,
		command.Status,
		command.StartedAt,
		command.CompletedAt,
		command.ErrorMessage,
		command.ResponseMessageID,
		command.RetryCount,
		command.MaxRetries,
		command.NextRetryAt,
		command.CreatedAt,
		command.UpdatedAt,
	)
	return err

}

func (r *Repository) FetchPendingCommands(ctx context.Context, tx pgx.Tx, limit int) (*[]models.BotCommandModel, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	commands := []models.BotCommandModel{}
	if err := pgxscan.Select(ctx, tx, &commands, `
		SELECT 
			id, command, message_id, chatroom_id, requesting_user_id, target_bot_id,
			status, started_at, completed_at, error_message, response_message_id,
			retry_count, max_retries, next_retry_at, created_at, updated_at
		FROM bot_commands
		WHERE 
			status = 'pending' AND retry_count < max_retries AND (next_retry_at IS NULL OR next_retry_at <= NOW())
		ORDER BY created_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT $1
	`, limit); err != nil {
		return nil, err
	}
	return &commands, nil
}

func (r *Repository) UpdateCommands(ctx context.Context, tx pgx.Tx, commands *[]models.BotCommandModel) error {
	batch := &pgx.Batch{}
	for _, command := range *commands {
		batch.Queue(`
			UPDATE bot_commands SET
				status = $1,
				started_at = $2,
				completed_at = $3,
				error_message = $4,
				response_message_id = $5,
				retry_count = $6,
				max_retries = $7,
				next_retry_at = $8,
				updated_at = $9
			WHERE id = $10
		`,
			command.Status,
			command.StartedAt,
			command.CompletedAt,
			command.ErrorMessage,
			command.ResponseMessageID,
			command.RetryCount,
			command.MaxRetries,
			command.NextRetryAt,
			command.UpdatedAt,
			command.ID,
		)
	}

	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	br := tx.SendBatch(ctx, batch)
	if err := br.Close(); err != nil {
		return err
	}
	return nil
}
