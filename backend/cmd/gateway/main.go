package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"vamsilk-backend/internal/gateway"
	"vamsilk-backend/internal/platform/config"
	"vamsilk-backend/internal/platform/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	origins := []string{"http://127.0.0.1:5173", "http://localhost:5173"}
	if extra := os.Getenv("CORS_ORIGINS"); extra != "" {
		origins = append(origins, strings.Split(extra, ",")...)
	}
	entry, err := gateway.New(
		config.String("AUTH_URL", "http://127.0.0.1:8081"),
		config.String("MESSAGES_URL", "http://127.0.0.1:8082"),
		os.Getenv("STATIC_DIR"),
		origins,
	)
	if err != nil {
		log.Fatal(err)
	}
	addr := ":" + config.String("PORT", "8080")
	log.Printf("gateway listens on %s", addr)
	if err := server.Serve(ctx, addr, entry.Handler()); err != nil {
		log.Fatal(err)
	}
}
