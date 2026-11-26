package messages

import (
	"context"
	"database/sql"
	"errors"
)

const schema = `
CREATE TABLE IF NOT EXISTS messages (
	id BIGSERIAL PRIMARY KEY,
	sender_id BIGINT NOT NULL,
	recipient_id BIGINT NOT NULL,
	text TEXT NOT NULL,
	image_token TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE messages ADD COLUMN IF NOT EXISTS image_token TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_messages_sender ON messages (sender_id, created_at, id);
CREATE INDEX IF NOT EXISTS idx_messages_recipient ON messages (recipient_id, created_at, id);
CREATE INDEX IF NOT EXISTS idx_messages_image ON messages (image_token) WHERE image_token <> '';
`

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func Migrate(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, schema)
	return err
}

func (r *Repository) Migrate(ctx context.Context) error {
	return Migrate(ctx, r.db)
}

func (r *Repository) Create(ctx context.Context, senderID, recipientID int64, text, imageToken string) (Message, error) {
	var message Message
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO messages (sender_id, recipient_id, text, image_token)
		VALUES ($1, $2, $3, $4)
		RETURNING id, sender_id, recipient_id, text, image_token, created_at`,
		senderID, recipientID, text, imageToken,
	).Scan(&message.ID, &message.SenderID, &message.RecipientID, &message.Text, &message.ImageID, &message.CreatedAt)
	return message, err
}

func (r *Repository) Participants(ctx context.Context, imageToken string) (int64, int64, bool, error) {
	if imageToken == "" {
		return 0, 0, false, nil
	}
	var senderID, recipientID int64
	err := r.db.QueryRowContext(ctx, `
		SELECT sender_id, recipient_id FROM messages WHERE image_token = $1 ORDER BY id LIMIT 1`,
		imageToken,
	).Scan(&senderID, &recipientID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return senderID, recipientID, true, nil
}

func (r *Repository) List(ctx context.Context, userID int64, withID int64) ([]Message, error) {
	query := `
		SELECT id, sender_id, recipient_id, text, image_token, created_at
		FROM messages
		WHERE sender_id = $1 OR recipient_id = $1
		ORDER BY created_at, id`
	args := []any{userID}
	if withID > 0 {
		query = `
			SELECT id, sender_id, recipient_id, text, image_token, created_at
			FROM messages
			WHERE (sender_id = $1 AND recipient_id = $2) OR (sender_id = $2 AND recipient_id = $1)
			ORDER BY created_at, id`
		args = append(args, withID)
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Message{}
	for rows.Next() {
		var message Message
		if err := rows.Scan(&message.ID, &message.SenderID, &message.RecipientID, &message.Text, &message.ImageID, &message.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, message)
	}
	return list, rows.Err()
}
