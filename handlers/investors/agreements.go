package investors

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	invact "app/actions/investors"
	"app/actions/media"
	"app/actions/teams"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// StoreAgreement validates and creates an investor agreement mirroring InvestorAgreementController::store.
func StoreAgreement(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}

	plan, err := teams.ResolveWorkspacePlan(r, team)
	if err != nil {
		return web.Fail(err)
	}
	if !plan.AllowsInvestorMode() {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Authorize(r, policies.ManageInvestorAgreements(team)); err != nil {
		return web.Fail(err)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	investorID, ok := in.int64("investor_id")
	if !ok || investorID <= 0 {
		errs.Add("investor_id", "The investor field is required.")
	} else {
		exists, qErr := db.Table("team_members").
			WhereEq("team_id", team.ID).
			WhereEq("user_id", investorID).
			WhereEq("role", enums.TeamRoleInvestor.String()).
			Exists(r)
		if qErr != nil {
			return web.Fail(qErr)
		}
		if !exists {
			errs.Add("investor_id", "The selected investor must be an investor member of this workspace.")
		}
	}

	farmID, ok := in.int64("farm_id")
	if !ok || farmID <= 0 {
		errs.Add("farm_id", "The farm field is required.")
	} else if exists, qErr := existsInTeam(r, "farms", team.ID, farmID); qErr != nil {
		return web.Fail(qErr)
	} else if !exists {
		errs.Add("farm_id", "The selected farm is invalid.")
	}

	cycleID, cycleOK := in.optInt64("production_cycle_id")
	if !cycleOK {
		errs.Add("production_cycle_id", "The selected production cycle is invalid.")
	} else if cycleID != nil && farmID > 0 {
		exists, qErr := db.Table("production_cycles").WhereEq("team_id", team.ID).WhereEq("farm_id", farmID).WhereEq("id", *cycleID).Exists(r)
		if qErr != nil {
			return web.Fail(qErr)
		}
		if !exists {
			errs.Add("production_cycle_id", "The selected production cycle is invalid.")
		}
	}

	title := in.str("title")
	if title == "" || len(title) > 255 {
		errs.Add("title", "The title field is required (max 255 characters).")
	}

	status := enums.InvestorAgreementStatusActive
	if raw := in.str("status"); raw != "" {
		status = enums.InvestorAgreementStatus(raw)
		if !status.Valid() {
			errs.Add("status", "The selected status is invalid.")
		}
	}

	rule := enums.CapitalRecoveryRuleCapitalFirst
	if raw := in.str("capital_recovery_rule"); raw != "" {
		rule = enums.CapitalRecoveryRule(raw)
		if !rule.Valid() {
			errs.Add("capital_recovery_rule", "The selected capital recovery rule is invalid.")
		}
	}

	defaultCurr, err := resolveTeamCurrency(r, *team)
	if err != nil {
		return web.Fail(err)
	}
	currency := defaultCurr
	if raw := in.str("currency"); raw != "" {
		norm, cErr := support.NormalizeCurrency(raw, defaultCurr)
		if cErr != nil {
			errs.Add("currency", "The currency must be a 3-letter ISO code.")
		} else {
			currency = norm
		}
	}

	var committedMinor, fundedMinor int64
	if raw := in.str("amount_committed"); raw == "" || !decimalAmountPattern.MatchString(raw) {
		errs.Add("amount_committed", "The committed amount must be a valid non-negative decimal.")
	} else if m, mErr := support.ToMinorUnit(raw); mErr != nil {
		errs.Add("amount_committed", mErr.Error())
	} else {
		committedMinor = m
	}

	if raw := in.str("amount_funded"); raw != "" {
		if !decimalAmountPattern.MatchString(raw) {
			errs.Add("amount_funded", "The funded amount must be a valid non-negative decimal.")
		} else if m, mErr := support.ToMinorUnit(raw); mErr != nil {
			errs.Add("amount_funded", mErr.Error())
		} else {
			fundedMinor = m
		}
	}

	invPct, invOK := in.int64("investor_profit_share_percentage")
	if !invOK || invPct < 0 || invPct > 100 {
		errs.Add("investor_profit_share_percentage", "The investor profit share must be between 0 and 100.")
	}
	farmPct, farmOK := in.int64("farm_profit_share_percentage")
	if !farmOK || farmPct < 0 || farmPct > 100 {
		errs.Add("farm_profit_share_percentage", "The farm profit share must be between 0 and 100.")
	}
	if invOK && farmOK && invPct+farmPct != 100 {
		errs.Add("investor_profit_share_percentage", "The investor and farm profit shares must total 100%.")
	}

	validateOptionalText(in, "funding_model", 255, &errs)
	validateOptionalText(in, "role_responsibilities", 5000, &errs)
	validateOptionalText(in, "public_notes", 5000, &errs)
	validateOptionalText(in, "internal_notes", 5000, &errs)
	validateOptionalText(in, "document_caption", 255, &errs)

	startsOn, _ := parseDateField(in, "starts_on", false, &errs)
	endsOn, _ := parseDateField(in, "ends_on", false, &errs)
	if startsOn != nil && endsOn != nil && endsOn.Before(*startsOn) {
		errs.Add("ends_on", "The end date must be on or after the start date.")
	}
	signedAt := parseTimeField(in, "signed_at", &errs)

	doc := in.firstFile("agreement_document")
	if doc != nil {
		if vErr := media.ValidateAgreementWebUpload("agreement_document", doc); vErr != nil {
			if mv, ok := vErr.(*media.ValidationError); ok {
				errs.Add(mv.Field, mv.Message)
			} else {
				return web.Fail(vErr)
			}
		}
	}

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	if _, err := invact.CreateInvestorAgreement(r, *team, *user, invact.CreateAgreementInput{
		InvestorID:                    investorID,
		FarmID:                        farmID,
		ProductionCycleID:             cycleID,
		Title:                         title,
		Status:                        status,
		Currency:                      currency,
		AmountCommittedMinor:          committedMinor,
		AmountFundedMinor:             fundedMinor,
		CapitalRecoveryRule:           rule,
		InvestorProfitSharePercentage: invPct,
		FarmProfitSharePercentage:     farmPct,
		FundingModel:                  in.optStr("funding_model"),
		RoleResponsibilities:          in.optStr("role_responsibilities"),
		PublicNotes:                   in.optStr("public_notes"),
		InternalNotes:                 in.optStr("internal_notes"),
		StartsOn:                      startsOn,
		EndsOn:                        endsOn,
		SignedAt:                      signedAt,
		DocumentUpload:                doc,
	}, nil, in.optStr("document_caption")); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Investor agreement created.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "investors")).WithStatus(http.StatusSeeOther)
}

// UpdateAgreement validates and updates an investor agreement mirroring InvestorAgreementController::update.
func UpdateAgreement(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}

	agreementID, err := r.PathInt("investor_agreement")
	if err != nil || agreementID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	agreement, err := model.Query[models.InvestorAgreement]().
		WhereEq("team_id", team.ID).
		WhereEq("id", agreementID).
		First(r)
	if err != nil {
		return handleActionError(err)
	}
	if err := auth.Authorize(r, policies.ManageInvestorAgreements(team)); err != nil {
		return web.Fail(err)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	cycleID, cycleOK := in.optInt64("production_cycle_id")
	if !cycleOK {
		errs.Add("production_cycle_id", "The selected production cycle is invalid.")
	} else if cycleID != nil {
		exists, qErr := db.Table("production_cycles").
			WhereEq("team_id", team.ID).
			WhereEq("farm_id", agreement.FarmID).
			WhereEq("id", *cycleID).
			Exists(r)
		if qErr != nil {
			return web.Fail(qErr)
		}
		if !exists {
			errs.Add("production_cycle_id", "The selected production cycle is invalid.")
		}
	}

	title := in.str("title")
	if title == "" || len(title) > 255 {
		errs.Add("title", "The title field is required (max 255 characters).")
	}

	status := enums.InvestorAgreementStatus(in.str("status"))
	if !status.Valid() {
		errs.Add("status", "The selected status is invalid.")
	}

	rule := enums.CapitalRecoveryRule(in.str("capital_recovery_rule"))
	if !rule.Valid() {
		errs.Add("capital_recovery_rule", "The selected capital recovery rule is invalid.")
	}

	currency := agreement.Currency
	if raw := in.str("currency"); raw != "" {
		norm, cErr := support.NormalizeCurrency(raw, agreement.Currency)
		if cErr != nil {
			errs.Add("currency", "The currency must be a 3-letter ISO code.")
		} else {
			currency = norm
		}
	}

	var committedMinor, fundedMinor int64
	if raw := in.str("amount_committed"); raw == "" || !decimalAmountPattern.MatchString(raw) {
		errs.Add("amount_committed", "The committed amount must be a valid non-negative decimal.")
	} else if m, mErr := support.ToMinorUnit(raw); mErr != nil {
		errs.Add("amount_committed", mErr.Error())
	} else {
		committedMinor = m
	}

	if raw := in.str("amount_funded"); raw != "" {
		if !decimalAmountPattern.MatchString(raw) {
			errs.Add("amount_funded", "The funded amount must be a valid non-negative decimal.")
		} else if m, mErr := support.ToMinorUnit(raw); mErr != nil {
			errs.Add("amount_funded", mErr.Error())
		} else {
			fundedMinor = m
		}
	}

	invPct, invOK := in.int64("investor_profit_share_percentage")
	if !invOK || invPct < 0 || invPct > 100 {
		errs.Add("investor_profit_share_percentage", "The investor profit share must be between 0 and 100.")
	}
	farmPct, farmOK := in.int64("farm_profit_share_percentage")
	if !farmOK || farmPct < 0 || farmPct > 100 {
		errs.Add("farm_profit_share_percentage", "The farm profit share must be between 0 and 100.")
	}
	if invOK && farmOK && invPct+farmPct != 100 {
		errs.Add("investor_profit_share_percentage", "The investor and farm profit shares must total 100%.")
	}

	validateOptionalText(in, "funding_model", 255, &errs)
	validateOptionalText(in, "role_responsibilities", 5000, &errs)
	validateOptionalText(in, "public_notes", 5000, &errs)
	validateOptionalText(in, "internal_notes", 5000, &errs)

	startsOn, _ := parseDateField(in, "starts_on", false, &errs)
	endsOn, _ := parseDateField(in, "ends_on", false, &errs)
	if startsOn != nil && endsOn != nil && endsOn.Before(*startsOn) {
		errs.Add("ends_on", "The end date must be on or after the start date.")
	}
	signedAt := parseTimeField(in, "signed_at", &errs)

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	if _, err := invact.UpdateInvestorAgreement(r, *team, agreement.ID, *user, invact.UpdateAgreementInput{
		ProductionCycleID:             cycleID,
		Title:                         title,
		Status:                        status,
		Currency:                      currency,
		AmountCommittedMinor:          committedMinor,
		UpdateAmountFunded:            true,
		AmountFundedMinor:             fundedMinor,
		CapitalRecoveryRule:           rule,
		InvestorProfitSharePercentage: invPct,
		FarmProfitSharePercentage:     farmPct,
		FundingModel:                  in.optStr("funding_model"),
		RoleResponsibilities:          in.optStr("role_responsibilities"),
		PublicNotes:                   in.optStr("public_notes"),
		InternalNotes:                 in.optStr("internal_notes"),
		StartsOn:                      startsOn,
		EndsOn:                        endsOn,
		SignedAt:                      signedAt,
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Investor agreement updated.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "investors")).WithStatus(http.StatusSeeOther)
}

// StoreAgreementDocument validates and attaches a document mirroring InvestorAgreementDocumentController::store.
func StoreAgreementDocument(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}

	agreementID, err := r.PathInt("investor_agreement")
	if err != nil || agreementID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	agreement, err := model.Query[models.InvestorAgreement]().
		WhereEq("team_id", team.ID).
		WhereEq("id", agreementID).
		First(r)
	if err != nil {
		return handleActionError(err)
	}
	if err := auth.Authorize(r, policies.ManageInvestorAgreements(team)); err != nil {
		return web.Fail(err)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	doc := in.firstFile("agreement_document")
	if doc == nil {
		errs.Add("agreement_document", "The agreement document field is required.")
	} else if vErr := media.ValidateAgreementWebUpload("agreement_document", doc); vErr != nil {
		if mv, ok := vErr.(*media.ValidationError); ok {
			errs.Add(mv.Field, mv.Message)
		} else {
			return web.Fail(vErr)
		}
	}
	validateOptionalText(in, "document_caption", 255, &errs)

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	if _, err := invact.AttachInvestorAgreementWebUpload(r, *team, agreement, *user, doc, in.optStr("document_caption")); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Agreement document attached.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "investors")).WithStatus(http.StatusSeeOther)
}

func validateOptionalText(in *parsedInput, key string, maxLen int, errs *validation.Errors) {
	if s := in.str(key); len(s) > maxLen {
		errs.Add(key, "The field must not exceed maximum length.")
	}
}
