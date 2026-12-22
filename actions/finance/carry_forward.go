package finance

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/support"
)

// FundingPhaseCarryForward tracks cumulative carry-forward balances across a phase.
type FundingPhaseCarryForward struct {
	PhaseID           int64  `json:"phaseId"`
	PhaseName         string `json:"phaseName"`
	OpeningMinor      int64  `json:"openingMinor"`
	ReleasedMinor     int64  `json:"releasedMinor"`
	SpentMinor        int64  `json:"spentMinor"`
	CarryForwardMinor int64  `json:"carryForwardMinor"`
	Opening           string `json:"opening"`
	Released          string `json:"released"`
	Spent             string `json:"spent"`
	CarryForward      string `json:"carryForward"`
}

// CarryForwardBalance holds team/farm/cycle release, spend, and carry-forward totals.
type CarryForwardBalance struct {
	ReleasedMinor     int64                      `json:"releasedMinor"`
	SpentMinor        int64                      `json:"spentMinor"`
	CarryForwardMinor int64                      `json:"carryForwardMinor"`
	Released          string                     `json:"released"`
	Spent             string                     `json:"spent"`
	CarryForward      string                     `json:"carryForward"`
	Phases            []FundingPhaseCarryForward `json:"phases"`
}

type phaseSpentTotal struct {
	FundingPhaseID int64 `db:"funding_phase_id"`
	SpentMinor     int64 `db:"spent_minor"`
}

// CalculateCarryForwardBalance mirrors App\Actions\Finance\CalculateCarryForwardBalance.
func CalculateCarryForwardBalance(ctx context.Context, team models.Team, farmID *int64, cycleID *int64) (CarryForwardBalance, error) {
	currency, err := ResolveTeamFinanceCurrency(ctx, team)
	if err != nil {
		return CarryForwardBalance{}, err
	}

	query := model.Query[models.FundingPhase]().
		WhereEq("team_id", team.ID).
		WhereEq("currency", currency)
	if farmID != nil {
		query = query.WhereEq("farm_id", *farmID)
	}
	if cycleID != nil {
		query = query.WhereEq("production_cycle_id", *cycleID)
	}

	phases, err := query.OrderBy("expected_on").OrderBy("id").Get(ctx)
	if err != nil {
		return CarryForwardBalance{}, err
	}

	spentByPhase := make(map[int64]int64, len(phases))
	if len(phases) > 0 {
		phaseIDs := make([]int64, len(phases))
		for i, p := range phases {
			phaseIDs[i] = p.ID
		}

		var rows []phaseSpentTotal
		err := db.Table("expenses").
			Select("funding_phase_id").
			SelectRaw("COALESCE(SUM(amount_minor), 0) AS spent_minor").
			Where("team_id", "=", team.ID).
			Where("currency", "=", currency).
			WhereIn("status", enums.ExpenseStatusSpendableValues()).
			WhereIn("funding_phase_id", phaseIDs).
			GroupBy("funding_phase_id").
			GetInto(ctx, &rows)
		if err != nil {
			return CarryForwardBalance{}, err
		}
		for _, row := range rows {
			spentByPhase[row.FundingPhaseID] = row.SpentMinor
		}
	}

	var carryForwardMinor int64
	var totalReleasedMinor int64
	var totalSpentMinor int64

	items := make([]FundingPhaseCarryForward, 0, len(phases))
	for _, phase := range phases {
		phaseReleased := phase.ExternallyReleasedAmountMinor
		phaseSpent := spentByPhase[phase.ID]
		opening := carryForwardMinor

		totalReleasedMinor += phaseReleased
		totalSpentMinor += phaseSpent
		carryForwardMinor += phaseReleased - phaseSpent

		items = append(items, FundingPhaseCarryForward{
			PhaseID:           phase.ID,
			PhaseName:         phase.Name,
			OpeningMinor:      opening,
			ReleasedMinor:     phaseReleased,
			SpentMinor:        phaseSpent,
			CarryForwardMinor: carryForwardMinor,
			Opening:           support.ToDecimal(opening),
			Released:          support.ToDecimal(phaseReleased),
			Spent:             support.ToDecimal(phaseSpent),
			CarryForward:      support.ToDecimal(carryForwardMinor),
		})
	}

	return CarryForwardBalance{
		ReleasedMinor:     totalReleasedMinor,
		SpentMinor:        totalSpentMinor,
		CarryForwardMinor: carryForwardMinor,
		Released:          support.ToDecimal(totalReleasedMinor),
		Spent:             support.ToDecimal(totalSpentMinor),
		CarryForward:      support.ToDecimal(carryForwardMinor),
		Phases:            items,
	}, nil
}
