package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"vamsilk-backend/internal/messages"
	"vamsilk-backend/internal/platform/config"
	"vamsilk-backend/internal/platform/httpx"
	"vamsilk-backend/internal/platform/postgres"
	"vamsilk-backend/internal/platform/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	secret, err := config.JWTSecret()
	if err != nil {
		log.Fatal(err)
	}
	internalToken, err := config.Require("INTERNAL_TOKEN")
	if err != nil {
		log.Fatal(err)
	}
	db, err := postgres.Open(ctx, config.String("DATABASE_URL", "postgres://vamsilk:vamsilk@localhost:5432/vamsilk_messages?sslmode=disable"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	repo := messages.NewRepository(db)
	if err := repo.Migrate(ctx); err != nil {
		log.Fatal(err)
	}
	directory := messages.NewDirectory(config.String("AUTH_URL", "http://127.0.0.1:8081"), internalToken)
	mediaDir := config.String("MEDIA_DIR", "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		log.Fatal(err)
	}
	handler := messages.NewHandler(messages.NewService(repo, directory, secret, mediaDir))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.DBHealth(db.PingContext))
	mux.HandleFunc("GET /api/messages", handler.List)
	mux.HandleFunc("POST /api/messages", handler.Send)
	mux.HandleFunc("GET /api/media/{token}", handler.Media)

	addr := ":" + config.String("PORT", "8082")
	log.Printf("messages service listens on %s", addr)
	if err := server.Serve(ctx, addr, mux); err != nil {
		log.Fatal(err)
	}
}
