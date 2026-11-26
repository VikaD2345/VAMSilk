package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"vamsilk-backend/internal/platform/httpx"
)

type memoryUsers struct {
	next int64
	list []stored
}

type stored struct {
	user User
	hash string
}

func (m *memoryUsers) Create(_ context.Context, username, displayName, passwordHash string) (User, error) {
	for _, item := range m.list {
		if strings.EqualFold(item.user.Username, username) {
			return User{}, ErrConflict
		}
	}
	m.next++
	user := User{ID: m.next, Username: username, DisplayName: displayName, CreatedAt: time.Unix(1_700_000_000, 0).UTC()}
	m.list = append(m.list, stored{user: user, hash: passwordHash})
	return user, nil
}

func (m *memoryUsers) ByUsername(_ context.Context, username string) (User, string, error) {
	for _, item := range m.list {
		if strings.EqualFold(item.user.Username, username) {
			return item.user, item.hash, nil
		}
	}
	return User{}, "", ErrNotFound
}

func (m *memoryUsers) ByID(_ context.Context, id int64) (User, error) {
	for _, item := range m.list {
		if item.user.ID == id {
			return item.user, nil
		}
	}
	return User{}, ErrNotFound
}

func (m *memoryUsers) Touch(_ context.Context, id int64) error {
	for i, item := range m.list {
		if item.user.ID == id {
			m.list[i].user.LastSeen = time.Now()
			return nil
		}
	}
	return ErrNotFound
}

func (m *memoryUsers) List(context.Context) ([]User, error) {
	users := make([]User, 0, len(m.list))
	for _, item := range m.list {
		user := item.user
		user.Online = !user.LastSeen.IsZero() && time.Since(user.LastSeen) <= PresenceWindow
		users = append(users, user)
	}
	return users, nil
}

func TestPresenceFollowsRecentVisit(t *testing.T) {
	store := &memoryUsers{}
	svc := NewService(store, []byte("test-secret"), time.Hour)
	user, _, err := svc.Register(context.Background(), "misha", "Михаил", "secret67")
	if err != nil {
		t.Fatal(err)
	}
	store.list[0].user.LastSeen = time.Time{}
	before, err := svc.List(context.Background())
	if err != nil || before[0].Online {
		t.Fatalf("before %+v err %v", before, err)
	}
	svc.Touch(context.Background(), user.ID)
	during, err := svc.List(context.Background())
	if err != nil || !during[0].Online {
		t.Fatalf("during %+v err %v", during, err)
	}
	store.list[0].user.LastSeen = time.Now().Add(-2 * PresenceWindow)
	after, err := svc.List(context.Background())
	if err != nil || after[0].Online {
		t.Fatalf("after %+v err %v", after, err)
	}
}

func TestRegisterAndLogin(t *testing.T) {
	svc := NewService(&memoryUsers{}, []byte("test-secret"), time.Hour)
	user, token, err := svc.Register(context.Background(), " Вика ", "Виктория", "secret67")
	if err != nil {
		t.Fatal(err)
	}
	if user.Username != "Вика" || token == "" {
		t.Fatalf("user %+v token %q", user, token)
	}
	if _, _, err := svc.Register(context.Background(), "вика", "Другая", "secret67"); err == nil {
		t.Fatal("duplicate username was accepted")
	}
	logged, _, err := svc.Login(context.Background(), "ВИКА", "secret67")
	if err != nil || logged.ID != user.ID {
		t.Fatalf("login user %+v err %v", logged, err)
	}
	if _, _, err := svc.Login(context.Background(), "Вика", "wrong-password"); err == nil {
		t.Fatal("wrong password was accepted")
	}
	current, err := svc.Current(context.Background(), "Bearer "+token)
	if err != nil || current.ID != user.ID {
		t.Fatalf("current %+v err %v", current, err)
	}
}

func TestRegisterValidation(t *testing.T) {
	svc := NewService(&memoryUsers{}, []byte("test-secret"), time.Hour)
	cases := []struct{ username, name, password string }{
		{username: "a", name: "Имя", password: "secret67"},
		{username: "ok name", name: "Имя", password: "secret67"},
		{username: "vika", name: "", password: "secret67"},
		{username: "vika", name: "Имя", password: "short"},
	}
	for _, tc := range cases {
		if _, _, err := svc.Register(context.Background(), tc.username, tc.name, tc.password); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
}

func TestLoginUnknownUser(t *testing.T) {
	svc := NewService(&memoryUsers{}, []byte("test-secret"), time.Hour)
	_, _, err := svc.Login(context.Background(), "nobody", "secret67")
	var status *httpx.StatusError
	if !errors.As(err, &status) || status.Status != 401 {
		t.Fatal(err)
	}
}
