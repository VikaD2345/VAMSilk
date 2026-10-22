// migrate-sqlite copies the old local SQLite data into PostgreSQL once.
package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

func main() {
	oldDB, err := sql.Open("sqlite", env("OLD_SQLITE_PATH", "vamsilk.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer oldDB.Close()
	newDB, err := sql.Open("pgx", env("DATABASE_URL", "postgres://vamsilk:vamsilk@localhost:5432/vamsilk?sslmode=disable"))
	if err != nil {
		log.Fatal(err)
	}
	defer newDB.Close()
	if err := newDB.Ping(); err != nil {
		log.Fatalf("PostgreSQL is unavailable: %v", err)
	}
	if err := createTables(newDB); err != nil {
		log.Fatal(err)
	}
	if err := migrateUsers(oldDB, newDB); err != nil {
		log.Fatal(err)
	}
	if err := migrateMessages(oldDB, newDB); err != nil {
		log.Fatal(err)
	}
	if _, err := newDB.Exec(`SELECT setval('users_id_seq', GREATEST(COALESCE((SELECT MAX(id) FROM users), 1), 1), true)`); err != nil {
		log.Fatal(err)
	}
	if _, err := newDB.Exec(`SELECT setval('messages_id_seq', GREATEST(COALESCE((SELECT MAX(id) FROM messages), 1), 1), true)`); err != nil {
		log.Fatal(err)
	}
	log.Println("Migration completed successfully.")
}

func createTables(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS users (id BIGSERIAL PRIMARY KEY, username TEXT NOT NULL UNIQUE, display_name TEXT NOT NULL, password_hash TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username_lower ON users(LOWER(username));
CREATE TABLE IF NOT EXISTS messages (id BIGSERIAL PRIMARY KEY, sender_id INTEGER NOT NULL REFERENCES users(id), recipient_id INTEGER NOT NULL REFERENCES users(id), text TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
CREATE INDEX IF NOT EXISTS idx_messages_dialog ON messages(sender_id, recipient_id, created_at);`)
	return err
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
