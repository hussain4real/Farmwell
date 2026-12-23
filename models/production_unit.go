package models

import (
	"time"

	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

type ProductionUnit struct {
	model.Model

	ID               int64            `json:"id"`
	TeamID           int64            `json:"team_id"`
	FarmID           int64            `json:"farm_id"`
	Name             string           `json:"name"`
	UnitType         string           `json:"unit_type"`
	Size             *numeric.Decimal `json:"size"`
	SizeUnit         *string          `json:"size_unit"`
	Capacity         *string          `json:"capacity"`
	Status           string           `json:"status" db:",default"`
	GPSCoordinates   *string          `json:"gps_coordinates" db:"gps_coordinates"`
	WaterSource      *string          `json:"water_source"`
	HousingSystem    *string          `json:"housing_system"`
	SuitabilityNotes *string          `json:"suitability_notes"`
	HistoryNotes     *string          `json:"history_notes"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`

	Team             *Team             `json:"team,omitzero" model:"belongs_to"`
	Farm             *Farm             `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycles []ProductionCycle `json:"production_cycles,omitzero" model:"belongs_to_many,table=production_cycle_production_unit,parent_column=production_unit_id,related_column=production_cycle_id"`
	FarmActivities   []FarmActivity    `json:"farm_activities,omitzero" model:"has_many"`
	FarmTasks        []FarmTask        `json:"farm_tasks,omitzero" model:"has_many"`
	HarvestRecords   []HarvestRecord   `json:"harvest_records,omitzero" model:"has_many"`
	ProductionLogs   []ProductionLog   `json:"production_logs,omitzero" model:"has_many"`
	HealthEvents     []HealthEvent     `json:"health_events,omitzero" model:"has_many"`
}
