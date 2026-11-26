package messages

import "time"

type Message struct {
	ID          int64     `json:"id"`
	SenderID    int64     `json:"senderId"`
	RecipientID int64     `json:"recipientId"`
	Text        string    `json:"text"`
	ImageID     string    `json:"imageId,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}
