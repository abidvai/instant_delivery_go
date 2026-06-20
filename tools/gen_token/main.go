package main

import (
	"fmt"
	"instant_delivery_go/pkg/jwt"
	"log"

	"github.com/google/uuid"
)

func main() {
	id := uuid.New()
	token, validTill, err := jwt.GenerateToken(id, "rider")
	if err != nil {
		log.Fatalf("failed to generate token: %v", err)
	}
	fmt.Println("USER_ID:", id.String())
	fmt.Println("ACCESS_TOKEN:", token)
	fmt.Println("VALID_TILL:", validTill.String())
}
