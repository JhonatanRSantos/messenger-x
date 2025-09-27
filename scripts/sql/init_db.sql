CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE OR REPLACE FUNCTION update_updated_at_column()
    RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ language 'plpgsql';

CREATE TABLE users (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name             VARCHAR(255) NOT NULL,
    email            VARCHAR(300) NULL,
    password         VARCHAR(255) NULL,
    is_bot           BOOLEAN NOT NULL DEFAULT FALSE,

    created_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at       TIMESTAMP WITH TIME ZONE NULL,
    
    CONSTRAINT users_non_bot_required_fields 
        CHECK (
            (is_bot = TRUE) OR 
            (is_bot = FALSE AND email IS NOT NULL AND password IS NOT NULL)
        )
);

CREATE TRIGGER update_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE INDEX idx_users_created_at ON users(created_at);
CREATE INDEX idx_users_is_bot ON users(is_bot) WHERE is_bot = TRUE;
CREATE UNIQUE INDEX idx_users_unique_email ON users(email) WHERE email IS NOT NULL;
CREATE UNIQUE INDEX idx_users_active_email ON users(email) WHERE deleted_at IS NULL AND email IS NOT NULL;

CREATE TABLE chatrooms (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name             VARCHAR(255) NOT NULL,
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    created_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at       TIMESTAMP WITH TIME ZONE NULL
);

CREATE TRIGGER update_chatrooms_updated_at
    BEFORE UPDATE ON chatrooms
    FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE INDEX idx_chatrooms_user_id ON chatrooms(user_id);
CREATE INDEX idx_chatrooms_created_at ON chatrooms(created_at);
CREATE UNIQUE INDEX idx_chatrooms_user_id_name ON chatrooms(user_id, name) WHERE deleted_at IS NULL;

CREATE TABLE messages (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    content         TEXT NOT NULL,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    chatroom_id     UUID NOT NULL REFERENCES chatrooms(id) ON DELETE CASCADE,
    
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_messages_chatroom_id_created_at ON messages(chatroom_id, created_at DESC);
CREATE INDEX idx_messages_user_id ON messages(user_id);
CREATE INDEX idx_messages_created_at ON messages(created_at DESC);

CREATE TABLE user_chatrooms (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    chatroom_id     UUID NOT NULL REFERENCES chatrooms(id) ON DELETE CASCADE,

    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at      TIMESTAMP WITH TIME ZONE NULL
);

CREATE TRIGGER update_user_chatrooms_updated_at
    BEFORE UPDATE ON user_chatrooms
    FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE INDEX idx_user_chatrooms_user_id ON user_chatrooms(user_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_user_chatrooms_chatroom_id ON user_chatrooms(chatroom_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_user_chatrooms_created_at ON user_chatrooms(created_at);
CREATE UNIQUE INDEX idx_user_chatrooms_active ON user_chatrooms(user_id, chatroom_id) WHERE deleted_at IS NULL;

CREATE TABLE bot_commands (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    command             VARCHAR(500) NOT NULL,

    message_id          UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    chatroom_id         UUID NOT NULL REFERENCES chatrooms(id) ON DELETE CASCADE,
    requesting_user_id  UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_bot_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    status              VARCHAR(10) NOT NULL DEFAULT 'pending',
    started_at          TIMESTAMP WITH TIME ZONE NULL,
    completed_at        TIMESTAMP WITH TIME ZONE NULL,
    error_message       TEXT NULL,

    response_message_id UUID NULL REFERENCES messages(id) ON DELETE SET NULL,

    retry_count         INTEGER NOT NULL DEFAULT 0,
    max_retries         INTEGER NOT NULL DEFAULT 3,
    next_retry_at       TIMESTAMP WITH TIME ZONE NULL,

    created_at          TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT bot_commands_valid_status CHECK (status IN ('pending', 'processing', 'completed', 'failed', 'cancelled'))   
);

CREATE TRIGGER update_bot_commands_updated_at
    BEFORE UPDATE ON bot_commands
    FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

CREATE INDEX idx_bot_commands_status ON bot_commands(status) WHERE status IN ('pending', 'processing');
CREATE INDEX idx_bot_commands_target_bot_status ON bot_commands(target_bot_id, status) WHERE status IN ('pending', 'processing');
CREATE INDEX idx_bot_commands_chatroom_id ON bot_commands(chatroom_id);
CREATE INDEX idx_bot_commands_created_at ON bot_commands(created_at DESC);
CREATE INDEX idx_bot_commands_next_retry ON bot_commands(next_retry_at) WHERE next_retry_at IS NOT NULL AND status = 'failed';
CREATE INDEX idx_bot_commands_requesting_user ON bot_commands(requesting_user_id);

INSERT INTO users
    (id, name, email, password, is_bot)
VALUES
    ('019978ed-1658-7e15-ac27-fb47d0b64607', 'John Wick', 'john.wick@continental.com', '$2a$10$6lD416D40m3hJPVjSQxumu3Rg9D0/ZdTA4sPunVK7zUMXbHTvnnZ6', FALSE), -- password: 123456789
    ('019978ee-a34a-7e5f-943f-b160220a827f', 'Stock Bot', NULL, NULL, TRUE),
    ('01998888-fd06-77b2-a0c9-708bb339adb9', 'Winston Scott', 'winston.scott@continental.com', '$2a$10$6lD416D40m3hJPVjSQxumu3Rg9D0/ZdTA4sPunVK7zUMXbHTvnnZ6', FALSE) -- password: 123456789
ON CONFLICT (id) DO NOTHING;

INSERT INTO chatrooms
    (id, name, user_id)
VALUES
    ('019988ba-2c51-7a75-a31a-3e59ae053fc7', 'Let''s talk!', '019978ed-1658-7e15-ac27-fb47d0b64607');
