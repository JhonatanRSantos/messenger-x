package handlers

import (
	"context"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
)

type UserService interface {
	Create(ctx context.Context, user *models.UserModel) error
	FindByEmail(ctx context.Context, email string) (*models.UserModel, error)
}

type ValidatorService interface {
	Struct(s any) error
}

type ChatroomService interface {
	Create(ctx context.Context, chatroom *models.ChatroomModel) error
	List(ctx context.Context) (*[]models.ChatroomModel, error)
}

type MessageService interface {
	Create(ctx context.Context, message *models.MessageModel) error
	ListByChatroomID(ctx context.Context, chatroomID string) (*[]models.MessageModel, error)
}
