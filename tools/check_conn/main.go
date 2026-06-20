package main

import (
	"fmt"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Println("DATABASE_URL is not set")
		os.Exit(2)
	}

	db, err := gorm.Open(postgres.Open(dbURL), &gorm.Config{})
	if err != nil {
		fmt.Printf("failed to open connection: %v\n", err)
		os.Exit(1)
	}

	sqlDB, err := db.DB()
	if err != nil {
		fmt.Printf("failed to get sql.DB: %v\n", err)
		os.Exit(1)
	}

	// quick ping
	sqlDB.SetConnMaxLifetime(5 * time.Second)
	if err := sqlDB.Ping(); err != nil {
		fmt.Printf("ping failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("OK: connected to database")
}
