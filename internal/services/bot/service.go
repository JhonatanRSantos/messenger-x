package bot

import (
	"context"
	"log"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/jackc/pgx/v5"
)

type sqlRepository interface {
	BeginTx(ctx context.Context) (pgx.Tx, error)
	CreateCommand(ctx context.Context, command *models.BotCommandModel) error
	FetchPendingCommands(ctx context.Context, tx pgx.Tx, limit int) (*[]models.BotCommandModel, error)
	UpdateCommands(ctx context.Context, tx pgx.Tx, commands *[]models.BotCommandModel) error
}

type Service struct {
	repository sqlRepository
}

func NewService(repository sqlRepository) *Service {
	return &Service{
		repository: repository,
	}
}

func (s *Service) BeginTx(ctx context.Context) (pgx.Tx, error) {
	return s.repository.BeginTx(ctx)
}

func (s *Service) CreateCommand(ctx context.Context, command *models.BotCommandModel) error {
	if err := s.repository.CreateCommand(ctx, command); err != nil {
		log.Printf("Failed to create bot command. Cause: %s", err)
		return err
	}
	return nil
}

func (s *Service) FetchPendingCommands(ctx context.Context, tx pgx.Tx, limit int) (*[]models.BotCommandModel, error) {
	commands, err := s.repository.FetchPendingCommands(ctx, tx, limit)
	if err != nil {
		log.Printf("Failed to fetch pending bot commands. Cause: %s", err)
		return nil, err
	}
	return commands, nil
}

func (s *Service) UpdateCommands(ctx context.Context, tx pgx.Tx, commands *[]models.BotCommandModel) error {
	if err := s.repository.UpdateCommands(ctx, tx, commands); err != nil {
		log.Printf("Failed to update bot commands. Cause: %s", err)
		return err
	}
	return nil
}
