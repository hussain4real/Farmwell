package services

import (
	"fmt"
	"math"
	"sort"

	"github.com/xuri/excelize/v2"
)

const (
	MaxExportRows    = 1000
	defaultSheetName = "Sheet1"
)

// ExportRowLimitError is returned when an export exceeds MaxExportRows.
type ExportRowLimitError struct {
	Field   string
	Message string
}

func (e *ExportRowLimitError) Error() string {
	return e.Message
}

// ActivityLogExportRow mirrors App\Actions\FarmOperations\ActivityLogExport row fields.
type ActivityLogExportRow struct {
	ActivityDate   string
	FarmName       string
	ProductionUnit *string
	Commodity      *string
	ActivityType   string
	Description    *string
	InputsUsed     *string
	LabourUsed     *string
	Cost           *float64
	Remarks        *string
	NextActivity   *string
	StatusLabel    string
	EvidenceCount  int
}

func BuildActivityLogXLSX(currency string, rows []ActivityLogExportRow) ([]byte, error) {
	if len(rows) > MaxExportRows {
		return nil, &ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d activities match. Shorten the period or narrow the filters.", MaxExportRows),
		}
	}

	grid := make([][]any, 0, len(rows)+1)
	grid = append(grid, []any{
		"Date", "Farm", "Production unit", "Commodity", "Activity type", "Description",
		"Inputs", "Labour", "Cost (" + currency + ")", "Remarks", "Next activity", "Status", "Evidence files",
	})
	for _, row := range rows {
		grid = append(grid, []any{
			row.ActivityDate,
			row.FarmName,
			row.ProductionUnit,
			row.Commodity,
			row.ActivityType,
			row.Description,
			row.InputsUsed,
			row.LabourUsed,
			row.Cost,
			row.Remarks,
			row.NextActivity,
			row.StatusLabel,
			row.EvidenceCount,
		})
	}

	return buildXLSXBytes(grid, nil)
}

// BudgetVarianceCategory mirrors planned budget sums per category in BudgetVarianceExport.
type BudgetVarianceCategory struct {
	CategoryID         int64
	CategoryName       string
	PlannedAmountMinor int64
}

// BudgetVarianceExpense mirrors spendable expenses exported by BudgetVarianceExport.
type BudgetVarianceExpense struct {
	IncurredOn       string
	CategoryID       int64
	AmountMinor      int64
	StatusLabel      string
	Description      *string
	Notes            *string
	FarmActivityID   *int64
	FarmActivityType *string
}

type BudgetVarianceExportInput struct {
	BudgetName  string
	FarmName    string
	PeriodStart string
	PeriodEnd   string
	Currency    string
	Categories  []BudgetVarianceCategory
	Expenses    []BudgetVarianceExpense
}

func BuildBudgetVarianceXLSX(input BudgetVarianceExportInput) ([]byte, error) {
	if len(input.Expenses) > MaxExportRows {
		return nil, &ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d expenses match. Choose a shorter period.", MaxExportRows),
		}
	}

	planned := make(map[int64]int64, len(input.Categories))
	names := make(map[int64]string, len(input.Categories))
	categorySet := make(map[int64]struct{}, len(input.Categories))
	var totalPlanned int64

	for _, cat := range input.Categories {
		planned[cat.CategoryID] += cat.PlannedAmountMinor
		totalPlanned += cat.PlannedAmountMinor
		if cat.CategoryName != "" {
			names[cat.CategoryID] = cat.CategoryName
		}
		categorySet[cat.CategoryID] = struct{}{}
	}

	spent := make(map[int64]int64)
	var totalSpent int64
	for _, exp := range input.Expenses {
		spent[exp.CategoryID] += exp.AmountMinor
		totalSpent += exp.AmountMinor
		categorySet[exp.CategoryID] = struct{}{}
	}

	categoryIDs := make([]int64, 0, len(categorySet))
	for id := range categorySet {
		categoryIDs = append(categoryIDs, id)
	}
	categoryLabel := func(id int64) string {
		if name := names[id]; name != "" {
			return name
		}
		return "Uncategorized"
	}
	sort.Slice(categoryIDs, func(i, j int) bool {
		li, lj := categoryLabel(categoryIDs[i]), categoryLabel(categoryIDs[j])
		if li != lj {
			return li < lj
		}
		return categoryIDs[i] < categoryIDs[j]
	})

	rows := make([][]any, 0, len(categoryIDs)+len(input.Expenses)+8)
	rows = append(rows,
		[]any{"Budget variance", input.BudgetName},
		[]any{"Farm", input.FarmName},
		[]any{"Expense period", input.PeriodStart, input.PeriodEnd},
		[]any{"Currency", input.Currency},
		[]any{"Category", "Full budget", "Period spend", "Variance (budget less spend)", "Remaining balance"},
	)

	for _, id := range categoryIDs {
		rows = append(rows, budgetVarianceSummaryRow(categoryLabel(id), planned[id], spent[id]))
	}
	rows = append(rows,
		budgetVarianceSummaryRow("Total", totalPlanned, totalSpent),
		[]any{},
		[]any{"Expense date", "Category", "Amount", "Status", "Expense description", "Recorded notes", "Linked field activity"},
	)

	for _, exp := range input.Expenses {
		var catName *string
		if name, ok := names[exp.CategoryID]; ok && name != "" {
			n := name
			catName = &n
		}
		var activity *string
		if exp.FarmActivityID != nil {
			actType := ""
			if exp.FarmActivityType != nil {
				actType = *exp.FarmActivityType
			}
			label := fmt.Sprintf("#%d %s", *exp.FarmActivityID, actType)
			activity = &label
		}
		rows = append(rows, []any{
			exp.IncurredOn,
			catName,
			float64(exp.AmountMinor) / 100.0,
			exp.StatusLabel,
			exp.Description,
			exp.Notes,
			activity,
		})
	}

	widths := map[string]float64{
		"A": 28, "B": 26, "C": 18, "D": 30, "E": 45, "F": 45, "G": 32,
	}
	return buildXLSXBytes(rows, widths)
}

func budgetVarianceSummaryRow(label string, plannedMinor, spentMinor int64) []any {
	variance := plannedMinor - spentMinor
	return []any{
		label,
		float64(plannedMinor) / 100.0,
		float64(spentMinor) / 100.0,
		float64(variance) / 100.0,
		float64(max(0, variance)) / 100.0,
	}
}

// HarvestExportRow mirrors App\Actions\Harvests\HarvestExport row fields.
type HarvestExportRow struct {
	ID              int64
	HarvestedOn     string
	FarmName        string
	ProductionCycle *string
	ProductionUnit  *string
	CommodityName   string
	StageLabel      string
	SequenceNumber  int
	Quantity        float64
	QuantityUnit    string
	SoldQuantity    float64
	StatusLabel     string
	QualityNotes    *string
	LabourCostMinor int64
	Currency        string
}

func BuildHarvestXLSX(periodEnd string, rows []HarvestExportRow) ([]byte, error) {
	if len(rows) > MaxExportRows {
		return nil, &ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d harvest records match. Choose a shorter period or narrow the filters.", MaxExportRows),
		}
	}

	grid := make([][]any, 0, len(rows)+1)
	grid = append(grid, []any{
		"Harvest ID", "Harvest date", "Farm", "Production cycle", "Production unit", "Commodity",
		"Stage", "Sequence", "Recorded quantity", "Quantity unit", "Sold through " + periodEnd,
		"Unsold through " + periodEnd, "Status at export", "Quality notes", "Labour cost", "Currency",
	})
	for _, row := range rows {
		sold := round2(row.SoldQuantity)
		unsold := max(0.0, round2(row.Quantity-sold))
		grid = append(grid, []any{
			row.ID,
			row.HarvestedOn,
			row.FarmName,
			row.ProductionCycle,
			row.ProductionUnit,
			row.CommodityName,
			row.StageLabel,
			row.SequenceNumber,
			row.Quantity,
			row.QuantityUnit,
			sold,
			unsold,
			row.StatusLabel,
			row.QualityNotes,
			float64(row.LabourCostMinor) / 100.0,
			row.Currency,
		})
	}

	widths := map[string]float64{
		"A": 13, "B": 16, "C": 26, "D": 24, "E": 24, "F": 22, "G": 16, "H": 12,
		"I": 19, "J": 16, "K": 26, "L": 28, "M": 22, "N": 45, "O": 15, "P": 12,
	}
	return buildXLSXBytes(grid, widths)
}

// SalesExportRow mirrors App\Actions\Harvests\SalesExport row fields.
type SalesExportRow struct {
	ID                   int64
	SoldOn               string
	FarmName             string
	ProductionCycle      *string
	HarvestRecordID      *int64
	CommodityID          int64
	CommodityName        string
	BuyerName            string
	Quantity             float64
	QuantityUnit         string
	UnitPriceMinor       int64
	GrossAmountMinor     int64
	DeductionAmountMinor int64
	NetAmountMinor       int64
	Currency             string
	PaymentStatusLabel   string
	Reference            *string
}

func BuildSalesXLSX(periodStart, periodEnd string, rows []SalesExportRow) ([]byte, error) {
	if len(rows) > MaxExportRows {
		return nil, &ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d sales match. Choose a shorter period or narrow the filters.", MaxExportRows),
		}
	}

	grid := make([][]any, 0, len(rows)+8)
	grid = append(grid,
		[]any{"Sales register", periodStart, periodEnd},
		[]any{
			"Sale ID", "Sale date", "Farm", "Production cycle", "Harvest ID", "Commodity", "Buyer",
			"Quantity", "Unit", "Unit price", "Gross sales", "Deductions", "Net sales", "Currency", "Payment status at export", "Reference",
		},
	)

	type salesGroupKey struct {
		commodityID  int64
		quantityUnit string
		currency     string
	}
	type salesGroup struct {
		commodityName string
		quantityUnit  string
		currency      string
		quantityCents int64
		grossMinor    int64
		deductMinor   int64
		netMinor      int64
	}
	var order []salesGroupKey
	groups := make(map[salesGroupKey]*salesGroup)

	for _, sale := range rows {
		grid = append(grid, []any{
			sale.ID,
			sale.SoldOn,
			sale.FarmName,
			sale.ProductionCycle,
			sale.HarvestRecordID,
			sale.CommodityName,
			sale.BuyerName,
			sale.Quantity,
			sale.QuantityUnit,
			float64(sale.UnitPriceMinor) / 100.0,
			float64(sale.GrossAmountMinor) / 100.0,
			float64(sale.DeductionAmountMinor) / 100.0,
			float64(sale.NetAmountMinor) / 100.0,
			sale.Currency,
			sale.PaymentStatusLabel,
			sale.Reference,
		})

		key := salesGroupKey{sale.CommodityID, sale.QuantityUnit, sale.Currency}
		g, ok := groups[key]
		if !ok {
			g = &salesGroup{
				commodityName: sale.CommodityName,
				quantityUnit:  sale.QuantityUnit,
				currency:      sale.Currency,
			}
			groups[key] = g
			order = append(order, key)
		}
		g.quantityCents += int64(math.Round(sale.Quantity * 100))
		g.grossMinor += sale.GrossAmountMinor
		g.deductMinor += sale.DeductionAmountMinor
		g.netMinor += sale.NetAmountMinor
	}

	grid = append(grid,
		[]any{"Totals by commodity, unit and currency"},
		[]any{"Commodity", "Unit", "Currency", "Quantity", "Gross sales", "Deductions", "Net sales"},
	)
	for _, key := range order {
		g := groups[key]
		grid = append(grid, []any{
			g.commodityName,
			g.quantityUnit,
			g.currency,
			float64(g.quantityCents) / 100.0,
			float64(g.grossMinor) / 100.0,
			float64(g.deductMinor) / 100.0,
			float64(g.netMinor) / 100.0,
		})
	}

	widths := map[string]float64{
		"A": 32, "B": 16, "C": 25, "D": 24, "E": 16, "F": 22, "G": 30, "H": 14,
		"I": 12, "J": 16, "K": 16, "L": 16, "M": 16, "N": 12, "O": 25, "P": 25,
	}
	return buildXLSXBytes(grid, widths)
}

// DistributionExportRow mirrors App\Actions\Harvests\DistributionExport row fields.
type DistributionExportRow struct {
	ID                            int64
	CalculatedAt                  string
	FarmName                      string
	ProductionCycle               *string
	InvestorAgreementID           int64
	AgreementTitle                string
	AgreementAmountFundedMinor    int64
	AgreementCurrency             string
	SaleRecordID                  int64
	Currency                      string
	SaleNetAmountMinor            int64
	PreviousCapitalRecoveredMinor int64
	CapitalRecoveredMinor         int64
	UnrecoveredCapitalMinor       int64
	GrossProfitMinor              int64
	NetProfitMinor                int64
	InvestorProfitSharePercentage float64
	FarmProfitSharePercentage     float64
	InvestorShareMinor            int64
	FarmShareMinor                int64
	StatusLabel                   string
	AcknowledgedAt                *string
	PaidAt                        *string
}

func BuildDistributionXLSX(periodStart, periodEnd string, rows []DistributionExportRow) ([]byte, error) {
	if len(rows) > MaxExportRows {
		return nil, &ExportRowLimitError{
			Field:   "period_end",
			Message: fmt.Sprintf("More than %d distributions match. Choose a shorter period or narrow the filters.", MaxExportRows),
		}
	}

	grid := make([][]any, 0, len(rows)+8)
	grid = append(grid,
		[]any{"Distribution register", periodStart, periodEnd},
		[]any{
			"Distribution ID", "Calculated at", "Farm", "Production cycle", "Agreement ID", "Agreement", "Sale ID",
			"Currency", "Net sale proceeds", "Previously recovered", "Capital recovered this sale", "Unrecovered capital",
			"Gross profit", "Net profit", "Investor split (%)", "Farm split (%)", "Investor profit share", "Farm profit share",
			"Investor allocation incl. capital", "Status at export", "Acknowledged at", "Paid at",
		},
	)

	type distGroupKey struct {
		agreementID int64
		currency    string
	}
	type distGroup struct {
		agreementID       int64
		agreementTitle    string
		amountFundedMinor int64
		agreementCurrency string
		currency          string
		recoveredMinor    int64
		netProfitMinor    int64
		investorMinor     int64
		farmMinor         int64
	}
	var order []distGroupKey
	groups := make(map[distGroupKey]*distGroup)

	for _, rec := range rows {
		grid = append(grid, []any{
			rec.ID,
			rec.CalculatedAt,
			rec.FarmName,
			rec.ProductionCycle,
			rec.InvestorAgreementID,
			rec.AgreementTitle,
			rec.SaleRecordID,
			rec.Currency,
			float64(rec.SaleNetAmountMinor) / 100.0,
			float64(rec.PreviousCapitalRecoveredMinor) / 100.0,
			float64(rec.CapitalRecoveredMinor) / 100.0,
			float64(rec.UnrecoveredCapitalMinor) / 100.0,
			float64(rec.GrossProfitMinor) / 100.0,
			float64(rec.NetProfitMinor) / 100.0,
			rec.InvestorProfitSharePercentage,
			rec.FarmProfitSharePercentage,
			float64(rec.InvestorShareMinor) / 100.0,
			float64(rec.FarmShareMinor) / 100.0,
			float64(rec.CapitalRecoveredMinor+rec.InvestorShareMinor) / 100.0,
			rec.StatusLabel,
			rec.AcknowledgedAt,
			rec.PaidAt,
		})

		key := distGroupKey{rec.InvestorAgreementID, rec.Currency}
		g, ok := groups[key]
		if !ok {
			g = &distGroup{
				agreementID:       rec.InvestorAgreementID,
				agreementTitle:    rec.AgreementTitle,
				amountFundedMinor: rec.AgreementAmountFundedMinor,
				agreementCurrency: rec.AgreementCurrency,
				currency:          rec.Currency,
			}
			groups[key] = g
			order = append(order, key)
		}
		g.recoveredMinor += rec.CapitalRecoveredMinor
		g.netProfitMinor += rec.NetProfitMinor
		g.investorMinor += rec.InvestorShareMinor
		g.farmMinor += rec.FarmShareMinor
	}

	grid = append(grid,
		[]any{"Totals for selected distributions"},
		[]any{
			"Agreement ID", "Agreement", "Funded capital at export", "Agreement currency", "Distribution currency",
			"Capital recovered", "Net profit", "Investor profit share", "Farm profit share", "Investor allocation incl. capital",
		},
	)
	for _, key := range order {
		g := groups[key]
		grid = append(grid, []any{
			g.agreementID,
			g.agreementTitle,
			float64(g.amountFundedMinor) / 100.0,
			g.agreementCurrency,
			g.currency,
			float64(g.recoveredMinor) / 100.0,
			float64(g.netProfitMinor) / 100.0,
			float64(g.investorMinor) / 100.0,
			float64(g.farmMinor) / 100.0,
			float64(g.recoveredMinor+g.investorMinor) / 100.0,
		})
	}

	widths := map[string]float64{
		"A": 32, "B": 28, "C": 26, "D": 24, "E": 24, "F": 26, "G": 16, "H": 22,
		"I": 20, "J": 30, "K": 26, "L": 22, "M": 16, "N": 16, "O": 19, "P": 16,
		"Q": 22, "R": 20, "S": 32, "T": 28, "U": 22, "V": 22,
	}
	return buildXLSXBytes(grid, widths)
}

func buildXLSXBytes(rows [][]any, widths map[string]float64) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	for col, width := range widths {
		if err := f.SetColWidth(defaultSheetName, col, col, width); err != nil {
			return nil, fmt.Errorf("excel: set column width %s: %w", col, err)
		}
	}

	for rIdx, row := range rows {
		for cIdx, val := range row {
			cell, err := excelize.CoordinatesToCellName(cIdx+1, rIdx+1)
			if err != nil {
				return nil, fmt.Errorf("excel: cell coordinate (%d,%d): %w", cIdx+1, rIdx+1, err)
			}
			if err := setStrictCellValue(f, defaultSheetName, cell, val); err != nil {
				return nil, fmt.Errorf("excel: set cell %s: %w", cell, err)
			}
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("excel: write workbook buffer: %w", err)
	}
	return buf.Bytes(), nil
}

// setStrictCellValue writes strings via SetCellStr so values starting with =, +, -, or @
// are always stored as literal text and never evaluated as formulas.
func setStrictCellValue(f *excelize.File, sheet, cell string, val any) error {
	switch v := val.(type) {
	case nil:
		return nil
	case string:
		return f.SetCellStr(sheet, cell, v)
	case *string:
		if v == nil {
			return nil
		}
		return f.SetCellStr(sheet, cell, *v)
	case int:
		return f.SetCellInt(sheet, cell, int64(v))
	case int64:
		return f.SetCellInt(sheet, cell, v)
	case *int64:
		if v == nil {
			return nil
		}
		return f.SetCellInt(sheet, cell, *v)
	case float64:
		return f.SetCellFloat(sheet, cell, v, -1, 64)
	case *float64:
		if v == nil {
			return nil
		}
		return f.SetCellFloat(sheet, cell, *v, -1, 64)
	default:
		return f.SetCellStr(sheet, cell, fmt.Sprint(v))
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
