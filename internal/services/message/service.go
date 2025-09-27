package message

import (
	"context"
	"database/sql"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/google/uuid"
)

var stockRegex = regexp.MustCompile(`/stock=(\S+)`)

type sqlRepository interface {
	Create(ctx context.Context, message *models.MessageModel) error
	ListByChatroomID(ctx context.Context, chatroomID string) (*[]models.MessageModel, error)
}

type botService interface {
	CreateCommand(ctx context.Context, command *models.BotCommandModel) error
}

type Service struct {
	repository sqlRepository
	bot        botService
}

func NewService(repository sqlRepository, bot botService) *Service {
	return &Service{
		repository: repository,
		bot:        bot,
	}
}

func (s *Service) Create(ctx context.Context, message *models.MessageModel) error {
	if err := s.repository.Create(ctx, message); err != nil {
		log.Printf("Failed to create message. Cause: %s", err)
		return err
	}

	if len(message.Content) > 0 && strings.Contains(message.Content, "/stock=") {
		commandID, err := uuid.NewV7()
		if err != nil {
			log.Printf("Failed to generate UUIDv7 for bot command. Cause: %s", err)
			commandID = uuid.New()
		}

		now := time.Now().UTC()
		commandStatus := models.CommandStatusPending
		command, _, ok := findStock(message.Content)
		startedAt := sql.NullTime{}
		completedAt := sql.NullTime{}
		errorMessage := sql.NullString{}
		if !ok {
			command = "UNKNOWN COMMAND"
			commandStatus = models.CommandStatusFailed
			startedAt = sql.NullTime{Time: now, Valid: true}
			completedAt = sql.NullTime{Time: now, Valid: true}
			errorMessage = sql.NullString{String: "Invalid stock command format", Valid: true}
		}

		s.bot.CreateCommand(ctx, &models.BotCommandModel{
			ID:                commandID.String(),
			Command:           command,
			MessageID:         message.ID,
			ChatroomID:        message.ChatroomID,
			RequestingUserID:  message.UserID,
			TargetBotID:       "019978ee-a34a-7e5f-943f-b160220a827f", // Static bot ID for now
			Status:            commandStatus,
			StartedAt:         startedAt,
			CompletedAt:       completedAt,
			ErrorMessage:      errorMessage,
			ResponseMessageID: sql.NullString{},
			RetryCount:        0,
			MaxRetries:        3,
			NextRetryAt:       sql.NullTime{Time: now.Add(10 * time.Second), Valid: true},
			CreatedAt:         now,
			UpdatedAt:         now,
		})
	}
	return nil
}

func findStock(s string) (token string, code string, ok bool) {
	m := stockRegex.FindStringSubmatch(s)
	if len(m) < 2 {
		return "", "", false
	}
	return m[0], m[1], true
}

func (s *Service) ListByChatroomID(ctx context.Context, chatroomID string) (*[]models.MessageModel, error) {
	messages, err := s.repository.ListByChatroomID(ctx, chatroomID)
	if err != nil {
		log.Printf("Failed to list messages by chatroom ID. Cause: %s", err)
		return nil, err
	}
	return messages, nil
}
