package types

import (
	"log"
	"time"

	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/google/uuid"
)

type CreateUserRequest struct {
	Name     string `json:"name" validate:"required,min=3,max=50"`
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=6,max=100"`
}

func (cur *CreateUserRequest) ToModel() *models.UserModel {
	userID, err := uuid.NewV7()
	if err != nil {
		log.Printf("Failed to generate UUIDv7. Cause: %s", err)
		userID = uuid.New()
	}
	now := time.Now().UTC()
	return &models.UserModel{
		ID:        userID.String(),
		Name:      cur.Name,
		Email:     cur.Email,
		IsBot:     false,
		Password:  cur.Password,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

type CreateUserResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (cur *CreateUserResponse) FromModel(user *models.UserModel) *CreateUserResponse {
	cur.ID = user.ID
	cur.Name = user.Name
	cur.Email = user.Email

	// As I'm in São Paulo, Brazil, set timezone to UTC-3. :)
	saoPauloTimeZone := time.FixedZone("UTC-3", -3*60*60)
	cur.CreatedAt = user.CreatedAt.In(saoPauloTimeZone)
	cur.UpdatedAt = user.UpdatedAt.In(saoPauloTimeZone)
	return cur
}
