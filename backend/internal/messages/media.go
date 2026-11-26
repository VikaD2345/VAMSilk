package messages

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var errNotImage = errors.New("not an image")

var imageName = regexp.MustCompile(`^[a-f0-9]{32}\.(jpg|png|gif|webp)$`)

func saveImage(dir string, data []byte) (string, error) {
	ext, ok := imageExt(data)
	if !ok {
		return "", errNotImage
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	name := hex.EncodeToString(raw[:]) + ext
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

func imagePath(dir, name string) (string, error) {
	if !imageName.MatchString(name) {
		return "", os.ErrNotExist
	}
	return filepath.Join(dir, name), nil
}

func imageExt(data []byte) (string, bool) {
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return ".jpg", true
	}
	if len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n" {
		return ".png", true
	}
	if len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return ".gif", true
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return ".webp", true
	}
	return "", false
}
