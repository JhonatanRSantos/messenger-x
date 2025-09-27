package models

import "time"

type MessageModel struct {
	ID         string    `json:"id" db:"id"`
	Content    string    `json:"content" db:"content"`
	UserID     string    `json:"user_id" db:"user_id"`
	ChatroomID string    `json:"chatroom_id" db:"chatroom_id"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}
