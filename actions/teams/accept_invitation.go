package teams

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// AcceptTeamInvitation accepts invitation for user inside a transaction: creates membership
// if absent, syncs Spatie team role permissions, marks accepted_at, and switches current team.
func AcceptTeamInvitation(ctx context.Context, invitation *models.TeamInvitation, user *models.User) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		var team *models.Team
		if invitation.Team != nil {
			team = invitation.Team
		} else {
			found, err := model.Find[models.Team](tx, invitation.TeamID)
			if err != nil {
				return err
			}
			team = &found
			invitation.Team = team
		}

		if enums.TeamRole(invitation.Role) == enums.TeamRoleInvestor {
			plan, err := ResolveWorkspacePlan(tx, &models.Team{ID: team.ID})
			if err != nil {
				return err
			}
			if !plan.AllowsInvestorMode() {
				return NewValidationError("invitation", "Accepting an investor invitation requires the Investor / Pilot plan.")
			}
		}

		membership, _, err := model.FirstOrCreate[models.Membership](
			tx,
			db.Values{
				"team_id": team.ID,
				"user_id": user.ID,
			},
			db.Values{
				"role": invitation.Role,
			},
		)
		if err != nil {
			return err
		}

		role := enums.TeamRole(membership.Role)
		if err := SyncMembership(tx, user, team, role); err != nil {
			return err
		}

		now := date.Now(tx).UTC()
		if err := model.Update(tx, invitation, db.Values{"accepted_at": now}); err != nil {
			return err
		}
		invitation.AcceptedAt = &now

		_, err = SwitchTeam(tx, user, team)
		return err
	})
}
