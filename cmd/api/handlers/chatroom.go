package handlers

import (
	"fmt"

	"github.com/JhonatanRSantos/messenger-x/internal/types"
	"github.com/gofiber/fiber/v2"
)

type ChatroomHandlers struct {
	chatroomService ChatroomService
	validator       ValidatorService
}

func NewChatroomHandlers(chatroomService ChatroomService, validator ValidatorService) *ChatroomHandlers {
	return &ChatroomHandlers{
		chatroomService: chatroomService,
		validator:       validator,
	}
}

func (ch *ChatroomHandlers) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Unauthorized")
	}

	var chatroom types.CreateChatroomRequest
	if err := c.BodyParser(&chatroom); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Failed to parse request body. Cause: %s", err.Error()))
	}

	if err := ch.validator.Struct(chatroom); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Invalid request body. Cause: %s", err.Error()))
	}

	chatroomModel := chatroom.ToModel(userID)
	if err := ch.chatroomService.Create(c.Context(), chatroomModel); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, fmt.Sprintf("Failed to create chatroom. Cause: %s", err.Error()))
	}

	return c.Status(fiber.StatusCreated).JSON(
		new(types.ChatroomResponse).FromModel(chatroomModel),
	)
}

func (ch *ChatroomHandlers) List(c *fiber.Ctx) error {
	if c.Locals("user_id").(string) == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Unauthorized")
	}

	chatrooms, err := ch.chatroomService.List(c.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, fmt.Sprintf("Failed to list chatrooms. Cause: %s", err.Error()))
	}

	return c.Status(fiber.StatusOK).JSON(
		new(types.ListChatroomsResponse).FromModel(chatrooms),
	)
}
