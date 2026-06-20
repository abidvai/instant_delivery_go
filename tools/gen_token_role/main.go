package main
package main

import (
    "fmt"
    "log"
    "os"
    "github.com/google/uuid"
    "instant_delivery_go/pkg/jwt"
)

func main() {
    role := "customer"
    if len(os.Args) > 1 {
        role = os.Args[1]
    }
    id := uuid.New()
    token, validTill, err := jwt.GenerateToken(id, role)
    if err != nil {
        log.Fatalf("failed to generate token: %v", err)
    }
    fmt.Println("USER_ID:", id.String())
    fmt.Println("ACCESS_TOKEN:", token)
    fmt.Println("ROLE:", role)
    fmt.Println("VALID_TILL:", validTill.String())
}
