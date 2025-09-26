package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/JhonatanRSantos/messenger-x/cmd/api/handlers"
	"github.com/JhonatanRSantos/messenger-x/internal/services/chatroom"
	"github.com/JhonatanRSantos/messenger-x/internal/services/message"
	"github.com/JhonatanRSantos/messenger-x/internal/services/user"
	"github.com/JhonatanRSantos/messenger-x/internal/types"
	"github.com/bytedance/sonic"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/websocket/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	databaseConnection *types.SQLDB
	jwtConfig          = &types.JWTConfig{
		SecretKey:       []byte(os.Getenv("JWT_SECRET")),
		AccessTokenTTL:  5 * time.Hour,
		RefreshTokenTTL: 7 * 24 * time.Hour,
		Issuer:          "messenger-x",
		Audience:        "messenger-x-users",
	}
)

func main() {
	baseCtx := context.Background()
	databaseConnection = newDatabaseConnection(baseCtx)
	defer databaseConnection.Close()

	logger := log.New(os.Stdout, "", log.LstdFlags|log.Lshortfile)
	// logger := log.New(io.Discard, "", 0)

	userRepository := user.NewRepository(databaseConnection)
	userService := user.NewService(userRepository)
	userHandlers := handlers.NewUserHandlers(userService, validator.New())
	authenticationHandlers := handlers.NewAuthenticationHandlers(jwtConfig, validator.New(), userService)
	chatroomRepository := chatroom.NewRepository(databaseConnection)
	chatroomService := chatroom.NewService(chatroomRepository)
	chatroomHandlers := handlers.NewChatroomHandlers(chatroomService, validator.New())
	messageRepository := message.NewRepository(databaseConnection)
	messageService := message.NewService(messageRepository)
	messageHandlers := handlers.NewMessageHandlers(messageService, validator.New())

	websocketHub := handlers.NewWebSocketHub(logger, messageService)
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

	app.Static("/", os.Getenv("PUBLIC_PATH"))
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowMethods: "GET,POST,HEAD,PUT,DELETE,PATCH",
		AllowHeaders: "Origin,Content-Type,Accept,Authorization,X-Requested-With",
	}))

	// Middleware to handle WebSocket upgrade
	app.Use("/ws", authenticationHandlers.CheckAuth, func(c *fiber.Ctx) error {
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

	// Routes
	app.Post("/api/v1/users", userHandlers.Create)
	app.Post("/api/v1/authenticate", authenticationHandlers.Auth)
	app.Post("/api/v1/chatrooms", authenticationHandlers.CheckAuth, chatroomHandlers.Create)
	app.Get("/api/v1/chatrooms", authenticationHandlers.CheckAuth, chatroomHandlers.List)
	app.Post("/api/v1/chatrooms/:chatroom_id/messages", authenticationHandlers.CheckAuth, messageHandlers.Create)
	app.Get("/api/v1/chatrooms/:chatroom_id/messages", authenticationHandlers.CheckAuth, messageHandlers.List)
	app.Get("/ws", websocketHandlers.Handle)

	log.Println("Starting server on :8080")
	if err := app.Listen(":8080"); err != nil {
		log.Fatalf("Failed to start server. Cause: %s", err)
	}
}

func newDatabaseConnection(ctx context.Context) *types.SQLDB {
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
	return &types.SQLDB{Pool: pool}
}
