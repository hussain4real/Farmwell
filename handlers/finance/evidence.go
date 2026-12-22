package finance

import (
	"net/http"
	"strconv"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	finactions "app/actions/finance"
	"app/enums"
	"app/models"
	"app/support"
)

var allowedMediaOwnerTables = map[string]string{
	model.MorphName[models.Expense]():           "expenses",
	model.MorphName[models.FundingPhase]():      "funding_phases",
	model.MorphName[models.ExternalTransfer]():  "external_transfers",
	model.MorphName[models.FarmActivity]():      "farm_activities",
	model.MorphName[models.ProductionLog]():     "production_logs",
	model.MorphName[models.WhatsappIntake]():    "whatsapp_intakes",
	model.MorphName[models.HarvestRecord]():     "harvest_records",
	model.MorphName[models.SaleRecord]():        "sale_records",
	model.MorphName[models.InvestorAgreement](): "investor_agreements",
}

func resolveTeamMedia(r *web.Request, teamID int64) (medialibrary.Media, *web.Response) {
	mediaID, err := r.PathInt("media")
	if err != nil || mediaID <= 0 {
		return medialibrary.Media{}, web.Abort(http.StatusNotFound)
	}

	lib := medialibrary.From(r)
	if lib == nil {
		return medialibrary.Media{}, web.Abort(http.StatusNotFound)
	}

	media, err := lib.Find(r, mediaID)
	if err != nil {
		if db.IsNotFound(err) {
			return medialibrary.Media{}, web.Abort(http.StatusNotFound)
		}
		return medialibrary.Media{}, web.Fail(err)
	}

	table, ok := allowedMediaOwnerTables[media.OwnerType]
	if !ok {
		return medialibrary.Media{}, web.Abort(http.StatusNotFound)
	}
	ownerID, err := strconv.ParseInt(media.OwnerID, 10, 64)
	if err != nil || ownerID <= 0 {
		return medialibrary.Media{}, web.Abort(http.StatusNotFound)
	}

	belongs, err := db.Table(table).
		Where("id", "=", ownerID).
		Where("team_id", "=", teamID).
		Exists(r)
	if err != nil {
		return medialibrary.Media{}, web.Fail(err)
	}
	if !belongs {
		return medialibrary.Media{}, web.Abort(http.StatusNotFound)
	}

	return media, nil
}

// EvidenceShow streams private team-scoped finance evidence or a cached image variant.
// Mirrors App\Http\Controllers\Finance\FinanceEvidenceController::show.
func EvidenceShow(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionViewFinance); errResp != nil {
		return errResp
	}

	media, errResp := resolveTeamMedia(r, team.ID)
	if errResp != nil {
		return errResp
	}

	variant := ""
	q := r.URL.Query()
	if q.Get("thumb") == "1" || q.Get("thumb") == "true" {
		variant = finactions.MediaVariantThumb
	} else if q.Get("preview") == "1" || q.Get("preview") == "true" {
		variant = finactions.MediaVariantPreview
	}

	return finactions.ServeMedia(r, media, variant)
}

// EvidenceReverify triggers AI re-verification on a team-scoped supported image evidence file.
// Mirrors App\Http\Controllers\Finance\FinanceEvidenceController::reverify.
func EvidenceReverify(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	media, errResp := resolveTeamMedia(r, team.ID)
	if errResp != nil {
		return errResp
	}

	if err := finactions.QueueEvidenceReverification(r, media); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Evidence verification queued.").Flash(r)
	return web.Back()
}
