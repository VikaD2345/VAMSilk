package messages

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Directory asks the auth service whether a user id exists.
// The two services do not share a database.
type Directory struct {
	base  string
	token string
	http  *http.Client
}

func NewDirectory(baseURL, internalToken string) *Directory {
	return &Directory{
		base:  strings.TrimRight(baseURL, "/"),
		token: internalToken,
		http:  &http.Client{Timeout: 3 * time.Second},
	}
}

func (d *Directory) Exists(ctx context.Context, id int64) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/internal/users/%d", d.base, id), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("X-Internal-Token", d.token)
	resp, err := d.http.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, fmt.Errorf("auth service returned %d", resp.StatusCode)
	}
}
