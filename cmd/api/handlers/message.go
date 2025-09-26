package handlers

import (
	"fmt"

	"github.com/JhonatanRSantos/messenger-x/internal/types"
	"github.com/gofiber/fiber/v2"
)

type MessageHandlers struct {
	messageService MessageService
	validator      ValidatorService
}

func NewMessageHandlers(messageService MessageService, validator ValidatorService) *MessageHandlers {
	return &MessageHandlers{
		messageService: messageService,
		validator:      validator,
	}
}

func (mh *MessageHandlers) Create(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Unauthorized")
	}

	chatroomID := c.Params("chatroom_id")
	if chatroomID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "Missing chatroom_id parameter")
	}

	var req types.CreateMessageRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Failed to parse request body. Cause: %s", err.Error()))
	}

	if err := mh.validator.Struct(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Invalid request body. Cause: %s", err.Error()))
	}

	messageModel := req.ToModel(userID, chatroomID)
	if err := mh.messageService.Create(c.Context(), messageModel); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, fmt.Sprintf("Failed to create message. Cause: %s", err.Error()))
	}

	return c.Status(fiber.StatusCreated).JSON(
		new(types.CreateMessageResponse).FromModel(messageModel),
	)
}

func (mh *MessageHandlers) List(c *fiber.Ctx) error {
	if c.Locals("user_id").(string) == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Unauthorized")
	}

	chatroomID := c.Params("chatroom_id")
	if chatroomID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "Missing chatroom_id parameter")
	}

	messages, err := mh.messageService.ListByChatroomID(c.Context(), chatroomID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, fmt.Sprintf("Failed to list messages. Cause: %s", err.Error()))
	}

	return c.Status(fiber.StatusOK).JSON(
		new(types.ListMessagesResponse).FromModel(messages),
	)
}
