package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"instant_delivery_go/pkg/jwt"
)

func main() {
	role := "customer"
	if len(os.Args) > 1 {
		role = os.Args[1]
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL must be set")
	}

	db, err := gorm.Open(postgres.Open(dbURL), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect db: %v", err)
	}

	id := uuid.New()
	pass := "password123"
	hashed, _ := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)

	// Insert minimal user record
	now := time.Now().UTC()
	res := db.Exec(`INSERT INTO users (id, name, phone, email, password, is_phone_verified, verification_status, status, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id.String(), "Test User", "0000000000", "test@example.com", string(hashed), true, "verified", "active", role, now, now)
	if res.Error != nil {
		log.Fatalf("failed to insert user: %v", res.Error)
	}

	token, validTill, err := jwt.GenerateToken(id, role)
	if err != nil {
		log.Fatalf("failed to generate token: %v", err)
	}

	fmt.Println("USER_ID:", id.String())
	fmt.Println("ACCESS_TOKEN:", token)
	fmt.Println("ROLE:", role)
	fmt.Println("VALID_TILL:", validTill.String())
}
