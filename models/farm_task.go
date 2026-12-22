package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

type FarmTask struct {
	model.Model

	ID                int64      `json:"id"`
	TeamID            int64      `json:"team_id"`
	FarmID            int64      `json:"farm_id"`
	ProductionUnitID  *int64     `json:"production_unit_id"`
	ProductionCycleID *int64     `json:"production_cycle_id"`
	AssignedToID      *int64     `json:"assigned_to_id"`
	CreatedByID       *int64     `json:"created_by_id"`
	CompletedByID     *int64     `json:"completed_by_id"`
	Title             string     `json:"title"`
	ActivityType      *string    `json:"activity_type"`
	Description       *string    `json:"description"`
	PlannedFor        *date.Date `json:"planned_for"`
	DueOn             date.Date  `json:"due_on"`
	ReminderAt        *time.Time `json:"reminder_at"`
	ReminderSentAt    *time.Time `json:"reminder_sent_at"`
	Status            string     `json:"status" db:",default"`
	StatusReason      *string    `json:"status_reason"`
	CompletedAt       *time.Time `json:"completed_at"`
	InvestorVisible   bool       `json:"investor_visible" db:",default"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`

	Team            *Team            `json:"team,omitzero" model:"belongs_to"`
	Farm            *Farm            `json:"farm,omitzero" model:"belongs_to"`
	ProductionUnit  *ProductionUnit  `json:"production_unit,omitzero" model:"belongs_to"`
	ProductionCycle *ProductionCycle `json:"production_cycle,omitzero" model:"belongs_to"`
	AssignedTo      *User            `json:"assigned_to,omitzero" model:"belongs_to"`
	CreatedBy       *User            `json:"created_by,omitzero" model:"belongs_to"`
	CompletedBy     *User            `json:"completed_by,omitzero" model:"belongs_to"`
}

func (*FarmTask) investorCommentSubject() {}
