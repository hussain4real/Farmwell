package platform

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions/audit"
	billingactions "app/actions/billing"
	"app/actions/teams"
	"app/enums"
	"app/models"
)

const (
	platformPageSize = 15
	maxSearchLength  = 100
)

type platformIndexQuery struct {
	Search *string `json:"search"`
}

func (q *platformIndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Search, rule.Max(maxSearchLength)),
	)
}

type StorePlatformFarm struct {
	TeamID       int64   `json:"team_id"`
	Name         string  `json:"name"`
	FarmType     string  `json:"farm_type"`
	Location     *string `json:"location"`
	ContactName  *string `json:"contact_name"`
	ContactPhone *string `json:"contact_phone"`
	Description  *string `json:"description"`
	Reason       string  `json:"reason"`
}

func (f *StorePlatformFarm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TeamID, rule.Required, activeTeamExistsRule()),
		rule.Field(&f.Name, rule.Required, rule.Max(255), model.Unique[models.Farm]("name").Where("team_id", f.TeamID)),
		rule.Field(&f.FarmType, rule.Required, rule.In(enums.FarmTypeStringValues()...)),
		rule.Field(&f.Location, rule.Max(255)),
		rule.Field(&f.ContactName, rule.Max(255)),
		rule.Field(&f.ContactPhone, rule.Max(100)),
		rule.Field(&f.Description, rule.Max(2000)),
		rule.Field(&f.Reason, rule.Required, rule.Max(maxReasonLength)),
	)
}

type UpdatePlatformFarm struct {
	teamID       int64
	ignoreFarmID int64

	TeamID       any                          `json:"team_id"`
	Name         string                       `json:"name"`
	FarmType     string                       `json:"farm_type"`
	Location     *string                      `json:"location"`
	ContactName  *string                      `json:"contact_name"`
	ContactPhone *string                      `json:"contact_phone"`
	Description  *string                      `json:"description"`
	Status       validation.Sometimes[string] `json:"status"`
	Reason       string                       `json:"reason"`
}

func (f *UpdatePlatformFarm) Rules() validation.Rules {
	nameRule := model.Unique[models.Farm]("name").Where("team_id", f.teamID).Ignore(f.ignoreFarmID)

	return validation.For(f,
		rule.Field(&f.TeamID, rule.Prohibited),
		rule.Field(&f.Name, rule.Required, rule.Max(255), nameRule),
		rule.Field(&f.FarmType, rule.Required, rule.In(enums.FarmTypeStringValues()...)),
		rule.Field(&f.Location, rule.Max(255)),
		rule.Field(&f.ContactName, rule.Max(255)),
		rule.Field(&f.ContactPhone, rule.Max(100)),
		rule.Field(&f.Description, rule.Max(2000)),
		rule.Field(&f.Status, rule.In("active", "inactive", "archived")),
		rule.Field(&f.Reason, rule.Required, rule.Max(maxReasonLength)),
	)
}

type UpdatePlatformFarmStatus struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func (f *UpdatePlatformFarmStatus) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required, rule.In("active", "inactive", "archived")),
		rule.Field(&f.Reason, rule.Required, rule.Max(maxReasonLength)),
	)
}

type DeletePlatformFarm struct {
	expectedName string

	ConfirmName string `json:"confirm_name"`
	Reason      string `json:"reason"`
}

func (f *DeletePlatformFarm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ConfirmName, rule.Required, rule.In(f.expectedName).Message("Enter the exact farm name to confirm deletion.")),
		rule.Field(&f.Reason, rule.Required, rule.Max(maxReasonLength)),
	)
}

type UpdatePlatformUser struct {
	Name         string `json:"name"`
	Reason       string `json:"reason"`
	PlatformRole any    `json:"platform_role"`
	Email        any    `json:"email"`
	Phone        any    `json:"phone"`
	Password     any    `json:"password"`
}

func (f *UpdatePlatformUser) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Reason, rule.Required, rule.Max(maxReasonLength)),
		rule.Field(&f.PlatformRole, rule.Prohibited),
		rule.Field(&f.Email, rule.Prohibited),
		rule.Field(&f.Phone, rule.Prohibited),
		rule.Field(&f.Password, rule.Prohibited),
	)
}

type UpdatePlatformMembership struct {
	TeamID int64  `json:"team_id"`
	Role   string `json:"role"`
	Reason string `json:"reason"`
}

func (f *UpdatePlatformMembership) Rules() validation.Rules {
	assignable := enums.TeamRoleAssignable()
	allowed := make([]string, 0, len(assignable)+1)
	for _, option := range assignable {
		allowed = append(allowed, option.Value)
	}
	allowed = append(allowed, "remove")

	return validation.For(f,
		rule.Field(&f.TeamID, rule.Required, activeTeamExistsRule()),
		rule.Field(&f.Role, rule.Required, rule.In(allowed...)),
		rule.Field(&f.Reason, rule.Required, rule.Max(maxReasonLength)),
	)
}

type UpdatePlatformWorkspacePlan struct {
	Plan   string `json:"plan"`
	Reason string `json:"reason"`
}

func (f *UpdatePlatformWorkspacePlan) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Plan, rule.Required, rule.In(enums.WorkspacePlanStringValues()...)),
		rule.Field(&f.Reason, rule.Required, rule.Max(maxReasonLength)),
	)
}

func activeTeamExistsRule() model.ExistsRule[models.Team] {
	return model.Exists[models.Team]().WhereGroup(func(q *model.Builder[models.Team]) *model.Builder[models.Team] {
		return q.WhereNull("deleted_at")
	})
}

type platformWorkspaceItem struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	Slug             string `json:"slug"`
	IsPersonal       bool   `json:"is_personal"`
	FarmsCount       int    `json:"farms_count"`
	MembershipsCount int    `json:"memberships_count"`
	Plan             string `json:"plan"`
	PlanLabel        string `json:"plan_label"`
}

type platformFarmTeamItem struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	Plan      string `json:"plan"`
	PlanLabel string `json:"plan_label"`
}

type platformFarmItem struct {
	ID                      int64                `json:"id"`
	TeamID                  int64                `json:"team_id"`
	Name                    string               `json:"name"`
	FarmType                string               `json:"farm_type"`
	Status                  string               `json:"status"`
	Location                *string              `json:"location"`
	RegistrationNumber      *string              `json:"registration_number"`
	ContactName             *string              `json:"contact_name"`
	ContactPhone            *string              `json:"contact_phone"`
	Description             *string              `json:"description"`
	CreatedAt               time.Time            `json:"created_at"`
	UpdatedAt               time.Time            `json:"updated_at"`
	ProductionUnitsCount    int                  `json:"production_units_count"`
	ProductionCyclesCount   int                  `json:"production_cycles_count"`
	InvestorAgreementsCount int                  `json:"investor_agreements_count"`
	Team                    platformFarmTeamItem `json:"team"`
}

type platformTeamPivot struct {
	Role string `json:"role"`
}

type platformUserTeamItem struct {
	ID         int64             `json:"id"`
	Name       string            `json:"name"`
	Slug       string            `json:"slug"`
	IsPersonal bool              `json:"is_personal"`
	Pivot      platformTeamPivot `json:"pivot"`
}

type platformUserItem struct {
	ID                    int64                  `json:"id"`
	Name                  string                 `json:"name"`
	Email                 *string                `json:"email"`
	PlatformRole          *string                `json:"platform_role"`
	WhatsappLinked        bool                   `json:"whatsapp_linked"`
	WhatsappLastInboundAt *time.Time             `json:"whatsapp_last_inbound_at"`
	Teams                 []platformUserTeamItem `json:"teams"`
}

type platformAuditActor struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type platformAuditTeam struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type platformAuditEventItem struct {
	ID        int64               `json:"id"`
	TeamID    *int64              `json:"team_id"`
	ActorID   *int64              `json:"actor_id"`
	Action    string              `json:"action"`
	Reason    *string             `json:"reason"`
	CreatedAt time.Time           `json:"created_at"`
	Actor     *platformAuditActor `json:"actor"`
	Team      *platformAuditTeam  `json:"team"`
}

// Index renders the cross-workspace platform administration dashboard.
func Index(r *web.Request) *web.Response {
	query, err := r.Query[platformIndexQuery]()
	if err != nil {
		return web.Fail(err)
	}

	search := ""
	if query.Search != nil {
		search = strings.TrimSpace(*query.Search)
	}

	workspaces, activeTeamByIDMap, activeTeamIDs, err := loadWorkspaces(r)
	if err != nil {
		return web.Fail(err)
	}

	farmsCount := 0
	if len(activeTeamIDs) > 0 {
		farmsCount, err = db.Table("farms").WhereIn("team_id", activeTeamIDs).Count(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	usersCount, err := db.Table("users").Count(r)
	if err != nil {
		return web.Fail(err)
	}

	farmsQuery := model.Query[models.Farm]()
	if len(activeTeamIDs) > 0 {
		farmsQuery = farmsQuery.WhereIn("team_id", activeTeamIDs)
	} else {
		farmsQuery = farmsQuery.WhereEq("team_id", int64(-1))
	}
	if search != "" {
		pattern := "%" + strings.ToLower(search) + "%"
		farmsQuery = farmsQuery.WhereRaw("LOWER(name) LIKE ?", pattern)
	}

	farmsPage, err := farmsQuery.OrderBy("name").Paginate(r, r.PageNamed("farms_page", platformPageSize))
	if err != nil {
		return web.Fail(err)
	}
	farmsPage = farmsPage.WithQueryString()

	farmIDs := make([]int64, 0, len(farmsPage.Items()))
	for _, farm := range farmsPage.Items() {
		farmIDs = append(farmIDs, farm.ID)
	}

	unitCounts, err := countByForeignKey(r, "production_units", "farm_id", farmIDs)
	if err != nil {
		return web.Fail(err)
	}
	cycleCounts, err := countByForeignKey(r, "production_cycles", "farm_id", farmIDs)
	if err != nil {
		return web.Fail(err)
	}
	agreementCounts, err := countByForeignKey(r, "investor_agreements", "farm_id", farmIDs)
	if err != nil {
		return web.Fail(err)
	}

	mappedFarms := farmsPage.Map(func(farm models.Farm) platformFarmItem {
		ws := activeTeamByIDMap[farm.TeamID]
		return platformFarmItem{
			ID:                      farm.ID,
			TeamID:                  farm.TeamID,
			Name:                    farm.Name,
			FarmType:                farm.FarmType,
			Status:                  farm.Status,
			Location:                farm.Location,
			RegistrationNumber:      farm.RegistrationNumber,
			ContactName:             farm.ContactName,
			ContactPhone:            farm.ContactPhone,
			Description:             farm.Description,
			CreatedAt:               farm.CreatedAt,
			UpdatedAt:               farm.UpdatedAt,
			ProductionUnitsCount:    unitCounts[farm.ID],
			ProductionCyclesCount:   cycleCounts[farm.ID],
			InvestorAgreementsCount: agreementCounts[farm.ID],
			Team: platformFarmTeamItem{
				ID:        ws.ID,
				Name:      ws.Name,
				Slug:      ws.Slug,
				Plan:      ws.Plan,
				PlanLabel: ws.PlanLabel,
			},
		}
	})

	usersQuery := model.Query[models.User]()
	if search != "" {
		pattern := "%" + strings.ToLower(search) + "%"
		usersQuery = usersQuery.WhereGroup(func(q *model.Builder[models.User]) *model.Builder[models.User] {
			return q.WhereRaw("LOWER(name) LIKE ?", pattern).OrWhereRaw("LOWER(COALESCE(email, '')) LIKE ?", pattern)
		})
	}

	usersPage, err := usersQuery.OrderBy("name").Paginate(r, r.PageNamed("users_page", platformPageSize))
	if err != nil {
		return web.Fail(err)
	}
	usersPage = usersPage.WithQueryString()

	userIDs := make([]int64, 0, len(usersPage.Items()))
	for _, user := range usersPage.Items() {
		userIDs = append(userIDs, user.ID)
	}

	userTeamsMap, err := loadTeamsForUsers(r, userIDs)
	if err != nil {
		return web.Fail(err)
	}

	whatsappLinked, whatsappLastInbound, err := loadWhatsappStatusForUsers(r, userIDs)
	if err != nil {
		return web.Fail(err)
	}

	mappedUsers := usersPage.Map(func(user models.User) platformUserItem {
		teamsList := userTeamsMap[user.ID]
		if teamsList == nil {
			teamsList = []platformUserTeamItem{}
		}
		return platformUserItem{
			ID:                    user.ID,
			Name:                  user.Name,
			Email:                 user.Email,
			PlatformRole:          user.PlatformRole,
			WhatsappLinked:        whatsappLinked[user.ID],
			WhatsappLastInboundAt: whatsappLastInbound[user.ID],
			Teams:                 teamsList,
		}
	})

	auditEvents, err := loadRecentPlatformAuditEvents(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("platform/Index", inertia.Props{
		"search": search,
		"counts": map[string]int{
			"farms": farmsCount,
			"users": usersCount,
			"teams": len(workspaces),
		},
		"farms":       mappedFarms,
		"users":       mappedUsers,
		"workspaces":  workspaces,
		"plans":       enums.WorkspacePlanOptions(),
		"roles":       enums.TeamRoleAssignable(),
		"farmTypes":   enums.FarmTypeOptions(),
		"auditEvents": auditEvents,
	})
}

// StoreFarm creates a new farm under an existing non-deleted workspace with audit logging.
func StoreFarm(r *web.Request) *web.Response {
	form, err := r.Validate[StorePlatformFarm]()
	if err != nil {
		return web.Fail(err)
	}

	actor := models.CurrentUser(r)
	if err := db.Transaction(r, func(ctx context.Context) error {
		team, err := requireActiveTeamByID(ctx, form.TeamID)
		if err != nil {
			return err
		}

		farm := models.Farm{
			TeamID:       team.ID,
			Name:         form.Name,
			FarmType:     form.FarmType,
			Location:     form.Location,
			ContactName:  form.ContactName,
			ContactPhone: form.ContactPhone,
			Description:  form.Description,
			Status:       "active",
		}
		if err := model.Create(ctx, &farm); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("farm", farm.ID)
		_, err = audit.Record(ctx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     userIDPtr(actor),
			Action:      "platform.farm_created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"name":      farm.Name,
				"farm_type": farm.FarmType,
				"location":  farm.Location,
			},
			Reason: stringPtr(form.Reason),
		})
		return err
	}); err != nil {
		return web.Fail(err)
	}

	flashToast(r, "success", "Farm created.")
	return web.Back()
}

// UpdateFarm edits an existing farm's metadata within its owning workspace.
func UpdateFarm(r *web.Request) *web.Response {
	routeFarm, err := model.FromRoute[models.Farm](r)
	if err != nil {
		return web.Fail(err)
	}

	form := UpdatePlatformFarm{
		teamID:       routeFarm.TeamID,
		ignoreFarmID: routeFarm.ID,
	}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	actor := models.CurrentUser(r)
	if err := db.Transaction(r, func(ctx context.Context) error {
		farm, err := model.Query[models.Farm]().LockForUpdate().WhereEq("id", routeFarm.ID).First(ctx)
		if err != nil {
			return err
		}

		team, err := activeTeamByID(ctx, farm.TeamID)
		if err != nil {
			return err
		}
		if team == nil {
			return auth.DenyAsNotFound()
		}

		before := map[string]any{
			"name":          farm.Name,
			"farm_type":     farm.FarmType,
			"location":      farm.Location,
			"contact_name":  farm.ContactName,
			"contact_phone": farm.ContactPhone,
			"description":   farm.Description,
		}
		updates := db.Values{
			"name":          form.Name,
			"farm_type":     form.FarmType,
			"location":      form.Location,
			"contact_name":  form.ContactName,
			"contact_phone": form.ContactPhone,
			"description":   form.Description,
		}
		after := map[string]any{
			"name":          form.Name,
			"farm_type":     form.FarmType,
			"location":      form.Location,
			"contact_name":  form.ContactName,
			"contact_phone": form.ContactPhone,
			"description":   form.Description,
		}
		if form.Status.Present && isValidFarmStatus(form.Status.Value) {
			before["status"] = farm.Status
			updates["status"] = form.Status.Value
			after["status"] = form.Status.Value
		}

		if err := model.Update(ctx, &farm, updates); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("farm", farm.ID)
		_, err = audit.Record(ctx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     userIDPtr(actor),
			Action:      "platform.farm_updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   before,
			NewValues:   after,
			Reason:      stringPtr(form.Reason),
		})
		return err
	}); err != nil {
		return web.Fail(err)
	}

	flashToast(r, "success", "Farm updated.")
	return web.Back()
}

// UpdateFarmStatus activates, deactivates, or archives a farm with audit logging.
func UpdateFarmStatus(r *web.Request) *web.Response {
	routeFarm, err := model.FromRoute[models.Farm](r)
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpdatePlatformFarmStatus]()
	if err != nil {
		return web.Fail(err)
	}

	actor := models.CurrentUser(r)
	if err := db.Transaction(r, func(ctx context.Context) error {
		farm, err := model.Query[models.Farm]().LockForUpdate().WhereEq("id", routeFarm.ID).First(ctx)
		if err != nil {
			return err
		}

		team, err := activeTeamByID(ctx, farm.TeamID)
		if err != nil {
			return err
		}
		if team == nil {
			return auth.DenyAsNotFound()
		}

		before := map[string]any{"status": farm.Status}
		if err := model.Update(ctx, &farm, db.Values{"status": form.Status}); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("farm", farm.ID)
		_, err = audit.Record(ctx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     userIDPtr(actor),
			Action:      "platform.farm_status_updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   before,
			NewValues:   map[string]any{"status": form.Status},
			Reason:      stringPtr(form.Reason),
		})
		return err
	}); err != nil {
		return web.Fail(err)
	}

	message := "Farm activated."
	switch form.Status {
	case "inactive":
		message = "Farm deactivated."
	case "archived":
		message = "Farm archived."
	}

	flashToast(r, "success", message)
	return web.Back()
}

// DestroyFarm permanently removes a farm and its report artifacts after exact-name confirmation.
func DestroyFarm(r *web.Request) *web.Response {
	routeFarm, err := model.FromRoute[models.Farm](r)
	if err != nil {
		return web.Fail(err)
	}

	form := DeletePlatformFarm{expectedName: routeFarm.Name}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	actor := models.CurrentUser(r)
	if err := db.Transaction(r, func(ctx context.Context) error {
		farm, err := model.Query[models.Farm]().LockForUpdate().WhereEq("id", routeFarm.ID).First(ctx)
		if err != nil {
			return err
		}

		team, err := activeTeamByID(ctx, farm.TeamID)
		if err != nil {
			return err
		}
		if team == nil {
			return auth.DenyAsNotFound()
		}

		unitsCount, err := db.Table("production_units").Where("farm_id", "=", farm.ID).Count(ctx)
		if err != nil {
			return err
		}
		cyclesCount, err := db.Table("production_cycles").Where("farm_id", "=", farm.ID).Count(ctx)
		if err != nil {
			return err
		}
		agreementsCount, err := db.Table("investor_agreements").Where("farm_id", "=", farm.ID).Count(ctx)
		if err != nil {
			return err
		}
		artifactsCount, err := db.Table("report_artifacts").Where("farm_id", "=", farm.ID).Count(ctx)
		if err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("farm", farm.ID)
		if _, err := audit.Record(ctx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     userIDPtr(actor),
			Action:      "platform.farm_deleted",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues: map[string]any{
				"name":      farm.Name,
				"farm_type": farm.FarmType,
				"location":  farm.Location,
				"status":    farm.Status,
			},
			Reason: stringPtr(form.Reason),
			Metadata: map[string]any{
				"production_units":    unitsCount,
				"production_cycles":   cyclesCount,
				"investor_agreements": agreementsCount,
				"report_artifacts":    artifactsCount,
			},
		}); err != nil {
			return err
		}

		if _, err := db.Table("report_artifacts").Where("farm_id", "=", farm.ID).Delete(ctx); err != nil {
			return err
		}

		return model.Delete(ctx, &farm)
	}); err != nil {
		return web.Fail(err)
	}

	flashToast(r, "success", "Farm deleted.")
	return web.Back()
}

// UpdateUser edits only a user's display name while prohibiting credential or privilege fields.
func UpdateUser(r *web.Request) *web.Response {
	routeUser, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpdatePlatformUser]()
	if err != nil {
		return web.Fail(err)
	}

	actor := models.CurrentUser(r)
	if err := db.Transaction(r, func(ctx context.Context) error {
		user, err := model.Query[models.User]().LockForUpdate().WhereEq("id", routeUser.ID).First(ctx)
		if err != nil {
			return err
		}

		before := map[string]any{"name": user.Name}
		if err := model.Update(ctx, &user, db.Values{"name": form.Name}); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("user", user.ID)
		_, err = audit.Record(ctx, audit.Input{
			TeamID:      nil,
			ActorID:     userIDPtr(actor),
			Action:      "platform.user_updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   before,
			NewValues:   map[string]any{"name": form.Name},
			Reason:      stringPtr(form.Reason),
		})
		return err
	}); err != nil {
		return web.Fail(err)
	}

	flashToast(r, "success", "User updated.")
	return web.Back()
}

// UpdateMembership assigns, updates, or removes a user's non-owner membership in a workspace.
func UpdateMembership(r *web.Request) *web.Response {
	routeUser, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpdatePlatformMembership]()
	if err != nil {
		return web.Fail(err)
	}

	actor := models.CurrentUser(r)
	if err := db.Transaction(r, func(ctx context.Context) error {
		team, err := model.Query[models.Team]().
			LockForUpdate().
			WhereNull("deleted_at").
			WhereEq("id", form.TeamID).
			First(ctx)
		if err != nil {
			return err
		}

		user, err := model.Find[models.User](ctx, routeUser.ID)
		if err != nil {
			return err
		}

		var member *models.Membership
		found, err := model.Query[models.Membership]().
			LockForUpdate().
			WhereEq("team_id", team.ID).
			WhereEq("user_id", user.ID).
			First(ctx)
		if err == nil {
			member = &found
		} else if !isNotFound(err) {
			return err
		}

		if member != nil && member.Role == enums.TeamRoleOwner.String() {
			return auth.Deny("The workspace owner cannot be changed here.")
		}

		var beforeRole any
		if member != nil {
			beforeRole = member.Role
		}

		if form.Role == "remove" {
			if member == nil {
				return auth.DenyAsNotFound()
			}

			if err := teams.RemoveMembership(ctx, &user, &team); err != nil {
				return err
			}
			if err := model.Delete(ctx, member); err != nil {
				return err
			}
			if user.CurrentTeamID != nil && *user.CurrentTeamID == team.ID {
				if err := teams.SwitchAfterLeaving(ctx, &user, &team); err != nil {
					return err
				}
			}
		} else {
			role := enums.TeamRole(form.Role)
			if member == nil {
				created := models.Membership{
					TeamID: team.ID,
					UserID: user.ID,
					Role:   role.String(),
				}
				if err := model.Create(ctx, &created); err != nil {
					return err
				}
			} else {
				if err := model.Update(ctx, member, db.Values{"role": role.String()}); err != nil {
					return err
				}
			}
			if err := teams.SyncMembership(ctx, &user, &team, role); err != nil {
				return err
			}
		}

		subjectType, subjectID := audit.SubjectRef("user", user.ID)
		_, err = audit.Record(ctx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     userIDPtr(actor),
			Action:      "platform.membership_updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   map[string]any{"role": beforeRole},
			NewValues:   map[string]any{"role": form.Role},
			Reason:      stringPtr(form.Reason),
		})
		return err
	}); err != nil {
		return web.Fail(err)
	}

	flashToast(r, "success", "Workspace access updated.")
	return web.Back()
}

// UpdateWorkspacePlan updates a workspace's billing plan setting and records an audit event.
func UpdateWorkspacePlan(r *web.Request) *web.Response {
	routeTeam, err := model.FromRoute[models.Team](r)
	if err != nil {
		return web.Fail(err)
	}
	if routeTeam.DeletedAt != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdatePlatformWorkspacePlan]()
	if err != nil {
		return web.Fail(err)
	}

	if _, recErr := billingactions.ReconcilePendingSubscriptionCreateForTeam(r, routeTeam.ID); recErr != nil {
		slog.WarnContext(r, "Failed to correlate pending Paystack subscription.create event before platform workspace plan update.",
			"team_id", routeTeam.ID,
			"error", recErr,
		)
	}

	actor := models.CurrentUser(r)
	if err := db.Transaction(r, func(ctx context.Context) error {
		lockedTeam, err := model.Query[models.Team]().
			LockForUpdate().
			WhereNull("deleted_at").
			WhereEq("id", routeTeam.ID).
			First(ctx)
		if err != nil {
			return err
		}

		sub, subErr := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("team_id", lockedTeam.ID).
			First(ctx)
		if subErr != nil && !isNotFound(subErr) {
			return subErr
		}
		if subErr == nil && billingactions.SubscriptionBlocksPlanOverride(sub, date.Now(ctx).UTC()) {
			return billingactions.ErrManagedSubscriptionPlanOverride
		}

		previousPlan, err := teams.ResolveWorkspacePlan(ctx, &lockedTeam)
		if err != nil {
			return err
		}

		newPlan := enums.WorkspacePlan(form.Plan)
		if err := teams.SetWorkspacePlan(ctx, &lockedTeam, newPlan, actor); err != nil {
			return err
		}

		if subErr == nil && !billingactions.HasPaystackBillingMetadata(sub) {
			nextStatus := enums.SubscriptionStatusActive
			if newPlan == enums.WorkspacePlanStarter {
				nextStatus = enums.SubscriptionStatusCanceled
			}
			if err := model.Update(ctx, &sub, db.Values{
				"plan":          newPlan.String(),
				"status":        nextStatus.String(),
				"trial_ends_at": nil,
			}); err != nil {
				return err
			}
		} else if subErr == nil && enums.SubscriptionStatus(sub.Status) == enums.SubscriptionStatusNonRenewing {
			if err := model.Update(ctx, &sub, db.Values{
				"status": enums.SubscriptionStatusExpired.String(),
			}); err != nil {
				return err
			}
		}

		subjectType, subjectID := audit.SubjectRef("team", lockedTeam.ID)
		_, err = audit.Record(ctx, audit.Input{
			TeamID:      &lockedTeam.ID,
			ActorID:     userIDPtr(actor),
			Action:      "platform.workspace_plan_updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   map[string]any{"plan": previousPlan.String()},
			NewValues:   map[string]any{"plan": newPlan.String()},
			Reason:      stringPtr(form.Reason),
		})
		return err
	}); err != nil {
		if errors.Is(err, billingactions.ErrManagedSubscriptionPlanOverride) {
			return web.Invalid("plan", err.Error())
		}
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	flashToast(r, "success", "Workspace plan updated.")
	return web.Back()
}

func loadWorkspaces(ctx context.Context) ([]platformWorkspaceItem, map[int64]platformWorkspaceItem, []int64, error) {
	teamRows, err := model.Query[models.Team]().
		WhereNull("deleted_at").
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, nil, nil, err
	}

	teamIDs := make([]int64, 0, len(teamRows))
	for _, team := range teamRows {
		teamIDs = append(teamIDs, team.ID)
	}

	planMap, err := loadWorkspacePlans(ctx, teamIDs)
	if err != nil {
		return nil, nil, nil, err
	}
	farmCounts, err := countByForeignKey(ctx, "farms", "team_id", teamIDs)
	if err != nil {
		return nil, nil, nil, err
	}
	membershipCounts, err := countByForeignKey(ctx, "team_members", "team_id", teamIDs)
	if err != nil {
		return nil, nil, nil, err
	}

	items := make([]platformWorkspaceItem, 0, len(teamRows))
	byID := make(map[int64]platformWorkspaceItem, len(teamRows))
	for _, team := range teamRows {
		plan := planMap[team.ID]
		if !plan.Valid() {
			plan = enums.WorkspacePlanInvestor
		}

		item := platformWorkspaceItem{
			ID:               team.ID,
			Name:             team.Name,
			Slug:             team.Slug,
			IsPersonal:       team.IsPersonal,
			FarmsCount:       farmCounts[team.ID],
			MembershipsCount: membershipCounts[team.ID],
			Plan:             plan.String(),
			PlanLabel:        plan.Label(),
		}
		items = append(items, item)
		byID[team.ID] = item
	}

	return items, byID, teamIDs, nil
}

func loadWorkspacePlans(ctx context.Context, teamIDs []int64) (map[int64]enums.WorkspacePlan, error) {
	result := make(map[int64]enums.WorkspacePlan, len(teamIDs))
	if len(teamIDs) == 0 {
		return result, nil
	}

	settings, err := model.Query[models.TeamSetting]().
		WhereIn("team_id", teamIDs).
		WhereEq("setting_group", teams.WorkspacePlanSettingGroup).
		WhereEq("setting_key", teams.WorkspacePlanSettingKey).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	for _, setting := range settings {
		if raw, ok := setting.Value.V["plan"].(string); ok {
			plan := enums.WorkspacePlan(raw)
			if plan.Valid() {
				result[setting.TeamID] = plan
			}
		}
	}

	return result, nil
}

func countByForeignKey(ctx context.Context, table, column string, ids []int64) (map[int64]int, error) {
	counts := make(map[int64]int, len(ids))
	if len(ids) == 0 {
		return counts, nil
	}

	var rows []struct {
		ID  int64 `db:"fk_id"`
		Cnt int   `db:"cnt"`
	}
	err := db.Table(table).
		Select(column+" AS fk_id", "COUNT(*) AS cnt").
		WhereIn(column, ids).
		GroupBy(column).
		GetInto(ctx, &rows)
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		counts[row.ID] = row.Cnt
	}

	return counts, nil
}

func loadTeamsForUsers(ctx context.Context, userIDs []int64) (map[int64][]platformUserTeamItem, error) {
	result := make(map[int64][]platformUserTeamItem, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}

	var rows []struct {
		UserID     int64  `db:"user_id"`
		TeamID     int64  `db:"team_id"`
		Name       string `db:"name"`
		Slug       string `db:"slug"`
		IsPersonal bool   `db:"is_personal"`
		Role       string `db:"role"`
	}
	err := db.Table("team_members").
		Join("teams", "teams.id", "=", "team_members.team_id").
		WhereIn("team_members.user_id", userIDs).
		WhereNull("teams.deleted_at").
		OrderBy("teams.name").
		Select(
			"team_members.user_id AS user_id",
			"teams.id AS team_id",
			"teams.name AS name",
			"teams.slug AS slug",
			"teams.is_personal AS is_personal",
			"team_members.role AS role",
		).
		GetInto(ctx, &rows)
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		result[row.UserID] = append(result[row.UserID], platformUserTeamItem{
			ID:         row.TeamID,
			Name:       row.Name,
			Slug:       row.Slug,
			IsPersonal: row.IsPersonal,
			Pivot:      platformTeamPivot{Role: row.Role},
		})
	}

	return result, nil
}

func loadWhatsappStatusForUsers(ctx context.Context, userIDs []int64) (map[int64]bool, map[int64]*time.Time, error) {
	linked := make(map[int64]bool, len(userIDs))
	lastInbound := make(map[int64]*time.Time, len(userIDs))
	if len(userIDs) == 0 {
		return linked, lastInbound, nil
	}

	sessions, err := model.Query[models.WhatsappAssistantSession]().
		WhereIn("user_id", userIDs).
		WhereEq("is_active", true).
		Get(ctx)
	if err != nil {
		return nil, nil, err
	}

	for _, session := range sessions {
		linked[session.UserID] = true
		if session.LastInboundAt == nil {
			continue
		}
		current := lastInbound[session.UserID]
		if current == nil || session.LastInboundAt.After(*current) {
			t := *session.LastInboundAt
			lastInbound[session.UserID] = &t
		}
	}

	return linked, lastInbound, nil
}

func loadRecentPlatformAuditEvents(ctx context.Context) ([]platformAuditEventItem, error) {
	events, err := model.Query[models.AuditEvent]().
		Where("action", "like", "platform.%").
		OrderByDesc("id").
		Limit(20).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	actorIDs := make([]int64, 0, len(events))
	teamIDs := make([]int64, 0, len(events))
	seenActors := map[int64]bool{}
	seenTeams := map[int64]bool{}
	for _, event := range events {
		if event.ActorID != nil && !seenActors[*event.ActorID] {
			seenActors[*event.ActorID] = true
			actorIDs = append(actorIDs, *event.ActorID)
		}
		if event.TeamID != nil && !seenTeams[*event.TeamID] {
			seenTeams[*event.TeamID] = true
			teamIDs = append(teamIDs, *event.TeamID)
		}
	}

	actors := map[int64]platformAuditActor{}
	if len(actorIDs) > 0 {
		users, err := model.Query[models.User]().WhereIn("id", actorIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, user := range users {
			actors[user.ID] = platformAuditActor{ID: user.ID, Name: user.Name}
		}
	}

	teamsMap := map[int64]platformAuditTeam{}
	if len(teamIDs) > 0 {
		teamRows, err := model.Query[models.Team]().WhereIn("id", teamIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, team := range teamRows {
			teamsMap[team.ID] = platformAuditTeam{ID: team.ID, Name: team.Name}
		}
	}

	items := make([]platformAuditEventItem, 0, len(events))
	for _, event := range events {
		item := platformAuditEventItem{
			ID:        event.ID,
			TeamID:    event.TeamID,
			ActorID:   event.ActorID,
			Action:    event.Action,
			Reason:    event.Reason,
			CreatedAt: event.CreatedAt,
		}
		if event.ActorID != nil {
			if actor, ok := actors[*event.ActorID]; ok {
				a := actor
				item.Actor = &a
			}
		}
		if event.TeamID != nil {
			if team, ok := teamsMap[*event.TeamID]; ok {
				t := team
				item.Team = &t
			}
		}
		items = append(items, item)
	}

	return items, nil
}
