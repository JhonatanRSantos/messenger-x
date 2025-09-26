package message

import (
	"context"
	"log"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
)

type sqlRepository interface {
	Create(ctx context.Context, message *models.Message) error
	ListByChatroomID(ctx context.Context, chatroomID string) (*[]models.Message, error)
}

type Service struct {
	repository sqlRepository
}

func NewService(repository sqlRepository) *Service {
	return &Service{
		repository: repository,
	}
}

func (s *Service) Create(ctx context.Context, message *models.Message) error {
	// TODO: Ajust WebSocket broadcasting to use the new WebSocketHub
	// userName := c.Locals("name").(string)

	// Broadcast da mensagem via WebSocket
	// broadcastMsg := WebSocketMessage{
	// 	Type:       "new_message",
	// 	MessageID:  newMessage.ID,
	// 	Content:    newMessage.Content,
	// 	UserID:     userID,
	// 	UserName:   userName,
	// 	ChatroomID: newMessage.ChatroomID,
	// 	CreatedAt:  newMessage.CreatedAt,
	// }
	// wsHub.BroadcastMessage(broadcastMsg)
	if err := s.repository.Create(ctx, message); err != nil {
		log.Printf("Failed to create message. Cause: %s", err)
		return err
	}
	return nil
}

func (s *Service) ListByChatroomID(ctx context.Context, chatroomID string) (*[]models.Message, error) {
	messages, err := s.repository.ListByChatroomID(ctx, chatroomID)
	if err != nil {
		log.Printf("Failed to list messages by chatroom ID. Cause: %s", err)
		return nil, err
	}
	return messages, nil
}
