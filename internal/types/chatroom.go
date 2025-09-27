package types

import (
	"log"
	"time"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/google/uuid"
)

type CreateChatroomRequest struct {
	Name string `json:"name" validate:"required,min=3,max=255"`
}

func (ccr *CreateChatroomRequest) ToModel(userID string) *models.ChatroomModel {
	chatroomID, err := uuid.NewV7()
	if err != nil {
		log.Printf("Failed to generate UUIDv7. Cause: %s", err)
		chatroomID = uuid.New()
	}
	now := time.Now().UTC()
	return &models.ChatroomModel{
		ID:        chatroomID.String(),
		Name:      ccr.Name,
		UserID:    userID,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

type ChatroomResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	UserID    string    `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (ccr *ChatroomResponse) FromModel(chatroom *models.ChatroomModel) *ChatroomResponse {
	return &ChatroomResponse{
		ID:        chatroom.ID,
		Name:      chatroom.Name,
		UserID:    chatroom.UserID,
		CreatedAt: chatroom.CreatedAt,
		UpdatedAt: chatroom.UpdatedAt,
	}
}

type ListChatroomsResponse struct {
	Chatrooms []ChatroomResponse `json:"chatrooms"`
}

func (lcr *ListChatroomsResponse) FromModel(chatrooms *[]models.ChatroomModel) *ListChatroomsResponse {
	responses := make([]ChatroomResponse, len(*chatrooms))
	for i, chatroom := range *chatrooms {
		responses[i] = ChatroomResponse{
			ID:        chatroom.ID,
			Name:      chatroom.Name,
			UserID:    chatroom.UserID,
			CreatedAt: chatroom.CreatedAt,
			UpdatedAt: chatroom.UpdatedAt,
		}
	}
	return &ListChatroomsResponse{
		Chatrooms: responses,
	}
}
