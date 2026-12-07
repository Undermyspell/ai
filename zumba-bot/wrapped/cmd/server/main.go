package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/michael/stammtisch-wrapped/assets"
	"github.com/michael/stammtisch-wrapped/internal/database"
	"github.com/michael/stammtisch-wrapped/internal/handlers"
	"github.com/michael/stammtisch-wrapped/internal/vorschau"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Initialize database connection (optional - falls back to mock data if not available)
	var db *database.PostgresDB
	var err error

	dbConfig := database.ConfigFromEnv()
	db, err = database.New(dbConfig)
	if err != nil {
		log.Printf("⚠️  Database connection failed: %v", err)
		log.Printf("📦 Using mock data instead")
		db = nil
	} else {
		log.Printf("✅ Connected to PostgreSQL database '%s'", dbConfig.DBName)
		defer db.Close()
	}

	// Create handler with optional database
	handler := handlers.NewWrappedHandler(db)

	// Link-Vorschau: das Bild zeichnet der renderer-service (RENDERER_URL);
	// ohne ihn verweist die Vorschau aufs Emblem.
	logo, err := fs.ReadFile(assets.Static, "static/img/logo.png")
	if err != nil {
		log.Fatalf("Emblem fehlt: %v", err)
	}
	handler.Vorschau = vorschau.New(os.Getenv("RENDERER_URL"), logo)
	if os.Getenv("RENDERER_URL") == "" {
		log.Printf("🖼️  Kein RENDERER_URL – Link-Vorschau mit Emblem statt Karte")
	} else {
		// Vorschaubild warm halten: kurz nach dem Start, dann alle 10 Minuten
		// (rendert nur, wenn sich die Zahlen geändert haben).
		go func() {
			time.Sleep(15 * time.Second)
			for {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				handler.WarmVorschau(ctx)
				cancel()
				time.Sleep(10 * time.Minute)
			}
		}()
	}

	// Routes
	http.HandleFunc("/", handler.HandleIndex)
	http.HandleFunc("/2026", handler.Handle2026)
	http.HandleFunc("/2026/vorschau.jpg", handler.HandleVorschau)
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	fsys, _ := fs.Sub(assets.Static, "static")
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(fsys))))

	addr := fmt.Sprintf(":%s", port)
	log.Printf("🍺 Stammtisch Wrapped läuft auf http://localhost%s\n", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
