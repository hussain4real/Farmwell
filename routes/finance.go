package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	mw "go.laravel.com/middleware"
	"go.laravel.com/routing"

	financehandler "app/handlers/finance"
	appmiddleware "app/middleware"
)

// RegisterFinance registers all team-scoped finance routes under /{current_team}/finance
// (mounted beneath middleware.TeamRoutePrefix to prevent ServeMux conflicts).
func RegisterFinance(route *routing.Router, _ *config.Config) {
	route.Prefix(appmiddleware.TeamRoutePrefix+"/finance").
		Name("finance.").
		Middleware(
			auth.Authenticate{},
			appmiddleware.EnsureContactIsVerified{},
			appmiddleware.EnsureTeamMembership{},
		).
		Group(func(route *routing.Router) {
			route.Get("/", financehandler.Dashboard).Name("index")

			route.Patch("/settings/currency", financehandler.UpdateCurrency).Name("settings.currency.update")

			route.Get("/budgets", financehandler.BudgetIndex).Name("budgets.index")
			route.Post("/budgets", financehandler.BudgetStore).Name("budgets.store")
			route.Patch("/budgets/{budget}", financehandler.BudgetUpdate).Where("budget", routing.Number).Name("budgets.update")

			route.Post("/budgets/{budget}/lines", financehandler.BudgetLineStore).Where("budget", routing.Number).Name("budget-lines.store")
			route.Patch("/budgets/{budget}/lines/{line}", financehandler.BudgetLineUpdate).
				Where("budget", routing.Number).
				Where("line", routing.Number).
				Name("budget-lines.update")

			route.Prefix("/budgets/{budget}/exports").Name("budget-exports.").Group(func(route *routing.Router) {
				route.Get("/", financehandler.BudgetExportIndex).Where("budget", routing.Number).Name("index")
				route.Post("/", financehandler.BudgetExportStore).
					Where("budget", routing.Number).
					Middleware(mw.ThrottlePerMinute(10).WithBucket("report-generation")).
					Name("store")
				route.Get("/{report_artifact}", financehandler.BudgetExportDownload).
					Where("budget", routing.Number).
					Where("report_artifact", routing.Number).
					Middleware(mw.ThrottlePerMinute(60).WithBucket("report-downloads")).
					Name("download")
			})

			route.Get("/expenses", financehandler.ExpenseIndex).Name("expenses.index")
			route.Post("/expenses", financehandler.ExpenseStore).Name("expenses.store")
			route.Patch("/expenses/{expense}", financehandler.ExpenseUpdate).Where("expense", routing.Number).Name("expenses.update")
			route.Patch("/expenses/{expense}/suggested-category", financehandler.ExpenseApplySuggestedCategory).
				Where("expense", routing.Number).
				Name("expenses.apply-suggested-category")

			route.Get("/funding-phases", financehandler.FundingPhaseIndex).Name("funding-phases.index")
			route.Post("/funding-phases", financehandler.FundingPhaseStore).Name("funding-phases.store")
			route.Patch("/funding-phases/{funding_phase}", financehandler.FundingPhaseUpdate).Where("funding_phase", routing.Number).Name("funding-phases.update")
			route.Post("/funding-phases/{funding_phase}/submit", financehandler.FundingPhaseSubmit).Where("funding_phase", routing.Number).Name("funding-phases.submit")
			route.Post("/funding-phases/{funding_phase}/release", financehandler.FundingPhaseRelease).Where("funding_phase", routing.Number).Name("funding-phases.release")

			route.Get("/external-transfers", financehandler.ExternalTransferIndex).Name("external-transfers.index")
			route.Post("/external-transfers", financehandler.ExternalTransferStore).Name("external-transfers.store")
			route.Post("/external-transfers/{external_transfer}/reconciliations", financehandler.TransferReconciliationStore).
				Where("external_transfer", routing.Number).
				Name("external-transfers.reconciliations.store")

			route.Get("/evidence/{media}", financehandler.EvidenceShow).Where("media", routing.Number).Name("evidence.show")
			route.Post("/evidence/{media}/reverify", financehandler.EvidenceReverify).Where("media", routing.Number).Name("evidence.reverify")
		})
}
