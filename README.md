# Messenger-X

A real-time messaging application built with Go, featuring WebSocket communication, bot commands, and microservices architecture.

<img width="868" height="456" alt="image" src="https://github.com/user-attachments/assets/28ed0233-4b00-4bb5-98bf-86e9ef277a7b" />
<img width="818" height="881" alt="image" src="https://github.com/user-attachments/assets/fab77afa-1966-484d-8571-478c4536ae18" />

## 🚀 Features

- **Real-time Messaging**: WebSocket-based instant messaging
- **User Authentication**: JWT-based authentication with access and refresh tokens
- **Chatroom Management**: Create and manage multiple chatrooms
- **Bot Commands**: Automated bot responses and command processing
- **Microservices Architecture**: Separate API and job processing services
- **Message Queue**: RabbitMQ for asynchronous message processing
- **Database**: PostgreSQL for persistent data storage
- **Containerized**: Docker and Docker Compose for easy deployment

## 🛠️ Tech Stack

- **Backend**: Go 1.24.2
- **Web Framework**: Fiber v2
- **Database**: PostgreSQL 17
- **Message Queue**: RabbitMQ 4.1.4
- **Authentication**: JWT tokens
- **WebSockets**: Fiber WebSocket support
- **Containerization**: Docker & Docker Compose

## 📁 Project Structure

```
messenger-x/
├── cmd/                    # Application entry points
│   ├── api/               # REST API and WebSocket server
│   └── jobs/              # Background job processor
├── internal/              # Private application code
│   ├── models/            # Data models
│   ├── services/          # Business logic
│   └── types/             # Type definitions
├── common/                # Shared utilities
│   ├── crypto/            # Cryptography utilities
│   └── token/             # Token management
├── public/                # Frontend assets
├── scripts/sql/           # Database initialization scripts
└── docker-compose.yaml    # Service orchestration
```

## 🚦 Getting Started

### Prerequisites

- Docker and Docker Compose
- Go 1.24.2 (for local development)

### Quick Start

1. **Clone the repository**
   ```bash
   git clone https://github.com/JhonatanRSantos/messenger-x.git
   cd messenger-x
   ```

2. **Start the services**
   ```bash
   docker-compose up -d
   ```

3. **Access the application**
   - API: `http://localhost:8080/api/v1`
   - Web (Frontend): `http://localhost:8080/`
   - RabbitMQ Management: `http://localhost:15672` (user: rabbitmq, pass: rabbitmq)

## 🔧 API Endpoints

### Users 
- `POS /api/v1/users` - Create user
- 

### Authentication
- `POST /api/v1/authenticate` - User login

### Chatrooms
- `GET /api/v1/chatrooms` - List user's chatrooms
- `POST /api/v1/chatrooms` - Create new chatroom
- `POST /api/v1/chatrooms/:chatroom_id/messages` - Create chatroom message
- `GET /api/v1/chatrooms/:chatroom_id/messages` - Get chatroom messages

### WebSocket
- `GET /ws` - WebSocket connection endpoint

## 🤖 Bot Commands

The system includes a bot service that processes commands asynchronously. Bot commands are queued and processed by the job service.

## 🐳 Docker Services

- **messenger_x_api**: Main API server (port 8080)
- **messenger_x_jobs**: Background job processor
- **messenger_x_db**: PostgreSQL database (port 5430)
- **messenger_x_queue**: RabbitMQ message broker (ports 5672, 15672)

## 🏗️ Architecture

The application follows a microservices architecture:

1. **API Service**: Handles HTTP requests and WebSocket connections
2. **Job Service**: Processes background tasks and bot commands
3. **Database**: PostgreSQL for data persistence
4. **Message Queue**: RabbitMQ for inter-service communication

## 🧪 Development

### Running Locally

1. **Start dependencies**
   ```bash
   docker-compose up -d messenger_x_db messenger_x_queue
   ```

2. **Run API service**
   ```bash
   go run cmd/api/main.go
   ```

3. **Run job service**
   ```bash
   go run cmd/jobs/main.go
   ```

### Testing

Access the included WebSocket client at `http://localhost:8080/` to test real-time messaging functionality.


## 📝 License

This project is open source and available under the [MIT License](LICENSE).

## 🤝 Contributing

Contributions are welcome! Please feel free to submit a Pull Request.