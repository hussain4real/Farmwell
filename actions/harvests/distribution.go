package harvests

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/actions/investors"
	"app/enums"
	"app/models"
	"app/support"
)

// DistributionCalculation holds integer minor-unit results of capital-first recovery calculation.
type DistributionCalculation struct {
	SaleGrossAmountMinor          int64
	SaleNetAmountMinor            int64
	PreviousCapitalRecoveredMinor int64
	CapitalRecoveredMinor         int64
	UnrecoveredCapitalMinor       int64
	GrossProfitMinor              int64
	NetProfitMinor                int64
	InvestorProfitSharePercentage int64
	FarmProfitSharePercentage     int64
	InvestorShareMinor            int64
	FarmShareMinor                int64
	Currency                      string
}

// CalculateCapitalRecoveryDistribution mirrors App\Actions\Harvests\CalculateCapitalRecoveryDistribution.
func CalculateCapitalRecoveryDistribution(
	ctx context.Context,
	agreement models.InvestorAgreement,
	sale models.SaleRecord,
) (DistributionCalculation, error) {
	agrCurr, err := support.NormalizeCurrency(agreement.Currency, "NGN")
	if err != nil {
		return DistributionCalculation{}, err
	}
	saleCurr, err := support.NormalizeCurrency(sale.Currency, "NGN")
	if err != nil {
		return DistributionCalculation{}, err
	}
	if agrCurr != saleCurr {
		return DistributionCalculation{}, fmt.Errorf("the sale currency must match the investor agreement currency")
	}

	previousRecovered, err := db.Table("distribution_records").
		WhereEq("investor_agreement_id", agreement.ID).
		Where("sale_record_id", "!=", sale.ID).
		Sum[int64](ctx, "capital_recovered_minor")
	if err != nil {
		return DistributionCalculation{}, err
	}

	remainingCapital := max(int64(0), agreement.AmountFundedMinor-previousRecovered)
	capitalRecovered := min(remainingCapital, sale.NetAmountMinor)
	unrecoveredCapital := max(int64(0), remainingCapital-capitalRecovered)
	grossProfit := max(int64(0), sale.GrossAmountMinor-capitalRecovered)
	netProfit := max(int64(0), sale.NetAmountMinor-capitalRecovered)
	investorShare := (netProfit * agreement.InvestorProfitSharePercentage) / 100
	farmShare := netProfit - investorShare

	return DistributionCalculation{
		SaleGrossAmountMinor:          sale.GrossAmountMinor,
		SaleNetAmountMinor:            sale.NetAmountMinor,
		PreviousCapitalRecoveredMinor: previousRecovered,
		CapitalRecoveredMinor:         capitalRecovered,
		UnrecoveredCapitalMinor:       unrecoveredCapital,
		GrossProfitMinor:              grossProfit,
		NetProfitMinor:                netProfit,
		InvestorProfitSharePercentage: agreement.InvestorProfitSharePercentage,
		FarmProfitSharePercentage:     agreement.FarmProfitSharePercentage,
		InvestorShareMinor:            investorShare,
		FarmShareMinor:                farmShare,
		Currency:                      sale.Currency,
	}, nil
}

// RecalculateDistribution mirrors App\Actions\Harvests\RecalculateDistribution.
func RecalculateDistribution(
	ctx context.Context,
	team models.Team,
	sale models.SaleRecord,
	actor models.User,
) (*models.DistributionRecord, error) {
	if sale.InvestorAgreementID == nil {
		return nil, nil
	}

	var result *models.DistributionRecord
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		lockedAgreement, err := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereEq("id", *sale.InvestorAgreementID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return ErrNotFound
			}
			return err
		}

		harvest, err := model.Query[models.HarvestRecord]().
			WhereEq("team_id", team.ID).
			WhereEq("id", sale.HarvestRecordID).
			First(txCtx)
		if err != nil {
			return err
		}

		farm, err := model.Query[models.Farm]().
			WhereEq("team_id", team.ID).
			WhereEq("id", sale.FarmID).
			First(txCtx)
		if err != nil {
			return err
		}

		calc, err := CalculateCapitalRecoveryDistribution(txCtx, lockedAgreement, sale)
		if err != nil {
			return err
		}

		status := enums.DistributionStatusPendingAcknowledgement
		if harvest.Status == enums.HarvestRecordStatusLoss.String() && calc.UnrecoveredCapitalMinor > 0 {
			status = enums.DistributionStatusLossRecorded
		}

		now := date.Now(txCtx).UTC()
		dist, _, err := model.UpdateOrCreate[models.DistributionRecord](
			txCtx,
			db.Values{
				"investor_agreement_id": lockedAgreement.ID,
				"sale_record_id":        sale.ID,
			},
			db.Values{
				"team_id":                          team.ID,
				"farm_id":                          sale.FarmID,
				"production_cycle_id":              sale.ProductionCycleID,
				"sale_gross_amount_minor":          calc.SaleGrossAmountMinor,
				"sale_net_amount_minor":            calc.SaleNetAmountMinor,
				"previous_capital_recovered_minor": calc.PreviousCapitalRecoveredMinor,
				"capital_recovered_minor":          calc.CapitalRecoveredMinor,
				"unrecovered_capital_minor":        calc.UnrecoveredCapitalMinor,
				"gross_profit_minor":               calc.GrossProfitMinor,
				"net_profit_minor":                 calc.NetProfitMinor,
				"investor_profit_share_percentage": calc.InvestorProfitSharePercentage,
				"farm_profit_share_percentage":     calc.FarmProfitSharePercentage,
				"investor_share_minor":             calc.InvestorShareMinor,
				"farm_share_minor":                 calc.FarmShareMinor,
				"currency":                         calc.Currency,
				"status":                           status.String(),
				"investor_visibility_status":       enums.InvestorVisibilityStatusPendingApproval.String(),
				"calculated_at":                    now,
			},
		)
		if err != nil {
			return err
		}

		farmType := farm.FarmType
		allocationMinor := dist.CapitalRecoveredMinor + dist.InvestorShareMinor
		requirement, err := investors.DetermineApprovalRequirement(txCtx, investors.ApprovalRequirementInput{
			Team:        team,
			Agreement:   &lockedAgreement,
			RequestType: enums.ApprovalRequestTypeDistributionAcknowledgement,
			AmountMinor: allocationMinor,
			FarmType:    &farmType,
		})
		if err != nil {
			return err
		}

		var ruleID *int64
		if requirement.Rule != nil {
			id := requirement.Rule.ID
			ruleID = &id
		}
		comment := requirement.Reason
		actorCopy := actor
		approvalReq, err := investors.CreateApprovalRequest(txCtx, investors.CreateApprovalRequestInput{
			Team:                 team,
			Agreement:            lockedAgreement,
			Actor:                &actorCopy,
			SubjectType:          model.MorphName[models.DistributionRecord](),
			SubjectID:            dist.ID,
			FarmID:               &dist.FarmID,
			ProductionCycleID:    dist.ProductionCycleID,
			RequestType:          enums.ApprovalRequestTypeDistributionAcknowledgement,
			TriggerType:          requirement.TriggerType,
			RequestedAmountMinor: allocationMinor,
			Currency:             dist.Currency,
			RuleID:               ruleID,
			ThresholdAmountMinor: requirement.ThresholdAmountMinor,
			Comment:              &comment,
		})
		if err != nil {
			return err
		}

		if err := model.Update(txCtx, &dist, db.Values{
			"approval_request_id": approvalReq.ID,
		}); err != nil {
			return err
		}
		approvalID := approvalReq.ID
		dist.ApprovalRequestID = &approvalID

		teamID := team.ID
		actorID := actor.ID
		subjType, subjID := audit.SubjectRef(model.MorphName[models.DistributionRecord](), dist.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "distribution.calculated",
			SubjectType: subjType,
			SubjectID:   subjID,
			NewValues: map[string]any{
				"sale_record_id":            sale.ID,
				"investor_agreement_id":     lockedAgreement.ID,
				"capital_recovered_minor":   dist.CapitalRecoveredMinor,
				"unrecovered_capital_minor": dist.UnrecoveredCapitalMinor,
				"net_profit_minor":          dist.NetProfitMinor,
				"investor_share_minor":      dist.InvestorShareMinor,
				"farm_share_minor":          dist.FarmShareMinor,
				"status":                    dist.Status,
			},
		}); err != nil {
			return err
		}

		distCopy := dist
		result = &distCopy
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}
