// create_admin is the only way to mint an admin account — there is no
// public-facing API for it (see internal/domain/auth_dto.go, SignupRequest
// deliberately rejects role=admin). Run this directly against the target
// DB, e.g.:
//
//	DATABASE_URL=... go run ./tools/create_admin -name="Ops Admin" -phone="01700000000" -password="a-strong-password"
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	_ = godotenv.Load()

	name := flag.String("name", "", "admin's full name (required)")
	phone := flag.String("phone", "", "admin's login phone number (required)")
	password := flag.String("password", "", "admin's login password, min 6 chars (required)")
	email := flag.String("email", "", "admin's email (optional)")
	flag.Parse()

	if *name == "" || *phone == "" || *password == "" {
		log.Fatal("usage: go run ./tools/create_admin -name=\"...\" -phone=\"...\" -password=\"...\" [-email=\"...\"]")
	}
	if len(*password) < 6 {
		log.Fatal("password must be at least 6 characters")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL must be set")
	}

	db, err := gorm.Open(postgres.Open(dbURL), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect db: %v", err)
	}

	var existing int64
	db.Raw("SELECT COUNT(*) FROM users WHERE phone = ?", *phone).Scan(&existing)
	if existing > 0 {
		log.Fatalf("a user with phone %s already exists", *phone)
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(*password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("failed to hash password: %v", err)
	}

	id := uuid.New()
	now := time.Now().UTC()
	var emailVal interface{}
	if *email != "" {
		emailVal = *email
	}
	if err := db.Exec(
		`INSERT INTO users (id, name, phone, email, password, is_phone_verified, verification_status, status, role, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, true, 'verified', 'active', 'admin', ?, ?)`,
		id.String(), *name, *phone, emailVal, string(hashed), now, now,
	).Error; err != nil {
		log.Fatalf("failed to create admin: %v", err)
	}

	fmt.Println("Admin created successfully.")
	fmt.Println("USER_ID:", id.String())
	fmt.Println("PHONE:", *phone)
	fmt.Println("Log in with POST /api/auth/login using this phone + password.")
}
