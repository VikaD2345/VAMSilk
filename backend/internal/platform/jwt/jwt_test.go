package jwt

import (
	"testing"
	"time"
)

func TestSignAndRead(t *testing.T) {
	secret := []byte("test-secret")
	token, err := Sign(secret, 42, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, err := UserID(secret, token)
	if err != nil {
		t.Fatal(err)
	}
	if id != 42 {
		t.Fatalf("user id = %d", id)
	}
	if _, err := UserID([]byte("other-secret"), token); err == nil {
		t.Fatal("token signed with another secret was accepted")
	}
}

func TestExpiredToken(t *testing.T) {
	token, err := Sign([]byte("test-secret"), 7, -time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UserID([]byte("test-secret"), token); err == nil {
		t.Fatal("expired token was accepted")
	}
}

func TestBearerPrefix(t *testing.T) {
	if got := Bearer("Bearer abc.def.ghi"); got != "abc.def.ghi" {
		t.Fatalf("bearer = %q", got)
	}
}
