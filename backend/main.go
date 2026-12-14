package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func sameSecret(given, expected string) bool {
	left, right := sha256.Sum256([]byte(given)), sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(left[:], right[:]) == 1
}

func run() error {
	db, err := openDB(envOr("FAMILY_DB_PATH", "data/family.sqlite"))
	if err != nil {
		return err
	}
	defer db.Close()

	args := os.Args[1:]
	if len(args) > 0 {
		if len(args) != 2 || args[0] != "migrate" {
			return errors.New("usage: go run . [migrate up|down|status]")
		}
		version, err := migrate(context.Background(), db, args[1])
		if err == nil {
			log.Printf("Версия схемы: %d", version)
		}
		return err
	}

	addr := envOr("FAMILY_ADDR", "127.0.0.1:8080")
	apiToken := os.Getenv("FAMILY_API_TOKEN")
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host != "localhost" && !net.ParseIP(host).IsLoopback() && apiToken == "" {
		return errors.New("FAMILY_API_TOKEN is required for a non-loopback FAMILY_ADDR")
	}
	if _, err := migrate(context.Background(), db, "up"); err != nil {
		return err
	}
	csrfToken, err := randomHex(32)
	if err != nil {
		return err
	}
	h := &apiHandler{
		family:        familyStore{db: db},
		apiToken:      apiToken,
		childToken:    os.Getenv("FAMILY_CHILD_TOKEN"),
		parentToken:   os.Getenv("FAMILY_PARENT_TOKEN"),
		origin:        envOr("FAMILY_CORS_ORIGIN", "http://localhost:5173"),
		adminUser:     envOr("FAMILY_ADMIN_USER", "admin"),
		adminPassword: os.Getenv("FAMILY_ADMIN_PASSWORD"),
		csrfToken:     csrfToken,
	}
	if h.adminPassword == "" {
		log.Print("Админка отключена. Задайте FAMILY_ADMIN_PASSWORD перед запуском.")
	}
	server := &http.Server{
		Addr: addr, Handler: newRouter(h),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("Семейный банкинг слушает http://%s", addr)
	return server.ListenAndServe()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
