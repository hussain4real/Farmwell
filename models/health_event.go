package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type HealthEvent struct {
	model.Model

	ID                  int64                    `json:"id"`
	TeamID              int64                    `json:"team_id"`
	FarmID              int64                    `json:"farm_id"`
	ProductionCycleID   *int64                   `json:"production_cycle_id"`
	ProductionUnitID    *int64                   `json:"production_unit_id"`
	InventoryItemID     *int64                   `json:"inventory_item_id"`
	RecordedByID        *int64                   `json:"recorded_by_id"`
	EventType           string                   `json:"event_type"`
	Title               string                   `json:"title"`
	ProductName         *string                  `json:"product_name"`
	Dosage              *string                  `json:"dosage"`
	AdministrationRoute *string                  `json:"administration_route"`
	ScheduledOn         date.Date                `json:"scheduled_on"`
	CompletedOn         *date.Date               `json:"completed_on"`
	WithdrawalDays      *int64                   `json:"withdrawal_days"`
	Status              string                   `json:"status" db:",default"`
	AffectedCount       *int64                   `json:"affected_count"`
	CostMinor           int64                    `json:"cost_minor" db:",default"`
	Currency            string                   `json:"currency"`
	Notes               *string                  `json:"notes"`
	OutcomeNotes        *string                  `json:"outcome_notes"`
	AIAssessment        *db.JSON[map[string]any] `json:"ai_assessment" db:"ai_assessment"`
	CreatedAt           time.Time                `json:"created_at"`
	UpdatedAt           time.Time                `json:"updated_at"`

	Team            *Team            `json:"team,omitzero" model:"belongs_to"`
	Farm            *Farm            `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle *ProductionCycle `json:"production_cycle,omitzero" model:"belongs_to"`
	ProductionUnit  *ProductionUnit  `json:"production_unit,omitzero" model:"belongs_to"`
	InventoryItem   *InventoryItem   `json:"inventory_item,omitzero" model:"belongs_to"`
	RecordedBy      *User            `json:"recorded_by,omitzero" model:"belongs_to"`
}
