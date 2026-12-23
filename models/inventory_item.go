package models

import (
	"time"

	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

type InventoryItem struct {
	model.Model

	ID              int64            `json:"id"`
	TeamID          int64            `json:"team_id"`
	FarmID          *int64           `json:"farm_id"`
	Name            string           `json:"name"`
	Category        string           `json:"category"`
	SKU             *string          `json:"sku" db:"sku"`
	Unit            string           `json:"unit"`
	UnitWeightKg    *numeric.Decimal `json:"unit_weight_kg"`
	CurrentQuantity numeric.Decimal  `json:"current_quantity" db:",default"`
	ReorderLevel    numeric.Decimal  `json:"reorder_level" db:",default"`
	UnitCostMinor   int64            `json:"unit_cost_minor" db:",default"`
	Currency        string           `json:"currency"`
	SupplierName    *string          `json:"supplier_name"`
	Notes           *string          `json:"notes"`
	IsActive        *bool            `json:"is_active" db:",default"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`

	Team               *Team               `json:"team,omitzero" model:"belongs_to"`
	Farm               *Farm               `json:"farm,omitzero" model:"belongs_to"`
	InventoryMovements []InventoryMovement `json:"inventory_movements,omitzero" model:"has_many"`
}
