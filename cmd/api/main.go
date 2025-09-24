package main

import (
	"context"
	"log"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
)

func main() {
	baseCtx := context.Background()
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
				"error": err.Error(),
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
		return c.SendStatus(fiber.StatusOK)
	})

	if err := app.Listen(":8080"); err != nil {
		log.Fatalf("Failed to start server. Cause: %s", err)
	}
}
