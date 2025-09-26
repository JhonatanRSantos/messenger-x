package handlers

import (
	"fmt"

	"github.com/JhonatanRSantos/messenger-x/internal/types"
	"github.com/gofiber/fiber/v2"
)

type UserHandlers struct {
	userService UserService
	validator   ValidatorService
}

func NewUserHandlers(userService UserService, validator ValidatorService) *UserHandlers {
	return &UserHandlers{userService: userService, validator: validator}
}

func (uh *UserHandlers) Create(c *fiber.Ctx) error {
	var user types.CreateUserRequest

	if err := c.BodyParser(&user); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}

	if err := uh.validator.Struct(&user); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Validation error. Cause: %s", err.Error()))
	}

	userModel := user.ToModel()
	if err := uh.userService.Create(c.Context(), userModel); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, fmt.Sprintf("Failed to create user. Cause: %s", err.Error()))
	}

	return c.Status(fiber.StatusCreated).JSON(
		new(types.CreateUserResponse).FromModel(userModel),
	)
}
