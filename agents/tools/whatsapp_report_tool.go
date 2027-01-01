package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	pdf "github.com/spatie/laravel-pdf-go"
	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/investors"
	"app/enums"
	"app/models"
	"app/services"
)

const whatsAppXlsxMimeType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// SendWhatsappReportPdfInput defines JSON schema inputs for SendWhatsappReportPdfTool.
type SendWhatsappReportPdfInput struct {
	ReportType          string `json:"report_type" description:"Which styled PDF report or Excel (.xlsx) export to generate and send to WhatsApp." ai:"enum=investor_statement|cycle_summary|budget_variance|activity_log"`
	InvestorAgreementID int64  `json:"investor_agreement_id,omitempty" description:"Investor agreement ID for investor_statement when the workspace has multiple agreements."`
	ProductionCycleID   int64  `json:"production_cycle_id,omitempty" description:"Production cycle ID for cycle_summary when the workspace has multiple cycles."`
	BudgetID            int64  `json:"budget_id,omitempty" description:"Budget ID for budget_variance when the workspace has multiple budgets."`
	FarmID              int64  `json:"farm_id,omitempty" description:"Farm ID for activity_log when the workspace has multiple farms."`
	PeriodStart         string `json:"period_start,omitempty" description:"Optional start date (YYYY-MM-DD). Defaults to agreement/budget start date, start of year, or 30 days ago for activity_log."`
	PeriodEnd           string `json:"period_end,omitempty" description:"Optional end date (YYYY-MM-DD). Defaults to budget end date or today."`
}

// NewSendWhatsappReportPdfTool constructs SendWhatsappReportPdfTool reusing services.GenerateCycleSummaryPDF,
// actions/investors.RenderStatementHTML, actions/finance.BuildBudgetVarianceExport,
// actions/farmops.QueryActivityExportRows / services.BuildActivityLogXLSX, and services.From(ctx).WhatsApp.
func NewSendWhatsappReportPdfTool(tc Context) ai.FunctionTool[SendWhatsappReportPdfInput] {
	return ai.Function("SendWhatsappReportPdfTool",
		"Generate and send a styled Farmwell PDF report (investor_statement, cycle_summary) or Excel (.xlsx) export (budget_variance, activity_log) directly into the user's WhatsApp chat.",
		func(ctx context.Context, in SendWhatsappReportPdfInput) (string, error) {
			if strings.TrimSpace(tc.RecipientWaID) == "" {
				return errorResult("Unable to generate or send the report right now. Please try again shortly.")
			}

			switch in.ReportType {
			case "investor_statement":
				return sendInvestorStatementPDF(ctx, tc, in)
			case "cycle_summary":
				return sendCycleSummaryPDF(ctx, tc, in)
			case "budget_variance":
				return sendBudgetVarianceExcel(ctx, tc, in)
			case "activity_log":
				return sendActivityLogExcel(ctx, tc, in)
			default:
				return errorResult("Unsupported report type. Use investor_statement, cycle_summary, budget_variance, or activity_log.")
			}
		},
	)
}

func sendInvestorStatementPDF(ctx context.Context, tc Context, in SendWhatsappReportPdfInput) (string, error) {
	canPortal, err := tc.allows(ctx, "viewInvestorPortal")
	if err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "authorize_portal", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}
	canAgreements, err := tc.allows(ctx, "viewInvestorAgreements")
	if err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "authorize_agreements", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}
	if !canPortal && !canAgreements {
		return errorResult("Not authorized to view investor statements.")
	}

	role, err := teamRole(ctx, &tc.User, tc.Team.ID)
	if err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "team_role", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}
	investorOnly := !canAgreements || role == enums.TeamRoleInvestor

	q := model.Query[models.InvestorAgreement]().
		WhereEq("team_id", tc.Team.ID).
		WhereIn("status", []string{
			enums.InvestorAgreementStatusActive.String(),
			enums.InvestorAgreementStatusCompleted.String(),
		})
	if investorOnly {
		q = q.WhereEq("investor_id", tc.User.ID)
	}

	var agreement models.InvestorAgreement
	if in.InvestorAgreementID > 0 {
		ag, err := q.WhereEq("id", in.InvestorAgreementID).First(ctx)
		if err != nil {
			if isNotFound(err) {
				return errorResult("Investor agreement not found.")
			}
			tc.logToolError(ctx, "SendWhatsappReportPdfTool", "find_agreement", err)
			return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
		}
		agreement = ag
	} else {
		agreements, err := q.OrderBy("id").Get(ctx)
		if err != nil {
			tc.logToolError(ctx, "SendWhatsappReportPdfTool", "list_agreements", err)
			return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
		}
		if len(agreements) == 0 {
			return errorResult("No active or completed investor agreements found.")
		}
		if len(agreements) > 1 {
			choices := make([]map[string]any, 0, len(agreements))
			for _, ag := range agreements {
				choices = append(choices, map[string]any{"id": ag.ID, "title": ag.Title})
			}
			return errorResult("Multiple investor agreements exist. Specify investor_agreement_id.", map[string]any{
				"agreements": choices,
			})
		}
		agreement = agreements[0]
	}

	today := date.Today(ctx)
	start := fmt.Sprintf("%04d-01-01", today.Year)
	if agreement.StartsOn != nil && !agreement.StartsOn.IsZero() {
		start = agreement.StartsOn.String()
	}
	if strings.TrimSpace(in.PeriodStart) != "" {
		parsed, ok := parseDateString(in.PeriodStart)
		if !ok {
			return errorResult("period_start must use YYYY-MM-DD format.")
		}
		start = parsed.String()
	}

	end := today.String()
	if strings.TrimSpace(in.PeriodEnd) != "" {
		parsed, ok := parseDateString(in.PeriodEnd)
		if !ok {
			return errorResult("period_end must use YYYY-MM-DD format.")
		}
		end = parsed.String()
	}

	if start > end {
		return errorResult("period_start must be on or before period_end.")
	}

	var summaryText *string
	if eligible, err := investors.FindEligibleStatementSummary(ctx, agreement, start, end, nil); err == nil && eligible != nil {
		txt := eligible.FinalText
		summaryText = &txt
	}

	html, err := investors.RenderStatementHTML(ctx, agreement, start, end, summaryText)
	if err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "render_statement_html", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}
	pdfBytes, err := pdf.From(ctx).HTML(html).Format(pdf.A4).Bytes(ctx)
	if err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "render_statement_pdf", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}

	svcs := services.From(ctx)
	if svcs == nil || svcs.WhatsApp == nil {
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}

	filename := slugifyReportFilename(agreement.Title+"-statement-"+start+"-to-"+end) + ".pdf"
	caption := fmt.Sprintf("📄 Investor Statement — %s (%s to %s)", agreement.Title, start, end)

	if err := svcs.WhatsApp.SendDocument(ctx, tc.RecipientWaID, pdfBytes, filename, caption); err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "send_statement_document", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}

	return encodeResult(map[string]any{
		"sent":         true,
		"report_type":  "investor_statement",
		"filename":     filename,
		"agreement":    agreement.Title,
		"period_start": start,
		"period_end":   end,
	})
}

func sendCycleSummaryPDF(ctx context.Context, tc Context, in SendWhatsappReportPdfInput) (string, error) {
	allowed, err := tc.allows(ctx, "viewFieldWork")
	if err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "authorize_field_work", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}
	if !allowed {
		return errorResult("Not authorized to view production cycle summaries.")
	}

	q := model.Query[models.ProductionCycle]().
		With("farm").
		WhereEq("team_id", tc.Team.ID)

	var cycle models.ProductionCycle
	if in.ProductionCycleID > 0 {
		c, err := q.WhereEq("id", in.ProductionCycleID).First(ctx)
		if err != nil {
			if isNotFound(err) {
				return errorResult("Production cycle not found.")
			}
			tc.logToolError(ctx, "SendWhatsappReportPdfTool", "find_cycle", err)
			return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
		}
		cycle = c
	} else {
		cycles, err := q.OrderBy("id").Get(ctx)
		if err != nil {
			tc.logToolError(ctx, "SendWhatsappReportPdfTool", "list_cycles", err)
			return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
		}
		if len(cycles) == 0 {
			return errorResult("No production cycles found in this workspace.")
		}
		if len(cycles) > 1 {
			choices := make([]map[string]any, 0, len(cycles))
			for _, c := range cycles {
				var farmName *string
				if c.Farm != nil {
					n := c.Farm.Name
					farmName = &n
				}
				choices = append(choices, map[string]any{
					"id":        c.ID,
					"name":      c.Name,
					"farm_name": farmName,
				})
			}
			return errorResult("Multiple production cycles exist. Specify production_cycle_id.", map[string]any{
				"cycles": choices,
			})
		}
		cycle = cycles[0]
	}

	var farm models.Farm
	if cycle.Farm != nil {
		farm = *cycle.Farm
	} else {
		f, found, err := teamModelByID[models.Farm](ctx, tc.Team.ID, cycle.FarmID)
		if err != nil || !found {
			if err != nil {
				tc.logToolError(ctx, "SendWhatsappReportPdfTool", "find_farm", err)
			}
			return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
		}
		farm = f
	}

	summary, err := farmops.BuildCycleSummaryExport(ctx, tc.Team, farm, cycle, tc.User)
	if err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "build_cycle_summary", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}

	pdfBytes, err := services.GenerateCycleSummaryPDF(ctx, summary.ToPDFData())
	if err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "generate_cycle_summary_pdf", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}

	svcs := services.From(ctx)
	if svcs == nil || svcs.WhatsApp == nil {
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}

	filename := slugifyReportFilename(farm.Name+"-"+cycle.Name+"-summary") + ".pdf"
	caption := fmt.Sprintf("📄 Cycle Summary — %s (%s)", farm.Name, cycle.Name)

	if err := svcs.WhatsApp.SendDocument(ctx, tc.RecipientWaID, pdfBytes, filename, caption); err != nil {
		tc.logToolError(ctx, "SendWhatsappReportPdfTool", "send_cycle_summary_document", err)
		return errorResult("Unable to generate or send the PDF report right now. Please try again shortly.")
	}

	return encodeResult(map[string]any{
		"sent":        true,
		"report_type": "cycle_summary",
		"filename":    filename,
		"farm":        farm.Name,
		"cycle":       cycle.Name,
	})
}

func sendBudgetVarianceExcel(ctx context.Context, tc Context, in SendWhatsappReportPdfInput) (string, error) {
	allowed, err := tc.allows(ctx, "manageFinance")
	if err != nil {
		return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
	}
	if !allowed {
		return errorResult("Not authorized to export budget variance spreadsheets.")
	}

	q := model.Query[models.Budget]().WhereEq("team_id", tc.Team.ID)

	var budget models.Budget
	if in.BudgetID > 0 {
		b, err := q.WhereEq("id", in.BudgetID).First(ctx)
		if err != nil {
			if isNotFound(err) {
				return errorResult("Budget not found.")
			}
			return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
		}
		budget = b
	} else {
		budgets, err := q.OrderBy("id").Get(ctx)
		if err != nil {
			return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
		}
		if len(budgets) == 0 {
			return errorResult("No budgets found in this workspace.")
		}
		if len(budgets) > 1 {
			choices := make([]map[string]any, 0, len(budgets))
			for _, b := range budgets {
				choices = append(choices, map[string]any{"id": b.ID, "name": b.Name})
			}
			return errorResult("Multiple budgets exist. Specify budget_id.", map[string]any{
				"budgets": choices,
			})
		}
		budget = budgets[0]
	}

	today := date.Today(ctx)
	defaultStart, _ := parseDateString(fmt.Sprintf("%04d-01-01", today.Year))
	if budget.PeriodStartOn != nil && !budget.PeriodStartOn.IsZero() {
		defaultStart = *budget.PeriodStartOn
	}
	defaultEnd := today
	if budget.PeriodEndOn != nil && !budget.PeriodEndOn.IsZero() {
		defaultEnd = *budget.PeriodEndOn
	}

	startDate, endDate, errMsg := resolveReportPeriod(defaultStart, defaultEnd, in.PeriodStart, in.PeriodEnd)
	if errMsg != "" {
		return errorResult(errMsg)
	}
	start := startDate.String()
	end := endDate.String()

	xlsxBytes, err := finance.BuildBudgetVarianceExport(ctx, budget, start, end)
	if err != nil {
		if limitErr, ok := errors.AsType[*services.ExportRowLimitError](err); ok {
			return errorResult(limitErr.Error())
		}
		if valErr, ok := errors.AsType[*finance.ValidationError](err); ok {
			return errorResult(valErr.Error())
		}
		return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
	}

	svcs := services.From(ctx)
	if svcs == nil || svcs.WhatsApp == nil {
		return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
	}

	filename := slugifyReportFilename(budget.Name+"-budget-variance-"+start+"-to-"+end) + ".xlsx"
	caption := fmt.Sprintf("📊 Budget Variance — %s (%s to %s)", budget.Name, start, end)

	if err := svcs.WhatsApp.SendDocumentWithMime(ctx, tc.RecipientWaID, xlsxBytes, whatsAppXlsxMimeType, filename, caption); err != nil {
		return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
	}

	return encodeResult(map[string]any{
		"sent":         true,
		"report_type":  "budget_variance",
		"filename":     filename,
		"budget":       budget.Name,
		"period_start": start,
		"period_end":   end,
	})
}

func sendActivityLogExcel(ctx context.Context, tc Context, in SendWhatsappReportPdfInput) (string, error) {
	allowed, err := tc.allows(ctx, "manageFarmOperations")
	if err != nil {
		return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
	}
	if !allowed {
		return errorResult("Not authorized to export field diary activity logs.")
	}

	q := model.Query[models.Farm]().WhereEq("team_id", tc.Team.ID)

	var farm models.Farm
	if in.FarmID > 0 {
		f, err := q.WhereEq("id", in.FarmID).First(ctx)
		if err != nil {
			if isNotFound(err) {
				return errorResult("Farm not found.")
			}
			return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
		}
		farm = f
	} else {
		farms, err := q.OrderBy("id").Get(ctx)
		if err != nil {
			return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
		}
		if len(farms) == 0 {
			return errorResult("No farms found in this workspace.")
		}
		if len(farms) > 1 {
			choices := make([]map[string]any, 0, len(farms))
			for _, f := range farms {
				choices = append(choices, map[string]any{"id": f.ID, "name": f.Name})
			}
			return errorResult("Multiple farms exist. Specify farm_id.", map[string]any{
				"farms": choices,
			})
		}
		farm = farms[0]
	}

	today := date.Today(ctx)
	startDate, endDate, errMsg := resolveReportPeriod(today.AddDays(-30), today, in.PeriodStart, in.PeriodEnd)
	if errMsg != "" {
		return errorResult(errMsg)
	}
	start := startDate.String()
	end := endDate.String()

	currency, err := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
	if err != nil || strings.TrimSpace(currency) == "" {
		currency = "NGN"
	}

	rows, err := farmops.QueryActivityExportRows(ctx, tc.Team.ID, farmops.ActivityExportFilters{
		FarmID:      farm.ID,
		PeriodStart: startDate,
		PeriodEnd:   endDate,
		Currency:    currency,
	})
	if err != nil {
		if limitErr, ok := errors.AsType[*services.ExportRowLimitError](err); ok {
			return errorResult(limitErr.Error())
		}
		if valErr, ok := errors.AsType[*farmops.ValidationError](err); ok {
			return errorResult(valErr.Error())
		}
		return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
	}

	xlsxBytes, err := services.BuildActivityLogXLSX(currency, rows)
	if err != nil {
		if limitErr, ok := errors.AsType[*services.ExportRowLimitError](err); ok {
			return errorResult(limitErr.Error())
		}
		return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
	}

	svcs := services.From(ctx)
	if svcs == nil || svcs.WhatsApp == nil {
		return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
	}

	filename := slugifyReportFilename(farm.Name+"-activity-log-"+start+"-to-"+end) + ".xlsx"
	caption := fmt.Sprintf("📊 Activity Log — %s (%s to %s)", farm.Name, start, end)

	if err := svcs.WhatsApp.SendDocumentWithMime(ctx, tc.RecipientWaID, xlsxBytes, whatsAppXlsxMimeType, filename, caption); err != nil {
		return errorResult("Unable to generate or send the Excel export right now. Please try again shortly.")
	}

	return encodeResult(map[string]any{
		"sent":         true,
		"report_type":  "activity_log",
		"filename":     filename,
		"farm":         farm.Name,
		"period_start": start,
		"period_end":   end,
	})
}

func resolveReportPeriod(defaultStart, defaultEnd date.Date, startRaw, endRaw string) (date.Date, date.Date, string) {
	start := defaultStart
	if strings.TrimSpace(startRaw) != "" {
		parsed, ok := parseDateString(startRaw)
		if !ok {
			return date.Date{}, date.Date{}, "period_start must use YYYY-MM-DD format."
		}
		start = parsed
	}

	end := defaultEnd
	if strings.TrimSpace(endRaw) != "" {
		parsed, ok := parseDateString(endRaw)
		if !ok {
			return date.Date{}, date.Date{}, "period_end must use YYYY-MM-DD format."
		}
		end = parsed
	}

	if start.String() > end.String() {
		return date.Date{}, date.Date{}, "period_start must be on or before period_end."
	}

	return start, end, ""
}

func slugifyReportFilename(raw string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (unicode.IsLetter(r) || unicode.IsDigit(r)) && r <= unicode.MaxASCII {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if b.Len() > 0 && !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "farmwell-report"
	}
	return res
}
