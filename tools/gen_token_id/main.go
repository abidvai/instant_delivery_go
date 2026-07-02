package main

import (
    "fmt"
    "log"
    "os"
    "github.com/google/uuid"
    "instant_delivery_go/pkg/jwt"
)

func main() {
    if len(os.Args) < 3 {
        log.Fatal("usage: gen_token <user_id> <role>")
    }
    id, err := uuid.Parse(os.Args[1])
    if err != nil {
        log.Fatalf("invalid uuid: %v", err)
    }
    token, validTill, err := jwt.GenerateToken(id, os.Args[2])
    if err != nil {
        log.Fatalf("failed to generate token: %v", err)
    }
    fmt.Println("TOKEN:", token)
    fmt.Println("VALID_TILL:", validTill)
}
