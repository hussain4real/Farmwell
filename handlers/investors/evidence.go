package investors

import (
	"errors"
	"net/http"
	"strconv"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/media"
	"app/enums"
	"app/models"
	"app/policies"
)

// ShowEvidence authorizes and streams investor-visible evidence mirroring InvestorEvidenceController::show.
func ShowEvidence(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}

	mediaID, err := r.PathInt("media")
	if err != nil || mediaID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	item, err := model.Query[medialibrary.Media]().WhereEq("id", mediaID).First(r)
	if err != nil {
		return handleActionError(err)
	}

	ownerID, err := strconv.ParseInt(item.OwnerID, 10, 64)
	if err != nil || ownerID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	subjectTeamID, subject, ok, err := loadEvidenceSubject(r, item.OwnerType, ownerID)
	if err != nil {
		return web.Fail(err)
	}
	if !ok || subjectTeamID != team.ID {
		return web.Abort(http.StatusNotFound)
	}

	canViewAgreements, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionViewInvestorAgreements)
	if err != nil {
		return web.Fail(err)
	}
	canViewFinance, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionViewFinance)
	if err != nil {
		return web.Fail(err)
	}

	if !canViewAgreements && !canViewFinance {
		canPortal, pErr := policies.HasTeamPermission(r, user, team, enums.TeamPermissionViewInvestorPortal)
		if pErr != nil {
			return web.Fail(pErr)
		}
		if !canPortal {
			return web.Abort(http.StatusForbidden)
		}
		visible, vErr := isInvestorVisibleEvidence(r, *team, *user, item, subject)
		if vErr != nil {
			return web.Fail(vErr)
		}
		if !visible {
			return web.Abort(http.StatusNotFound)
		}
	}

	wantThumb := isTruthyQuery(r, "thumb")
	wantPreview := isTruthyQuery(r, "preview")
	if wantThumb || wantPreview {
		act, isActivity := subject.(*models.FarmActivity)
		if !isActivity || !act.SharesEvidenceWithInvestors(item) || !media.IsSupportedImage(item) {
			return web.Abort(http.StatusNotFound)
		}
		variant := media.VariantPreview
		if wantThumb {
			variant = media.VariantThumb
		}
		return media.VariantResponse(r, item, variant)
	}

	return media.StreamMedia(r, item, false)
}

func loadEvidenceSubject(r *web.Request, ownerType string, ownerID int64) (teamID int64, subject any, ok bool, err error) {
	switch ownerType {
	case model.MorphName[models.InvestorAgreement]():
		m, qErr := model.Query[models.InvestorAgreement]().WhereEq("id", ownerID).First(r)
		if qErr != nil {
			return 0, nil, false, ignoreNotFound(qErr)
		}
		return m.TeamID, &m, true, nil
	case model.MorphName[models.FundingPhase]():
		m, qErr := model.Query[models.FundingPhase]().WhereEq("id", ownerID).First(r)
		if qErr != nil {
			return 0, nil, false, ignoreNotFound(qErr)
		}
		return m.TeamID, &m, true, nil
	case model.MorphName[models.Expense]():
		m, qErr := model.Query[models.Expense]().WhereEq("id", ownerID).First(r)
		if qErr != nil {
			return 0, nil, false, ignoreNotFound(qErr)
		}
		return m.TeamID, &m, true, nil
	case model.MorphName[models.ExternalTransfer]():
		m, qErr := model.Query[models.ExternalTransfer]().WhereEq("id", ownerID).First(r)
		if qErr != nil {
			return 0, nil, false, ignoreNotFound(qErr)
		}
		return m.TeamID, &m, true, nil
	case model.MorphName[models.HarvestRecord]():
		m, qErr := model.Query[models.HarvestRecord]().WhereEq("id", ownerID).First(r)
		if qErr != nil {
			return 0, nil, false, ignoreNotFound(qErr)
		}
		return m.TeamID, &m, true, nil
	case model.MorphName[models.SaleRecord]():
		m, qErr := model.Query[models.SaleRecord]().With("distribution_record").WhereEq("id", ownerID).First(r)
		if qErr != nil {
			return 0, nil, false, ignoreNotFound(qErr)
		}
		return m.TeamID, &m, true, nil
	case model.MorphName[models.DistributionRecord]():
		m, qErr := model.Query[models.DistributionRecord]().WhereEq("id", ownerID).First(r)
		if qErr != nil {
			return 0, nil, false, ignoreNotFound(qErr)
		}
		return m.TeamID, &m, true, nil
	case model.MorphName[models.FarmActivity]():
		m, qErr := model.Query[models.FarmActivity]().WhereEq("id", ownerID).First(r)
		if qErr != nil {
			return 0, nil, false, ignoreNotFound(qErr)
		}
		return m.TeamID, &m, true, nil
	default:
		return 0, nil, false, nil
	}
}

func isInvestorVisibleEvidence(r *web.Request, team models.Team, user models.User, item medialibrary.Media, subject any) (bool, error) {
	approved := enums.InvestorVisibilityStatusApproved.String()

	switch s := subject.(type) {
	case *models.InvestorAgreement:
		st := enums.InvestorAgreementStatus(s.Status)
		return s.InvestorID == user.ID &&
			(st == enums.InvestorAgreementStatusActive || st == enums.InvestorAgreementStatusCompleted), nil

	case *models.FundingPhase:
		if item.CollectionName != models.FundingPhaseEvidenceCollection || s.InvestorAgreementID == nil {
			return false, nil
		}
		okAgr, err := hasVisibleAgreement(r, team.ID, user.ID, *s.InvestorAgreementID)
		if err != nil || !okAgr {
			return false, err
		}
		return model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("investor_agreement_id", *s.InvestorAgreementID).
			WhereEq("subject_type", model.MorphName[models.FundingPhase]()).
			WhereEq("subject_id", s.ID).
			WhereEq("request_type", enums.ApprovalRequestTypeFundingRelease.String()).
			WhereIn("status", []string{
				enums.ApprovalRequestStatusPending.String(),
				enums.ApprovalRequestStatusApproved.String(),
				enums.ApprovalRequestStatusClarificationRequested.String(),
			}).
			Exists(r)

	case *models.Expense:
		if s.InvestorVisibilityStatus != approved || s.InvestorAgreementID == nil {
			return false, nil
		}
		return hasVisibleAgreement(r, team.ID, user.ID, *s.InvestorAgreementID)

	case *models.ExternalTransfer:
		if s.InvestorVisibilityStatus != approved || s.InvestorAgreementID == nil {
			return false, nil
		}
		return hasVisibleAgreement(r, team.ID, user.ID, *s.InvestorAgreementID)

	case *models.HarvestRecord:
		if s.InvestorVisibilityStatus != approved || s.InvestorAgreementID == nil {
			return false, nil
		}
		return hasVisibleAgreement(r, team.ID, user.ID, *s.InvestorAgreementID)

	case *models.SaleRecord:
		if s.InvestorAgreementID == nil {
			return false, nil
		}
		okAgr, err := hasVisibleAgreement(r, team.ID, user.ID, *s.InvestorAgreementID)
		if err != nil || !okAgr {
			return false, err
		}
		return s.InvestorVisibilityStatus == approved ||
			(s.DistributionRecord != nil && s.DistributionRecord.InvestorVisibilityStatus == approved), nil

	case *models.DistributionRecord:
		if s.InvestorVisibilityStatus != approved {
			return false, nil
		}
		return hasVisibleAgreement(r, team.ID, user.ID, s.InvestorAgreementID)

	case *models.FarmActivity:
		if !s.SharesEvidenceWithInvestors(item) {
			return false, nil
		}
		q := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereEq("investor_id", user.ID).
			WhereEq("farm_id", s.FarmID).
			WhereIn("status", []string{
				enums.InvestorAgreementStatusActive.String(),
				enums.InvestorAgreementStatusCompleted.String(),
			}).
			WhereGroup(func(b *model.Builder[models.InvestorAgreement]) *model.Builder[models.InvestorAgreement] {
				b = b.WhereNull("production_cycle_id")
				if s.ProductionCycleID != nil {
					b = b.OrWhere("production_cycle_id", "=", *s.ProductionCycleID)
				}
				return b
			})
		return q.Exists(r)
	default:
		return false, nil
	}
}

func hasVisibleAgreement(r *web.Request, teamID, userID, agreementID int64) (bool, error) {
	return model.Query[models.InvestorAgreement]().
		WhereEq("team_id", teamID).
		WhereEq("id", agreementID).
		WhereEq("investor_id", userID).
		WhereIn("status", []string{
			enums.InvestorAgreementStatusActive.String(),
			enums.InvestorAgreementStatusCompleted.String(),
		}).
		Exists(r)
}

func ignoreNotFound(err error) error {
	if err == nil {
		return nil
	}
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	return err
}
