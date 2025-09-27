package models

import (
	"database/sql"
	"time"
)

type ChatroomModel struct {
	ID        string       `json:"id" db:"id"`
	Name      string       `json:"name" db:"name"`
	UserID    string       `json:"user_id" db:"user_id"`
	CreatedAt time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt time.Time    `json:"updated_at" db:"updated_at"`
	DeletedAt sql.NullTime `json:"deleted_at" db:"deleted_at"`
}
