//go:build ignore

package main
import (
	"fmt"
	"log"
	"os"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)
func main() {
	_ = godotenv.Load()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgresql://neondb_owner:npg_SV4bUYarKu9l@ep-bitter-block-aovjddrp-pooler.c-2.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil { log.Fatal(err) }

	var riderID = "4e800e56-3c5b-4cbe-87a3-63583d43ac9d"
	var count int64
	db.Table("order_claims").Where("rider_id = (SELECT id FROM riders WHERE user_id = ?) AND status IN ('CLAIMED','PICKED_UP')", riderID).Count(&count)
	fmt.Printf("Rider %s active orders count: %d\n", riderID, count)
}
