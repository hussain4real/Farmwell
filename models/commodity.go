package models

import (
	"time"

	"go.laravel.com/model"
)

type Commodity struct {
	model.Model

	ID              int64     `json:"id"`
	TeamID          int64     `json:"team_id"`
	Name            string    `json:"name"`
	FarmType        string    `json:"farm_type"`
	MeasurementUnit *string   `json:"measurement_unit"`
	Notes           *string   `json:"notes"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	Team             *Team             `json:"team,omitzero" model:"belongs_to"`
	ProductionCycles []ProductionCycle `json:"production_cycles,omitzero" model:"belongs_to_many,table=commodity_production_cycle,parent_column=commodity_id,related_column=production_cycle_id"`
	HarvestRecords   []HarvestRecord   `json:"harvest_records,omitzero" model:"has_many"`
	SaleRecords      []SaleRecord      `json:"sale_records,omitzero" model:"has_many"`
}
