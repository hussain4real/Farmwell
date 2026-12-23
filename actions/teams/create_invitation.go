package teams

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// CreateInvitationInput holds inputs for creating a team invitation.
type CreateInvitationInput struct {
	Email     *string
	Phone     *string
	Role      enums.TeamRole
	ExpiresAt *time.Time
}

// CreateTeamInvitation validates role/plan entitlements, seat limits, and recipient uniqueness
// before inserting a pending team invitation inside a transaction.
func CreateTeamInvitation(ctx context.Context, team *models.Team, inviter *models.User, input CreateInvitationInput) (models.TeamInvitation, error) {
	if team == nil || inviter == nil {
		return models.TeamInvitation{}, NewValidationError("invitation", "Workspace or inviter is unavailable.")
	}
	if !EnsureTeamRoleAssignable(input.Role) {
		return models.TeamInvitation{}, NewValidationError("role", "Please choose a valid assignable team role.")
	}

	var emailPtr, phonePtr *string
	if input.Email != nil {
		if trimmed := strings.ToLower(strings.TrimSpace(*input.Email)); trimmed != "" {
			emailPtr = &trimmed
		}
	}
	if input.Phone != nil {
		if trimmed := strings.TrimSpace(*input.Phone); trimmed != "" {
			phonePtr = &trimmed
		}
	}

	hasEmail := emailPtr != nil
	hasPhone := phonePtr != nil
	if !hasEmail && !hasPhone {
		return models.TeamInvitation{}, NewValidationError("email", "Either email or phone is required.")
	}
	if hasEmail && hasPhone {
		return models.TeamInvitation{}, NewValidationError("email", "Provide either an email address or a phone number, not both.")
	}

	var created models.TeamInvitation
	err := db.Transaction(ctx, func(tx context.Context) error {
		plan, err := ResolveWorkspacePlan(tx, &models.Team{ID: team.ID})
		if err != nil {
			return err
		}

		if hasPhone && !plan.AllowsPhoneInvitations() {
			return NewValidationError("phone", "SMS phone invitations require the Pro Farm or Investor plan.")
		}
		if input.Role == enums.TeamRoleInvestor && !plan.AllowsInvestorMode() {
			return NewValidationError("role", "Inviting investors requires the Investor / Pilot plan.")
		}

		attr := "email"
		recipient := ""
		if hasEmail {
			recipient = *emailPtr
		} else {
			attr = "phone"
			recipient = *phonePtr
		}
		if msg, err := CheckUniqueTeamInvitation(tx, team, attr, recipient); err != nil {
			return err
		} else if msg != "" {
			return NewValidationError(attr, msg)
		}

		canAdd, err := CanAddMember(tx, &models.Team{ID: team.ID})
		if err != nil {
			return err
		}
		if !canAdd {
			return NewValidationError(attr, "Your Starter plan includes up to 2 team members. Upgrade to Pro Farm to invite more workers.")
		}

		expiresAt := date.Now(tx).UTC().Add(72 * time.Hour)
		if input.ExpiresAt != nil && !input.ExpiresAt.IsZero() {
			v := input.ExpiresAt.UTC()
			expiresAt = v
		}

		invitation := models.TeamInvitation{
			TeamID:    team.ID,
			Email:     emailPtr,
			Phone:     phonePtr,
			Role:      input.Role.String(),
			InvitedBy: inviter.ID,
			ExpiresAt: &expiresAt,
		}
		if err := model.Create(tx, &invitation); err != nil {
			return err
		}

		created = invitation
		return nil
	})
	if err != nil {
		return models.TeamInvitation{}, err
	}

	return created, nil
}
