package models

import (
	"time"

	"go.laravel.com/model"
)

type TransferReconciliation struct {
	model.Model

	ID                    int64     `json:"id"`
	TeamID                int64     `json:"team_id"`
	ExternalTransferID    int64     `json:"external_transfer_id"`
	ReconciledByID        *int64    `json:"reconciled_by_id"`
	Status                string    `json:"status"`
	ReconciledAmountMinor int64     `json:"reconciled_amount_minor"`
	Currency              string    `json:"currency"`
	ReconciledAt          time.Time `json:"reconciled_at"`
	Notes                 *string   `json:"notes"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`

	Team             *Team             `json:"team,omitzero" model:"belongs_to"`
	ExternalTransfer *ExternalTransfer `json:"external_transfer,omitzero" model:"belongs_to"`
	ReconciledBy     *User             `json:"reconciled_by,omitzero" model:"belongs_to"`
}
