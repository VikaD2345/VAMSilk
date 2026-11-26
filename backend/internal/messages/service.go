package messages

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"vamsilk-backend/internal/platform/httpx"
	"vamsilk-backend/internal/platform/jwt"
)

type store interface {
	Create(ctx context.Context, senderID, recipientID int64, text, imageToken string) (Message, error)
	List(ctx context.Context, userID int64, withID int64) ([]Message, error)
	Participants(ctx context.Context, imageToken string) (int64, int64, bool, error)
}

type directory interface {
	Exists(ctx context.Context, id int64) (bool, error)
}

type Service struct {
	messages  store
	directory directory
	secret    []byte
	mediaDir  string
}

func NewService(messages store, directory directory, secret []byte, mediaDir string) *Service {
	return &Service{messages: messages, directory: directory, secret: secret, mediaDir: mediaDir}
}

func (s *Service) UserID(header string) (int64, error) {
	id, err := jwt.UserID(s.secret, jwt.Bearer(header))
	if err != nil {
		return 0, httpx.Fail(http.StatusUnauthorized, "Требуется вход.")
	}
	return id, nil
}

func (s *Service) List(ctx context.Context, userID, withID int64) ([]Message, error) {
	list, err := s.messages.List(ctx, userID, withID)
	if err != nil {
		slog.Error("list messages", "err", err)
		return nil, httpx.Fail(http.StatusInternalServerError, "Не удалось получить сообщения.")
	}
	return list, nil
}

func (s *Service) Send(ctx context.Context, senderID, recipientID int64, text string) (Message, error) {
	text = strings.TrimSpace(text)
	if recipientID < 1 || text == "" || len([]rune(text)) > 2000 {
		return Message{}, httpx.Fail(http.StatusBadRequest, "Сообщение должно содержать от 1 до 2000 символов.")
	}
	if err := s.ensureRecipient(ctx, senderID, recipientID); err != nil {
		return Message{}, err
	}
	message, err := s.messages.Create(ctx, senderID, recipientID, text, "")
	if err != nil {
		slog.Error("save message", "err", err)
		return Message{}, httpx.Fail(http.StatusInternalServerError, "Не удалось сохранить сообщение.")
	}
	return message, nil
}

func (s *Service) SendPhoto(ctx context.Context, senderID, recipientID int64, text string, data []byte) (Message, error) {
	text = strings.TrimSpace(text)
	if len([]rune(text)) > 2000 {
		return Message{}, httpx.Fail(http.StatusBadRequest, "Подпись не длиннее 2000 символов.")
	}
	if len(data) == 0 || len(data) > 8<<20 {
		return Message{}, httpx.Fail(http.StatusBadRequest, "Можно отправить фотографию размером до 8 МБ.")
	}
	if err := s.ensureRecipient(ctx, senderID, recipientID); err != nil {
		return Message{}, err
	}
	name, err := saveImage(s.mediaDir, data)
	if errors.Is(err, errNotImage) {
		return Message{}, httpx.Fail(http.StatusBadRequest, "Можно отправить только фотографию.")
	}
	if err != nil {
		slog.Error("save photo", "err", err)
		return Message{}, httpx.Fail(http.StatusInternalServerError, "Не удалось сохранить фотографию.")
	}
	message, err := s.messages.Create(ctx, senderID, recipientID, text, name)
	if err != nil {
		_ = os.Remove(imagePathMust(s.mediaDir, name))
		slog.Error("save photo message", "err", err)
		return Message{}, httpx.Fail(http.StatusInternalServerError, "Не удалось сохранить фотографию.")
	}
	return message, nil
}

func (s *Service) OpenImage(ctx context.Context, userID int64, name string) (string, error) {
	path, err := imagePath(s.mediaDir, name)
	if err != nil {
		return "", httpx.Fail(http.StatusNotFound, "Фотография не найдена.")
	}
	senderID, recipientID, found, err := s.messages.Participants(ctx, name)
	if err != nil {
		slog.Error("find photo", "err", err)
		return "", httpx.Fail(http.StatusInternalServerError, "Не удалось открыть фотографию.")
	}
	if !found || (userID != senderID && userID != recipientID) {
		return "", httpx.Fail(http.StatusNotFound, "Фотография не найдена.")
	}
	if _, err := os.Stat(path); err != nil {
		return "", httpx.Fail(http.StatusNotFound, "Фотография не найдена.")
	}
	return path, nil
}

func (s *Service) ensureRecipient(ctx context.Context, senderID, recipientID int64) error {
	if recipientID == senderID {
		return httpx.Fail(http.StatusBadRequest, "Нельзя отправить сообщение самому себе.")
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	exists, err := s.directory.Exists(lookupCtx, recipientID)
	if err != nil {
		slog.Error("check recipient", "err", err)
		return httpx.Fail(http.StatusServiceUnavailable, "Сервис пользователей недоступен.")
	}
	if !exists {
		return httpx.Fail(http.StatusNotFound, "Получатель не найден.")
	}
	return nil
}

func imagePathMust(dir, name string) string {
	path, err := imagePath(dir, name)
	if err != nil {
		return ""
	}
	return path
}
