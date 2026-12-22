package farmops

import (
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/support"
)

// QuickEggSaleStore serves POST /{current_team}/farms/{farm}/production-cycles/{production_cycle}/quick-egg-sale.
func QuickEggSaleStore(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFinance(r, user, team); resp != nil {
		return resp
	}
	farm, errResp := resolveFarm(r, team.ID, "farm")
	if errResp != nil {
		return errResp
	}
	cycle, errResp := resolveCycle(r, team.ID, farm.ID, "production_cycle")
	if errResp != nil {
		return errResp
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("sold_on", "Invalid request body.")
	}

	errs := map[string]string{}
	soldOn, ok := mapDatePtr(data, "sold_on")
	if !ok || soldOn == nil {
		errs["sold_on"] = "The sold date field is required."
	}
	cratesSold, ok := mapDecimalPtr(data, "crates_sold")
	if !ok || cratesSold == nil || cratesSold.Sign() <= 0 {
		errs["crates_sold"] = "Crates sold must be a positive number."
	}
	pricePerCrate := mapString(data, "price_per_crate")
	if pricePerCrate == "" {
		errs["price_per_crate"] = "Price per crate is required."
	} else if _, err := support.ToMinorUnit(pricePerCrate); err != nil {
		errs["price_per_crate"] = err.Error()
	}
	buyerName := mapString(data, "buyer_name")
	if buyerName == "" {
		errs["buyer_name"] = "The buyer name field is required."
	} else {
		validateLength(errs, "buyer_name", buyerName, 255)
	}
	paymentStatus := enums.SalePaymentStatus(mapString(data, "payment_status"))
	if !paymentStatus.Valid() {
		errs["payment_status"] = "The selected payment status is invalid."
	}
	validateLength(errs, "notes", mapString(data, "notes"), 1000)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.RecordQuickEggSale(r, *team, farm, cycle, *user, farmopsact.QuickEggSaleInput{
		SoldOn:        *soldOn,
		CratesSold:    *cratesSold,
		PricePerCrate: pricePerCrate,
		BuyerName:     buyerName,
		PaymentStatus: paymentStatus,
		Notes:         mapStringPtr(data, "notes"),
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Egg crate sale recorded and cycle revenue updated.").Flash(r)
	return web.Back()
}
