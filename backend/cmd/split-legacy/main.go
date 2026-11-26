// split-legacy copies the old single-database VAMSilk schema into the auth and
// messages databases. It is safe to run again: a database that already has rows is left untouched.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"time"

	"vamsilk-backend/internal/auth"
	"vamsilk-backend/internal/messages"
	"vamsilk-backend/internal/platform/config"
	"vamsilk-backend/internal/platform/postgres"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	adminURL := config.String("DATABASE_URL", "postgres://vamsilk:vamsilk@localhost:5432/postgres?sslmode=disable")
	admin, err := postgres.Open(ctx, adminURL)
	if err != nil {
		log.Fatal(err)
	}
	defer admin.Close()

	for _, name := range []string{"vamsilk_auth", "vamsilk_messages"} {
		if err := createDatabase(ctx, admin, name); err != nil {
			log.Fatal(err)
		}
	}

	authURL, err := databaseURL(adminURL, "vamsilk_auth")
	if err != nil {
		log.Fatal(err)
	}
	messagesURL, err := databaseURL(adminURL, "vamsilk_messages")
	if err != nil {
		log.Fatal(err)
	}
	authDB, err := postgres.Open(ctx, authURL)
	if err != nil {
		log.Fatal(err)
	}
	defer authDB.Close()
	messagesDB, err := postgres.Open(ctx, messagesURL)
	if err != nil {
		log.Fatal(err)
	}
	defer messagesDB.Close()
	if err := auth.Migrate(ctx, authDB); err != nil {
		log.Fatal(err)
	}
	if err := messages.Migrate(ctx, messagesDB); err != nil {
		log.Fatal(err)
	}

	legacyURL, err := databaseURL(adminURL, "vamsilk")
	if err != nil {
		log.Fatal(err)
	}
	legacy, err := postgres.Open(ctx, legacyURL)
	if err != nil {
		log.Printf("old database vamsilk is not available, skipping copy: %v", err)
		return
	}
	defer legacy.Close()
	if err := copyUsers(ctx, legacy, authDB); err != nil {
		log.Fatal(err)
	}
	if err := copyMessages(ctx, legacy, messagesDB); err != nil {
		log.Fatal(err)
	}
	log.Println("service databases are ready")
}

func createDatabase(ctx context.Context, admin *sql.DB, name string) error {
	switch name {
	case "vamsilk_auth", "vamsilk_messages":
	default:
		return fmt.Errorf("unexpected database %s", name)
	}
	var exists bool
	if err := admin.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)`, name).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err := admin.ExecContext(ctx, "CREATE DATABASE "+name)
	return err
}

func databaseURL(adminURL, name string) (string, error) {
	parsed, err := url.Parse(adminURL)
	if err != nil {
		return "", err
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

func copyUsers(ctx context.Context, from, to *sql.DB) error {
	ok, err := tableExists(ctx, from, "users")
	if err != nil || !ok {
		return err
	}
	var count int
	if err := to.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		log.Printf("auth database already has %d users, old rows were not copied", count)
		return nil
	}
	rows, err := from.QueryContext(ctx, `SELECT id, username, display_name, password_hash, created_at FROM users ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	copied := 0
	for rows.Next() {
		var id int64
		var username, displayName, passwordHash string
		var createdAt time.Time
		if err := rows.Scan(&id, &username, &displayName, &passwordHash, &createdAt); err != nil {
			return err
		}
		if _, err := to.ExecContext(ctx, `
			INSERT INTO users (id, username, display_name, password_hash, created_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT DO NOTHING`, id, username, displayName, passwordHash, createdAt); err != nil {
			return err
		}
		copied++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if copied == 0 {
		return nil
	}
	_, err = to.ExecContext(ctx, `SELECT setval(pg_get_serial_sequence('users', 'id'), GREATEST(COALESCE((SELECT MAX(id) FROM users), 1), 1), true)`)
	log.Printf("copied %d users into vamsilk_auth", copied)
	return err
}

func copyMessages(ctx context.Context, from, to *sql.DB) error {
	ok, err := tableExists(ctx, from, "messages")
	if err != nil || !ok {
		return err
	}
	var count int
	if err := to.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		log.Printf("messages database already has %d rows, old rows were not copied", count)
		return nil
	}
	rows, err := from.QueryContext(ctx, `SELECT id, sender_id, recipient_id, text, created_at FROM messages ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	copied := 0
	for rows.Next() {
		var id, senderID, recipientID int64
		var text string
		var createdAt time.Time
		if err := rows.Scan(&id, &senderID, &recipientID, &text, &createdAt); err != nil {
			return err
		}
		if _, err := to.ExecContext(ctx, `
			INSERT INTO messages (id, sender_id, recipient_id, text, created_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT DO NOTHING`, id, senderID, recipientID, text, createdAt); err != nil {
			return err
		}
		copied++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if copied == 0 {
		return nil
	}
	_, err = to.ExecContext(ctx, `SELECT setval(pg_get_serial_sequence('messages', 'id'), GREATEST(COALESCE((SELECT MAX(id) FROM messages), 1), 1), true)`)
	log.Printf("copied %d messages into vamsilk_messages", copied)
	return err
}

func tableExists(ctx context.Context, db *sql.DB, name string) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = $1
		)`, name).Scan(&exists)
	return exists, err
}
