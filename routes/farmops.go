package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	mw "go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/farmops"
	appmiddleware "app/middleware"
)

// RegisterFarmOps registers all farm operations routes under /{current_team}/...
// (internally mounted beneath middleware.TeamRoutePrefix to prevent ServeMux conflicts).
func RegisterFarmOps(route *routing.Router, _ *config.Config) {
	route.Prefix(appmiddleware.TeamRoutePrefix).
		Middleware(
			auth.Authenticate{},
			appmiddleware.EnsureContactIsVerified{},
			appmiddleware.EnsureTeamMembership{},
		).
		Group(func(route *routing.Router) {
			route.Get("/dashboard", farmops.Dashboard).Name("dashboard")

			route.Get("/onboarding", farmops.OnboardingIndex).Name("onboarding.index")
			route.Post("/onboarding", farmops.OnboardingStore).Name("onboarding.store")

			route.Post("/sample-farm", farmops.SampleFarmStore).Name("sample-farm.store")
			route.Delete("/sample-farm", farmops.SampleFarmDestroy).Name("sample-farm.destroy")

			route.Get("/farms", farmops.FarmsIndex).Name("farms.index")
			route.Post("/farms", farmops.FarmStore).Name("farms.store")
			route.Get("/farms/{farm}", farmops.FarmShow).
				Where("farm", routing.Number).
				Name("farms.show")
			route.Patch("/farms/{farm}", farmops.FarmUpdate).
				Where("farm", routing.Number).
				Name("farms.update")

			route.Post("/farms/{farm}/production-units", farmops.ProductionUnitStore).
				Where("farm", routing.Number).
				Name("farms.production-units.store")
			route.Patch("/farms/{farm}/production-units/{production_unit}", farmops.ProductionUnitUpdate).
				Where("farm", routing.Number).
				Where("production_unit", routing.Number).
				Name("farms.production-units.update")

			route.Post("/farms/{farm}/production-cycles", farmops.ProductionCycleStore).
				Where("farm", routing.Number).
				Name("farms.production-cycles.store")
			route.Get("/farms/{farm}/production-cycles/{production_cycle}", farmops.ProductionCycleShow).
				Where("farm", routing.Number).
				Where("production_cycle", routing.Number).
				Name("farms.production-cycles.show")
			route.Get("/farms/{farm}/production-cycles/{production_cycle}/summary-pdf", farmops.CycleSummaryPDF).
				Where("farm", routing.Number).
				Where("production_cycle", routing.Number).
				Name("farms.production-cycles.summary-pdf")
			route.Patch("/farms/{farm}/production-cycles/{production_cycle}", farmops.ProductionCycleUpdate).
				Where("farm", routing.Number).
				Where("production_cycle", routing.Number).
				Name("farms.production-cycles.update")
			route.Post("/farms/{farm}/production-cycles/{production_cycle}/quick-egg-sale", farmops.QuickEggSaleStore).
				Where("farm", routing.Number).
				Where("production_cycle", routing.Number).
				Name("farms.production-cycles.quick-egg-sale.store")
			route.Post("/farms/{farm}/production-cycles/{production_cycle}/production-logs", farmops.ProductionLogStore).
				Where("farm", routing.Number).
				Where("production_cycle", routing.Number).
				Name("farms.production-cycles.production-logs.store")
			route.Delete("/farms/{farm}/production-cycles/{production_cycle}/production-logs/{production_log}", farmops.ProductionLogDestroy).
				Where("farm", routing.Number).
				Where("production_cycle", routing.Number).
				Where("production_log", routing.Number).
				Name("farms.production-cycles.production-logs.destroy")
			route.Post("/farms/{farm}/production-cycles/{production_cycle}/grade-transfer", farmops.GradeTransferStore).
				Where("farm", routing.Number).
				Where("production_cycle", routing.Number).
				Name("farms.production-cycles.grade-transfer.store")
			route.Post("/farms/{farm}/production-cycles/{production_cycle}/plan-changes", farmops.ProductionPlanChangeStore).
				Where("farm", routing.Number).
				Where("production_cycle", routing.Number).
				Name("farms.production-cycles.plan-changes.store")

			route.Prefix("/field-diary/exports").Name("activity-exports.").Group(func(route *routing.Router) {
				route.Get("/", farmops.ActivityExportsIndex).Name("index")
				route.Post("/", farmops.ActivityExportsStore).
					Middleware(mw.ThrottlePerMinute(10).WithBucket("report-generation")).
					Name("store")
				route.Get("/{report_artifact}", farmops.ActivityExportsDownload).
					Middleware(mw.ThrottlePerMinute(60).WithBucket("report-downloads")).
					Where("report_artifact", routing.Number).
					Name("download")
			})

			route.Get("/field-diary", farmops.FieldDiaryIndex).Name("field-diary.index")

			route.Get("/farm-tasks", farmops.FarmTasksIndex).Name("farm-tasks.index")
			route.Post("/farm-tasks", farmops.FarmTaskStore).Name("farm-tasks.store")
			route.Patch("/farm-tasks/{farm_task}/status", farmops.FarmTaskUpdateStatus).
				Where("farm_task", routing.Number).
				Name("farm-tasks.status.update")

			route.Get("/whatsapp-intakes", farmops.WhatsappIntakesIndex).Name("whatsapp-intakes.index")
			route.Post("/whatsapp-intakes", farmops.WhatsappIntakeStore).Name("whatsapp-intakes.store")
			route.Patch("/whatsapp-intakes/{whatsapp_intake}/convert", farmops.WhatsappIntakeConvert).
				Where("whatsapp_intake", routing.Number).
				Name("whatsapp-intakes.convert")
			route.Patch("/whatsapp-intakes/{whatsapp_intake}/reject", farmops.WhatsappIntakeReject).
				Where("whatsapp_intake", routing.Number).
				Name("whatsapp-intakes.reject")

			route.Post("/commodities", farmops.CommodityStore).Name("commodities.store")
			route.Post("/farm-activities", farmops.FarmActivityStore).Name("farm-activities.store")

			route.Get("/evidence/{media}", farmops.EvidenceShow).
				Where("media", routing.Number).
				Name("farm-evidence.show")
		})
}
