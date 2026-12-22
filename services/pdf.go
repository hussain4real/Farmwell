package services

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"regexp"
	"strings"

	pdf "github.com/spatie/laravel-pdf-go"
	"github.com/yuin/goldmark"

	"app/resources"
)

type CycleStockTelemetry struct {
	CurrentCount         *int
	TotalMortality       int
	TotalCulled          int
	MortalityRatePercent *float64
}

type CycleFeedingTelemetry struct {
	TotalFeedKg        string
	FCR                *string
	EstimatedBiomassKg *string
}

type CyclePoultryTelemetry struct {
	TotalEggs   int
	TotalCrates string
}

type CycleAquacultureTelemetry struct {
	LatestPh              *string
	LatestDissolvedOxygen *string
	WaterStatus           string
}

func (t CycleAquacultureTelemetry) WaterStatusUpper() string {
	return strings.ToUpper(t.WaterStatus)
}

type CycleCropTelemetry struct {
	CurrentGrowthStageLabel *string
	StageProgressPercent    int
	TotalRainfallMm         string
	IrrigationCount         int
	LatestPestPressureLabel *string
	TotalHarvestedQuantity  string
}

type CycleTelemetryData struct {
	AgeDays     int
	LogCount    int
	Stock       CycleStockTelemetry
	Feeding     CycleFeedingTelemetry
	Poultry     CyclePoultryTelemetry
	Aquaculture CycleAquacultureTelemetry
	Crop        CycleCropTelemetry
}

type CycleWithdrawalHold struct {
	Title  string
	EndsOn *string
}

type CycleProfitabilityData struct {
	Currency       string
	DirectExpenses string
	InventoryUsage string
	HealthCosts    string
	HarvestLabour  string
	TotalCost      string
	NetRevenue     string
	GrossProfit    string
	MarginPercent  *string
}

type CycleLogEntry struct {
	LogDate            string
	ProductionUnitName *string
	MortalityCount     int
	FeedUsedKg         *string
	EggsCollected      *int
	WaterPh            *string
	RainfallMm         *string
	Notes              string
	RecordedBy         *string
}

type CycleSummaryData struct {
	TeamName          string
	FarmName          string
	CycleName         string
	FarmTypeLabel     string
	Domain            string // "poultry", "aquaculture", "crop", or other
	StatusLabel       string
	PlannedStartOn    string
	PlannedEndOn      *string
	Units             string
	Commodities       string
	Telemetry         CycleTelemetryData
	ActiveWithdrawals []CycleWithdrawalHold
	Profitability     *CycleProfitabilityData
	RecentLogs        []CycleLogEntry
	GeneratedAt       string
}

type InvestorStatementAmount struct {
	Label  string
	Amount string
}

type InvestorStatementHarvest struct {
	HarvestedOn   string
	CommodityName string
	Quantity      string
	QuantityUnit  string
}

type InvestorStatementData struct {
	AgreementTitle                string
	FarmName                      string
	ProductionCycleName           *string
	Start                         string
	End                           string
	InvestorProfitSharePercentage string
	FarmProfitSharePercentage     string
	CapitalRecoveryRuleLabel      string
	Currency                      string
	Amounts                       []InvestorStatementAmount
	Receipts                      int
	Harvests                      []InvestorStatementHarvest
	SummaryHTML                   template.HTML
	GeneratedAt                   string
}

var allowedSummaryTags = map[string]bool{
	"p": true, "strong": true, "em": true, "ul": true, "ol": true, "li": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "blockquote": true, "br": true,
}

var (
	htmlTagPattern     = regexp.MustCompile(`(?s)<(/?)([a-zA-Z0-9]+)(?:\s[^>]*)?>`)
	htmlCommentPattern = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// RenderSummaryMarkdown converts markdown text to sanitized HTML allowing only the
// subset of tags permitted by investor-statement.blade.php, with all attributes stripped.
func RenderSummaryMarkdown(markdown string) (template.HTML, error) {
	if strings.TrimSpace(markdown) == "" {
		return "", nil
	}

	var buf bytes.Buffer
	if err := goldmark.New().Convert([]byte(markdown), &buf); err != nil {
		return "", fmt.Errorf("reports: render summary markdown: %w", err)
	}

	withoutComments := htmlCommentPattern.ReplaceAllString(buf.String(), "")
	sanitized := htmlTagPattern.ReplaceAllStringFunc(withoutComments, func(tag string) string {
		parts := htmlTagPattern.FindStringSubmatch(tag)
		if len(parts) != 3 {
			return ""
		}
		slash := parts[1]
		name := strings.ToLower(parts[2])
		if !allowedSummaryTags[name] {
			return ""
		}
		if name == "br" && slash == "" {
			return "<br>"
		}
		return "<" + slash + name + ">"
	})

	return template.HTML(sanitized), nil
}

// RenderCycleSummaryHTML renders resources/views/reports/cycle-summary.html with data.
func RenderCycleSummaryHTML(data CycleSummaryData) (string, error) {
	return renderReportTemplate("reports/cycle-summary.html", data)
}

// RenderInvestorStatementHTML renders resources/views/reports/investor-statement.html with data.
func RenderInvestorStatementHTML(data InvestorStatementData) (string, error) {
	return renderReportTemplate("reports/investor-statement.html", data)
}

// GenerateCycleSummaryPDF renders the cycle summary report to PDF bytes via laravel-pdf-go.
// Uses the application's configured PDF driver (Cloudflare by default in bootstrap/app.go).
func GenerateCycleSummaryPDF(ctx context.Context, data CycleSummaryData) ([]byte, error) {
	html, err := RenderCycleSummaryHTML(data)
	if err != nil {
		return nil, err
	}
	return pdf.From(ctx).HTML(html).Format(pdf.A4).Bytes(ctx)
}

// GenerateInvestorStatementPDF renders the investor statement report to PDF bytes via laravel-pdf-go.
// Uses the application's configured PDF driver (Cloudflare by default in bootstrap/app.go).
func GenerateInvestorStatementPDF(ctx context.Context, data InvestorStatementData) ([]byte, error) {
	html, err := RenderInvestorStatementHTML(data)
	if err != nil {
		return nil, err
	}
	return pdf.From(ctx).HTML(html).Format(pdf.A4).Bytes(ctx)
}

func renderReportTemplate(path string, data any) (string, error) {
	tmpl, err := template.ParseFS(resources.Views, path)
	if err != nil {
		return "", fmt.Errorf("reports: parse template %s: %w", path, err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("reports: execute template %s: %w", path, err)
	}
	return buf.String(), nil
}
