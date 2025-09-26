package chatroom

import (
	"context"
	"log"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
)

type sqlRepository interface {
	Create(ctx context.Context, chatroom *models.Chatroom) error
	List(ctx context.Context) (*[]models.Chatroom, error)
}

type Service struct {
	repository sqlRepository
}

func NewService(repository sqlRepository) *Service {
	return &Service{
		repository: repository,
	}
}

func (s *Service) Create(ctx context.Context, chatroom *models.Chatroom) error {
	if err := s.repository.Create(ctx, chatroom); err != nil {
		log.Printf("Failed to create chatroom. Cause: %s", err)
		return err
	}
	return nil
}

func (s *Service) List(ctx context.Context) (*[]models.Chatroom, error) {
	chatrooms, err := s.repository.List(ctx)
	if err != nil {
		log.Printf("Failed to list chatrooms. Cause: %s", err)
		return nil, err
	}
	return chatrooms, nil
}
