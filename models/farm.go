package models

import (
	"time"

	"go.laravel.com/model"
)

type Farm struct {
	model.Model

	ID                 int64     `json:"id"`
	TeamID             int64     `json:"team_id"`
	Name               string    `json:"name"`
	FarmType           string    `json:"farm_type"`
	Location           *string   `json:"location"`
	Status             string    `json:"status" db:",default"`
	IsSample           bool      `json:"is_sample" db:",default"`
	RegistrationNumber *string   `json:"registration_number"`
	ContactName        *string   `json:"contact_name"`
	ContactPhone       *string   `json:"contact_phone"`
	Description        *string   `json:"description"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`

	Team                *Team                `json:"team,omitzero" model:"belongs_to"`
	ProductionUnits     []ProductionUnit     `json:"production_units,omitzero" model:"has_many"`
	ProductionCycles    []ProductionCycle    `json:"production_cycles,omitzero" model:"has_many"`
	FarmActivities      []FarmActivity       `json:"farm_activities,omitzero" model:"has_many"`
	FarmTasks           []FarmTask           `json:"farm_tasks,omitzero" model:"has_many"`
	Budgets             []Budget             `json:"budgets,omitzero" model:"has_many"`
	FundingPhases       []FundingPhase       `json:"funding_phases,omitzero" model:"has_many"`
	Expenses            []Expense            `json:"expenses,omitzero" model:"has_many"`
	ExternalTransfers   []ExternalTransfer   `json:"external_transfers,omitzero" model:"has_many"`
	HarvestRecords      []HarvestRecord      `json:"harvest_records,omitzero" model:"has_many"`
	SaleRecords         []SaleRecord         `json:"sale_records,omitzero" model:"has_many"`
	DistributionRecords []DistributionRecord `json:"distribution_records,omitzero" model:"has_many"`
	InvestorAgreements  []InvestorAgreement  `json:"investor_agreements,omitzero" model:"has_many"`
	ProductionLogs      []ProductionLog      `json:"production_logs,omitzero" model:"has_many"`
	InventoryItems      []InventoryItem      `json:"inventory_items,omitzero" model:"has_many"`
	HealthEvents        []HealthEvent        `json:"health_events,omitzero" model:"has_many"`
}
