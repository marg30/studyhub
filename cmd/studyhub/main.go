package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"studyhub/internal/api"
	"studyhub/internal/core"
	"studyhub/internal/reminder"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}
	s, err := core.Open(dsn, time.Now)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	if err := s.Bootstrap(os.Getenv("STUDYHUB_ADMIN_TOKEN")); err != nil {
		log.Fatalf("STUDYHUB_ADMIN_TOKEN: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if hook := os.Getenv("DISCORD_WEBHOOK_URL"); hook != "" {
		d := reminder.Discord{WebhookURL: hook, Client: &http.Client{Timeout: 10 * time.Second}}
		go reminder.Run(ctx, s, d, time.Minute, 24*time.Hour)
	}

	addr := os.Getenv("STUDYHUB_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	web := os.Getenv("STUDYHUB_WEB_DIR")
	if web == "" {
		web = "web/dist"
	}
	if _, err := os.Stat(web); err != nil {
		log.Printf("no frontend at %s, serving the API only", web)
		web = ""
	}
	srv := &http.Server{
		Addr:         addr,
		Handler:      api.New(s, web),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("StudyHub listening on %s", addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-done
}
