package teams

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// ErrTeamHasPendingBillingSync indicates a workspace has active Paystack billing
// whose subscription code has not synced yet, so deletion is blocked until it can be canceled safely.
var ErrTeamHasPendingBillingSync = errors.New("cannot delete workspace while recurring Paystack subscription details are still syncing; try again shortly or cancel recurring billing first")

// UpdateTeam renames team inside a transaction with row locking and returns the refreshed team.
func UpdateTeam(ctx context.Context, team *models.Team, name string) (models.Team, error) {
	var updated models.Team

	err := db.Transaction(ctx, func(tx context.Context) error {
		locked, err := model.Query[models.Team]().
			WhereEq("id", team.ID).
			WhereNull("deleted_at").
			LockForUpdate().
			First(tx)
		if err != nil {
			return err
		}

		if err := model.Update(tx, &locked, db.Values{"name": name}); err != nil {
			return err
		}

		refreshed, err := model.Find[models.Team](tx, locked.ID)
		if err != nil {
			return err
		}
		updated = refreshed
		return nil
	})
	if err != nil {
		return models.Team{}, err
	}

	return updated, nil
}

// PrepareTeamSubscriptionForDeletionTx locks the workspace subscription, durably queues any
// remotely active Paystack subscription for disablement, cancels the local record, and resets
// the workspace plan to Starter. It fails closed with ErrTeamHasPendingBillingSync when Paystack
// billing metadata exists without a synced subscription code.
func PrepareTeamSubscriptionForDeletionTx(tx context.Context, team *models.Team, actor *models.User, now time.Time) (bool, error) {
	sub, err := model.Query[models.WorkspaceSubscription]().
		LockForUpdate().
		WhereEq("team_id", team.ID).
		First(tx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return false, nil
		}
		return false, err
	}

	var subCode, emailToken string
	if sub.PaystackSubscriptionCode != nil {
		subCode = strings.TrimSpace(*sub.PaystackSubscriptionCode)
	}
	if sub.PaystackEmailToken != nil {
		emailToken = strings.TrimSpace(*sub.PaystackEmailToken)
	}

	hasPaystackMeta := subCode != "" ||
		(sub.PaystackCustomerCode != nil && strings.TrimSpace(*sub.PaystackCustomerCode) != "") ||
		(sub.PaystackPlanCode != nil && strings.TrimSpace(*sub.PaystackPlanCode) != "") ||
		(sub.PaystackAuthorizationCode != nil && strings.TrimSpace(*sub.PaystackAuthorizationCode) != "")

	status := enums.SubscriptionStatus(sub.Status)
	var remotelyActive bool
	switch status {
	case enums.SubscriptionStatusActive, enums.SubscriptionStatusPastDue:
		remotelyActive = hasPaystackMeta
	case enums.SubscriptionStatusExpired:
		remotelyActive = sub.CanceledAt == nil && hasPaystackMeta
	case enums.SubscriptionStatusCanceled, enums.SubscriptionStatusNonRenewing:
		remotelyActive = false
	default:
		remotelyActive = subCode != ""
	}

	if remotelyActive {
		if subCode == "" {
			return false, ErrTeamHasPendingBillingSync
		}

		if _, err := db.Table("billing_subscription_cleanups").InsertOrIgnore(tx, db.Values{
			"team_id":                    team.ID,
			"paystack_subscription_code": subCode,
			"paystack_email_token":       emailToken,
			"attempts":                   0,
			"created_at":                 now,
			"updated_at":                 now,
		}); err != nil {
			return false, err
		}
		if emailToken != "" {
			if _, err := db.Table("billing_subscription_cleanups").
				Where("paystack_subscription_code", "=", subCode).
				Where("paystack_email_token", "=", "").
				WhereNull("completed_at").
				Update(tx, db.Values{
					"paystack_email_token": emailToken,
					"updated_at":           now,
				}); err != nil {
				return false, err
			}
		}

		if err := model.Update(tx, &sub, db.Values{
			"status":                     enums.SubscriptionStatusCanceled.String(),
			"canceled_at":                now,
			"paystack_subscription_code": nil,
			"paystack_email_token":       nil,
		}); err != nil {
			return false, err
		}
		if err := SetWorkspacePlan(tx, team, enums.WorkspacePlanStarter, actor); err != nil {
			return false, err
		}

		var actorID *int64
		if actor != nil {
			id := actor.ID
			actorID = &id
		}
		teamID := team.ID
		subjectType, subjectID := audit.SubjectRef("workspace_subscription", sub.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     actorID,
			Action:      "billing.subscription_canceled",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"status": enums.SubscriptionStatusCanceled.String(),
				"reason": "workspace_deleted",
			},
		}); err != nil {
			return false, err
		}
		return true, nil
	}

	if status != enums.SubscriptionStatusCanceled || sub.PaystackSubscriptionCode != nil || sub.PaystackEmailToken != nil {
		updates := db.Values{
			"status":                     enums.SubscriptionStatusCanceled.String(),
			"paystack_subscription_code": nil,
			"paystack_email_token":       nil,
		}
		if sub.CanceledAt == nil {
			updates["canceled_at"] = now
		}
		if err := model.Update(tx, &sub, updates); err != nil {
			return false, err
		}
		if err := SetWorkspacePlan(tx, team, enums.WorkspacePlanStarter, actor); err != nil {
			return false, err
		}
	}

	return false, nil
}

// DeleteTeam queues recurring billing cleanup, soft-deletes team, removes its invitations and memberships,
// and switches affected users (including actor) to their personal or fallback team.
func DeleteTeam(ctx context.Context, actor *models.User, team *models.Team) error {
	var fallback *models.Team
	var err error

	if IsCurrentTeam(actor, team) {
		fallback, err = FallbackTeam(ctx, actor, team.ID)
		if err != nil {
			return err
		}
	}

	if err := db.Transaction(ctx, func(tx context.Context) error {
		locked, err := model.Query[models.Team]().
			WhereEq("id", team.ID).
			LockForUpdate().
			First(tx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return nil
			}
			return err
		}
		if locked.DeletedAt != nil {
			return nil
		}

		now := date.Now(tx).UTC()
		if _, err := PrepareTeamSubscriptionForDeletionTx(tx, &locked, actor, now); err != nil {
			return err
		}

		affected, err := model.Query[models.User]().
			WhereEq("current_team_id", team.ID).
			WhereNe("id", actor.ID).
			Get(tx)
		if err != nil {
			return err
		}

		for i := range affected {
			if err := SwitchAfterLeaving(tx, &affected[i], team); err != nil {
				return err
			}
		}

		if _, err := db.Table("team_invitations").Where("team_id", "=", team.ID).Delete(tx); err != nil {
			return err
		}

		if _, err := db.Table("team_members").Where("team_id", "=", team.ID).Delete(tx); err != nil {
			return err
		}

		if err := model.Update(tx, &locked, db.Values{"deleted_at": now}); err != nil {
			return err
		}
		team.DeletedAt = &now
		return nil
	}); err != nil {
		return err
	}

	if fallback != nil {
		_, err = SwitchTeam(ctx, actor, fallback)
		return err
	}

	return nil
}

// CandidateTeamIDsWithoutOtherBillingAdmins returns active team IDs (sorted ascending) that user
// owns or administers where the team is a personal workspace owned by user or no other owner/admin remains.
func CandidateTeamIDsWithoutOtherBillingAdmins(ctx context.Context, user *models.User) ([]int64, error) {
	if user == nil {
		return nil, nil
	}

	memberships, err := sortedUserMemberships(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	candidates := make([]int64, 0, len(memberships))
	for _, m := range memberships {
		role := enums.TeamRole(m.Role)
		if role != enums.TeamRoleOwner && role != enums.TeamRoleAdmin {
			continue
		}

		team, err := model.Query[models.Team]().
			WhereEq("id", m.TeamID).
			WhereNull("deleted_at").
			First(ctx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				continue
			}
			return nil, err
		}
		if team.IsPersonal && role == enums.TeamRoleOwner {
			candidates = append(candidates, m.TeamID)
			continue
		}
		otherAdmins, err := otherBillingAdminCount(ctx, m.TeamID, user.ID)
		if err != nil {
			return nil, err
		}
		if otherAdmins == 0 {
			candidates = append(candidates, m.TeamID)
		}
	}

	return candidates, nil
}

// DeleteUserAccount atomically prepares recurring billing cleanup on any active team that would
// be left without another owner/admin (and on personal teams owned by user), soft-deletes owned
// personal teams after switching remaining members off them, and deletes user. It returns team
// IDs that received newly queued Paystack cleanups.
func DeleteUserAccount(ctx context.Context, user *models.User) ([]int64, error) {
	if user == nil {
		return nil, errors.New("teams: user is required")
	}

	var queuedTeamIDs []int64
	err := db.Transaction(ctx, func(tx context.Context) error {
		memberships, err := sortedUserMemberships(tx, user.ID)
		if err != nil {
			return err
		}

		now := date.Now(tx).UTC()
		for _, m := range memberships {
			lockedTeam, err := model.Query[models.Team]().
				WhereEq("id", m.TeamID).
				LockForUpdate().
				First(tx)
			if err != nil {
				if _, missing := errors.AsType[*db.NotFoundError](err); missing {
					continue
				}
				return err
			}
			if lockedTeam.DeletedAt != nil {
				continue
			}

			currentMembership, err := model.Query[models.Membership]().
				WhereEq("team_id", lockedTeam.ID).
				WhereEq("user_id", user.ID).
				First(tx)
			if err != nil {
				if _, missing := errors.AsType[*db.NotFoundError](err); missing {
					continue
				}
				return err
			}

			role := enums.TeamRole(currentMembership.Role)
			isOwner := role == enums.TeamRoleOwner
			isBillingAdmin := isOwner || role == enums.TeamRoleAdmin
			if !isBillingAdmin {
				continue
			}

			ownsPersonalTeam := lockedTeam.IsPersonal && isOwner
			shouldCancelBilling := ownsPersonalTeam
			if !shouldCancelBilling {
				otherAdmins, err := otherBillingAdminCount(tx, lockedTeam.ID, user.ID)
				if err != nil {
					return err
				}
				shouldCancelBilling = otherAdmins == 0
			}
			if !shouldCancelBilling {
				continue
			}

			queued, err := PrepareTeamSubscriptionForDeletionTx(tx, &lockedTeam, nil, now)
			if err != nil {
				return err
			}
			if queued {
				queuedTeamIDs = append(queuedTeamIDs, lockedTeam.ID)
			}

			if ownsPersonalTeam {
				affected, err := model.Query[models.User]().
					WhereEq("current_team_id", lockedTeam.ID).
					WhereNe("id", user.ID).
					Get(tx)
				if err != nil {
					return err
				}
				for i := range affected {
					if err := SwitchAfterLeaving(tx, &affected[i], &lockedTeam); err != nil {
						return err
					}
				}
				if _, err := db.Table("team_invitations").Where("team_id", "=", lockedTeam.ID).Delete(tx); err != nil {
					return err
				}
				if _, err := db.Table("team_members").Where("team_id", "=", lockedTeam.ID).Delete(tx); err != nil {
					return err
				}
				if err := model.Update(tx, &lockedTeam, db.Values{"deleted_at": now}); err != nil {
					return err
				}
			}
		}

		return model.Delete(tx, user)
	})
	if err != nil {
		return nil, err
	}

	return queuedTeamIDs, nil
}

func sortedUserMemberships(ctx context.Context, userID int64) ([]models.Membership, error) {
	memberships, err := model.Query[models.Membership]().
		WhereEq("user_id", userID).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	seen := make(map[int64]struct{}, len(memberships))
	out := make([]models.Membership, 0, len(memberships))
	for _, m := range memberships {
		if _, exists := seen[m.TeamID]; exists {
			continue
		}
		seen[m.TeamID] = struct{}{}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TeamID < out[j].TeamID })
	return out, nil
}

func otherBillingAdminCount(ctx context.Context, teamID, excludeUserID int64) (int, error) {
	return db.Table("team_members").
		Where("team_id", "=", teamID).
		Where("user_id", "!=", excludeUserID).
		WhereIn("role", []string{enums.TeamRoleOwner.String(), enums.TeamRoleAdmin.String()}).
		Count(ctx)
}
