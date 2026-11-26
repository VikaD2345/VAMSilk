package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"vamsilk-backend/internal/auth"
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
	db, err := postgres.Open(ctx, config.String("DATABASE_URL", "postgres://vamsilk:vamsilk@localhost:5432/vamsilk_auth?sslmode=disable"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	repo := auth.NewRepository(db)
	if err := repo.Migrate(ctx); err != nil {
		log.Fatal(err)
	}
	handler := auth.NewHandler(auth.NewService(repo, secret, 24*time.Hour), internalToken)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.DBHealth(db.PingContext))
	mux.HandleFunc("POST /api/auth/register", handler.Register)
	mux.HandleFunc("POST /api/auth/login", handler.Login)
	mux.HandleFunc("GET /api/me", handler.Me)
	mux.HandleFunc("GET /api/users", handler.Users)
	mux.HandleFunc("GET /internal/users/{id}", handler.InternalUser)

	addr := ":" + config.String("PORT", "8081")
	log.Printf("auth service listens on %s", addr)
	if err := server.Serve(ctx, addr, mux); err != nil {
		log.Fatal(err)
	}
}
