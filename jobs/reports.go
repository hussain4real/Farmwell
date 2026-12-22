package jobs

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"app/actions/audit"
	"app/actions/investors"
	"app/actions/media"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/services"
)

const (
	ReportStatusQueued     = "queued"
	ReportStatusGenerating = "generating"
	ReportStatusReady      = "ready"
	ReportStatusFailed     = "failed"

	reportUnavailableMessage = "The report is no longer available for this account or scope."
	reportGenericFailMessage = "Generation failed. Please submit the report again."
)

var (
	errReportUnavailable = errors.New(reportUnavailableMessage)

	// OnReportStatusChanged is an optional hook fired after a report transitions to ready or failed.
	OnReportStatusChanged func(ctx context.Context, report models.ReportArtifact) error
)

// ReportArtifactInput holds fields needed to enqueue a ReportArtifact and dispatch GenerateReport.
type ReportArtifactInput struct {
	TeamID              int64
	InvestorAgreementID *int64
	GeneratedByID       int64
	FarmID              int64
	ProductionCycleID   *int64
	Type                string
	PeriodStart         date.Date
	PeriodEnd           date.Date
	Filters             map[string]any
}

// GenerateReport renders a queued ReportArtifact (all 5 XLSX exports + investor statement PDF)
// and persists bytes to farmwell_private alongside base64 in report_artifacts.document.
type GenerateReport struct {
	ReportArtifactID int64 `json:"report_artifact_id"`
}

func (GenerateReport) JobOptions() queue.Options {
	return queue.Options{
		Tries:     3,
		Backoff:   []time.Duration{10 * time.Second, 30 * time.Second},
		Timeout:   90 * time.Second,
		Unique:    true,
		UniqueFor: 3 * time.Minute,
	}
}

func (j GenerateReport) UniqueID() string {
	return fmt.Sprintf("generate-report:%d", j.ReportArtifactID)
}

// EnqueueReport persists a queued report_artifacts row and dispatches GenerateReport atomically.
func EnqueueReport(ctx context.Context, input ReportArtifactInput) (models.ReportArtifact, error) {
	var created models.ReportArtifact

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		var filtersPtr *db.JSON[map[string]any]
		if input.Filters != nil {
			f := db.NewJSON(input.Filters)
			filtersPtr = &f
		}

		report := models.ReportArtifact{
			TeamID:              input.TeamID,
			InvestorAgreementID: input.InvestorAgreementID,
			GeneratedByID:       input.GeneratedByID,
			FarmID:              input.FarmID,
			ProductionCycleID:   input.ProductionCycleID,
			Type:                input.Type,
			PeriodStart:         input.PeriodStart,
			PeriodEnd:           input.PeriodEnd,
			Document:            "",
			Filters:             filtersPtr,
			Status:              ReportStatusQueued,
		}
		if err := model.Create(txCtx, &report); err != nil {
			return err
		}

		if _, err := queue.Dispatch(txCtx, GenerateReport{ReportArtifactID: report.ID}); err != nil {
			return err
		}
		middleware.SignalQueuedWorkAfterCommit(txCtx)

		created = report
		return nil
	})
	if err != nil {
		return models.ReportArtifact{}, err
	}

	return created, nil
}

// ReportStoragePath returns the disk-relative storage path for a report artifact on farmwell_private.
func ReportStoragePath(report models.ReportArtifact) string {
	ext := "xlsx"
	if report.Type == "investor_statement" {
		ext = "pdf"
	}
	return fmt.Sprintf("reports/report-artifact-%d.%s", report.ID, ext)
}

// ReadReportDocument loads raw document bytes from farmwell_private, falling back to base64 in report.Document.
func ReadReportDocument(ctx context.Context, report models.ReportArtifact) ([]byte, error) {
	path := ReportStoragePath(report)
	if data, err := storage.From(ctx).Disk(media.PrivateDisk).Get(ctx, path); err == nil && len(data) > 0 {
		return data, nil
	}
	if report.Document == "" {
		return nil, errReportUnavailable
	}
	return base64.StdEncoding.DecodeString(report.Document)
}

func (j GenerateReport) Handle(ctx context.Context) error {
	var claimed *models.ReportArtifact

	if err := db.Transaction(ctx, func(txCtx context.Context) error {
		report, err := model.Query[models.ReportArtifact]().
			WhereEq("id", j.ReportArtifactID).
			WhereIn("status", []string{ReportStatusQueued, ReportStatusGenerating}).
			WhereNull("generated_at").
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return nil
			}
			return err
		}

		if report.Status != ReportStatusGenerating {
			if err := model.Update(txCtx, &report, db.Values{
				"status": ReportStatusGenerating,
			}); err != nil {
				return err
			}
			report.Status = ReportStatusGenerating
		}
		claimed = &report
		return nil
	}); err != nil {
		return err
	}

	if claimed == nil {
		return nil
	}

	docBytes, updatedFilters, renderErr := renderReport(ctx, *claimed)
	if renderErr != nil {
		var failureMsg string
		var limitErr *services.ExportRowLimitError
		switch {
		case errors.Is(renderErr, errReportUnavailable):
			failureMsg = reportUnavailableMessage
		case errors.As(renderErr, &limitErr):
			failureMsg = limitErr.Message
		default:
			return renderErr
		}

		if err := markReportFailed(ctx, *claimed, failureMsg); err != nil {
			return err
		}
		return nil
	}

	storagePath := ReportStoragePath(*claimed)
	if err := storage.From(ctx).Disk(media.PrivateDisk).Put(ctx, storagePath, docBytes); err != nil {
		return err
	}

	now := date.Now(ctx).UTC()
	encoded := base64.StdEncoding.EncodeToString(docBytes)
	updates := db.Values{
		"status":          ReportStatusReady,
		"generated_at":    now,
		"failure_message": nil,
		"document":        encoded,
	}
	if updatedFilters != nil {
		f := db.NewJSON(updatedFilters)
		updates["filters"] = &f
		claimed.Filters = &f
	}

	if err := model.Update(ctx, claimed, updates); err != nil {
		return err
	}
	claimed.Status = ReportStatusReady
	claimed.GeneratedAt = &now
	claimed.FailureMessage = nil
	claimed.Document = encoded

	recordReportAudit(ctx, *claimed, "report.generated", map[string]any{
		"type":         claimed.Type,
		"status":       ReportStatusReady,
		"storage_path": storagePath,
		"byte_size":    len(docBytes),
	})
	if OnReportStatusChanged != nil {
		_ = OnReportStatusChanged(ctx, *claimed)
	}

	return nil
}

// Failed marks a report as failed after GenerateReport exhausts retries or times out terminally.
func (j GenerateReport) Failed(ctx context.Context, _ error) error {
	return db.Transaction(ctx, func(txCtx context.Context) error {
		report, err := model.Query[models.ReportArtifact]().
			WhereEq("id", j.ReportArtifactID).
			WhereIn("status", []string{ReportStatusQueued, ReportStatusGenerating}).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return nil
			}
			return err
		}

		return markReportFailed(txCtx, report, reportGenericFailMessage)
	})
}

func markReportFailed(ctx context.Context, report models.ReportArtifact, message string) error {
	if err := model.Update(ctx, &report, db.Values{
		"status":          ReportStatusFailed,
		"failure_message": message,
	}); err != nil {
		return err
	}
	report.Status = ReportStatusFailed
	report.FailureMessage = &message

	recordReportAudit(ctx, report, "report.failed", map[string]any{
		"type":            report.Type,
		"status":          ReportStatusFailed,
		"failure_message": message,
	})
	if OnReportStatusChanged != nil {
		_ = OnReportStatusChanged(ctx, report)
	}
	return nil
}

func recordReportAudit(ctx context.Context, report models.ReportArtifact, action string, newValues map[string]any) {
	teamID := report.TeamID
	actorID := report.GeneratedByID
	subjectType, subjectID := audit.SubjectRef(model.MorphName[models.ReportArtifact](), report.ID)
	_, _ = audit.Record(ctx, audit.Input{
		TeamID:      &teamID,
		ActorID:     &actorID,
		Action:      action,
		SubjectType: subjectType,
		SubjectID:   subjectID,
		NewValues:   newValues,
	})
}

func renderReport(ctx context.Context, report models.ReportArtifact) ([]byte, map[string]any, error) {
	user, err := model.Find[models.User](ctx, report.GeneratedByID)
	if err != nil {
		if isReportNotFound(err) {
			return nil, nil, errReportUnavailable
		}
		return nil, nil, err
	}

	team, err := model.Find[models.Team](ctx, report.TeamID)
	if err != nil || team.DeletedAt != nil {
		if err == nil || isReportNotFound(err) {
			return nil, nil, errReportUnavailable
		}
		return nil, nil, err
	}

	if err := authorizeReport(ctx, report.Type, &user, &team); err != nil {
		return nil, nil, err
	}

	filters := make(map[string]any)
	if report.Filters != nil {
		for k, v := range report.Filters.V {
			filters[k] = v
		}
	}

	switch report.Type {
	case "investor_statement":
		return renderInvestorStatement(ctx, report, filters)
	case "activity_log":
		data, err := renderActivityLog(ctx, report, filters)
		return data, nil, err
	case "budget_variance":
		data, err := renderBudgetVariance(ctx, report, filters)
		return data, nil, err
	case "harvest_log":
		data, err := renderHarvestLog(ctx, report, filters)
		return data, nil, err
	case "sales_log":
		data, err := renderSalesLog(ctx, report, filters)
		return data, nil, err
	case "distribution_log":
		data, err := renderDistributionLog(ctx, report, filters)
		return data, nil, err
	default:
		return nil, nil, errReportUnavailable
	}
}

func authorizeReport(ctx context.Context, reportType string, user *models.User, team *models.Team) error {
	var err error
	switch reportType {
	case "activity_log":
		err = policies.ManageFarmOperations(team)(ctx, user)
	case "harvest_log":
		err = policies.ManageHarvests(team)(ctx, user)
	case "investor_statement":
		err = policies.ViewInvestorPortal(team)(ctx, user)
	default:
		err = policies.ManageFinance(team)(ctx, user)
	}
	if err != nil {
		return errReportUnavailable
	}
	return nil
}

func renderInvestorStatement(ctx context.Context, report models.ReportArtifact, filters map[string]any) ([]byte, map[string]any, error) {
	if report.InvestorAgreementID == nil {
		return nil, nil, errReportUnavailable
	}

	query := model.Query[models.InvestorAgreement]().
		WhereEq("id", *report.InvestorAgreementID).
		WhereEq("team_id", report.TeamID).
		WhereEq("farm_id", report.FarmID).
		WhereEq("investor_id", report.GeneratedByID).
		WhereIn("status", []string{
			enums.InvestorAgreementStatusActive.String(),
			enums.InvestorAgreementStatusCompleted.String(),
		})
	if report.ProductionCycleID != nil {
		query = query.WhereEq("production_cycle_id", *report.ProductionCycleID)
	} else {
		query = query.WhereNull("production_cycle_id")
	}

	agreement, err := query.First(ctx)
	if err != nil {
		if isReportNotFound(err) {
			return nil, nil, errReportUnavailable
		}
		return nil, nil, err
	}

	var summaryText *string
	var updatedFilters map[string]any
	if include, _ := filters["include_summary"].(bool); include {
		summary, err := investors.FindEligibleStatementSummary(ctx, agreement, report.PeriodStart.String(), report.PeriodEnd.String(), nil)
		if err != nil {
			return nil, nil, err
		}
		if summary != nil {
			text := summary.FinalText
			summaryText = &text
			updatedFilters = make(map[string]any, len(filters)+2)
			for k, v := range filters {
				updatedFilters[k] = v
			}
			updatedFilters["summary_id"] = summary.ID
			updatedFilters["summary_hash"] = investors.SummaryTextHash(text)
		}
	}

	data, err := investors.BuildStatementData(ctx, agreement, report.PeriodStart.String(), report.PeriodEnd.String(), summaryText)
	if err != nil {
		return nil, nil, err
	}

	pdfBytes, err := services.GenerateInvestorStatementPDF(ctx, data)
	if err != nil {
		return nil, nil, err
	}

	return pdfBytes, updatedFilters, nil
}

func renderActivityLog(ctx context.Context, report models.ReportArtifact, filters map[string]any) ([]byte, error) {
	periodStart := filterString(filters, "period_start", report.PeriodStart.String())
	periodEnd := filterString(filters, "period_end", report.PeriodEnd.String())
	endDate, err := date.Parse(periodEnd)
	if err != nil {
		return nil, err
	}
	until := endDate.AddDays(1).String()

	query := model.Query[models.FarmActivity]().
		With("farm", "commodity", "production_unit").
		WhereEq("team_id", report.TeamID).
		Where("activity_date", ">=", periodStart).
		Where("activity_date", "<", until).
		OrderBy("activity_date").OrderBy("id").
		Limit(services.MaxExportRows + 1)

	if id, ok := filterInt64(filters, "farm_id"); ok {
		query = query.WhereEq("farm_id", id)
	}
	if id, ok := filterInt64(filters, "commodity_id"); ok {
		query = query.WhereEq("commodity_id", id)
	}
	if id, ok := filterInt64(filters, "production_unit_id"); ok {
		query = query.WhereEq("production_unit_id", id)
	}
	if actType := filterString(filters, "activity_type", ""); actType != "" {
		query = query.WhereEq("activity_type", actType)
	}
	if phaseID, ok := filterInt64(filters, "funding_phase_id"); ok {
		sub := db.Table("expenses").
			Select("farm_activity_id").
			WhereEq("team_id", report.TeamID).
			WhereEq("farm_id", report.FarmID).
			WhereEq("funding_phase_id", phaseID).
			WhereNotNull("farm_activity_id")
		query = query.WhereIn("id", sub)
	}

	activities, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(activities) > services.MaxExportRows {
		return nil, &services.ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d activities match. Shorten the period or narrow the filters.", services.MaxExportRows),
		}
	}

	evidenceCounts := map[string]int{}
	if len(activities) > 0 {
		ownerIDs := make([]string, len(activities))
		for i, a := range activities {
			ownerIDs[i] = strconv.FormatInt(a.ID, 10)
		}
		mediaRows, err := db.Table("media").
			Select("owner_id").
			WhereEq("owner_type", model.MorphName[models.FarmActivity]()).
			WhereEq("collection_name", models.FarmActivityEvidenceCollection).
			WhereIn("owner_id", ownerIDs).
			Pluck[string](ctx, "owner_id")
		if err != nil {
			return nil, err
		}
		for _, id := range mediaRows {
			evidenceCounts[id]++
		}
	}

	currency := filterString(filters, "currency", "NGN")
	rows := make([]services.ActivityLogExportRow, 0, len(activities))
	for _, a := range activities {
		farmName := ""
		if a.Farm != nil {
			farmName = a.Farm.Name
		}
		var unitName *string
		if a.ProductionUnit != nil {
			u := a.ProductionUnit.Name
			unitName = &u
		}
		var commodityName *string
		if a.Commodity != nil {
			c := a.Commodity.Name
			commodityName = &c
		}
		var cost *float64
		if a.Cost != nil {
			c := a.Cost.Float64()
			cost = &c
		}
		desc := a.Description
		rows = append(rows, services.ActivityLogExportRow{
			ActivityDate:   a.ActivityDate.String(),
			FarmName:       farmName,
			ProductionUnit: unitName,
			Commodity:      commodityName,
			ActivityType:   a.ActivityType,
			Description:    &desc,
			InputsUsed:     a.InputsUsed,
			LabourUsed:     a.LabourUsed,
			Cost:           cost,
			Remarks:        a.Remarks,
			NextActivity:   a.NextActivity,
			StatusLabel:    enums.FarmActivityStatus(a.Status).Label(),
			EvidenceCount:  evidenceCounts[strconv.FormatInt(a.ID, 10)],
		})
	}

	return services.BuildActivityLogXLSX(currency, rows)
}

func renderBudgetVariance(ctx context.Context, report models.ReportArtifact, filters map[string]any) ([]byte, error) {
	budgetID, ok := filterInt64(filters, "budget_id")
	if !ok {
		return nil, errReportUnavailable
	}
	currency := filterString(filters, "currency", "")

	budgetQuery := model.Query[models.Budget]().
		With("farm").
		WhereEq("id", budgetID).
		WhereEq("team_id", report.TeamID).
		WhereEq("farm_id", report.FarmID)
	if report.ProductionCycleID != nil {
		budgetQuery = budgetQuery.WhereEq("production_cycle_id", *report.ProductionCycleID)
	} else {
		budgetQuery = budgetQuery.WhereNull("production_cycle_id")
	}
	if currency != "" {
		budgetQuery = budgetQuery.WhereEq("currency", currency)
	}

	budget, err := budgetQuery.First(ctx)
	if err != nil {
		if isReportNotFound(err) {
			return nil, errReportUnavailable
		}
		return nil, err
	}

	lines, err := model.Query[models.BudgetLine]().
		WhereEq("budget_id", budget.ID).
		WhereEq("team_id", budget.TeamID).
		WhereEq("farm_id", budget.FarmID).
		WhereEq("currency", budget.Currency).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	lineIDs := make([]int64, 0, len(lines))
	plannedByCat := make(map[int64]int64)
	catIDSet := make(map[int64]struct{})
	for _, line := range lines {
		lineIDs = append(lineIDs, line.ID)
		var catID int64
		if line.ExpenseCategoryID != nil {
			catID = *line.ExpenseCategoryID
		}
		plannedByCat[catID] += line.PlannedAmountMinor
		if catID > 0 {
			catIDSet[catID] = struct{}{}
		}
	}

	periodStart := report.PeriodStart.String()
	periodEnd := report.PeriodEnd.String()
	endDate, err := date.Parse(periodEnd)
	if err != nil {
		return nil, err
	}
	until := endDate.AddDays(1).String()

	expQuery := model.Query[models.Expense]().
		WhereEq("team_id", budget.TeamID).
		WhereEq("farm_id", budget.FarmID).
		WhereEq("currency", budget.Currency).
		WhereIn("status", enums.ExpenseStatusSpendableValues()).
		Where("incurred_on", ">=", periodStart).
		Where("incurred_on", "<", until).
		WhereGroup(func(q *model.Builder[models.Expense]) *model.Builder[models.Expense] {
			q = q.WhereEq("budget_id", budget.ID)
			if len(lineIDs) > 0 {
				q = q.OrWhereGroup(func(inner *model.Builder[models.Expense]) *model.Builder[models.Expense] {
					return inner.WhereNull("budget_id").WhereIn("budget_line_id", lineIDs)
				})
			}
			return q
		}).
		OrderBy("incurred_on").OrderBy("id").
		Limit(services.MaxExportRows + 1)

	expenses, err := expQuery.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(expenses) > services.MaxExportRows {
		return nil, &services.ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d expenses match. Choose a shorter period.", services.MaxExportRows),
		}
	}

	activityIDs := make([]int64, 0)
	activitySeen := make(map[int64]bool)
	for _, exp := range expenses {
		if exp.ExpenseCategoryID > 0 {
			catIDSet[exp.ExpenseCategoryID] = struct{}{}
		}
		if exp.FarmActivityID != nil && !activitySeen[*exp.FarmActivityID] {
			activitySeen[*exp.FarmActivityID] = true
			activityIDs = append(activityIDs, *exp.FarmActivityID)
		}
	}

	catIDs := make([]int64, 0, len(catIDSet))
	for id := range catIDSet {
		catIDs = append(catIDs, id)
	}
	catNames := make(map[int64]string, len(catIDs))
	if len(catIDs) > 0 {
		cats, err := model.Query[models.ExpenseCategory]().
			WhereEq("team_id", budget.TeamID).
			WhereIn("id", catIDs).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, c := range cats {
			catNames[c.ID] = c.Name
		}
	}

	actTypes := make(map[int64]string, len(activityIDs))
	if len(activityIDs) > 0 {
		acts, err := model.Query[models.FarmActivity]().
			WhereEq("team_id", budget.TeamID).
			WhereEq("farm_id", budget.FarmID).
			WhereIn("id", activityIDs).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, a := range acts {
			actTypes[a.ID] = a.ActivityType
		}
	}

	categories := make([]services.BudgetVarianceCategory, 0, len(plannedByCat))
	for catID, planned := range plannedByCat {
		categories = append(categories, services.BudgetVarianceCategory{
			CategoryID:         catID,
			CategoryName:       catNames[catID],
			PlannedAmountMinor: planned,
		})
	}
	for catID, name := range catNames {
		if _, exists := plannedByCat[catID]; !exists {
			categories = append(categories, services.BudgetVarianceCategory{
				CategoryID:         catID,
				CategoryName:       name,
				PlannedAmountMinor: 0,
			})
		}
	}

	exportExpenses := make([]services.BudgetVarianceExpense, 0, len(expenses))
	for _, exp := range expenses {
		desc := exp.Description
		var actType *string
		if exp.FarmActivityID != nil {
			if t, ok := actTypes[*exp.FarmActivityID]; ok {
				actType = &t
			}
		}
		exportExpenses = append(exportExpenses, services.BudgetVarianceExpense{
			IncurredOn:       exp.IncurredOn.String(),
			CategoryID:       exp.ExpenseCategoryID,
			AmountMinor:      exp.AmountMinor,
			StatusLabel:      enums.ExpenseStatus(exp.Status).Label(),
			Description:      &desc,
			Notes:            exp.Notes,
			FarmActivityID:   exp.FarmActivityID,
			FarmActivityType: actType,
		})
	}

	farmName := ""
	if budget.Farm != nil {
		farmName = budget.Farm.Name
	}

	return services.BuildBudgetVarianceXLSX(services.BudgetVarianceExportInput{
		BudgetName:  budget.Name,
		FarmName:    farmName,
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
		Currency:    budget.Currency,
		Categories:  categories,
		Expenses:    exportExpenses,
	})
}

func renderHarvestLog(ctx context.Context, report models.ReportArtifact, filters map[string]any) ([]byte, error) {
	periodStart := filterString(filters, "period_start", report.PeriodStart.String())
	periodEnd := filterString(filters, "period_end", report.PeriodEnd.String())
	endDate, err := date.Parse(periodEnd)
	if err != nil {
		return nil, err
	}
	until := endDate.AddDays(1).String()

	query := model.Query[models.HarvestRecord]().
		With("farm", "commodity", "production_cycle", "production_unit").
		WhereEq("team_id", report.TeamID).
		Where("harvested_on", ">=", periodStart).
		Where("harvested_on", "<", until).
		OrderBy("harvested_on").OrderBy("id").
		Limit(services.MaxExportRows + 1)

	if id, ok := filterInt64(filters, "farm_id"); ok {
		query = query.WhereEq("farm_id", id)
	}
	if id, ok := filterInt64(filters, "production_cycle_id"); ok {
		query = query.WhereEq("production_cycle_id", id)
	}
	if id, ok := filterInt64(filters, "production_unit_id"); ok {
		query = query.WhereEq("production_unit_id", id)
	}
	if id, ok := filterInt64(filters, "commodity_id"); ok {
		query = query.WhereEq("commodity_id", id)
	}

	records, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(records) > services.MaxExportRows {
		return nil, &services.ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d harvest records match. Choose a shorter period or narrow the filters.", services.MaxExportRows),
		}
	}

	harvestIDs := make([]int64, len(records))
	unitByHarvest := make(map[int64]string, len(records))
	for i, h := range records {
		harvestIDs[i] = h.ID
		unitByHarvest[h.ID] = h.QuantityUnit
	}

	soldByHarvest := make(map[int64]float64, len(records))
	if len(harvestIDs) > 0 {
		sales, err := model.Query[models.SaleRecord]().
			WhereEq("team_id", report.TeamID).
			WhereEq("farm_id", report.FarmID).
			WhereIn("harvest_record_id", harvestIDs).
			Where("sold_on", "<", until).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, sale := range sales {
			if sale.QuantityUnit == unitByHarvest[sale.HarvestRecordID] {
				soldByHarvest[sale.HarvestRecordID] += sale.Quantity.Float64()
			}
		}
	}

	rows := make([]services.HarvestExportRow, 0, len(records))
	for _, h := range records {
		farmName := ""
		if h.Farm != nil {
			farmName = h.Farm.Name
		}
		var cycleName *string
		if h.ProductionCycle != nil {
			c := h.ProductionCycle.Name
			cycleName = &c
		}
		var unitName *string
		if h.ProductionUnit != nil {
			u := h.ProductionUnit.Name
			unitName = &u
		}
		commodityName := ""
		if h.Commodity != nil {
			commodityName = h.Commodity.Name
		}
		rows = append(rows, services.HarvestExportRow{
			ID:              h.ID,
			HarvestedOn:     h.HarvestedOn.String(),
			FarmName:        farmName,
			ProductionCycle: cycleName,
			ProductionUnit:  unitName,
			CommodityName:   commodityName,
			StageLabel:      enums.HarvestStage(h.Stage).Label(),
			SequenceNumber:  int(h.SequenceNumber),
			Quantity:        h.Quantity.Float64(),
			QuantityUnit:    h.QuantityUnit,
			SoldQuantity:    soldByHarvest[h.ID],
			StatusLabel:     enums.HarvestRecordStatus(h.Status).Label(),
			QualityNotes:    h.QualityNotes,
			LabourCostMinor: h.LabourCostMinor,
			Currency:        h.Currency,
		})
	}

	return services.BuildHarvestXLSX(periodEnd, rows)
}

func renderSalesLog(ctx context.Context, report models.ReportArtifact, filters map[string]any) ([]byte, error) {
	periodStart := filterString(filters, "period_start", report.PeriodStart.String())
	periodEnd := filterString(filters, "period_end", report.PeriodEnd.String())
	endDate, err := date.Parse(periodEnd)
	if err != nil {
		return nil, err
	}
	until := endDate.AddDays(1).String()

	query := model.Query[models.SaleRecord]().
		With("farm", "commodity", "production_cycle").
		WhereEq("team_id", report.TeamID).
		Where("sold_on", ">=", periodStart).
		Where("sold_on", "<", until).
		OrderBy("sold_on").OrderBy("id").
		Limit(services.MaxExportRows + 1)

	if id, ok := filterInt64(filters, "farm_id"); ok {
		query = query.WhereEq("farm_id", id)
	}
	if id, ok := filterInt64(filters, "production_cycle_id"); ok {
		query = query.WhereEq("production_cycle_id", id)
	}
	if id, ok := filterInt64(filters, "commodity_id"); ok {
		query = query.WhereEq("commodity_id", id)
	}
	if ps := filterString(filters, "payment_status", ""); ps != "" {
		query = query.WhereEq("payment_status", ps)
	}

	sales, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(sales) > services.MaxExportRows {
		return nil, &services.ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d sales match. Choose a shorter period or narrow the filters.", services.MaxExportRows),
		}
	}

	rows := make([]services.SalesExportRow, 0, len(sales))
	for _, s := range sales {
		farmName := ""
		if s.Farm != nil {
			farmName = s.Farm.Name
		}
		var cycleName *string
		if s.ProductionCycle != nil {
			c := s.ProductionCycle.Name
			cycleName = &c
		}
		commodityName := ""
		if s.Commodity != nil {
			commodityName = s.Commodity.Name
		}
		hID := s.HarvestRecordID
		rows = append(rows, services.SalesExportRow{
			ID:                   s.ID,
			SoldOn:               s.SoldOn.String(),
			FarmName:             farmName,
			ProductionCycle:      cycleName,
			HarvestRecordID:      &hID,
			CommodityID:          s.CommodityID,
			CommodityName:        commodityName,
			BuyerName:            s.BuyerName,
			Quantity:             s.Quantity.Float64(),
			QuantityUnit:         s.QuantityUnit,
			UnitPriceMinor:       s.UnitPriceMinor,
			GrossAmountMinor:     s.GrossAmountMinor,
			DeductionAmountMinor: s.DeductionAmountMinor,
			NetAmountMinor:       s.NetAmountMinor,
			Currency:             s.Currency,
			PaymentStatusLabel:   enums.SalePaymentStatus(s.PaymentStatus).Label(),
			Reference:            s.Reference,
		})
	}

	return services.BuildSalesXLSX(periodStart, periodEnd, rows)
}

func renderDistributionLog(ctx context.Context, report models.ReportArtifact, filters map[string]any) ([]byte, error) {
	periodStart := filterString(filters, "period_start", report.PeriodStart.String())
	periodEnd := filterString(filters, "period_end", report.PeriodEnd.String())
	endDate, err := date.Parse(periodEnd)
	if err != nil {
		return nil, err
	}
	until := endDate.AddDays(1).String()

	query := model.Query[models.DistributionRecord]().
		With("farm", "production_cycle", "investor_agreement").
		WhereEq("team_id", report.TeamID).
		Where("calculated_at", ">=", periodStart).
		Where("calculated_at", "<", until).
		OrderBy("calculated_at").OrderBy("id").
		Limit(services.MaxExportRows + 1)

	if id, ok := filterInt64(filters, "farm_id"); ok {
		query = query.WhereEq("farm_id", id)
	}
	if id, ok := filterInt64(filters, "production_cycle_id"); ok {
		query = query.WhereEq("production_cycle_id", id)
	}
	if id, ok := filterInt64(filters, "investor_agreement_id"); ok {
		query = query.WhereEq("investor_agreement_id", id)
	}
	if st := filterString(filters, "status", ""); st != "" {
		query = query.WhereEq("status", st)
	}

	records, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(records) > services.MaxExportRows {
		return nil, &services.ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d distributions match. Choose a shorter period or narrow the filters.", services.MaxExportRows),
		}
	}

	rows := make([]services.DistributionExportRow, 0, len(records))
	for _, r := range records {
		farmName := ""
		if r.Farm != nil {
			farmName = r.Farm.Name
		}
		var cycleName *string
		if r.ProductionCycle != nil {
			c := r.ProductionCycle.Name
			cycleName = &c
		}
		var agreementTitle, agreementCurrency string
		var agreementFunded int64
		if r.InvestorAgreement != nil {
			agreementTitle = r.InvestorAgreement.Title
			agreementCurrency = r.InvestorAgreement.Currency
			agreementFunded = r.InvestorAgreement.AmountFundedMinor
		}
		var ackAt, paidAt *string
		if r.AcknowledgedAt != nil {
			s := r.AcknowledgedAt.UTC().Format("2006-01-02 15:04:05")
			ackAt = &s
		}
		if r.PaidAt != nil {
			s := r.PaidAt.UTC().Format("2006-01-02 15:04:05")
			paidAt = &s
		}
		rows = append(rows, services.DistributionExportRow{
			ID:                            r.ID,
			CalculatedAt:                  r.CalculatedAt.UTC().Format("2006-01-02 15:04:05"),
			FarmName:                      farmName,
			ProductionCycle:               cycleName,
			InvestorAgreementID:           r.InvestorAgreementID,
			AgreementTitle:                agreementTitle,
			AgreementAmountFundedMinor:    agreementFunded,
			AgreementCurrency:             agreementCurrency,
			SaleRecordID:                  r.SaleRecordID,
			Currency:                      r.Currency,
			SaleNetAmountMinor:            r.SaleNetAmountMinor,
			PreviousCapitalRecoveredMinor: r.PreviousCapitalRecoveredMinor,
			CapitalRecoveredMinor:         r.CapitalRecoveredMinor,
			UnrecoveredCapitalMinor:       r.UnrecoveredCapitalMinor,
			GrossProfitMinor:              r.GrossProfitMinor,
			NetProfitMinor:                r.NetProfitMinor,
			InvestorProfitSharePercentage: float64(r.InvestorProfitSharePercentage),
			FarmProfitSharePercentage:     float64(r.FarmProfitSharePercentage),
			InvestorShareMinor:            r.InvestorShareMinor,
			FarmShareMinor:                r.FarmShareMinor,
			StatusLabel:                   enums.DistributionStatus(r.Status).Label(),
			AcknowledgedAt:                ackAt,
			PaidAt:                        paidAt,
		})
	}

	return services.BuildDistributionXLSX(periodStart, periodEnd, rows)
}

func filterString(filters map[string]any, key, fallback string) string {
	v, ok := filters[key]
	if !ok || v == nil {
		return fallback
	}
	s, ok := v.(string)
	if !ok || s == "" {
		return fallback
	}
	return s
}

func filterInt64(filters map[string]any, key string) (int64, bool) {
	v, ok := filters[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case int64:
		if n > 0 {
			return n, true
		}
	case int:
		if n > 0 {
			return int64(n), true
		}
	case float64:
		if n > 0 && n == float64(int64(n)) {
			return int64(n), true
		}
	case string:
		if parsed, err := strconv.ParseInt(n, 10, 64); err == nil && parsed > 0 {
			return parsed, true
		}
	}
	return 0, false
}

func isReportNotFound(err error) bool {
	if err == nil {
		return false
	}
	_, missing := errors.AsType[*db.NotFoundError](err)
	return missing
}
