package main

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Azure/go-amqp"
	"github.com/JhonatanRSantos/messenger-x/internal/models"
	"github.com/JhonatanRSantos/messenger-x/internal/services/bot"
	"github.com/JhonatanRSantos/messenger-x/internal/services/message"
	"github.com/JhonatanRSantos/messenger-x/internal/types"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WebSocketMessage struct {
	Type       string    `json:"type"`
	MessageID  string    `json:"message_id,omitempty"`
	Content    string    `json:"content,omitempty"`
	UserID     string    `json:"user_id,omitempty"`
	UserName   string    `json:"user_name,omitempty"`
	ChatroomID string    `json:"chatroom_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	Error      string    `json:"error,omitempty"`
}

const (
	maxWorkers         = 10
	maxPendingCommands = 1
)

var rabbitmqAddress = fmt.Sprintf(
	"amqp://%s:%s@%s:%s/",
	os.Getenv("RABBITMQ_USER"),
	os.Getenv("RABBITMQ_PASSWORD"),
	os.Getenv("RABBITMQ_HOST"),
	os.Getenv("RABBITMQ_PORT"),
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	databaseConnection := newDatabaseConnection(ctx)
	defer databaseConnection.Close()

	queue, err := amqp.Dial(ctx, rabbitmqAddress, &amqp.ConnOptions{})
	if err != nil {
		log.Fatalf("Failed to connect to RabbitMQ. Cause: %s", err)
	}
	defer queue.Close()

	queueSession, err := queue.NewSession(ctx, &amqp.SessionOptions{})
	if err != nil {
		log.Fatalf("Failed to create RabbitMQ session. Cause: %s", err)
	}
	defer queueSession.Close(ctx)

	queueSender, err := queueSession.NewSender(ctx, "messages", &amqp.SenderOptions{})
	if err != nil {
		log.Fatalf("Failed to create RabbitMQ sender. Cause: %s", err)
	}
	defer queueSender.Close(ctx)

	botRepository := bot.NewRepository(databaseConnection)
	botService := bot.NewService(botRepository)
	messageRepository := message.NewRepository(databaseConnection)
	messageService := message.NewService(messageRepository, botService)

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	semaphore := make(chan struct{}, maxWorkers)
	for {
		select {
		case <-ctx.Done():
			log.Println("Shutting down workers and connections...")
			return
		case <-ticker.C:
			select {
			case semaphore <- struct{}{}:
				go func() {
					defer func() { <-semaphore }()
					work(ctx, botService, messageService, queueSender)
				}()
			default:
				log.Println("Max parallel workers reached, skipping this tick for now.")
			}
		}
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

func work(ctx context.Context, botService *bot.Service, messageService *message.Service, queueSender *amqp.Sender) {
	log.Println("Running scheduled task routine...")

	tx, err := botService.BeginTx(ctx)
	if err != nil {
		log.Printf("Failed to begin transaction for fetching pending bot commands. Cause: %s", err)
		return
	}
	defer func() {
		if err != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				log.Printf("Failed to rollback transaction. Cause: %s", rbErr)
			}
			return
		}
		if cmErr := tx.Commit(ctx); cmErr != nil {
			log.Printf("Failed to commit transaction. Cause: %s", cmErr)
		}
	}()

	commands, err := botService.FetchPendingCommands(ctx, tx, maxPendingCommands)
	if err != nil {
		log.Printf("Failed to fetch pending bot commands. Cause: %s", err)
		return
	}
	if len(*commands) == 0 {
		log.Println("No pending bot commands found.")
		return
	}

	for _, command := range *commands {
		log.Printf("Processing bot command ID: %s, Command: %s", command.ID, command.Command)

		now := time.Now().UTC()
		command.Status = models.CommandStatusProcessing
		command.StartedAt = sql.NullTime{Time: now, Valid: true}

		if err := botService.UpdateCommands(ctx, tx, &[]models.BotCommandModel{command}); err != nil {
			log.Printf("Failed to update bot command. Cause: %s", err)
			return
		}

		broadcastMsg := WebSocketMessage{
			Type:       "new_message",
			UserID:     "019978ee-a34a-7e5f-943f-b160220a827f", // Static bot user ID (Hardcoded for simplicity! haha :))
			UserName:   "Stock Bot",                            // Static bot user name
			ChatroomID: command.ChatroomID,
		}

		if stockSymbol, ok := strings.CutPrefix(command.Command, "/stock="); ok {
			var stockData []StockData
			stockData, err = fetchStockData(strings.ToLower(stockSymbol))

			if err != nil {
				log.Printf("Failed to fetch stock data for symbol %s. Cause: %s", stockSymbol, err)

				if command.RetryCount == command.MaxRetries-1 {
					command.Status = models.CommandStatusFailed
					command.CompletedAt = sql.NullTime{Time: now, Valid: true}
					command.ErrorMessage = sql.NullString{String: err.Error(), Valid: true}
					broadcastMsg.Content = fmt.Sprintf("Failed to fetch stock data for symbol %s after %d attempts.", stockSymbol, command.MaxRetries)
				} else {
					command.Status = models.CommandStatusPending
					command.RetryCount++
					command.NextRetryAt = sql.NullTime{Time: now.Add(10 * time.Second), Valid: true}
				}

			} else if len(stockData) == 0 {
				log.Printf("No stock data found for symbol %s.", stockSymbol)
				command.Status = models.CommandStatusCompleted
				command.CompletedAt = sql.NullTime{Time: now, Valid: true}
				command.ErrorMessage = sql.NullString{String: "No data found for the given stock symbol", Valid: true}
				broadcastMsg.Content = fmt.Sprintf("No data found for stock symbol %s.", stockSymbol)
			} else {
				latest := stockData[0]
				broadcastMsg.Content = fmt.Sprintf("%s quote is $%.2f per share", latest.Symbol, latest.Close)
				command.Status = models.CommandStatusCompleted
				command.CompletedAt = sql.NullTime{Time: now, Valid: true}
				log.Println(broadcastMsg.Content)
			}
		} else {
			log.Printf("Invalid command format: %s", command.Command)
			command.Status = models.CommandStatusFailed
			command.CompletedAt = sql.NullTime{Time: now, Valid: true}
			command.ErrorMessage = sql.NullString{String: "Invalid command format", Valid: true}
			broadcastMsg.Content = "Invalid command format. Use /stock={symbol}, e.g., /stock=AAPL"
		}

		if err = botService.UpdateCommands(ctx, tx, &[]models.BotCommandModel{command}); err != nil {
			log.Printf("Failed to update bot command after processing. Cause: %s", err)
			return
		}

		if command.Status != models.CommandStatusPending {
			messageID, err := uuid.NewV7()
			if err != nil {
				log.Printf("Failed to generate UUIDv7. Cause: %s", err)
				messageID = uuid.New()
			}

			now := time.Now().UTC()
			newMessage := models.MessageModel{
				ID:         messageID.String(),
				Content:    broadcastMsg.Content,
				UserID:     "019978ee-a34a-7e5f-943f-b160220a827f", // Static bot user ID (Hardcoded for simplicity! haha :))
				ChatroomID: broadcastMsg.ChatroomID,
				CreatedAt:  now,
			}
			broadcastMsg.MessageID = newMessage.ID
			broadcastMsg.CreatedAt = now

			if err = messageService.Create(ctx, &newMessage); err != nil {
				log.Printf("Failed to create message for bot response. Cause: %s", err)
				return
			}

			bs, _ := json.Marshal(broadcastMsg)
			// To prevent data loss we could use outbox pattern here instead of sending directly to RabbitMQ.
			// Similar to how it was done by saving the commands in the database. :)
			if err = queueSender.Send(ctx, amqp.NewMessage(bs), &amqp.SendOptions{}); err != nil {
				log.Printf("Failed to send message to RabbitMQ. Cause: %s", err)
				return
			}
		}
		log.Printf("Successfully processed bot command ID: %s", command.ID)
	}
}

type StockData struct {
	Symbol string
	Date   time.Time
	Time   time.Time
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume int64
}

func fetchStockData(symbol string) ([]StockData, error) {
	url := fmt.Sprintf("https://stooq.com/q/l/?s=%s&f=sd2t2ohlcv&h&e=csv", symbol)

	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("Failed to fetch stock data: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Failed to fetch stock data: status %d", resp.StatusCode)
	}

	reader := csv.NewReader(resp.Body)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("Failed to read CSV: %v", err)
	}

	if len(records) < 2 {
		return nil, fmt.Errorf("CSV does not contain enough data")
	}

	var stockData []StockData
	for i := 1; i < len(records); i++ {
		record := records[i]

		if len(record) != 8 {
			continue
		}

		open, err := strconv.ParseFloat(record[3], 64)
		if err != nil {
			return nil, fmt.Errorf("Failed to parse Open '%s': %v", record[3], err)
		}

		high, err := strconv.ParseFloat(record[4], 64)
		if err != nil {
			return nil, fmt.Errorf("Failed to parse High '%s': %v", record[4], err)
		}

		low, err := strconv.ParseFloat(record[5], 64)
		if err != nil {
			return nil, fmt.Errorf("Failed to parse Low '%s': %v", record[5], err)
		}

		close, err := strconv.ParseFloat(record[6], 64)
		if err != nil {
			return nil, fmt.Errorf("Failed to parse Close '%s': %v", record[6], err)
		}

		volume, err := strconv.ParseInt(record[7], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("Failed to parse Volume '%s': %v", record[7], err)
		}

		data := StockData{
			Symbol: strings.ToUpper(record[0]),
			Open:   open,
			High:   high,
			Low:    low,
			Close:  close,
			Volume: volume,
		}

		stockData = append(stockData, data)
	}

	return stockData, nil
}
