package investors

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/services"
	"app/support"
)

// StatementSummary holds an eligible published AI summary attached to an investor statement.
type StatementSummary struct {
	ID          int64
	FinalText   string
	PublishedAt *time.Time
}

// ResolveStatementSummary is an optional hook wired by Wave 4 to override statement AI summary eligibility.
var ResolveStatementSummary func(ctx context.Context, agreement models.InvestorAgreement, start, end string, summaryID *int64) (*StatementSummary, error)

// SummaryTextHash computes the SHA-256 hex digest of an AI summary's final text.
func SummaryTextHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// FindEligibleStatementSummary returns the newest published investor_progress summary matching the
// agreement scope and reporting window (mirrors App\Actions\AiSummaries\InvestorSummaryEligibility::forStatement).
func FindEligibleStatementSummary(ctx context.Context, agreement models.InvestorAgreement, start, end string, summaryID *int64) (*StatementSummary, error) {
	if ResolveStatementSummary != nil {
		return ResolveStatementSummary(ctx, agreement, start, end, summaryID)
	}

	query := model.Query[models.AiSummary]().
		WhereEq("team_id", agreement.TeamID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("type", "investor_progress").
		WhereEq("status", "published").
		WhereNotNull("final_text").
		WhereNotNull("published_at")

	if summaryID != nil {
		query = query.WhereEq("id", *summaryID)
	}

	candidates, err := query.OrderByDesc("published_at").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	for _, candidate := range candidates {
		current, err := IsSummaryCurrent(ctx, candidate, agreement)
		if err != nil {
			return nil, err
		}
		if !current {
			continue
		}
		if candidate.SourceSnapshot == nil {
			continue
		}
		inRange := true
		for _, src := range candidate.SourceSnapshot.V {
			d, _ := src["date"].(string)
			if d < start || d > end {
				inRange = false
				break
			}
		}
		if !inRange {
			continue
		}
		text := ""
		if candidate.FinalText != nil {
			text = *candidate.FinalText
		}
		return &StatementSummary{
			ID:          candidate.ID,
			FinalText:   text,
			PublishedAt: cloneTimePtr(candidate.PublishedAt),
		}, nil
	}

	return nil, nil
}

// IsSummaryCurrent verifies an investor_progress AI summary still matches its underlying farm activities.
func IsSummaryCurrent(ctx context.Context, summary models.AiSummary, agreement models.InvestorAgreement) (bool, error) {
	status := enums.InvestorAgreementStatus(agreement.Status)
	if summary.Type != "investor_progress" ||
		summary.TeamID != agreement.TeamID ||
		summary.InvestorAgreementID == nil || *summary.InvestorAgreementID != agreement.ID ||
		(status != enums.InvestorAgreementStatusActive && status != enums.InvestorAgreementStatusCompleted) {
		return false, nil
	}

	if summary.GenerationContext == nil || !matchesGenerationContext(summary.GenerationContext.V, agreement) {
		return false, nil
	}

	if summary.SourceSnapshot == nil || len(summary.SourceSnapshot.V) == 0 {
		return false, nil
	}

	seen := make(map[int64]bool, len(summary.SourceSnapshot.V))
	ids := make([]int64, 0, len(summary.SourceSnapshot.V))
	for _, rec := range summary.SourceSnapshot.V {
		id, ok := jsonInt64(rec["id"])
		if !ok || seen[id] {
			return false, nil
		}
		seen[id] = true
		ids = append(ids, id)
	}

	actQuery := model.Query[models.FarmActivity]().
		WhereEq("team_id", agreement.TeamID).
		WhereEq("farm_id", agreement.FarmID).
		WhereNotNull("investor_safe_summary").
		WhereIn("id", ids)
	if agreement.ProductionCycleID != nil {
		actQuery = actQuery.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
	}
	activities, err := actQuery.Get(ctx)
	if err != nil {
		return false, err
	}

	byID := make(map[int64]models.FarmActivity, len(activities))
	for _, act := range activities {
		byID[act.ID] = act
	}

	for _, rec := range summary.SourceSnapshot.V {
		id, _ := jsonInt64(rec["id"])
		act, ok := byID[id]
		if !ok {
			return false, nil
		}
		safeSummary := ""
		if act.InvestorSafeSummary != nil {
			safeSummary = *act.InvestorSafeSummary
		}
		if rec["date"] != act.ActivityDate.String() ||
			rec["type"] != act.ActivityType ||
			rec["status"] != act.Status ||
			rec["summary"] != safeSummary {
			return false, nil
		}
	}

	return true, nil
}

func matchesGenerationContext(ctxMap map[string]any, agreement models.InvestorAgreement) bool {
	if ctxMap == nil || len(ctxMap) != 4 {
		return false
	}
	teamID, ok1 := jsonInt64(ctxMap["team_id"])
	investorID, ok2 := jsonInt64(ctxMap["investor_id"])
	farmID, ok3 := jsonInt64(ctxMap["farm_id"])
	if !ok1 || !ok2 || !ok3 {
		return false
	}
	if teamID != agreement.TeamID || investorID != agreement.InvestorID || farmID != agreement.FarmID {
		return false
	}
	rawCycle, exists := ctxMap["production_cycle_id"]
	if !exists {
		return false
	}
	if agreement.ProductionCycleID == nil {
		return rawCycle == nil
	}
	cycleID, ok4 := jsonInt64(rawCycle)
	return ok4 && cycleID == *agreement.ProductionCycleID
}

func jsonInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		if n != float64(int64(n)) {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}

// BuildStatementData mirrors App\Actions\Investors\BuildInvestorStatement.
func BuildStatementData(
	ctx context.Context,
	agreement models.InvestorAgreement,
	start, end string,
	summary *string,
) (services.InvestorStatementData, error) {
	startDate, err := date.Parse(start)
	if err != nil {
		return services.InvestorStatementData{}, err
	}
	endDate, err := date.Parse(end)
	if err != nil {
		return services.InvestorStatementData{}, err
	}
	until := endDate.AddDays(1).String()

	if err := model.Load(ctx, &agreement, "farm", "production_cycle"); err != nil {
		return services.InvestorStatementData{}, err
	}

	applyScope := func(q *db.Query) *db.Query {
		q = q.WhereEq("investor_agreement_id", agreement.ID).
			WhereEq("team_id", agreement.TeamID).
			WhereEq("farm_id", agreement.FarmID).
			WhereEq("investor_visibility_status", enums.InvestorVisibilityStatusApproved.String())
		if agreement.ProductionCycleID != nil {
			q = q.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
		}
		return q
	}

	openReleased, err := applyScope(db.Table("funding_phases")).
		WhereEq("currency", agreement.Currency).
		Where("released_on", "<", startDate.String()).
		Sum[int64](ctx, "externally_released_amount_minor")
	if err != nil {
		return services.InvestorStatementData{}, err
	}

	openSpent, err := applyScope(db.Table("expenses")).
		WhereEq("currency", agreement.Currency).
		Where("incurred_on", "<", startDate.String()).
		Sum[int64](ctx, "amount_minor")
	if err != nil {
		return services.InvestorStatementData{}, err
	}
	opening := openReleased - openSpent

	released, err := applyScope(db.Table("funding_phases")).
		WhereEq("currency", agreement.Currency).
		Where("released_on", ">=", startDate.String()).
		Where("released_on", "<", until).
		Sum[int64](ctx, "externally_released_amount_minor")
	if err != nil {
		return services.InvestorStatementData{}, err
	}

	expQuery := model.Query[models.Expense]().
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("team_id", agreement.TeamID).
		WhereEq("farm_id", agreement.FarmID).
		WhereEq("investor_visibility_status", enums.InvestorVisibilityStatusApproved.String()).
		WhereEq("currency", agreement.Currency).
		Where("incurred_on", ">=", startDate.String()).
		Where("incurred_on", "<", until)
	if agreement.ProductionCycleID != nil {
		expQuery = expQuery.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
	}
	periodExpenses, err := expQuery.Get(ctx)
	if err != nil {
		return services.InvestorStatementData{}, err
	}

	var spent int64
	expenseIDs := make([]string, 0, len(periodExpenses))
	for _, exp := range periodExpenses {
		spent += exp.AmountMinor
		expenseIDs = append(expenseIDs, fmt.Sprintf("%d", exp.ID))
	}

	receiptsCount := 0
	if len(expenseIDs) > 0 {
		receiptsCount, err = db.Table("media").
			WhereEq("owner_type", model.MorphName[models.Expense]()).
			WhereEq("collection_name", models.ExpenseReceiptsCollection).
			WhereIn("owner_id", expenseIDs).
			Count(ctx)
		if err != nil {
			return services.InvestorStatementData{}, err
		}
	}

	netSales, err := applyScope(db.Table("sale_records")).
		WhereEq("currency", agreement.Currency).
		Where("sold_on", ">=", startDate.String()).
		Where("sold_on", "<", until).
		Sum[int64](ctx, "net_amount_minor")
	if err != nil {
		return services.InvestorStatementData{}, err
	}

	capitalRecovered, err := applyScope(db.Table("distribution_records")).
		WhereEq("currency", agreement.Currency).
		Where("calculated_at", ">=", startDate.String()).
		Where("calculated_at", "<", until).
		Sum[int64](ctx, "capital_recovered_minor")
	if err != nil {
		return services.InvestorStatementData{}, err
	}

	investorShare, err := applyScope(db.Table("distribution_records")).
		WhereEq("currency", agreement.Currency).
		Where("calculated_at", ">=", startDate.String()).
		Where("calculated_at", "<", until).
		Sum[int64](ctx, "investor_share_minor")
	if err != nil {
		return services.InvestorStatementData{}, err
	}

	harvestQuery := model.Query[models.HarvestRecord]().
		With("commodity").
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("team_id", agreement.TeamID).
		WhereEq("farm_id", agreement.FarmID).
		WhereEq("investor_visibility_status", enums.InvestorVisibilityStatusApproved.String()).
		Where("harvested_on", ">=", startDate.String()).
		Where("harvested_on", "<", until).
		OrderBy("harvested_on").OrderBy("id")
	if agreement.ProductionCycleID != nil {
		harvestQuery = harvestQuery.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
	}
	harvestRecords, err := harvestQuery.Get(ctx)
	if err != nil {
		return services.InvestorStatementData{}, err
	}

	harvests := make([]services.InvestorStatementHarvest, 0, len(harvestRecords))
	for _, h := range harvestRecords {
		commodityName := ""
		if h.Commodity != nil {
			commodityName = h.Commodity.Name
		}
		harvests = append(harvests, services.InvestorStatementHarvest{
			HarvestedOn:   h.HarvestedOn.String(),
			CommodityName: commodityName,
			Quantity:      h.Quantity.String(),
			QuantityUnit:  h.QuantityUnit,
		})
	}

	var rawSummary string
	if summary != nil {
		rawSummary = *summary
	}
	renderedSummary, err := services.RenderSummaryMarkdown(rawSummary)
	if err != nil {
		return services.InvestorStatementData{}, err
	}

	farmName := ""
	if agreement.Farm != nil {
		farmName = agreement.Farm.Name
	}
	var cycleName *string
	if agreement.ProductionCycle != nil {
		name := agreement.ProductionCycle.Name
		cycleName = &name
	}
	recoveryLabel := enums.CapitalRecoveryRule(agreement.CapitalRecoveryRule).Label()

	return services.InvestorStatementData{
		AgreementTitle:                agreement.Title,
		FarmName:                      farmName,
		ProductionCycleName:           cycleName,
		Start:                         startDate.String(),
		End:                           endDate.String(),
		InvestorProfitSharePercentage: fmt.Sprintf("%d", agreement.InvestorProfitSharePercentage),
		FarmProfitSharePercentage:     fmt.Sprintf("%d", agreement.FarmProfitSharePercentage),
		CapitalRecoveryRuleLabel:      recoveryLabel,
		Currency:                      agreement.Currency,
		Amounts: []services.InvestorStatementAmount{
			{Label: "Opening funding balance", Amount: support.ToDecimal(opening)},
			{Label: "Funds released", Amount: support.ToDecimal(released)},
			{Label: "Approved spend", Amount: support.ToDecimal(spent)},
			{Label: "Closing funding balance", Amount: support.ToDecimal(opening + released - spent)},
			{Label: "Net sales", Amount: support.ToDecimal(netSales)},
			{Label: "Capital recovered", Amount: support.ToDecimal(capitalRecovered)},
			{Label: "Investor profit share", Amount: support.ToDecimal(investorShare)},
		},
		Receipts:    receiptsCount,
		Harvests:    harvests,
		SummaryHTML: renderedSummary,
		GeneratedAt: date.Now(ctx).UTC().Format(time.RFC3339),
	}, nil
}

// RenderStatementHTML renders the investor statement HTML using services.RenderInvestorStatementHTML.
func RenderStatementHTML(ctx context.Context, agreement models.InvestorAgreement, start, end string, summary *string) (string, error) {
	data, err := BuildStatementData(ctx, agreement, start, end, summary)
	if err != nil {
		return "", err
	}
	return services.RenderInvestorStatementHTML(data)
}
