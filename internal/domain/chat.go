package domain

import (
	"time"

	"github.com/google/uuid"
)

type ChatConversation struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	OrderID    uuid.UUID `gorm:"type:uuid;unique;not null" json:"order_id"`
	CustomerID uuid.UUID `gorm:"type:uuid;not null" json:"customer_id"`
	RiderID    uuid.UUID `gorm:"type:uuid;not null" json:"rider_id"`
	Status     string    `gorm:"type:varchar;default:'active'" json:"status"`
	CreatedAt  time.Time `gorm:"autoCreateTime" json:"created_at"`
	ClosedAt   time.Time `json:"closed_at"`

	Order    *Order         `gorm:"foreignKey:OrderID" json:"order,omitempty"`
	Customer *User          `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	Rider    *Rider         `gorm:"foreignKey:RiderID" json:"rider,omitempty"`
	Messages []ChatMessage  `gorm:"foreignKey:ConversationID" json:"messages"`
}

type ChatMessage struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	ConversationID uuid.UUID `gorm:"type:uuid;not null" json:"conversation_id"`
	SenderID       uuid.UUID `gorm:"type:uuid;not null" json:"sender_id"`
	SenderRole     string    `gorm:"type:varchar;not null" json:"sender_role"`
	MessageType    string    `gorm:"type:varchar;default:'text'" json:"message_type"`
	Content        string    `gorm:"type:text" json:"content"`
	MediaURL       string    `gorm:"type:varchar" json:"media_url"`
	LocationLat    float64   `json:"location_lat"`
	LocationLng    float64   `json:"location_lng"`
	IsRead         bool      `gorm:"default:false" json:"is_read"`
	SentAt         time.Time `gorm:"autoCreateTime" json:"sent_at"`

	Conversation *ChatConversation `gorm:"foreignKey:ConversationID" json:"conversation,omitempty"`
}
