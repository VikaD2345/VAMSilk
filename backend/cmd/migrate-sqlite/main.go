// migrate-sqlite copies the old local SQLite data into the auth and messages databases.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	"vamsilk-backend/internal/auth"
	"vamsilk-backend/internal/messages"
	"vamsilk-backend/internal/platform/postgres"

	_ "modernc.org/sqlite"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	oldDB, err := sql.Open("sqlite", env("OLD_SQLITE_PATH", "vamsilk.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer oldDB.Close()

	authDB, err := postgres.Open(ctx, env("AUTH_DATABASE_URL", "postgres://vamsilk:vamsilk@localhost:5432/vamsilk_auth?sslmode=disable"))
	if err != nil {
		log.Fatalf("auth database is unavailable: %v", err)
	}
	defer authDB.Close()
	messagesDB, err := postgres.Open(ctx, env("MESSAGES_DATABASE_URL", "postgres://vamsilk:vamsilk@localhost:5432/vamsilk_messages?sslmode=disable"))
	if err != nil {
		log.Fatalf("messages database is unavailable: %v", err)
	}
	defer messagesDB.Close()
	if err := auth.Migrate(ctx, authDB); err != nil {
		log.Fatal(err)
	}
	if err := messages.Migrate(ctx, messagesDB); err != nil {
		log.Fatal(err)
	}
	if err := migrateUsers(oldDB, authDB); err != nil {
		log.Fatal(err)
	}
	if err := migrateMessages(oldDB, messagesDB); err != nil {
		log.Fatal(err)
	}
	if _, err := authDB.ExecContext(ctx, `SELECT setval(pg_get_serial_sequence('users', 'id'), GREATEST(COALESCE((SELECT MAX(id) FROM users), 1), 1), true)`); err != nil {
		log.Fatal(err)
	}
	if _, err := messagesDB.ExecContext(ctx, `SELECT setval(pg_get_serial_sequence('messages', 'id'), GREATEST(COALESCE((SELECT MAX(id) FROM messages), 1), 1), true)`); err != nil {
		log.Fatal(err)
	}
	log.Println("Migration completed successfully.")
}

func migrateUsers(oldDB, newDB *sql.DB) error {
	rows, err := oldDB.Query(`SELECT id, username, display_name, password_hash, created_at FROM users ORDER BY id`)
	if err != nil {
		return fmt.Errorf("cannot read users from SQLite: %w", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id int64
		var username, name, passwordHash, createdAt string
		if err := rows.Scan(&id, &username, &name, &passwordHash, &createdAt); err != nil {
			return err
		}
		if _, err := newDB.Exec(`INSERT INTO users (id, username, display_name, password_hash, created_at) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`, id, username, name, passwordHash, createdAt); err != nil {
			return fmt.Errorf("cannot import user %q: %w", username, err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	log.Printf("Users read from SQLite: %d", count)
	return nil
}

func migrateMessages(oldDB, newDB *sql.DB) error {
	rows, err := oldDB.Query(`SELECT id, sender_id, recipient_id, text, created_at FROM messages ORDER BY id`)
	if err != nil {
		return fmt.Errorf("cannot read messages from SQLite: %w", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id, senderID, recipientID int64
		var text, createdAt string
		if err := rows.Scan(&id, &senderID, &recipientID, &text, &createdAt); err != nil {
			return err
		}
		if _, err := newDB.Exec(`INSERT INTO messages (id, sender_id, recipient_id, text, created_at) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`, id, senderID, recipientID, text, createdAt); err != nil {
			return fmt.Errorf("cannot import message %d: %w", id, err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	log.Printf("Messages read from SQLite: %d", count)
	return nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
