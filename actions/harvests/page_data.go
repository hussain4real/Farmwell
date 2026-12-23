package harvests

import (
	"context"
	"fmt"
	"sort"
	"strconv"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/media"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// BuildDashboardPageData mirrors BuildHarvestPageData::dashboard.
func BuildDashboardPageData(ctx context.Context, team models.Team, user models.User) (map[string]any, error) {
	permissions, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}
	canViewFinance := permissions.CanViewFinance

	currency, err := resolveTeamCurrency(ctx, team)
	if err != nil {
		return nil, err
	}

	var summary map[string]any
	if canViewFinance {
		summary, err = BuildDashboardSummary(ctx, team)
	} else {
		summary, err = operationalSummary(ctx, team)
	}
	if err != nil {
		return nil, err
	}

	farms, err := model.Query[models.Farm]().
		With("production_units", "production_cycles").
		WhereEq("team_id", team.ID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	farmPayloads := make([]map[string]any, 0, len(farms))
	for _, f := range farms {
		units := make([]map[string]any, 0, len(f.ProductionUnits))
		for _, u := range f.ProductionUnits {
			units = append(units, map[string]any{"id": u.ID, "name": u.Name})
		}
		cycles := append([]models.ProductionCycle(nil), f.ProductionCycles...)
		sort.Slice(cycles, func(i, j int) bool { return cycles[i].ID > cycles[j].ID })
		cyclePayloads := make([]map[string]any, 0, len(cycles))
		for _, c := range cycles {
			cyclePayloads = append(cyclePayloads, map[string]any{"id": c.ID, "name": c.Name})
		}
		farmPayloads = append(farmPayloads, map[string]any{
			"id":               f.ID,
			"name":             f.Name,
			"productionUnits":  units,
			"productionCycles": cyclePayloads,
		})
	}

	commodities, err := model.Query[models.Commodity]().
		WhereEq("team_id", team.ID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	commPayloads := make([]map[string]any, 0, len(commodities))
	for _, c := range commodities {
		commPayloads = append(commPayloads, map[string]any{
			"id":              c.ID,
			"name":            c.Name,
			"measurementUnit": c.MeasurementUnit,
		})
	}

	agreementPayloads := []map[string]any{}
	if canViewFinance {
		agreements, err := model.Query[models.InvestorAgreement]().
			With("investor").
			WhereEq("team_id", team.ID).
			WhereIn("status", []string{
				enums.InvestorAgreementStatusDraft.String(),
				enums.InvestorAgreementStatusActive.String(),
				enums.InvestorAgreementStatusCompleted.String(),
			}).
			OrderByDesc("created_at").OrderByDesc("id").
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, a := range agreements {
			invName := ""
			if a.Investor != nil {
				invName = a.Investor.Name
			}
			agreementPayloads = append(agreementPayloads, map[string]any{
				"id":                            a.ID,
				"title":                         a.Title,
				"investorName":                  invName,
				"farmId":                        a.FarmID,
				"productionCycleId":             a.ProductionCycleID,
				"currency":                      a.Currency,
				"amountFunded":                  support.ToDecimal(a.AmountFundedMinor),
				"investorProfitSharePercentage": a.InvestorProfitSharePercentage,
				"farmProfitSharePercentage":     a.FarmProfitSharePercentage,
			})
		}
	}

	harvestPayloads, err := loadHarvestPayloads(ctx, team, canViewFinance)
	if err != nil {
		return nil, err
	}

	salePayloads := []map[string]any{}
	distPayloads := []map[string]any{}
	if canViewFinance {
		salePayloads, err = loadSalePayloads(ctx, team)
		if err != nil {
			return nil, err
		}
		distPayloads, err = loadDistributionPayloads(ctx, team)
		if err != nil {
			return nil, err
		}
	}

	withdrawals, err := loadActiveWithdrawals(ctx, team)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"permissions":         permissions,
		"currency":            currency,
		"summary":             summary,
		"farms":               farmPayloads,
		"commodities":         commPayloads,
		"investorAgreements":  agreementPayloads,
		"harvestRecords":      harvestPayloads,
		"saleRecords":         salePayloads,
		"distributionRecords": distPayloads,
		"activeWithdrawals":   withdrawals,
		"options": map[string]any{
			"harvestStages":              enums.HarvestStageOptions(),
			"harvestStatuses":            enums.HarvestRecordStatusOptions(),
			"salePaymentStatuses":        enums.SalePaymentStatusOptions(),
			"distributionStatuses":       enums.DistributionStatusOptions(),
			"investorVisibilityStatuses": enums.InvestorVisibilityStatusOptions(),
		},
	}, nil
}

// BuildDashboardSummary mirrors BuildHarvestPageData::dashboardSummary.
func BuildDashboardSummary(ctx context.Context, team models.Team) (map[string]any, error) {
	currency, err := resolveTeamCurrency(ctx, team)
	if err != nil {
		return nil, err
	}

	harvestCount, err := db.Table("harvest_records").WhereEq("team_id", team.ID).Count(ctx)
	if err != nil {
		return nil, err
	}
	saleCount, err := db.Table("sale_records").WhereEq("team_id", team.ID).Count(ctx)
	if err != nil {
		return nil, err
	}
	distCount, err := db.Table("distribution_records").WhereEq("team_id", team.ID).Count(ctx)
	if err != nil {
		return nil, err
	}

	saleNetMinor, err := db.Table("sale_records").
		WhereEq("team_id", team.ID).
		WhereEq("currency", currency).
		Sum[int64](ctx, "net_amount_minor")
	if err != nil {
		return nil, err
	}
	capitalRecoveredMinor, err := db.Table("distribution_records").
		WhereEq("team_id", team.ID).
		WhereEq("currency", currency).
		Sum[int64](ctx, "capital_recovered_minor")
	if err != nil {
		return nil, err
	}
	investorShareMinor, err := db.Table("distribution_records").
		WhereEq("team_id", team.ID).
		WhereEq("currency", currency).
		Sum[int64](ctx, "investor_share_minor")
	if err != nil {
		return nil, err
	}
	farmShareMinor, err := db.Table("distribution_records").
		WhereEq("team_id", team.ID).
		WhereEq("currency", currency).
		Sum[int64](ctx, "farm_share_minor")
	if err != nil {
		return nil, err
	}

	agreements, err := model.Query[models.InvestorAgreement]().
		WhereEq("team_id", team.ID).
		WhereEq("currency", currency).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	recoveredByAgr := make(map[int64]int64, len(agreements))
	if len(agreements) > 0 {
		dists, err := model.Query[models.DistributionRecord]().
			WhereEq("team_id", team.ID).
			WhereEq("currency", currency).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range dists {
			recoveredByAgr[d.InvestorAgreementID] += d.CapitalRecoveredMinor
		}
	}

	var unrecoveredMinor int64
	for _, a := range agreements {
		unrecoveredMinor += max(int64(0), a.AmountFundedMinor-recoveredByAgr[a.ID])
	}

	return map[string]any{
		"currency":                currency,
		"harvestRecords":          harvestCount,
		"saleRecords":             saleCount,
		"distributionRecords":     distCount,
		"saleNetMinor":            saleNetMinor,
		"capitalRecoveredMinor":   capitalRecoveredMinor,
		"unrecoveredCapitalMinor": unrecoveredMinor,
		"investorShareMinor":      investorShareMinor,
		"farmShareMinor":          farmShareMinor,
		"saleNet":                 support.ToDecimal(saleNetMinor),
		"capitalRecovered":        support.ToDecimal(capitalRecoveredMinor),
		"unrecoveredCapital":      support.ToDecimal(unrecoveredMinor),
		"investorShare":           support.ToDecimal(investorShareMinor),
		"farmShare":               support.ToDecimal(farmShareMinor),
	}, nil
}

func operationalSummary(ctx context.Context, team models.Team) (map[string]any, error) {
	harvestCount, err := db.Table("harvest_records").WhereEq("team_id", team.ID).Count(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"harvestRecords":          harvestCount,
		"saleRecords":             nil,
		"distributionRecords":     nil,
		"saleNetMinor":            nil,
		"capitalRecoveredMinor":   nil,
		"unrecoveredCapitalMinor": nil,
		"investorShareMinor":      nil,
		"farmShareMinor":          nil,
		"saleNet":                 nil,
		"capitalRecovered":        nil,
		"unrecoveredCapital":      nil,
		"investorShare":           nil,
		"farmShare":               nil,
	}, nil
}

func loadHarvestPayloads(ctx context.Context, team models.Team, includeFinance bool) ([]map[string]any, error) {
	records, err := model.Query[models.HarvestRecord]().
		With("farm", "production_unit", "production_cycle", "commodity", "investor_agreement", "sale_records").
		WhereEq("team_id", team.ID).
		OrderByDesc("harvested_on").OrderByDesc("id").
		Limit(30).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	ownerIDs := make([]string, len(records))
	for i, h := range records {
		ownerIDs[i] = strconv.FormatInt(h.ID, 10)
	}
	mediaByOwner, err := loadMediaByOwner(ctx, model.MorphName[models.HarvestRecord](), ownerIDs)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(records))
	for _, h := range records {
		var sold float64
		for _, s := range h.SaleRecords {
			sold += s.Quantity.Float64()
		}
		remaining := max(0.0, h.Quantity.Float64()-sold)

		farmName, commName := "", ""
		if h.Farm != nil {
			farmName = h.Farm.Name
		}
		if h.Commodity != nil {
			commName = h.Commodity.Name
		}
		var unitName, cycleName, agrTitle *string
		var agrID *int64
		if h.ProductionUnit != nil {
			u := h.ProductionUnit.Name
			unitName = &u
		}
		if h.ProductionCycle != nil {
			c := h.ProductionCycle.Name
			cycleName = &c
		}
		if includeFinance {
			agrID = h.InvestorAgreementID
			if h.InvestorAgreement != nil {
				t := h.InvestorAgreement.Title
				agrTitle = &t
			}
		}

		ev := make([]map[string]any, 0)
		for _, m := range mediaByOwner[strconv.FormatInt(h.ID, 10)] {
			dlURL := middleware.TeamPath(team.Slug, "evidence/"+strconv.FormatInt(m.ID, 10))
			ev = append(ev, media.MediaPayload(m, dlURL))
		}

		out = append(out, map[string]any{
			"id":                            h.ID,
			"farmId":                        h.FarmID,
			"farmName":                      farmName,
			"productionUnitId":              h.ProductionUnitID,
			"productionUnitName":            unitName,
			"productionCycleId":             h.ProductionCycleID,
			"productionCycleName":           cycleName,
			"commodityId":                   h.CommodityID,
			"commodityName":                 commName,
			"investorAgreementId":           agrID,
			"investorAgreementTitle":        agrTitle,
			"harvestedOn":                   h.HarvestedOn.String(),
			"stage":                         h.Stage,
			"stageLabel":                    enums.HarvestStage(h.Stage).Label(),
			"sequenceNumber":                h.SequenceNumber,
			"quantity":                      h.Quantity.String(),
			"soldQuantity":                  fmt.Sprintf("%.2f", sold),
			"remainingQuantity":             fmt.Sprintf("%.2f", remaining),
			"quantityUnit":                  h.QuantityUnit,
			"qualityNotes":                  h.QualityNotes,
			"labourCostMinor":               h.LabourCostMinor,
			"labourCost":                    support.ToDecimal(h.LabourCostMinor),
			"currency":                      h.Currency,
			"status":                        h.Status,
			"statusLabel":                   enums.HarvestRecordStatus(h.Status).Label(),
			"investorVisibilityStatus":      h.InvestorVisibilityStatus,
			"investorVisibilityStatusLabel": enums.InvestorVisibilityStatus(h.InvestorVisibilityStatus).Label(),
			"notes":                         h.Notes,
			"evidence":                      ev,
		})
	}
	return out, nil
}

func loadSalePayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	sales, err := model.Query[models.SaleRecord]().
		With("farm", "production_cycle", "commodity", "investor_agreement", "distribution_record").
		WhereEq("team_id", team.ID).
		OrderByDesc("sold_on").OrderByDesc("id").
		Limit(30).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	ownerIDs := make([]string, len(sales))
	for i, s := range sales {
		ownerIDs[i] = strconv.FormatInt(s.ID, 10)
	}
	mediaByOwner, err := loadMediaByOwner(ctx, model.MorphName[models.SaleRecord](), ownerIDs)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(sales))
	for _, s := range sales {
		farmName, commName := "", ""
		if s.Farm != nil {
			farmName = s.Farm.Name
		}
		if s.Commodity != nil {
			commName = s.Commodity.Name
		}
		var cycleName, agrTitle *string
		if s.ProductionCycle != nil {
			c := s.ProductionCycle.Name
			cycleName = &c
		}
		if s.InvestorAgreement != nil {
			t := s.InvestorAgreement.Title
			agrTitle = &t
		}
		var distID *int64
		if s.DistributionRecord != nil {
			id := s.DistributionRecord.ID
			distID = &id
		}

		ev := make([]map[string]any, 0)
		for _, m := range mediaByOwner[strconv.FormatInt(s.ID, 10)] {
			dlURL := middleware.TeamPath(team.Slug, "finance/evidence/"+strconv.FormatInt(m.ID, 10))
			ev = append(ev, media.MediaPayload(m, dlURL))
		}

		out = append(out, map[string]any{
			"id":                            s.ID,
			"harvestRecordId":               s.HarvestRecordID,
			"farmId":                        s.FarmID,
			"farmName":                      farmName,
			"productionCycleId":             s.ProductionCycleID,
			"productionCycleName":           cycleName,
			"commodityId":                   s.CommodityID,
			"commodityName":                 commName,
			"investorAgreementId":           s.InvestorAgreementID,
			"investorAgreementTitle":        agrTitle,
			"soldOn":                        s.SoldOn.String(),
			"buyerName":                     s.BuyerName,
			"quantity":                      s.Quantity.String(),
			"quantityUnit":                  s.QuantityUnit,
			"unitPriceMinor":                s.UnitPriceMinor,
			"grossAmountMinor":              s.GrossAmountMinor,
			"deductionAmountMinor":          s.DeductionAmountMinor,
			"netAmountMinor":                s.NetAmountMinor,
			"unitPrice":                     support.ToDecimal(s.UnitPriceMinor),
			"grossAmount":                   support.ToDecimal(s.GrossAmountMinor),
			"deductionAmount":               support.ToDecimal(s.DeductionAmountMinor),
			"netAmount":                     support.ToDecimal(s.NetAmountMinor),
			"currency":                      s.Currency,
			"paymentStatus":                 s.PaymentStatus,
			"paymentStatusLabel":            enums.SalePaymentStatus(s.PaymentStatus).Label(),
			"reference":                     s.Reference,
			"investorVisibilityStatus":      s.InvestorVisibilityStatus,
			"investorVisibilityStatusLabel": enums.InvestorVisibilityStatus(s.InvestorVisibilityStatus).Label(),
			"notes":                         s.Notes,
			"evidence":                      ev,
			"distributionRecordId":          distID,
		})
	}
	return out, nil
}

func loadDistributionPayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	dists, err := model.Query[models.DistributionRecord]().
		With("investor_agreement.investor", "sale_record").
		WhereEq("team_id", team.ID).
		OrderByDesc("calculated_at").OrderByDesc("id").
		Limit(30).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(dists))
	for _, d := range dists {
		agrTitle, invName, buyer := "", "", ""
		if d.InvestorAgreement != nil {
			agrTitle = d.InvestorAgreement.Title
			if d.InvestorAgreement.Investor != nil {
				invName = d.InvestorAgreement.Investor.Name
			}
		}
		if d.SaleRecord != nil {
			buyer = d.SaleRecord.BuyerName
		}
		out = append(out, map[string]any{
			"id":                            d.ID,
			"investorAgreementId":           d.InvestorAgreementID,
			"investorAgreementTitle":        agrTitle,
			"investorName":                  invName,
			"saleRecordId":                  d.SaleRecordID,
			"buyerName":                     buyer,
			"saleNetAmountMinor":            d.SaleNetAmountMinor,
			"previousCapitalRecoveredMinor": d.PreviousCapitalRecoveredMinor,
			"capitalRecoveredMinor":         d.CapitalRecoveredMinor,
			"unrecoveredCapitalMinor":       d.UnrecoveredCapitalMinor,
			"netProfitMinor":                d.NetProfitMinor,
			"investorShareMinor":            d.InvestorShareMinor,
			"farmShareMinor":                d.FarmShareMinor,
			"saleNetAmount":                 support.ToDecimal(d.SaleNetAmountMinor),
			"previousCapitalRecovered":      support.ToDecimal(d.PreviousCapitalRecoveredMinor),
			"capitalRecovered":              support.ToDecimal(d.CapitalRecoveredMinor),
			"unrecoveredCapital":            support.ToDecimal(d.UnrecoveredCapitalMinor),
			"netProfit":                     support.ToDecimal(d.NetProfitMinor),
			"investorShare":                 support.ToDecimal(d.InvestorShareMinor),
			"farmShare":                     support.ToDecimal(d.FarmShareMinor),
			"investorProfitSharePercentage": d.InvestorProfitSharePercentage,
			"farmProfitSharePercentage":     d.FarmProfitSharePercentage,
			"currency":                      d.Currency,
			"status":                        d.Status,
			"statusLabel":                   enums.DistributionStatus(d.Status).Label(),
			"investorVisibilityStatus":      d.InvestorVisibilityStatus,
			"investorVisibilityStatusLabel": enums.InvestorVisibilityStatus(d.InvestorVisibilityStatus).Label(),
			"approvalRequestId":             d.ApprovalRequestID,
			"calculatedAt":                  d.CalculatedAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
		})
	}
	return out, nil
}

func loadActiveWithdrawals(ctx context.Context, team models.Team) ([]map[string]any, error) {
	events, err := model.Query[models.HealthEvent]().
		With("farm", "production_cycle").
		WhereEq("team_id", team.ID).
		WhereEq("status", enums.HealthEventStatusCompleted.String()).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	today := date.Today(ctx)
	out := make([]map[string]any, 0)
	for _, ev := range events {
		if ev.CompletedOn == nil || ev.WithdrawalDays == nil || *ev.WithdrawalDays <= 0 {
			continue
		}
		endsOn := ev.CompletedOn.AddDays(int(*ev.WithdrawalDays))
		if !endsOn.After(today) {
			continue
		}
		farmName := ""
		if ev.Farm != nil {
			farmName = ev.Farm.Name
		}
		var cycleName *string
		if ev.ProductionCycle != nil {
			c := ev.ProductionCycle.Name
			cycleName = &c
		}
		endsStr := endsOn.String()
		out = append(out, map[string]any{
			"id":               ev.ID,
			"title":            ev.Title,
			"productName":      ev.ProductName,
			"farmName":         farmName,
			"cycleName":        cycleName,
			"withdrawalEndsOn": &endsStr,
		})
	}
	return out, nil
}

func loadMediaByOwner(ctx context.Context, ownerType string, ownerIDs []string) (map[string][]medialibrary.Media, error) {
	out := make(map[string][]medialibrary.Media, len(ownerIDs))
	if len(ownerIDs) == 0 {
		return out, nil
	}
	items, err := model.Query[medialibrary.Media]().
		WhereEq("owner_type", ownerType).
		WhereIn("owner_id", ownerIDs).
		OrderBy("order_column").OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		out[item.OwnerID] = append(out[item.OwnerID], item)
	}
	return out, nil
}
