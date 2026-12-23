package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions/audit"
	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/investors"
	"app/enums"
	"app/models"
	"app/support"
)

func numericPtrFromFloat(v *float64) *numeric.Decimal {
	if v == nil {
		return nil
	}
	d, err := numeric.Parse(fmt.Sprintf("%g", *v))
	if err != nil {
		return nil
	}
	return &d
}

// RecordDailyLogInput defines JSON schema inputs for RecordDailyLogTool.
type RecordDailyLogInput struct {
	FarmID             int64    `json:"farm_id"`
	LogDate            string   `json:"log_date" description:"YYYY-MM-DD"`
	ProductionCycleID  int64    `json:"production_cycle_id,omitempty"`
	InventoryItemID    int64    `json:"inventory_item_id,omitempty"`
	FeedUsedKg         *float64 `json:"feed_used_kg,omitempty"`
	MortalityCount     int64    `json:"mortality_count,omitempty" ai:"min=0"`
	CullCount          int64    `json:"cull_count,omitempty" ai:"min=0"`
	EggsCollected      *int64   `json:"eggs_collected,omitempty" ai:"min=0"`
	EggsDamaged        *int64   `json:"eggs_damaged,omitempty" ai:"min=0"`
	AverageWeightG     *float64 `json:"average_weight_g,omitempty"`
	WaterPH            *float64 `json:"water_ph,omitempty"`
	WaterTempC         *float64 `json:"water_temp_c,omitempty"`
	DissolvedOxygenMgL *float64 `json:"dissolved_oxygen_mg_l,omitempty"`
	AmmoniaMgL         *float64 `json:"ammonia_mg_l,omitempty"`
	RainfallMm         *float64 `json:"rainfall_mm,omitempty"`
	Notes              string   `json:"notes,omitempty"`
	AttachEvidence     *bool    `json:"attach_evidence,omitempty" description:"Attach uploaded chat/WhatsApp images or PDFs from the current turn as permanent evidence."`
	EvidenceCaption    string   `json:"evidence_caption,omitempty"`
}

// NewRecordDailyLogTool constructs RecordDailyLogTool with human-approval gating.
func NewRecordDailyLogTool(tc Context) ai.FunctionTool[RecordDailyLogInput] {
	return ai.Function("RecordDailyLogTool",
		"Record a daily field production log (feed, mortality, culls, eggs, weight, water quality, or rainfall) on a farm or production cycle.",
		func(ctx context.Context, in RecordDailyLogInput) (string, error) {
			allowed, err := tc.allows(ctx, "manageFieldWork")
			if err != nil {
				tc.logToolError(ctx, "RecordDailyLogTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Not authorized to record production logs.")
			}

			logDate, ok := parseDateString(in.LogDate)
			if !ok {
				return errorResult("log_date must use YYYY-MM-DD format.")
			}

			farm, found, err := teamModelByID[models.Farm](ctx, tc.Team.ID, in.FarmID)
			if err != nil {
				tc.logToolError(ctx, "RecordDailyLogTool", "find_farm", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !found {
				return errorResult("Farm not found in this workspace.")
			}

			var cycle *models.ProductionCycle
			if in.ProductionCycleID > 0 {
				c, err := model.Query[models.ProductionCycle]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("farm_id", farm.ID).
					WhereEq("id", in.ProductionCycleID).
					First(ctx)
				if err != nil {
					if isNotFound(err) {
						return errorResult("Production cycle not found on the selected farm.")
					}
					tc.logToolError(ctx, "RecordDailyLogTool", "find_cycle", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				cycle = &c
			}

			if in.InventoryItemID > 0 {
				_, exists, err := teamModelByID[models.InventoryItem](ctx, tc.Team.ID, in.InventoryItemID)
				if err != nil {
					tc.logToolError(ctx, "RecordDailyLogTool", "find_inventory_item", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				if !exists {
					return errorResult("Inventory item not found in this workspace.")
				}
			}

			domain := enums.ProductionLogDomainFromFarmType(enums.FarmType(farm.FarmType)).String()
			log, err := farmops.RecordProductionLog(ctx, tc.Team, farm, cycle, tc.User, farmops.RecordProductionLogInput{
				InventoryItemID:    int64PtrIfPositive(in.InventoryItemID),
				LogDate:            logDate,
				Domain:             domain,
				MortalityCount:     in.MortalityCount,
				CullCount:          in.CullCount,
				FeedUsedKg:         numericPtrFromFloat(in.FeedUsedKg),
				EggsCollected:      in.EggsCollected,
				EggsDamaged:        in.EggsDamaged,
				AverageWeightG:     numericPtrFromFloat(in.AverageWeightG),
				WaterPH:            numericPtrFromFloat(in.WaterPH),
				WaterTempC:         numericPtrFromFloat(in.WaterTempC),
				DissolvedOxygenMgL: numericPtrFromFloat(in.DissolvedOxygenMgL),
				AmmoniaMgL:         numericPtrFromFloat(in.AmmoniaMgL),
				RainfallMm:         numericPtrFromFloat(in.RainfallMm),
				Notes:              strPtrIfNonEmpty(in.Notes),
			})
			if err != nil {
				var vErr *farmops.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error())
				}
				tc.logToolError(ctx, "RecordDailyLogTool", "record_production_log", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			var caption *string
			if trimmed := strings.TrimSpace(in.EvidenceCaption); trimmed != "" {
				c := limitRunes(trimmed, 255)
				caption = &c
			}
			attachedCount, err := AttachConversationEvidence(
				ctx, tc.Team, tc.User, tc.ConversationID,
				&log, models.ProductionLogEvidenceCollection,
				in.AttachEvidence, caption, "private", &log.LogDate,
			)
			if err != nil {
				attachedCount = 0
			}

			logID := log.ID
			tc.recordAssistantAudit(ctx, "daily_log_recorded", model.MorphName[models.ProductionLog](), &logID, map[string]any{
				"production_log_id":       log.ID,
				"evidence_attached_count": attachedCount,
			})

			return encodeResult(map[string]any{
				"recorded":                true,
				"production_log_id":       log.ID,
				"farm":                    farm.Name,
				"log_date":                logDate.String(),
				"domain":                  log.Domain,
				"evidence_attached_count": attachedCount,
			})
		},
	).NeedsApproval()
}

// RecordFarmActivityInput defines JSON schema inputs for RecordFarmActivityTool.
type RecordFarmActivityInput struct {
	FarmID              int64  `json:"farm_id"`
	ActivityDate        string `json:"activity_date" description:"YYYY-MM-DD"`
	ActivityType        string `json:"activity_type"`
	Description         string `json:"description"`
	ProductionCycleID   int64  `json:"production_cycle_id,omitempty"`
	Status              string `json:"status,omitempty" ai:"enum=planned|in_progress|completed|delayed"`
	InvestorSafeSummary string `json:"investor_safe_summary,omitempty"`
	AttachEvidence      *bool  `json:"attach_evidence,omitempty" description:"Attach uploaded chat/WhatsApp images or PDFs from the current turn as permanent evidence."`
	EvidenceCaption     string `json:"evidence_caption,omitempty"`
	EvidenceVisibility  string `json:"evidence_visibility,omitempty" ai:"enum=private|investor_visible"`
}

// NewRecordFarmActivityTool constructs RecordFarmActivityTool with human-approval gating.
func NewRecordFarmActivityTool(tc Context) ai.FunctionTool[RecordFarmActivityInput] {
	return ai.Function("RecordFarmActivityTool",
		"Record a field diary activity (e.g. Vaccination, Feeding, Pond Prep, Land Clearing, Scouting) for a farm.",
		func(ctx context.Context, in RecordFarmActivityInput) (string, error) {
			allowed, err := tc.allows(ctx, "manageFieldWork")
			if err != nil {
				tc.logToolError(ctx, "RecordFarmActivityTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Not authorized to record farm activities.")
			}

			activityDate, ok := parseDateString(in.ActivityDate)
			activityType := strings.TrimSpace(in.ActivityType)
			description := strings.TrimSpace(in.Description)
			if !ok || activityType == "" || description == "" {
				return errorResult("YYYY-MM-DD activity_date, activity_type, and description are required.")
			}

			farm, found, err := teamModelByID[models.Farm](ctx, tc.Team.ID, in.FarmID)
			if err != nil {
				tc.logToolError(ctx, "RecordFarmActivityTool", "find_farm", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !found {
				return errorResult("Farm not found in this workspace.")
			}

			if in.ProductionCycleID > 0 {
				exists, err := model.Query[models.ProductionCycle]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("farm_id", farm.ID).
					WhereEq("id", in.ProductionCycleID).
					Exists(ctx)
				if err != nil {
					tc.logToolError(ctx, "RecordFarmActivityTool", "check_cycle", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				if !exists {
					return errorResult("Production cycle not found on the selected farm.")
				}
			}

			status := enums.FarmActivityStatus(in.Status)
			if !status.Valid() {
				status = enums.FarmActivityStatusCompleted
			}

			activity, err := farmops.RecordFarmActivity(ctx, tc.Team, tc.User, farmops.RecordFarmActivityInput{
				FarmID:              farm.ID,
				ProductionCycleID:   int64PtrIfPositive(in.ProductionCycleID),
				ActivityDate:        activityDate,
				ActivityType:        activityType,
				Description:         description,
				Status:              status.String(),
				InvestorSafeSummary: strPtrIfNonEmpty(in.InvestorSafeSummary),
			})
			if err != nil {
				var vErr *farmops.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error())
				}
				tc.logToolError(ctx, "RecordFarmActivityTool", "record_farm_activity", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			visibility := "private"
			if in.EvidenceVisibility == "investor_visible" {
				visibility = "investor_visible"
			}
			var caption *string
			if trimmed := strings.TrimSpace(in.EvidenceCaption); trimmed != "" {
				c := limitRunes(trimmed, 255)
				caption = &c
			}
			attachedCount, err := AttachConversationEvidence(
				ctx, tc.Team, tc.User, tc.ConversationID,
				&activity, models.FarmActivityEvidenceCollection,
				in.AttachEvidence, caption, visibility, &activity.ActivityDate,
			)
			if err != nil {
				attachedCount = 0
			}

			actID := activity.ID
			tc.recordAssistantAudit(ctx, "farm_activity_recorded", model.MorphName[models.FarmActivity](), &actID, map[string]any{
				"farm_activity_id":        activity.ID,
				"evidence_attached_count": attachedCount,
			})

			return encodeResult(map[string]any{
				"recorded":                true,
				"farm_activity_id":        activity.ID,
				"farm":                    farm.Name,
				"activity_type":           activity.ActivityType,
				"activity_date":           activityDate.String(),
				"status":                  activity.Status,
				"evidence_attached_count": attachedCount,
				"saved_record":            map[string]any{"description": activity.Description},
			})
		},
	).NeedsApproval()
}

// RecordExpenseInput defines JSON schema inputs for RecordExpenseTool.
type RecordExpenseInput struct {
	FarmID                   int64  `json:"farm_id"`
	ExpenseCategoryID        int64  `json:"expense_category_id"`
	Amount                   string `json:"amount" description:"Decimal amount, e.g. 85000.00"`
	IncurredOn               string `json:"incurred_on" description:"YYYY-MM-DD"`
	Description              string `json:"description"`
	ProductionCycleID        int64  `json:"production_cycle_id,omitempty"`
	InvestorAgreementID      int64  `json:"investor_agreement_id,omitempty"`
	Vendor                   string `json:"vendor,omitempty"`
	InvestorVisibilityStatus string `json:"investor_visibility_status,omitempty" ai:"enum=private|approved"`
	AttachEvidence           *bool  `json:"attach_evidence,omitempty" description:"Attach uploaded chat/WhatsApp receipt images or PDFs from the current turn as permanent receipts."`
	ReceiptCaption           string `json:"receipt_caption,omitempty"`
}

// NewRecordExpenseTool constructs RecordExpenseTool with human-approval gating.
func NewRecordExpenseTool(tc Context) ai.FunctionTool[RecordExpenseInput] {
	return ai.Function("RecordExpenseTool",
		"Record a farm expense under a farm and expense category (optionally linked to a production cycle and investor agreement).",
		func(ctx context.Context, in RecordExpenseInput) (string, error) {
			allowed, err := tc.allows(ctx, "manageFinance")
			if err != nil {
				tc.logToolError(ctx, "RecordExpenseTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Not authorized to record expenses.")
			}

			amountMinor, okAmount := parsePositiveMinorAmount(in.Amount)
			incurredOn, okDate := parseDateString(in.IncurredOn)
			description := strings.TrimSpace(in.Description)
			if !okAmount || !okDate || description == "" {
				return errorResult("Valid positive amount, YYYY-MM-DD incurred_on date, and description are required.")
			}

			farm, farmFound, err := teamModelByID[models.Farm](ctx, tc.Team.ID, in.FarmID)
			if err != nil {
				tc.logToolError(ctx, "RecordExpenseTool", "find_farm", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			category, catFound, err := teamModelByID[models.ExpenseCategory](ctx, tc.Team.ID, in.ExpenseCategoryID)
			if err != nil {
				tc.logToolError(ctx, "RecordExpenseTool", "find_category", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !farmFound || !catFound {
				return errorResult("The selected farm or expense category was not found in this workspace.")
			}

			if in.ProductionCycleID > 0 {
				exists, err := model.Query[models.ProductionCycle]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("farm_id", farm.ID).
					WhereEq("id", in.ProductionCycleID).
					Exists(ctx)
				if err != nil {
					tc.logToolError(ctx, "RecordExpenseTool", "check_cycle", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				if !exists {
					return errorResult("The production cycle does not belong to the selected farm.")
				}
			}

			if in.InvestorAgreementID > 0 {
				exists, err := model.Query[models.InvestorAgreement]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("farm_id", farm.ID).
					WhereEq("id", in.InvestorAgreementID).
					Exists(ctx)
				if err != nil {
					tc.logToolError(ctx, "RecordExpenseTool", "check_agreement", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				if !exists {
					return errorResult("The investor agreement does not belong to the selected farm.")
				}
			}

			visibility := enums.InvestorVisibilityStatus(in.InvestorVisibilityStatus)
			if visibility != enums.InvestorVisibilityStatusApproved {
				visibility = enums.InvestorVisibilityStatusPrivate
			}

			expense, err := finance.RecordExpense(ctx, tc.Team, tc.User, finance.RecordExpenseInput{
				FarmID:                   farm.ID,
				ProductionCycleID:        int64PtrIfPositive(in.ProductionCycleID),
				InvestorAgreementID:      int64PtrIfPositive(in.InvestorAgreementID),
				ExpenseCategoryID:        category.ID,
				IncurredOn:               incurredOn,
				Vendor:                   strPtrIfNonEmpty(in.Vendor),
				Description:              description,
				AmountMinor:              amountMinor,
				Status:                   enums.ExpenseStatusApproved.String(),
				InvestorVisibilityStatus: visibility.String(),
			})
			if err != nil {
				var vErr *finance.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error())
				}
				tc.logToolError(ctx, "RecordExpenseTool", "record_expense", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			var caption *string
			if trimmed := strings.TrimSpace(in.ReceiptCaption); trimmed != "" {
				c := limitRunes(trimmed, 255)
				caption = &c
			}
			attachedCount, err := AttachConversationEvidence(
				ctx, tc.Team, tc.User, tc.ConversationID,
				&expense, models.ExpenseReceiptsCollection,
				in.AttachEvidence, caption, "private", nil,
			)
			if err != nil {
				attachedCount = 0
			}

			expID := expense.ID
			if attachedCount > 0 {
				teamID := tc.Team.ID
				actorID := tc.User.ID
				subjectType, subjectID := audit.SubjectRef(model.MorphName[models.Expense](), expID)
				_, _ = audit.Record(ctx, audit.Input{
					TeamID:      &teamID,
					ActorID:     &actorID,
					Action:      "expense_receipt.attached",
					SubjectType: subjectType,
					SubjectID:   subjectID,
					NewValues:   map[string]any{"receipt_count": attachedCount},
				})
			}

			tc.recordAssistantAudit(ctx, "expense_recorded", model.MorphName[models.Expense](), &expID, map[string]any{
				"expense_id":              expense.ID,
				"evidence_attached_count": attachedCount,
			})

			return encodeResult(map[string]any{
				"recorded":                true,
				"expense_id":              expense.ID,
				"farm":                    farm.Name,
				"category":                category.Name,
				"amount":                  support.ToDecimal(expense.AmountMinor),
				"currency":                expense.Currency,
				"incurred_on":             incurredOn.String(),
				"status":                  expense.Status,
				"evidence_attached_count": attachedCount,
			})
		},
	).NeedsApproval()
}

// CorrectExpenseInput defines JSON schema inputs for CorrectExpenseTool.
type CorrectExpenseInput struct {
	ExpenseID     int64   `json:"expense_id"`
	Amount        *string `json:"amount,omitempty" description:"Corrected decimal amount in the record currency."`
	Description   *string `json:"description,omitempty"`
	IncurredOn    *string `json:"incurred_on,omitempty" description:"Expense date in YYYY-MM-DD."`
	Vendor        *string `json:"vendor,omitempty"`
	PaymentMethod *string `json:"payment_method,omitempty"`
	Notes         *string `json:"notes,omitempty"`
	Reason        string  `json:"reason"`
}

// NewCorrectExpenseTool constructs CorrectExpenseTool with human-approval gating.
func NewCorrectExpenseTool(tc Context) ai.FunctionTool[CorrectExpenseInput] {
	return ai.Function("CorrectExpenseTool",
		"Correct details on a previously recorded expense in place. Find the expense in GetFinanceSummaryTool and supply a reason and only the corrected fields.",
		func(ctx context.Context, in CorrectExpenseInput) (string, error) {
			allowed, err := tc.allows(ctx, "manageFinance")
			if err != nil {
				tc.logToolError(ctx, "CorrectExpenseTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Only finance managers can correct expenses.")
			}

			if in.ExpenseID <= 0 {
				return errorResult("A valid expense_id is required.")
			}
			reason := strings.TrimSpace(in.Reason)
			if reason == "" {
				return errorResult("A reason is required to correct an expense.")
			}

			patch := finance.CorrectExpenseInput{Reason: reason}
			changed := false

			if in.Amount != nil && strings.TrimSpace(*in.Amount) != "" {
				minor, ok := parsePositiveMinorAmount(*in.Amount)
				if !ok {
					return errorResult("amount must be a positive decimal amount.")
				}
				patch.AmountMinor = &minor
				changed = true
			}
			if in.Description != nil {
				d := strings.TrimSpace(*in.Description)
				if d == "" {
					return errorResult("description cannot be empty.")
				}
				patch.Description = &d
				changed = true
			}
			if in.IncurredOn != nil && strings.TrimSpace(*in.IncurredOn) != "" {
				d, ok := parseDateString(*in.IncurredOn)
				if !ok {
					return errorResult("incurred_on must use YYYY-MM-DD format.")
				}
				patch.IncurredOn = &d
				changed = true
			}
			if in.Vendor != nil {
				patch.HasVendor = true
				patch.Vendor = strPtrIfNonEmpty(*in.Vendor)
				changed = true
			}
			if in.PaymentMethod != nil {
				patch.HasPaymentMethod = true
				patch.PaymentMethod = strPtrIfNonEmpty(*in.PaymentMethod)
				changed = true
			}
			if in.Notes != nil {
				patch.HasNotes = true
				patch.Notes = strPtrIfNonEmpty(*in.Notes)
				changed = true
			}

			if !changed {
				return errorResult("Provide at least one expense detail to correct.")
			}

			if _, err := finance.CorrectExpense(ctx, tc.Team, tc.User, in.ExpenseID, patch); err != nil {
				if isNotFound(err) {
					return errorResult("Record not found in this workspace.")
				}
				if errors.Is(err, finance.ErrForbidden) {
					return errorResult("Only finance managers can correct expenses.")
				}
				var vErr *finance.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error(), map[string]any{"fields": vErr.Fields})
				}
				tc.logToolError(ctx, "CorrectExpenseTool", "correct_expense", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			return encodeResult(map[string]any{"corrected": true, "expense_id": in.ExpenseID})
		},
	).NeedsApproval()
}

// CreateFundingPhaseInput defines JSON schema inputs for CreateFundingPhaseTool.
type CreateFundingPhaseInput struct {
	FarmID              int64  `json:"farm_id"`
	InvestorAgreementID int64  `json:"investor_agreement_id"`
	Name                string `json:"name"`
	RequestedAmount     string `json:"requested_amount" description:"Decimal amount requested, e.g. 200000.00"`
	ProductionCycleID   int64  `json:"production_cycle_id,omitempty"`
	Milestone           string `json:"milestone,omitempty"`
	ExpectedOn          string `json:"expected_on,omitempty" description:"Optional YYYY-MM-DD target date"`
	Notes               string `json:"notes,omitempty"`
}

// NewCreateFundingPhaseTool constructs CreateFundingPhaseTool with human-approval gating.
func NewCreateFundingPhaseTool(tc Context) ai.FunctionTool[CreateFundingPhaseInput] {
	return ai.Function("CreateFundingPhaseTool",
		"Create a funding phase linked to an investor agreement and submit it for investor approval.",
		func(ctx context.Context, in CreateFundingPhaseInput) (string, error) {
			allowed, err := tc.allows(ctx, "manageFinance")
			if err != nil {
				tc.logToolError(ctx, "CreateFundingPhaseTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Not authorized to create funding phases.")
			}

			requestedMinor, okAmt := parsePositiveMinorAmount(in.RequestedAmount)
			name := strings.TrimSpace(in.Name)
			if !okAmt || name == "" {
				return errorResult("Phase name and positive requested_amount are required.")
			}

			farm, farmFound, err := teamModelByID[models.Farm](ctx, tc.Team.ID, in.FarmID)
			if err != nil {
				tc.logToolError(ctx, "CreateFundingPhaseTool", "find_farm", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			agreement, agFound, err := teamModelByID[models.InvestorAgreement](ctx, tc.Team.ID, in.InvestorAgreementID)
			if err != nil {
				tc.logToolError(ctx, "CreateFundingPhaseTool", "find_agreement", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !farmFound || !agFound || agreement.FarmID != farm.ID {
				return errorResult("The farm and investor agreement must belong together in this workspace.")
			}

			if in.ProductionCycleID > 0 {
				exists, err := model.Query[models.ProductionCycle]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("farm_id", farm.ID).
					WhereEq("id", in.ProductionCycleID).
					Exists(ctx)
				if err != nil {
					tc.logToolError(ctx, "CreateFundingPhaseTool", "check_cycle", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				if !exists {
					return errorResult("The production cycle does not belong to the selected farm.")
				}
			}

			var expectedOn *date.Date
			if strings.TrimSpace(in.ExpectedOn) != "" {
				d, ok := parseDateString(in.ExpectedOn)
				if !ok {
					return errorResult("expected_on must use YYYY-MM-DD format.")
				}
				expectedOn = &d
			}

			phase, err := finance.CreateFundingPhase(ctx, tc.Team, tc.User, finance.CreateFundingPhaseInput{
				FarmID:                        farm.ID,
				ProductionCycleID:             int64PtrIfPositive(in.ProductionCycleID),
				InvestorAgreementID:           &agreement.ID,
				Name:                          name,
				Milestone:                     strPtrIfNonEmpty(in.Milestone),
				Status:                        enums.FundingPhaseStatusRequested.String(),
				InvestorVisibilityStatus:      enums.InvestorVisibilityStatusApproved.String(),
				PlannedAmountMinor:            requestedMinor,
				RequestedAmountMinor:          requestedMinor,
				ApprovedAmountMinor:           0,
				ExternallyReleasedAmountMinor: 0,
				ExpectedOn:                    expectedOn,
				Notes:                         strPtrIfNonEmpty(in.Notes),
			})
			if err != nil {
				var vErr *finance.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error())
				}
				tc.logToolError(ctx, "CreateFundingPhaseTool", "create_funding_phase", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			phaseID := phase.ID
			tc.recordAssistantAudit(ctx, "funding_phase_requested", model.MorphName[models.FundingPhase](), &phaseID, map[string]any{
				"funding_phase_id": phase.ID,
			})

			return encodeResult(map[string]any{
				"created":          true,
				"funding_phase_id": phase.ID,
				"name":             phase.Name,
				"status":           phase.Status,
				"requested_amount": support.ToDecimal(phase.RequestedAmountMinor),
				"currency":         phase.Currency,
			})
		},
	).NeedsApproval()
}

// RecordFundingReleaseInput defines JSON schema inputs for RecordFundingReleaseTool.
type RecordFundingReleaseInput struct {
	FundingPhaseID int64  `json:"funding_phase_id"`
	Amount         string `json:"amount" description:"Decimal released amount, e.g. 150000.00"`
	ReleasedOn     string `json:"released_on" description:"YYYY-MM-DD"`
}

// NewRecordFundingReleaseTool constructs RecordFundingReleaseTool with human-approval gating.
func NewRecordFundingReleaseTool(tc Context) ai.FunctionTool[RecordFundingReleaseInput] {
	return ai.Function("RecordFundingReleaseTool",
		"Record an external release against an investor-approved funding phase, which also updates the agreement recorded funding.",
		func(ctx context.Context, in RecordFundingReleaseInput) (string, error) {
			allowed, err := tc.allows(ctx, "manageFinance")
			if err != nil {
				tc.logToolError(ctx, "RecordFundingReleaseTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Not authorized to record funding releases.")
			}

			amountMinor, okAmt := parsePositiveMinorAmount(in.Amount)
			releasedOn, okDate := parseDateString(in.ReleasedOn)
			if !okAmt || !okDate {
				return errorResult("Positive decimal amount and YYYY-MM-DD released_on date are required.")
			}

			phase, found, err := teamModelByID[models.FundingPhase](ctx, tc.Team.ID, in.FundingPhaseID)
			if err != nil {
				tc.logToolError(ctx, "RecordFundingReleaseTool", "find_phase", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !found {
				return errorResult("Funding phase not found in this workspace.")
			}

			if err := finance.RecordFundingRelease(ctx, tc.Team, tc.User, phase.ID, amountMinor, releasedOn); err != nil {
				var vErr *finance.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error())
				}
				if errors.Is(err, finance.ErrForbidden) {
					return errorResult("Not authorized to record funding releases.")
				}
				tc.logToolError(ctx, "RecordFundingReleaseTool", "record_funding_release", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			refreshed, err := model.Find[models.FundingPhase](ctx, phase.ID)
			if err != nil {
				refreshed = phase
			}
			phaseID := refreshed.ID
			tc.recordAssistantAudit(ctx, "funding_phase_released", model.MorphName[models.FundingPhase](), &phaseID, map[string]any{
				"funding_phase_id": refreshed.ID,
			})

			return encodeResult(map[string]any{
				"released":         true,
				"funding_phase_id": refreshed.ID,
				"released_amount":  support.ToDecimal(refreshed.ExternallyReleasedAmountMinor),
				"currency":         refreshed.Currency,
				"released_on":      releasedOn.String(),
			})
		},
	).NeedsApproval()
}

// UpdateFundingRequestInput defines JSON schema inputs for UpdateFundingRequestTool.
type UpdateFundingRequestInput struct {
	FundingPhaseID  int64   `json:"funding_phase_id"`
	Name            *string `json:"name,omitempty"`
	RequestedAmount *string `json:"requested_amount,omitempty" description:"Updated decimal amount in the record currency."`
	Milestone       *string `json:"milestone,omitempty"`
	ExpectedOn      *string `json:"expected_on,omitempty" description:"Target date in YYYY-MM-DD."`
	Notes           *string `json:"notes,omitempty"`
}

// NewUpdateFundingRequestTool constructs UpdateFundingRequestTool with human-approval gating.
func NewUpdateFundingRequestTool(tc Context) ai.FunctionTool[UpdateFundingRequestInput] {
	return ai.Function("UpdateFundingRequestTool",
		"Edit an existing funding request awaiting an investor decision. Find the funding phase in GetFinanceSummaryTool. Supply only fields the user wants changed.",
		func(ctx context.Context, in UpdateFundingRequestInput) (string, error) {
			allowed, err := tc.allows(ctx, "manageFinance")
			if err != nil {
				tc.logToolError(ctx, "UpdateFundingRequestTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Only finance managers can edit funding requests.")
			}
			if in.FundingPhaseID <= 0 {
				return errorResult("A valid funding_phase_id is required.")
			}

			patch := finance.UpdateFundingRequestInput{}
			changed := false

			if in.Name != nil {
				n := strings.TrimSpace(*in.Name)
				if n == "" {
					return errorResult("name cannot be empty.")
				}
				patch.Name = &n
				changed = true
			}
			if in.RequestedAmount != nil && strings.TrimSpace(*in.RequestedAmount) != "" {
				minor, ok := parsePositiveMinorAmount(*in.RequestedAmount)
				if !ok {
					return errorResult("requested_amount must be a positive decimal amount.")
				}
				patch.RequestedAmountMinor = &minor
				changed = true
			}
			if in.Milestone != nil {
				patch.HasMilestone = true
				patch.Milestone = strPtrIfNonEmpty(*in.Milestone)
				changed = true
			}
			if in.ExpectedOn != nil {
				patch.HasExpectedOn = true
				if strings.TrimSpace(*in.ExpectedOn) != "" {
					d, ok := parseDateString(*in.ExpectedOn)
					if !ok {
						return errorResult("expected_on must use YYYY-MM-DD format.")
					}
					patch.ExpectedOn = &d
				}
				changed = true
			}
			if in.Notes != nil {
				patch.HasNotes = true
				patch.Notes = strPtrIfNonEmpty(*in.Notes)
				changed = true
			}

			if !changed {
				return errorResult("Provide at least one funding request detail to change.")
			}

			if _, err := finance.UpdateFundingRequest(ctx, tc.Team, tc.User, in.FundingPhaseID, patch); err != nil {
				if isNotFound(err) {
					return errorResult("Record not found in this workspace.")
				}
				if errors.Is(err, finance.ErrForbidden) {
					return errorResult("Only finance managers can edit funding requests.")
				}
				var vErr *finance.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error(), map[string]any{"fields": vErr.Fields})
				}
				tc.logToolError(ctx, "UpdateFundingRequestTool", "update_funding_request", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			return encodeResult(map[string]any{"updated": true, "funding_phase_id": in.FundingPhaseID})
		},
	).NeedsApproval()
}

// UpdateAgreementFundingInput defines JSON schema inputs for UpdateAgreementFundingTool.
type UpdateAgreementFundingInput struct {
	InvestorAgreementID int64  `json:"investor_agreement_id"`
	AmountFunded        string `json:"amount_funded" description:"New total recorded funding decimal amount, e.g. 400000.00"`
}

// NewUpdateAgreementFundingTool constructs UpdateAgreementFundingTool with human-approval gating.
func NewUpdateAgreementFundingTool(tc Context) ai.FunctionTool[UpdateAgreementFundingInput] {
	return ai.Function("UpdateAgreementFundingTool",
		"Update the recorded funded amount on an existing investor agreement.",
		func(ctx context.Context, in UpdateAgreementFundingInput) (string, error) {
			allowed, err := tc.allows(ctx, "manageInvestorAgreements")
			if err != nil {
				tc.logToolError(ctx, "UpdateAgreementFundingTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Not authorized to update investor agreement funding.")
			}

			fundedMinor, ok := parseNonNegativeMinorAmount(in.AmountFunded)
			if !ok {
				return errorResult("A valid non-negative decimal amount_funded is required.")
			}

			agreement, found, err := teamModelByID[models.InvestorAgreement](ctx, tc.Team.ID, in.InvestorAgreementID)
			if err != nil {
				tc.logToolError(ctx, "UpdateAgreementFundingTool", "find_agreement", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !found {
				return errorResult("Investor agreement not found in this workspace.")
			}

			updated, err := investors.UpdateInvestorAgreement(ctx, tc.Team, agreement.ID, tc.User, investors.UpdateAgreementInput{
				ProductionCycleID:             agreement.ProductionCycleID,
				Title:                         agreement.Title,
				Status:                        enums.InvestorAgreementStatus(agreement.Status),
				Currency:                      agreement.Currency,
				AmountCommittedMinor:          agreement.AmountCommittedMinor,
				UpdateAmountFunded:            true,
				AmountFundedMinor:             fundedMinor,
				CapitalRecoveryRule:           enums.CapitalRecoveryRule(agreement.CapitalRecoveryRule),
				InvestorProfitSharePercentage: agreement.InvestorProfitSharePercentage,
				FarmProfitSharePercentage:     agreement.FarmProfitSharePercentage,
				FundingModel:                  agreement.FundingModel,
				RoleResponsibilities:          agreement.RoleResponsibilities,
				PublicNotes:                   agreement.PublicNotes,
				InternalNotes:                 agreement.InternalNotes,
				StartsOn:                      agreement.StartsOn,
				EndsOn:                        agreement.EndsOn,
				SignedAt:                      agreement.SignedAt,
			})
			if err != nil {
				var vErr *investors.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error())
				}
				tc.logToolError(ctx, "UpdateAgreementFundingTool", "update_agreement", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			agID := updated.ID
			tc.recordAssistantAudit(ctx, "agreement_funding_updated", model.MorphName[models.InvestorAgreement](), &agID, map[string]any{
				"investor_agreement_id": updated.ID,
			})

			return encodeResult(map[string]any{
				"updated":               true,
				"investor_agreement_id": updated.ID,
				"title":                 updated.Title,
				"amount_funded":         support.ToDecimal(updated.AmountFundedMinor),
				"currency":              updated.Currency,
			})
		},
	).NeedsApproval()
}

// DecideApprovalRequestInput defines JSON schema inputs for DecideApprovalRequestTool.
type DecideApprovalRequestInput struct {
	ApprovalRequestID int64  `json:"approval_request_id"`
	ReviewToken       string `json:"review_token,omitempty" description:"Copy from ListPendingApprovalsTool when deciding an approval request."`
	Decision          string `json:"decision" ai:"enum=approved|rejected|clarification_requested"`
	ApprovedAmount    string `json:"approved_amount,omitempty" description:"Optional partial or full approved decimal amount"`
	Comment           string `json:"comment,omitempty"`
}

// NewDecideApprovalRequestTool constructs DecideApprovalRequestTool with human-approval gating.
func NewDecideApprovalRequestTool(tc Context) ai.FunctionTool[DecideApprovalRequestInput] {
	return ai.Function("DecideApprovalRequestTool",
		"Submit an investor decision (approved, rejected, or clarification_requested) on one of your pending approval requests.",
		func(ctx context.Context, in DecideApprovalRequestInput) (string, error) {
			allowed, err := tc.allows(ctx, "viewInvestorPortal")
			if err != nil {
				tc.logToolError(ctx, "DecideApprovalRequestTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			role, err := teamRole(ctx, &tc.User, tc.Team.ID)
			if err != nil {
				tc.logToolError(ctx, "DecideApprovalRequestTool", "team_role", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed || role != enums.TeamRoleInvestor {
				return errorResult("Only the assigned investor can decide investor approval requests.")
			}

			decision := enums.ApprovalRequestStatus(in.Decision)
			if decision != enums.ApprovalRequestStatusApproved &&
				decision != enums.ApprovalRequestStatusRejected &&
				decision != enums.ApprovalRequestStatusClarificationRequested {
				return errorResult("Decision must be approved, rejected, or clarification_requested.")
			}

			approvalReq, err := model.Query[models.ApprovalRequest]().
				With("investor_agreement").
				WhereEq("team_id", tc.Team.ID).
				WhereEq("id", in.ApprovalRequestID).
				First(ctx)
			if err != nil {
				if isNotFound(err) {
					return errorResult("Approval request not found for your investor agreements.")
				}
				tc.logToolError(ctx, "DecideApprovalRequestTool", "find_approval_request", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if approvalReq.InvestorAgreement == nil || approvalReq.InvestorAgreement.InvestorID != tc.User.ID {
				return errorResult("Approval request not found for your investor agreements.")
			}

			var approvedMinor *int64
			if strings.TrimSpace(in.ApprovedAmount) != "" {
				m, ok := parsePositiveMinorAmount(in.ApprovedAmount)
				if !ok {
					return errorResult("approved_amount must be a positive decimal amount.")
				}
				approvedMinor = &m
			}

			decided, err := investors.DecideApprovalRequest(
				ctx, tc.Team, approvalReq.ID, tc.User, decision,
				approvedMinor, strPtrIfNonEmpty(in.Comment), strPtrIfNonEmpty(in.ReviewToken),
			)
			if err != nil {
				var vErr *investors.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error())
				}
				if errors.Is(err, investors.ErrForbidden) {
					return errorResult("Only the assigned investor can decide investor approval requests.")
				}
				if errors.Is(err, investors.ErrNotFound) {
					return errorResult("Approval request not found for your investor agreements.")
				}
				tc.logToolError(ctx, "DecideApprovalRequestTool", "decide_approval_request", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			decID := decided.ID
			tc.recordAssistantAudit(ctx, "approval_decided", model.MorphName[models.ApprovalRequest](), &decID, map[string]any{
				"approval_request_id": decided.ID,
			})

			var approvedAmount *string
			if decided.ApprovedAmountMinor != nil {
				s := support.ToDecimal(*decided.ApprovedAmountMinor)
				approvedAmount = &s
			}

			return encodeResult(map[string]any{
				"decided":             true,
				"approval_request_id": decided.ID,
				"status":              decided.Status,
				"approved_amount":     approvedAmount,
				"currency":            decided.Currency,
			})
		},
	).NeedsApproval()
}

// ReplyToClarificationInput defines JSON schema inputs for ReplyToClarificationTool.
type ReplyToClarificationInput struct {
	ApprovalRequestID int64  `json:"approval_request_id"`
	Body              string `json:"body" description:"The exact reply to send to the investor."`
}

// NewReplyToClarificationTool constructs ReplyToClarificationTool with human-approval gating.
func NewReplyToClarificationTool(tc Context) ai.FunctionTool[ReplyToClarificationInput] {
	return ai.Function("ReplyToClarificationTool",
		"Post the farm team's reply directly on a request awaiting investor clarification. Use ListPendingApprovalsTool to read the decision comment and identify the request.",
		func(ctx context.Context, in ReplyToClarificationInput) (string, error) {
			canReply, err := investors.CanReplyToClarification(ctx, &tc.User, &tc.Team)
			if err != nil {
				tc.logToolError(ctx, "ReplyToClarificationTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !canReply {
				return errorResult("You do not have permission to reply to clarification requests.")
			}

			body := strings.TrimSpace(in.Body)
			if in.ApprovalRequestID <= 0 || body == "" {
				return errorResult("Valid approval_request_id and reply body are required.")
			}

			if _, err := investors.ReplyToClarification(ctx, tc.Team, tc.User, in.ApprovalRequestID, body); err != nil {
				if errors.Is(err, investors.ErrNotFound) {
					return errorResult("Record not found in this workspace.")
				}
				if errors.Is(err, investors.ErrForbidden) {
					return errorResult("You do not have permission to reply to clarification requests.")
				}
				var vErr *investors.ValidationError
				if errors.As(err, &vErr) {
					return errorResult(vErr.Error(), map[string]any{"fields": map[string]string{vErr.Field: vErr.Message}})
				}
				tc.logToolError(ctx, "ReplyToClarificationTool", "reply_to_clarification", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			return encodeResult(map[string]any{
				"replied":             true,
				"approval_request_id": in.ApprovalRequestID,
			})
		},
	).NeedsApproval()
}
