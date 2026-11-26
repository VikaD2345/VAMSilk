package messages

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"vamsilk-backend/internal/platform/httpx"
	"vamsilk-backend/internal/platform/jwt"
)

type memoryStore struct {
	next int64
	list []Message
}

func (m *memoryStore) Create(_ context.Context, senderID, recipientID int64, text, imageToken string) (Message, error) {
	m.next++
	message := Message{ID: m.next, SenderID: senderID, RecipientID: recipientID, Text: text, ImageID: imageToken, CreatedAt: time.Unix(1_700_000_000, 0).UTC()}
	m.list = append(m.list, message)
	return message, nil
}

func (m *memoryStore) Participants(_ context.Context, imageToken string) (int64, int64, bool, error) {
	if imageToken == "" {
		return 0, 0, false, nil
	}
	for _, message := range m.list {
		if message.ImageID == imageToken {
			return message.SenderID, message.RecipientID, true, nil
		}
	}
	return 0, 0, false, nil
}

func (m *memoryStore) List(_ context.Context, userID, withID int64) ([]Message, error) {
	out := []Message{}
	for _, message := range m.list {
		if message.SenderID != userID && message.RecipientID != userID {
			continue
		}
		if withID > 0 && message.SenderID != withID && message.RecipientID != withID {
			continue
		}
		out = append(out, message)
	}
	return out, nil
}

type fakeDirectory struct {
	ids map[int64]bool
	err error
}

func (f fakeDirectory) Exists(_ context.Context, id int64) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return f.ids[id], nil
}

func TestSendAndListKeepsDialogPrivate(t *testing.T) {
	store := &memoryStore{}
	secret := []byte("test-secret")
	svc := NewService(store, fakeDirectory{ids: map[int64]bool{2: true}}, secret, t.TempDir())
	sent, err := svc.Send(context.Background(), 1, 2, "  Привет ")
	if err != nil {
		t.Fatal(err)
	}
	if sent.Text != "Привет" || sent.SenderID != 1 {
		t.Fatalf("message %+v", sent)
	}
	alice, err := svc.List(context.Background(), 1, 2)
	if err != nil || len(alice) != 1 {
		t.Fatalf("alice %+v err %v", alice, err)
	}
	carol, err := svc.List(context.Background(), 3, 0)
	if err != nil || len(carol) != 0 {
		t.Fatalf("carol %+v err %v", carol, err)
	}
	token, err := jwt.Sign(secret, 1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, err := svc.UserID("Bearer " + token)
	if err != nil || id != 1 {
		t.Fatalf("id %d err %v", id, err)
	}
}

func TestSendRejectsBadRequests(t *testing.T) {
	svc := NewService(&memoryStore{}, fakeDirectory{ids: map[int64]bool{2: true}}, []byte("test-secret"), t.TempDir())
	if _, err := svc.Send(context.Background(), 1, 1, "себе"); statusOf(err) != 400 {
		t.Fatalf("self status %d", statusOf(err))
	}
	if _, err := svc.Send(context.Background(), 1, 9, "нет"); statusOf(err) != 404 {
		t.Fatalf("missing status %d", statusOf(err))
	}
	down := NewService(&memoryStore{}, fakeDirectory{err: errors.New("down")}, []byte("test-secret"), t.TempDir())
	if _, err := down.Send(context.Background(), 1, 2, "привет"); statusOf(err) != 503 {
		t.Fatalf("down status %d", statusOf(err))
	}
}

func TestSendPhotoStoresImageForParticipants(t *testing.T) {
	dir := t.TempDir()
	store := &memoryStore{}
	svc := NewService(store, fakeDirectory{ids: map[int64]bool{2: true}}, []byte("test-secret"), dir)
	sent, err := svc.SendPhoto(context.Background(), 1, 2, "  ", []byte{0xFF, 0xD8, 0xFF, 0xD9})
	if err != nil {
		t.Fatal(err)
	}
	if sent.Text != "" || sent.ImageID == "" {
		t.Fatalf("message %+v", sent)
	}
	if _, err := svc.OpenImage(context.Background(), 2, sent.ImageID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.OpenImage(context.Background(), 3, sent.ImageID); statusOf(err) != 404 {
		t.Fatalf("stranger status %d", statusOf(err))
	}
	if _, err := svc.SendPhoto(context.Background(), 1, 2, "", []byte("not-a-photo")); statusOf(err) != 400 {
		t.Fatalf("plain status %d", statusOf(err))
	}
}

func TestMediaAuthUsesCookieWhenHeaderIsEmpty(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/media/photo.jpg", nil)
	request.AddCookie(&http.Cookie{Name: "vamsilk-token", Value: "abc"})
	if got := mediaAuth(request); got != "Bearer abc" {
		t.Fatalf("cookie auth %q", got)
	}
	request.Header.Set("Authorization", "Bearer header")
	if got := mediaAuth(request); got != "Bearer header" {
		t.Fatalf("header auth %q", got)
	}
}

func statusOf(err error) int {
	var status *httpx.StatusError
	if errors.As(err, &status) {
		return status.Status
	}
	return 0
}
