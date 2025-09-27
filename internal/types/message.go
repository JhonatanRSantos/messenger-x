package types

import (
	"log"
	"time"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/google/uuid"
)

type CreateMessageRequest struct {
	Content string `json:"content" validate:"required,min=1,max=10000"`
}

func (cmr *CreateMessageRequest) ToModel(userID, chatroomID string) *models.MessageModel {
	messageID, err := uuid.NewV7()
	if err != nil {
		log.Printf("Failed to generate UUIDv7. Cause: %s", err)
		messageID = uuid.New()
	}
	now := time.Now().UTC()
	return &models.MessageModel{
		ID:         messageID.String(),
		Content:    cmr.Content,
		UserID:     userID,
		ChatroomID: chatroomID,
		CreatedAt:  now,
	}
}

type CreateMessageResponse struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	ChatroomID string    `json:"chatroom_id"`
	CreatedAt  time.Time `json:"created_at"`
}

func (cmr *CreateMessageResponse) FromModel(message *models.MessageModel) *CreateMessageResponse {
	return &CreateMessageResponse{
		ID:         message.ID,
		UserID:     message.UserID,
		ChatroomID: message.ChatroomID,
		CreatedAt:  message.CreatedAt,
	}
}

type MessageResponse struct {
	ID         string    `json:"id"`
	Content    string    `json:"content"`
	UserID     string    `json:"user_id"`
	ChatroomID string    `json:"chatroom_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type ListMessagesResponse struct {
	Messages []MessageResponse `json:"messages"`
}

func (lmr *ListMessagesResponse) FromModel(messages *[]models.MessageModel) *ListMessagesResponse {
	responseMessages := make([]MessageResponse, len(*messages))
	for i, msg := range *messages {
		responseMessages[i] = MessageResponse{
			ID:         msg.ID,
			Content:    msg.Content,
			UserID:     msg.UserID,
			ChatroomID: msg.ChatroomID,
			CreatedAt:  msg.CreatedAt,
		}
	}
	return &ListMessagesResponse{
		Messages: responseMessages,
	}
}
