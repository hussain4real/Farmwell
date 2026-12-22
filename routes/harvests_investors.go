package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/harvests"
	"app/handlers/investors"
	appmiddleware "app/middleware"
)

// RegisterHarvestsInvestors registers /my-investments (not team-scoped) plus all
// team-scoped harvests, exports, investors, investor portal, statements, comments,
// and investor evidence routes beneath middleware.TeamRoutePrefix.
func RegisterHarvestsInvestors(route *routing.Router, _ *config.Config) {
	route.Get("/my-investments", investors.Portfolio).
		Middleware(auth.Authenticate{}, appmiddleware.EnsureContactIsVerified{}).
		Name("my-investments.index")

	reportGen := middleware.ThrottlePerMinute(10).WithBucket("report-generation")
	reportDL := middleware.ThrottlePerMinute(60).WithBucket("report-downloads")
	approvalDecisions := middleware.ThrottlePerMinute(20).WithBucket("approval-decisions")

	route.Prefix(appmiddleware.TeamRoutePrefix).
		Middleware(
			auth.Authenticate{},
			appmiddleware.EnsureContactIsVerified{},
			appmiddleware.EnsureTeamMembership{},
		).
		Group(func(route *routing.Router) {
			route.Prefix("/harvests").Name("harvests.").Group(func(route *routing.Router) {
				route.Get("/", harvests.Dashboard).Name("index")
				route.Post("/", harvests.StoreHarvest).Name("store")
				route.Post("/sales", harvests.StoreSale).Name("sales.store")

				route.Prefix("/exports").Name("exports.").Group(func(route *routing.Router) {
					route.Get("/", harvests.HarvestExportsIndex).Name("index")
					route.Post("/", harvests.HarvestExportsStore).Middleware(reportGen).Name("store")
					route.Get("/{report_artifact}", harvests.HarvestExportsDownload).
						Where("report_artifact", routing.Number).
						Middleware(reportDL).
						Name("download")
				})

				route.Prefix("/sales/exports").Name("sales.exports.").Group(func(route *routing.Router) {
					route.Get("/", harvests.SalesExportsIndex).Name("index")
					route.Post("/", harvests.SalesExportsStore).Middleware(reportGen).Name("store")
					route.Get("/{report_artifact}", harvests.SalesExportsDownload).
						Where("report_artifact", routing.Number).
						Middleware(reportDL).
						Name("download")
				})

				route.Prefix("/distributions/exports").Name("distributions.exports.").Group(func(route *routing.Router) {
					route.Get("/", harvests.DistributionExportsIndex).Name("index")
					route.Post("/", harvests.DistributionExportsStore).Middleware(reportGen).Name("store")
					route.Get("/{report_artifact}", harvests.DistributionExportsDownload).
						Where("report_artifact", routing.Number).
						Middleware(reportDL).
						Name("download")
				})
			})

			route.Prefix("/investors").Name("investors.").Group(func(route *routing.Router) {
				route.Get("/", investors.Index).Name("index")
				route.Post("/agreements", investors.StoreAgreement).Name("agreements.store")
				route.Patch("/agreements/{investor_agreement}", investors.UpdateAgreement).
					Where("investor_agreement", routing.Number).
					Name("agreements.update")
				route.Post("/agreements/{investor_agreement}/documents", investors.StoreAgreementDocument).
					Where("investor_agreement", routing.Number).
					Name("agreements.documents.store")
				route.Patch("/approval-settings", investors.UpdateApprovalSettings).Name("approval-settings.update")
				route.Get("/approvals", investors.ApprovalsIndex).Name("approvals.index")
				route.Post("/approvals/{approval_request}/decisions", investors.StoreApprovalDecision).
					Where("approval_request", routing.Number).
					Middleware(approvalDecisions).
					Name("approvals.decisions.store")
				route.Post("/approvals/{approval_request}/replies", investors.ReplyClarification).
					Where("approval_request", routing.Number).
					Name("approvals.replies.store")
			})

			route.Prefix("/investor-portal").Group(func(route *routing.Router) {
				route.Get("/", investors.Portal).Name("investor-portal.index")

				route.Prefix("/{investor_agreement}/statements").Name("investor-statements.").Group(func(route *routing.Router) {
					route.Get("/", investors.StatementsIndex).
						Where("investor_agreement", routing.Number).
						Name("index")
					route.Post("/", investors.StatementsStore).
						Where("investor_agreement", routing.Number).
						Middleware(reportGen).
						Name("store")
					route.Get("/{report_artifact}", investors.StatementsDownload).
						Where("investor_agreement", routing.Number).
						Where("report_artifact", routing.Number).
						Middleware(reportDL).
						Name("download")
				})
			})

			route.Post("/investor-agreements/{investor_agreement}/comments", investors.StoreComment).
				Where("investor_agreement", routing.Number).
				Name("investor-comments.store")

			route.Get("/investor-evidence/{media}", investors.ShowEvidence).
				Where("media", routing.Number).
				Name("investor-evidence.show")
		})
}
