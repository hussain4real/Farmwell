package farmops

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

func uniquePositiveIDs(ids []int64) ([]int64, bool) {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, false
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, true
}

func requireFarmInTeam(ctx context.Context, teamID, farmID int64) error {
	if farmID <= 0 {
		return newValidationError("farm_id", "The selected farm is invalid.")
	}
	ok, err := db.Table("farms").
		WhereEq("team_id", teamID).
		WhereEq("id", farmID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return newValidationError("farm_id", "The selected farm is invalid.")
	}
	return nil
}

func requireUnitsInFarm(ctx context.Context, teamID, farmID int64, ids []int64, field string) ([]int64, error) {
	unique, valid := uniquePositiveIDs(ids)
	if !valid {
		return nil, newValidationError(field, "One or more selected production units are invalid.")
	}
	for _, id := range unique {
		ok, err := db.Table("production_units").
			WhereEq("team_id", teamID).
			WhereEq("farm_id", farmID).
			WhereEq("id", id).
			Exists(ctx)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newValidationError(field, "One or more selected production units are invalid.")
		}
	}
	return unique, nil
}

func requireOptionalUnitInFarm(ctx context.Context, teamID, farmID int64, unitID *int64, field string) error {
	if unitID == nil {
		return nil
	}
	if *unitID <= 0 {
		return newValidationError(field, "The selected production unit is invalid.")
	}
	ok, err := db.Table("production_units").
		WhereEq("team_id", teamID).
		WhereEq("farm_id", farmID).
		WhereEq("id", *unitID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return newValidationError(field, "The selected production unit is invalid.")
	}
	return nil
}

func requireOptionalCycleInFarm(ctx context.Context, teamID, farmID int64, cycleID *int64, field string) error {
	if cycleID == nil {
		return nil
	}
	if *cycleID <= 0 {
		return newValidationError(field, "The selected production cycle is invalid.")
	}
	ok, err := db.Table("production_cycles").
		WhereEq("team_id", teamID).
		WhereEq("farm_id", farmID).
		WhereEq("id", *cycleID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return newValidationError(field, "The selected production cycle is invalid.")
	}
	return nil
}

func requireCommoditiesInTeam(ctx context.Context, teamID int64, comms []CycleCommodityInput) error {
	seen := make(map[int64]struct{}, len(comms))
	for _, c := range comms {
		if c.ID <= 0 {
			return newValidationError("commodities", "One or more selected commodities are invalid.")
		}
		if _, exists := seen[c.ID]; exists {
			continue
		}
		seen[c.ID] = struct{}{}
		ok, err := db.Table("commodities").
			WhereEq("team_id", teamID).
			WhereEq("id", c.ID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !ok {
			return newValidationError("commodities", "One or more selected commodities are invalid.")
		}
	}
	return nil
}

func requireOptionalCommodityInTeam(ctx context.Context, teamID int64, commodityID *int64, field string) error {
	if commodityID == nil {
		return nil
	}
	if *commodityID <= 0 {
		return newValidationError(field, "The selected commodity is invalid.")
	}
	ok, err := db.Table("commodities").
		WhereEq("team_id", teamID).
		WhereEq("id", *commodityID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return newValidationError(field, "The selected commodity is invalid.")
	}
	return nil
}

func requireOptionalInventoryItemInTeam(ctx context.Context, teamID int64, itemID *int64, field string) error {
	if itemID == nil {
		return nil
	}
	if *itemID <= 0 {
		return newValidationError(field, "The selected inventory item is invalid.")
	}
	ok, err := db.Table("inventory_items").
		WhereEq("team_id", teamID).
		WhereEq("id", *itemID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return newValidationError(field, "The selected inventory item is invalid.")
	}
	return nil
}

func requireOptionalTeamMember(ctx context.Context, teamID int64, userID *int64, field string) error {
	if userID == nil {
		return nil
	}
	if *userID <= 0 {
		return newValidationError(field, "The selected team member is invalid.")
	}
	ok, err := db.Table("team_members").
		WhereEq("team_id", teamID).
		WhereEq("user_id", *userID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return newValidationError(field, "The selected team member is invalid.")
	}
	return nil
}

func requireOptionalAgreementInFarm(ctx context.Context, teamID, farmID int64, cycleID *int64, agreementID *int64, field string) error {
	if agreementID == nil {
		return nil
	}
	if *agreementID <= 0 {
		return newValidationError(field, "The selected investor agreement is invalid.")
	}
	ag, err := model.Query[models.InvestorAgreement]().
		WhereEq("team_id", teamID).
		WhereEq("id", *agreementID).
		First(ctx)
	if err != nil {
		if _, missing := errorAsNotFound(err); missing {
			return newValidationError(field, "The selected investor agreement is invalid.")
		}
		return err
	}
	if ag.FarmID != farmID {
		return newValidationError(field, "The selected investor agreement is invalid.")
	}
	if ag.ProductionCycleID != nil && cycleID != nil && *ag.ProductionCycleID != *cycleID {
		return newValidationError(field, "The selected investor agreement is invalid.")
	}
	return nil
}

func errorAsNotFound(err error) (*db.NotFoundError, bool) {
	if nf, ok := err.(*db.NotFoundError); ok {
		return nf, true
	}
	return nil, false
}
