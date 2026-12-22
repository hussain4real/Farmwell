package farmops

import (
	"net/http"
	"strconv"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/model"
	"go.laravel.com/web"

	mediaact "app/actions/media"
	"app/enums"
	"app/models"
	"app/policies"
)

// EvidenceShow serves GET /{current_team}/evidence/{media}.
// Verifies team ownership of the underlying media subject and streams from farmwell_private
// without ever leaking storage paths or cross-team media.
func EvidenceShow(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canViewFieldWork(r, user, team); resp != nil {
		return resp
	}

	mediaID, err := r.PathInt("media")
	if err != nil || mediaID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	lib := medialibrary.From(r)
	if lib == nil {
		return web.Abort(http.StatusNotFound)
	}

	m, err := lib.Find(r, mediaID)
	if err != nil {
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	ownerID, err := strconv.ParseInt(m.OwnerID, 10, 64)
	if err != nil || ownerID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	subjectTeamID, isFieldWorkSubject, found, err := resolveEvidenceSubjectTeam(r, m.OwnerType, ownerID)
	if err != nil {
		return web.Fail(err)
	}
	if !found || subjectTeamID != team.ID {
		return web.Abort(http.StatusNotFound)
	}

	if !isFieldWorkSubject {
		canViewOps, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionViewFarmOperations)
		if err != nil {
			return web.Fail(err)
		}
		if !canViewOps {
			return web.Abort(http.StatusForbidden)
		}
	}

	q := r.URL.Query()
	wantThumb := isTruthyQuery(q.Get("thumb"))
	wantPreview := isTruthyQuery(q.Get("preview"))
	if wantThumb || wantPreview {
		if !mediaact.IsSupportedImage(m) {
			return web.Abort(http.StatusNotFound)
		}
		variant := mediaact.VariantPreview
		if wantThumb {
			variant = mediaact.VariantThumb
		}
		return mediaact.VariantResponse(r, m, variant)
	}

	return mediaact.StreamMedia(r, m, false)
}

func resolveEvidenceSubjectTeam(r *web.Request, ownerType string, ownerID int64) (teamID int64, isFieldWork bool, found bool, err error) {
	switch ownerType {
	case model.MorphName[models.FarmActivity](), "farm_activity", `App\Models\FarmActivity`:
		rec, err := model.Find[models.FarmActivity](r, ownerID)
		if isNotFound(err) {
			return 0, false, false, nil
		}
		if err != nil {
			return 0, false, false, err
		}
		return rec.TeamID, true, true, nil

	case model.MorphName[models.ProductionLog](), "production_log", `App\Models\ProductionLog`:
		rec, err := model.Find[models.ProductionLog](r, ownerID)
		if isNotFound(err) {
			return 0, false, false, nil
		}
		if err != nil {
			return 0, false, false, err
		}
		return rec.TeamID, true, true, nil

	case model.MorphName[models.WhatsappIntake](), "whatsapp_intake", `App\Models\WhatsappIntake`:
		rec, err := model.Find[models.WhatsappIntake](r, ownerID)
		if isNotFound(err) {
			return 0, false, false, nil
		}
		if err != nil {
			return 0, false, false, err
		}
		return rec.TeamID, false, true, nil

	case model.MorphName[models.Expense](), "expense", `App\Models\Expense`:
		rec, err := model.Find[models.Expense](r, ownerID)
		if isNotFound(err) {
			return 0, false, false, nil
		}
		if err != nil {
			return 0, false, false, err
		}
		return rec.TeamID, false, true, nil

	case model.MorphName[models.ExternalTransfer](), "external_transfer", `App\Models\ExternalTransfer`:
		rec, err := model.Find[models.ExternalTransfer](r, ownerID)
		if isNotFound(err) {
			return 0, false, false, nil
		}
		if err != nil {
			return 0, false, false, err
		}
		return rec.TeamID, false, true, nil

	case model.MorphName[models.HarvestRecord](), "harvest_record", `App\Models\HarvestRecord`:
		rec, err := model.Find[models.HarvestRecord](r, ownerID)
		if isNotFound(err) {
			return 0, false, false, nil
		}
		if err != nil {
			return 0, false, false, err
		}
		return rec.TeamID, false, true, nil

	case model.MorphName[models.SaleRecord](), "sale_record", `App\Models\SaleRecord`:
		rec, err := model.Find[models.SaleRecord](r, ownerID)
		if isNotFound(err) {
			return 0, false, false, nil
		}
		if err != nil {
			return 0, false, false, err
		}
		return rec.TeamID, false, true, nil

	case model.MorphName[models.InvestorAgreement](), "investor_agreement", `App\Models\InvestorAgreement`:
		rec, err := model.Find[models.InvestorAgreement](r, ownerID)
		if isNotFound(err) {
			return 0, false, false, nil
		}
		if err != nil {
			return 0, false, false, err
		}
		return rec.TeamID, false, true, nil

	default:
		return 0, false, false, nil
	}
}

func isTruthyQuery(val string) bool {
	switch val {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
