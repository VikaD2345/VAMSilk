package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"
	"vamsilk-backend/internal/platform/httpx"
	"vamsilk-backend/internal/platform/jwt"
)

const validationText = "Логин — от 2 до 64 символов без пробелов, имя — до 80, пароль — от 6 до 72 символов."

type userStore interface {
	Create(ctx context.Context, username, displayName, passwordHash string) (User, error)
	ByUsername(ctx context.Context, username string) (User, string, error)
	ByID(ctx context.Context, id int64) (User, error)
	List(ctx context.Context) ([]User, error)
	Touch(ctx context.Context, id int64) error
}

type Service struct {
	users  userStore
	secret []byte
	ttl    time.Duration
}

func NewService(users userStore, secret []byte, ttl time.Duration) *Service {
	return &Service{users: users, secret: secret, ttl: ttl}
}

func (s *Service) Register(ctx context.Context, username, displayName, password string) (User, string, error) {
	username, displayName = strings.TrimSpace(username), strings.TrimSpace(displayName)
	if !validAccount(username, displayName, password) {
		return User{}, "", httpx.Fail(http.StatusBadRequest, validationText)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		slog.Error("hash password", "err", err)
		return User{}, "", httpx.Fail(http.StatusInternalServerError, "Не удалось защитить пароль.")
	}
	user, err := s.users.Create(ctx, username, displayName, string(hash))
	if errors.Is(err, ErrConflict) {
		return User{}, "", httpx.Fail(http.StatusConflict, "Этот логин уже занят.")
	}
	if err != nil {
		slog.Error("create user", "err", err)
		return User{}, "", httpx.Fail(http.StatusInternalServerError, "Не удалось создать пользователя.")
	}
	token, err := s.token(user.ID)
	if err != nil {
		return User{}, "", err
	}
	s.Touch(ctx, user.ID)
	user.Online = true
	return user, token, nil
}

func (s *Service) Login(ctx context.Context, username, password string) (User, string, error) {
	user, hash, err := s.users.ByUsername(ctx, strings.TrimSpace(username))
	if errors.Is(err, ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return User{}, "", httpx.Fail(http.StatusUnauthorized, "Неверный логин или пароль.")
	}
	if err != nil {
		slog.Error("find user", "err", err)
		return User{}, "", httpx.Fail(http.StatusInternalServerError, "Не удалось выполнить вход.")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, "", httpx.Fail(http.StatusUnauthorized, "Неверный логин или пароль.")
	}
	token, err := s.token(user.ID)
	if err != nil {
		return User{}, "", err
	}
	s.Touch(ctx, user.ID)
	user.Online = true
	return user, token, nil
}

func (s *Service) Current(ctx context.Context, header string) (User, error) {
	id, err := jwt.UserID(s.secret, jwt.Bearer(header))
	if err != nil {
		return User{}, httpx.Fail(http.StatusUnauthorized, "Требуется вход.")
	}
	user, err := s.users.ByID(ctx, id)
	if err != nil {
		return User{}, httpx.Fail(http.StatusUnauthorized, "Требуется вход.")
	}
	return user, nil
}

func (s *Service) Touch(ctx context.Context, id int64) {
	if err := s.users.Touch(ctx, id); err != nil {
		slog.Error("touch presence", "id", id, "err", err)
	}
}

func (s *Service) List(ctx context.Context) ([]User, error) {
	list, err := s.users.List(ctx)
	if err != nil {
		slog.Error("list users", "err", err)
		return nil, httpx.Fail(http.StatusInternalServerError, "Не удалось получить пользователей.")
	}
	return list, nil
}

func (s *Service) Exists(ctx context.Context, id int64) (bool, error) {
	_, err := s.users.ByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		slog.Error("lookup user", "err", err)
		return false, err
	}
	return true, nil
}

func (s *Service) token(userID int64) (string, error) {
	token, err := jwt.Sign(s.secret, userID, s.ttl)
	if err != nil {
		slog.Error("sign token", "err", err)
		return "", httpx.Fail(http.StatusInternalServerError, "Не удалось выдать токен.")
	}
	return token, nil
}

func validAccount(username, displayName, password string) bool {
	if !validUsername(username) || len([]rune(displayName)) < 1 || len([]rune(displayName)) > 80 {
		return false
	}
	return len(password) >= 6 && len(password) <= 72
}

func validUsername(username string) bool {
	runes := []rune(username)
	if len(runes) < 2 || len(runes) > 64 {
		return false
	}
	for _, r := range runes {
		if r < 32 || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// dummyHash keeps login time similar for unknown and known usernames.
var dummyHash []byte

func init() {
	var err error
	dummyHash, err = bcrypt.GenerateFromPassword([]byte("vamsilk-timing-placeholder"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
}
