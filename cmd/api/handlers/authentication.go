package handlers

import (
	"fmt"
	"log"

	"github.com/JhonatanRSantos/messenger-x/common/crypto"
	"github.com/JhonatanRSantos/messenger-x/common/token"
	"github.com/JhonatanRSantos/messenger-x/internal/types"
	"github.com/gofiber/fiber/v2"
)

type AuthenticationHandlers struct {
	jwtConfig   *types.JWTConfig
	validator   ValidatorService
	userService UserService
}

func NewAuthenticationHandlers(
	jwtConfig *types.JWTConfig,
	validator ValidatorService,
	userService UserService,
) *AuthenticationHandlers {
	return &AuthenticationHandlers{
		jwtConfig:   jwtConfig,
		validator:   validator,
		userService: userService,
	}
}

func (ah *AuthenticationHandlers) CheckAuth(c *fiber.Ctx) error {
	authorizationToken := c.Query("token")
	authorizationHeader := c.Get("Authorization")

	if authorizationHeader == "" && authorizationToken == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Missing Authorization header")
	}

	authorization := authorizationHeader
	if authorization == "" {
		authorization = fmt.Sprintf("Bearer %s", authorizationToken)
	}

	var tokenString string
	fmt.Sscanf(authorization, "Bearer %s", &tokenString)
	if tokenString == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Invalid Authorization header format")
	}

	claims, err := token.ValidateToken(tokenString, ah.jwtConfig)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, fmt.Sprintf("Invalid token. Cause: %s", err.Error()))
	}

	c.Locals("name", claims.Name)
	c.Locals("email", claims.Email)
	c.Locals("user_id", claims.UserID)

	return c.Next()
}

func (ah *AuthenticationHandlers) Auth(c *fiber.Ctx) error {
	var req types.AuthenticationRequest

	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}

	if err := ah.validator.Struct(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Validation error. Cause: %s", err.Error()))
	}

	user, err := ah.userService.FindByEmail(c.Context(), req.Email)
	if err != nil {
		// Do not reveal whether the email exists or not
		return fiber.NewError(fiber.StatusUnauthorized, "Invalid email or password")
	}

	if !crypto.CheckPasswordHash(req.Password, user.Password) {
		return fiber.NewError(fiber.StatusUnauthorized, "Invalid email or password")
	}

	tokenResponse, err := token.BuildJWTToken(user, ah.jwtConfig)
	if err != nil {
		log.Printf("Failed to generate JWT tokens. Cause: %s", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to authenticate user")
	}

	return c.Status(fiber.StatusOK).JSON(tokenResponse)
}
