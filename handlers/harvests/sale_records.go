package harvests

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	harvestact "app/actions/harvests"
	"app/actions/media"
	"app/enums"
	"app/middleware"
	"app/policies"
	"app/support"
)

// StoreSale validates and records a sale record mirroring SaleRecordController::store.
func StoreSale(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageFinance(team)); err != nil {
		return web.Fail(err)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	harvestID, ok := in.int64("harvest_record_id")
	if !ok || harvestID <= 0 {
		errs.Add("harvest_record_id", "The harvest record field is required.")
	} else if exists, err := existsInTeam(r, "harvest_records", team.ID, harvestID); err != nil {
		return web.Fail(err)
	} else if !exists {
		errs.Add("harvest_record_id", "The selected harvest record is invalid.")
	}

	agreementID, agrOK := in.optInt64("investor_agreement_id")
	if !agrOK {
		errs.Add("investor_agreement_id", "The selected investor agreement is invalid.")
	} else if agreementID != nil {
		if exists, err := existsInTeam(r, "investor_agreements", team.ID, *agreementID); err != nil {
			return web.Fail(err)
		} else if !exists {
			errs.Add("investor_agreement_id", "The selected investor agreement is invalid.")
		}
	}

	soldOn, _ := parseDateField(in, "sold_on", &errs)

	buyerName := in.str("buyer_name")
	if buyerName == "" || len(buyerName) > 255 {
		errs.Add("buyer_name", "The buyer name field is required (max 255 characters).")
	}

	qtyStr := in.str("quantity")
	var qty numeric.Decimal
	if qtyStr == "" || !decimalAmountPattern.MatchString(qtyStr) {
		errs.Add("quantity", "The quantity must be a positive number with up to 2 decimal places.")
	} else if parsed, pErr := numeric.Parse(qtyStr); pErr != nil || parsed.Sign() <= 0 {
		errs.Add("quantity", "The quantity must be greater than zero.")
	} else {
		qty = parsed
	}

	qtyUnit := in.str("quantity_unit")
	if qtyUnit == "" || len(qtyUnit) > 32 {
		errs.Add("quantity_unit", "The quantity unit field is required (max 32 characters).")
	}

	var unitPriceMinor, grossMinor, deductionMinor int64
	if up := in.str("unit_price"); up == "" || !decimalAmountPattern.MatchString(up) {
		errs.Add("unit_price", "The unit price must be a valid non-negative amount.")
	} else if m, mErr := support.ToMinorUnit(up); mErr != nil {
		errs.Add("unit_price", mErr.Error())
	} else {
		unitPriceMinor = m
	}

	if ga := in.str("gross_amount"); ga == "" || !decimalAmountPattern.MatchString(ga) {
		errs.Add("gross_amount", "The gross amount must be a valid non-negative amount.")
	} else if m, mErr := support.ToMinorUnit(ga); mErr != nil {
		errs.Add("gross_amount", mErr.Error())
	} else {
		grossMinor = m
	}

	if da := in.str("deduction_amount"); da != "" {
		if !decimalAmountPattern.MatchString(da) {
			errs.Add("deduction_amount", "The deduction amount must be a valid non-negative amount.")
		} else if m, mErr := support.ToMinorUnit(da); mErr != nil {
			errs.Add("deduction_amount", mErr.Error())
		} else {
			deductionMinor = m
		}
	}
	if deductionMinor > grossMinor {
		errs.Add("deduction_amount", "The deduction amount must be less than or equal to the gross amount.")
	}

	paymentStatus := enums.SalePaymentStatus(in.str("payment_status"))
	if !paymentStatus.Valid() {
		errs.Add("payment_status", "The selected payment status is invalid.")
	}

	if ref := in.str("reference"); len(ref) > 255 {
		errs.Add("reference", "The reference must not exceed 255 characters.")
	}
	if notes := in.str("notes"); len(notes) > 4000 {
		errs.Add("notes", "The notes must not exceed 4000 characters.")
	}
	if capStr := in.str("evidence_caption"); len(capStr) > 255 {
		errs.Add("evidence_caption", "The evidence caption must not exceed 255 characters.")
	}

	visibility := enums.InvestorVisibilityStatusPrivate
	if in.has("investor_visibility_status") {
		visibility = enums.InvestorVisibilityStatus(in.str("investor_visibility_status"))
		if !visibility.Valid() {
			errs.Add("investor_visibility_status", "The selected investor visibility status is invalid.")
		}
	}

	files := in.files["evidence"]
	if err := media.ValidateWebUploads("evidence", files, 5); err != nil {
		if mv, ok := err.(*media.ValidationError); ok {
			errs.Add(mv.Field, mv.Message)
		} else {
			return web.Fail(err)
		}
	}

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	if _, err := harvestact.RecordSale(r, *team, *user, harvestact.RecordSaleInput{
		HarvestRecordID:          harvestID,
		InvestorAgreementID:      agreementID,
		SoldOn:                   soldOn,
		BuyerName:                buyerName,
		Quantity:                 qty,
		QuantityUnit:             qtyUnit,
		UnitPriceMinor:           unitPriceMinor,
		GrossAmountMinor:         grossMinor,
		DeductionAmountMinor:     deductionMinor,
		NetAmountMinor:           grossMinor - deductionMinor,
		PaymentStatus:            paymentStatus,
		Reference:                in.optStr("reference"),
		InvestorVisibilityStatus: visibility,
		Notes:                    in.optStr("notes"),
		EvidenceUploads:          files,
	}, nil, in.optStr("evidence_caption")); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Sale recorded and recovery recalculated.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "harvests")).WithStatus(http.StatusSeeOther)
}
