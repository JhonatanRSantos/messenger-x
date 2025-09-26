package user

import (
	"context"
	"log"

	"github.com/JhonatanRSantos/messenger-x/common/crypto"
	"github.com/JhonatanRSantos/messenger-x/internal/models"
)

type sqlRepository interface {
	Create(ctx context.Context, user *models.UserModel) error
	FindByEmail(ctx context.Context, email string) (*models.UserModel, error)
}

type Service struct {
	repo sqlRepository
}

func NewService(repo sqlRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, user *models.UserModel) error {
	hashedPassword, err := crypto.HashPassword(user.Password)
	if err != nil {
		log.Printf("Failed to hash password. Cause: %s", err)
		return err
	}

	user.Password = hashedPassword
	if err := s.repo.Create(ctx, user); err != nil {
		log.Printf("Failed to create user. Cause: %s", err)
		return err
	}
	return nil
}

func (s *Service) FindByEmail(ctx context.Context, email string) (*models.UserModel, error) {
	user, err := s.repo.FindByEmail(ctx, email)
	if err != nil {
		log.Printf("Failed to find user by email. Cause: %s", err)
		return nil, err
	}
	return user, nil
}
