package models

import (
	"time"

	"github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

const ProductionLogEvidenceCollection = "production_log_evidence"

type ProductionLog struct {
	model.Model

	ID                   int64                    `json:"id"`
	TeamID               int64                    `json:"team_id"`
	FarmID               int64                    `json:"farm_id"`
	ProductionCycleID    *int64                   `json:"production_cycle_id"`
	ProductionUnitID     *int64                   `json:"production_unit_id"`
	RecordedByID         *int64                   `json:"recorded_by_id"`
	InventoryItemID      *int64                   `json:"inventory_item_id"`
	LogDate              date.Date                `json:"log_date"`
	Domain               string                   `json:"domain"`
	MortalityCount       int64                    `json:"mortality_count" db:",default"`
	CullCount            int64                    `json:"cull_count" db:",default"`
	GradedOutCount       int64                    `json:"graded_out_count" db:",default"`
	FeedUsedKg           *numeric.Decimal         `json:"feed_used_kg"`
	FeedType             *string                  `json:"feed_type"`
	FeedPelletSizeMm     *string                  `json:"feed_pellet_size_mm" db:"feed_pellet_size_mm"`
	WaterUsedLiters      *numeric.Decimal         `json:"water_used_liters"`
	AverageWeightG       *numeric.Decimal         `json:"average_weight_g" db:"average_weight_g"`
	SampleSize           *int64                   `json:"sample_size"`
	EggsCollected        *int64                   `json:"eggs_collected"`
	EggsDamaged          *int64                   `json:"eggs_damaged"`
	WaterPH              *numeric.Decimal         `json:"water_ph" db:"water_ph"`
	WaterTempC           *numeric.Decimal         `json:"water_temp_c" db:"water_temp_c"`
	DissolvedOxygenMgL   *numeric.Decimal         `json:"dissolved_oxygen_mg_l" db:"dissolved_oxygen_mg_l"`
	AmmoniaMgL           *numeric.Decimal         `json:"ammonia_mg_l" db:"ammonia_mg_l"`
	WaterExchanged       bool                     `json:"water_exchanged" db:",default"`
	GrowthStage          *string                  `json:"growth_stage"`
	RainfallMm           *numeric.Decimal         `json:"rainfall_mm" db:"rainfall_mm"`
	IrrigationApplied    bool                     `json:"irrigation_applied" db:",default"`
	PestPressure         *string                  `json:"pest_pressure"`
	DiseaseObserved      *string                  `json:"disease_observed"`
	InputAppliedName     *string                  `json:"input_applied_name"`
	InputAppliedQuantity *numeric.Decimal         `json:"input_applied_quantity"`
	InputAppliedUnit     *string                  `json:"input_applied_unit"`
	WeatherNotes         *string                  `json:"weather_notes"`
	Notes                *string                  `json:"notes"`
	Metrics              *db.JSON[map[string]any] `json:"metrics"`
	CreatedAt            time.Time                `json:"created_at"`
	UpdatedAt            time.Time                `json:"updated_at"`

	Team            *Team                `json:"team,omitzero" model:"belongs_to"`
	Farm            *Farm                `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle *ProductionCycle     `json:"production_cycle,omitzero" model:"belongs_to"`
	ProductionUnit  *ProductionUnit      `json:"production_unit,omitzero" model:"belongs_to"`
	RecordedBy      *User                `json:"recorded_by,omitzero" model:"belongs_to"`
	InventoryItem   *InventoryItem       `json:"inventory_item,omitzero" model:"belongs_to"`
	Media           []medialibrary.Media `json:"media,omitzero" model:"morph_many,name=owner"`
}
