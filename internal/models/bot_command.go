package models

import (
	"database/sql"
	"time"
)

type BotCommandStatus string

const (
	CommandStatusPending    BotCommandStatus = "pending"
	CommandStatusProcessing BotCommandStatus = "processing"
	CommandStatusCompleted  BotCommandStatus = "completed"
	CommandStatusFailed     BotCommandStatus = "failed"
	CommandStatusCancelled  BotCommandStatus = "cancelled"
)

func (s BotCommandStatus) IsValid() bool {
	switch s {
	case CommandStatusPending, CommandStatusProcessing, CommandStatusCompleted, CommandStatusFailed, CommandStatusCancelled:
		return true
	default:
		return false
	}
}

type BotCommandModel struct {
	ID                string           `db:"id" json:"id"`
	Command           string           `db:"command" json:"command"`
	MessageID         string           `db:"message_id" json:"message_id"`
	ChatroomID        string           `db:"chatroom_id" json:"chatroom_id"`
	RequestingUserID  string           `db:"requesting_user_id" json:"requesting_user_id"`
	TargetBotID       string           `db:"target_bot_id" json:"target_bot_id"`
	Status            BotCommandStatus `db:"status" json:"status"`
	StartedAt         sql.NullTime     `db:"started_at" json:"started_at"`
	CompletedAt       sql.NullTime     `db:"completed_at" json:"completed_at"`
	ErrorMessage      sql.NullString   `db:"error_message" json:"error_message"`
	ResponseMessageID sql.NullString   `db:"response_message_id" json:"response_message_id"`
	RetryCount        int              `db:"retry_count" json:"retry_count"`
	MaxRetries        int              `db:"max_retries" json:"max_retries"`
	NextRetryAt       sql.NullTime     `db:"next_retry_at" json:"next_retry_at"`
	CreatedAt         time.Time        `db:"created_at" json:"created_at"`
	UpdatedAt         time.Time        `db:"updated_at" json:"updated_at"`
}
