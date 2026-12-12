package main

import (
	"log"
	"os"

	"github.com/joho/godotenv"

	"cold-call-assist/backend/internal/database"
)

func main() {
	_ = godotenv.Load()
	_ = godotenv.Load("../.env")

	databaseURL := os.Getenv("DATABASE_URL_UNPOOLED")
	if databaseURL == "" {
		databaseURL = os.Getenv("DATABASE_URL")
	}
	if databaseURL == "" {
		log.Fatal("DATABASE_URL_UNPOOLED or DATABASE_URL is required")
	}

	db, err := database.Open(databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		log.Fatal("migrate database: ", err)
	}
}
