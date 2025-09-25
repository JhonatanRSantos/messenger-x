package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/JhonatanRSantos/messenger-x/cmd/api/handlers"
	"github.com/bytedance/sonic"
	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/websocket/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var (
	validate           = validator.New()
	databaseConnection *pgxpool.Pool
)

func main() {
	baseCtx := context.Background()
	databaseConnection = newDatabaseConnection(baseCtx)
	defer databaseConnection.Close()

	logger := log.New(os.Stdout, "", log.LstdFlags|log.Lshortfile)
	// logger := log.New(io.Discard, "", 0)

	websocketHub := handlers.NewWebSocketHub(logger, databaseConnection)
	go websocketHub.ManageConnections()
	websocketHandlers := handlers.NewWebSocketHandlers(websocketHub, logger)

	app := fiber.New(fiber.Config{
		BodyLimit:            10 * 1024 * 1024, // 10 MB
		Concurrency:          256 * 1024,       // 256k
		ReadTimeout:          5 * time.Second,
		WriteTimeout:         5 * time.Second,
		IdleTimeout:          5 * time.Minute,
		ReadBufferSize:       10 * 1024 * 1024,
		WriteBufferSize:      10 * 1024 * 1024,
		CompressedFileSuffix: ".messenger-x.gz",
		ErrorHandler: func(ctx *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
			}
			return ctx.Status(code).JSON(fiber.Map{
				"message": err.Error(),
			})
		},
		AppName:           "Messenger-X",
		ReduceMemoryUsage: false,
		JSONEncoder:       sonic.Marshal,
		JSONDecoder:       sonic.Unmarshal,
	})

	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowMethods: "GET,POST,HEAD,PUT,DELETE,PATCH",
		AllowHeaders: "Origin,Content-Type,Accept,Authorization,X-Requested-With",
	}))

	// Middleware para WebSocket upgrade
	app.Use("/ws", AuthenticationMiddleware, func(c *fiber.Ctx) error {
		if websocket.IsWebSocketUpgrade(c) {
			c.Locals("allowed", true)
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	})

	signalCtx, stop := signal.NotifyContext(baseCtx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var wg sync.WaitGroup
	defer wg.Wait()

	wg.Add(1)
	go func() {
		<-signalCtx.Done()
		log.Println("Shutting down server...")
		if err := app.ShutdownWithTimeout(1 * time.Minute); err != nil {
			log.Fatalf("Failed to shutdown server. Cause: %s", err)
		}
		wg.Done()
	}()

	app.Get("/api/v1/health", func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
		defer cancel()

		if databaseConnection == nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"status": "unhealthy",
			})
		}
		if err := databaseConnection.Ping(ctx); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"status": "unhealthy",
			})
		}
		return c.SendStatus(fiber.StatusOK)
	})

	// Rotas existentes
	app.Post("/api/v1/users", CreateUser)
	app.Post("/api/v1/authenticate", AuthenticateUser)
	app.Post("/api/v1/chatrooms", AuthenticationMiddleware, CreateChatroom)
	app.Get("/api/v1/chatrooms", AuthenticationMiddleware, ListChatrooms)
	app.Post("/api/v1/chatrooms/:chatroom_id/messages", AuthenticationMiddleware, CreateMessage)
	app.Get("/api/v1/chatrooms/:chatroom_id/messages", AuthenticationMiddleware, ListMessages)

	// Rota WebSocket
	app.Get("/ws", websocketHandlers.Handle)

	log.Println("Starting server on :8080")
	if err := app.Listen(":8080"); err != nil {
		log.Fatalf("Failed to start server. Cause: %s", err)
	}
}

func newDatabaseConnection(ctx context.Context) *pgxpool.Pool {
	connectionString := fmt.Sprintf(
		"host=%s port=%s dbname=%s user='%s' password=%s sslmode=%s timezone=%s",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_NAME"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_SSLMODE"),
		os.Getenv("DB_TIMEZONE"),
	)
	pool, err := pgxpool.New(ctx, connectionString)
	if err != nil {
		log.Fatalf("Failed to create database pool. Cause: %s", err)
	}

	ctxWithTimeout, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if err := pool.Ping(ctxWithTimeout); err != nil {
		log.Fatalf("Failed to ping database. Cause: %s", err)
	}
	return pool
}

type User struct {
	ID        string       `json:"id" db:"id"`
	Name      string       `json:"name" db:"name"`
	Email     string       `json:"email" db:"email"`
	Password  string       `json:"-" db:"password"`
	IsBot     bool         `json:"-" db:"is_bot"`
	CreatedAt time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt time.Time    `json:"updated_at" db:"updated_at"`
	DeletedAt sql.NullTime `json:"deleted_at" db:"deleted_at"`
}
type CreateUserRequest struct {
	Name     string `json:"name" validate:"required,min=3,max=50"`
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=6,max=100"`
}

func CreateUser(c *fiber.Ctx) error {
	var req CreateUserRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}

	if err := validate.Struct(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Validation error. Cause: %s", err.Error()))
	}

	userID, err := uuid.NewV7()
	if err != nil {
		log.Printf("Failed to generate UUIDv7. Cause: %s", err)
		userID = uuid.New()
	}

	hashedPassword, err := hashPassword(req.Password)
	if err != nil {
		log.Printf("Failed to hash password. Cause: %s", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to create user")
	}

	now := time.Now().UTC()
	newUser := User{
		ID:        userID.String(),
		Name:      req.Name,
		Email:     req.Email,
		Password:  hashedPassword,
		IsBot:     false,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if _, err := databaseConnection.Exec(
		c.Context(),
		`INSERT INTO users 
			(id, name, email, password, is_bot, created_at, updated_at)
		 VALUES 
		 	($1, $2, $3, $4, $5, $6, $7)
		`,
		newUser.ID,
		newUser.Name,
		newUser.Email,
		newUser.Password,
		newUser.IsBot,
		newUser.CreatedAt,
		newUser.UpdatedAt,
	); err != nil {
		log.Printf("Failed to insert user into database. Cause: %s", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to create user")
	}

	// As I'm in São Paulo, Brazil, set timezone to UTC-3. :)
	saoPauloTimeZone := time.FixedZone("UTC-3", -3*60*60)
	newUser.CreatedAt = newUser.CreatedAt.In(saoPauloTimeZone)
	newUser.UpdatedAt = newUser.UpdatedAt.In(saoPauloTimeZone)

	// Proceed with creating the user in the database
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"user": fiber.Map{
			"id":         newUser.ID,
			"name":       newUser.Name,
			"email":      newUser.Email,
			"created_at": newUser.CreatedAt,
			"updated_at": newUser.UpdatedAt,
		},
	})
}

type AuthenticateUserRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=6,max=100"`
}

func AuthenticateUser(c *fiber.Ctx) error {
	var req AuthenticateUserRequest

	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}

	if err := validate.Struct(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Validation error. Cause: %s", err.Error()))
	}

	var user User
	if err := databaseConnection.QueryRow(
		c.Context(),
		`SELECT id, name, email, password, is_bot, created_at, updated_at, deleted_at 
		 FROM users 
		 WHERE email=$1 AND deleted_at IS NULL`,
		req.Email,
	).Scan(
		&user.ID,
		&user.Name,
		&user.Email,
		&user.Password,
		&user.IsBot,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.DeletedAt,
	); err != nil {
		log.Printf("Failed to fetch user from database. Cause: %s", err)
		return fiber.NewError(fiber.StatusUnauthorized, "Invalid email or password")
	}

	if !checkPasswordHash(req.Password, user.Password) {
		return fiber.NewError(fiber.StatusUnauthorized, "Invalid email or password")
	}

	tokenResponse, err := buildJWTToken(user, jwtConfig)
	if err != nil {
		log.Printf("Failed to generate JWT tokens. Cause: %s", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to authenticate user")
	}

	return c.Status(fiber.StatusOK).JSON(tokenResponse)
}

func hashPassword(password string) (string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashedPassword), nil
}

func checkPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

type JWTClaims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	jwt.RegisteredClaims
}

type JWTConfig struct {
	SecretKey       []byte
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	Issuer          string
	Audience        string
}

type TokenResponse struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int64     `json:"expires_in"`
	ExpiresAt    time.Time `json:"expires_at"`
}

var jwtConfig = JWTConfig{
	SecretKey:       []byte(os.Getenv("JWT_SECRET")),
	AccessTokenTTL:  5 * time.Hour,
	RefreshTokenTTL: 7 * 24 * time.Hour,
	Issuer:          "messenger-x",
	Audience:        "messenger-x-users",
}

func buildJWTToken(user User, config JWTConfig) (*TokenResponse, error) {
	if len(config.SecretKey) < 32 {
		return nil, errors.New("secre t key must be at least 32 bytes long")
	}

	now := time.Now()
	accessTokenExpiry := now.Add(config.AccessTokenTTL)

	accessClaims := JWTClaims{
		UserID: user.ID,
		Email:  user.Email,
		Name:   user.Name,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        generateJTI(),
			Subject:   user.ID,
			Audience:  jwt.ClaimStrings{config.Audience},
			Issuer:    config.Issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(accessTokenExpiry),
		},
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessTokenString, err := accessToken.SignedString(config.SecretKey)
	if err != nil {
		return nil, err
	}

	refreshClaims := jwt.RegisteredClaims{
		ID:        generateJTI(),
		Subject:   user.ID,
		Audience:  jwt.ClaimStrings{config.Audience},
		Issuer:    config.Issuer,
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(config.RefreshTokenTTL)),
	}

	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshTokenString, err := refreshToken.SignedString(config.SecretKey)
	if err != nil {
		return nil, err
	}

	return &TokenResponse{
		AccessToken:  accessTokenString,
		RefreshToken: refreshTokenString,
		TokenType:    "Bearer",
		ExpiresIn:    int64(config.AccessTokenTTL.Seconds()),
		ExpiresAt:    accessTokenExpiry,
	}, nil
}

func generateJTI() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(bytes)
}

func validateToken(tokenString string, config JWTConfig) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("invalid signing method")
		}
		return config.SecretKey, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*JWTClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}

func AuthenticationMiddleware(c *fiber.Ctx) error {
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

	claims, err := validateToken(tokenString, jwtConfig)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, fmt.Sprintf("Invalid token. Cause: %s", err.Error()))
	}

	c.Locals("name", claims.Name)
	c.Locals("email", claims.Email)
	c.Locals("user_id", claims.UserID)

	return c.Next()
}

type Chatroom struct {
	ID        string       `json:"id" db:"id"`
	Name      string       `json:"name" db:"name"`
	UserID    string       `json:"user_id" db:"user_id"`
	CreatedAt time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt time.Time    `json:"updated_at" db:"updated_at"`
	DeletedAt sql.NullTime `json:"deleted_at" db:"deleted_at"`
}

type CreateChatroomRequest struct {
	Name string `json:"name" validate:"required,min=3,max=255"`
}

type ChatroomResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	UserID    string    `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func CreateChatroom(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Unauthorized")
	}

	var req CreateChatroomRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Failed to parse request body. Cause: %s", err.Error()))
	}

	if err := validate.Struct(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Invalid request body. Cause: %s", err.Error()))
	}

	chatroomID, err := uuid.NewV7()
	if err != nil {
		log.Printf("Failed to generate UUIDv7. Cause: %s", err)
		chatroomID = uuid.New()
	}

	now := time.Now().UTC()
	newChatroom := Chatroom{
		ID:        chatroomID.String(),
		Name:      req.Name,
		UserID:    userID,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if _, err := databaseConnection.Exec(
		c.Context(),
		`INSERT INTO chatrooms 
			(id, name, user_id, created_at, updated_at)
		 VALUES 
		 	($1, $2, $3, $4, $5)
		`,
		newChatroom.ID,
		newChatroom.Name,
		newChatroom.UserID,
		newChatroom.CreatedAt,
		newChatroom.UpdatedAt,
	); err != nil {
		log.Printf("Failed to insert chatroom into database. Cause: %s", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to create chatroom")
	}

	return c.Status(fiber.StatusCreated).JSON(ChatroomResponse{
		ID:        newChatroom.ID,
		Name:      newChatroom.Name,
		UserID:    newChatroom.UserID,
		CreatedAt: newChatroom.CreatedAt,
		UpdatedAt: newChatroom.UpdatedAt,
	})
}

type ListChatroomsResponse struct {
	Chatrooms []ChatroomResponse `json:"chatrooms"`
}

func ListChatrooms(c *fiber.Ctx) error {
	if c.Locals("user_id").(string) == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Unauthorized")
	}

	// All chatrooms are public so we don't filter by user_id
	var chatrooms []Chatroom
	if err := pgxscan.Select(c.Context(), databaseConnection, &chatrooms, `
		SELECT id, name, user_id, created_at, updated_at, deleted_at FROM chatrooms WHERE deleted_at IS NULL ORDER BY created_at DESC
	`); err != nil {
		log.Printf("Failed to retrieve chatrooms from database. Cause: %s", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to retrieve chatrooms")
	}

	return c.JSON(ListChatroomsResponse{
		Chatrooms: func() []ChatroomResponse {
			resp := make([]ChatroomResponse, len(chatrooms))
			for i, chatroom := range chatrooms {
				resp[i] = ChatroomResponse{
					ID:        chatroom.ID,
					Name:      chatroom.Name,
					UserID:    chatroom.UserID,
					CreatedAt: chatroom.CreatedAt,
					UpdatedAt: chatroom.UpdatedAt,
				}
			}
			return resp
		}(),
	})
}

type Message struct {
	ID         string    `json:"id" db:"id"`
	Content    string    `json:"content" db:"content"`
	UserID     string    `json:"user_id" db:"user_id"`
	ChatroomID string    `json:"chatroom_id" db:"chatroom_id"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}

type CreateMessageRequest struct {
	Content string `json:"content" validate:"required,min=1,max=10000"`
}

type CreateMessageResponse struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	ChatroomID string    `json:"chatroom_id"`
	CreatedAt  time.Time `json:"created_at"`
}

func CreateMessage(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Unauthorized")
	}

	chatroomID := c.Params("chatroom_id")
	if chatroomID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "Missing chatroom_id parameter")
	}

	var req CreateMessageRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Failed to parse request body. Cause: %s", err.Error()))
	}

	if err := validate.Struct(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Invalid request body. Cause: %s", err.Error()))
	}

	messageID, err := uuid.NewV7()
	if err != nil {
		log.Printf("Failed to generate UUIDv7. Cause: %s", err)
		messageID = uuid.New()
	}

	now := time.Now().UTC()
	newMessage := Message{
		ID:         messageID.String(),
		Content:    req.Content,
		UserID:     userID,
		ChatroomID: chatroomID,
		CreatedAt:  now,
	}

	if _, err := databaseConnection.Exec(
		c.Context(),
		`INSERT INTO messages 
			(id, content, user_id, chatroom_id, created_at)
		 VALUES 
		 	($1, $2, $3, $4, $5)
		`,
		newMessage.ID,
		newMessage.Content,
		newMessage.UserID,
		newMessage.ChatroomID,
		newMessage.CreatedAt,
	); err != nil {
		log.Printf("Failed to insert message into database. Cause: %s", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to create message")
	}

	// TODO: Ajust WebSocket broadcasting to use the new WebSocketHub
	// userName := c.Locals("name").(string)

	// Broadcast da mensagem via WebSocket
	// broadcastMsg := WebSocketMessage{
	// 	Type:       "new_message",
	// 	MessageID:  newMessage.ID,
	// 	Content:    newMessage.Content,
	// 	UserID:     userID,
	// 	UserName:   userName,
	// 	ChatroomID: newMessage.ChatroomID,
	// 	CreatedAt:  newMessage.CreatedAt,
	// }
	// wsHub.BroadcastMessage(broadcastMsg)

	return c.Status(fiber.StatusCreated).JSON(CreateMessageResponse{
		ID:         newMessage.ID,
		UserID:     newMessage.UserID,
		ChatroomID: newMessage.ChatroomID,
		CreatedAt:  newMessage.CreatedAt,
	})
}

type MessageResponse struct {
	ID         string    `json:"id"`
	Content    string    `json:"content"`
	UserID     string    `json:"user_id"`
	ChatroomID string    `json:"chatroom_id"`
	CreatedAt  time.Time `json:"created_at"`
}
type ListMessagesResponse struct {
	Messages []MessageResponse `json:"messages"`
}

func ListMessages(c *fiber.Ctx) error {
	if c.Locals("user_id").(string) == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Unauthorized")
	}

	chatroomID := c.Params("chatroom_id")
	if chatroomID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "Missing chatroom_id parameter")
	}

	var messages []Message
	if err := pgxscan.Select(c.Context(), databaseConnection, &messages, `
		SELECT id, content, user_id, chatroom_id, created_at 
		FROM messages 
		WHERE chatroom_id=$1 
		ORDER BY created_at ASC
	`, chatroomID); err != nil {
		log.Printf("Failed to retrieve messages from database. Cause: %s", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to retrieve messages")
	}

	return c.JSON(ListMessagesResponse{
		Messages: func() []MessageResponse {
			resp := make([]MessageResponse, len(messages))
			for i, message := range messages {
				resp[i] = MessageResponse(message)
			}
			return resp
		}(),
	})
}
