package models

import (
	"time"

	"go.laravel.com/model"
)

// WhatsappInboundEvent tracks webhook idempotency and processing state for incoming WhatsApp messages.
type WhatsappInboundEvent struct {
	model.Model

	ID           int64      `json:"id"`
	Wamid        string     `json:"wamid"`
	WaID         string     `json:"wa_id"`
	MessageType  string     `json:"message_type"`
	Status       string     `json:"status" db:",default"`
	ErrorMessage *string    `json:"error_message"`
	ProcessedAt  *time.Time `json:"processed_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
