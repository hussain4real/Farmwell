package investors

import (
	"context"
	"sort"
	"strconv"
	"strings"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/media"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/services"
	"app/support"
)

var investorPhotoMIMEs = []string{"image/jpeg", "image/png", "image/webp"}

// BuildInvestorsPageData mirrors BuildInvestorPageData::investors.
func BuildInvestorsPageData(ctx context.Context, team models.Team, user models.User) (map[string]any, error) {
	permissions, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}

	approvalSettings, err := ResolveApprovalSettings(ctx, team)
	if err != nil {
		return nil, err
	}

	investorMembers, err := model.Query[models.Membership]().
		With("user").
		WhereEq("team_id", team.ID).
		WhereEq("role", enums.TeamRoleInvestor.String()).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	investorUsers := make([]models.User, 0, len(investorMembers))
	for _, m := range investorMembers {
		if m.User != nil {
			investorUsers = append(investorUsers, *m.User)
		}
	}
	sort.Slice(investorUsers, func(i, j int) bool {
		return strings.ToLower(investorUsers[i].Name) < strings.ToLower(investorUsers[j].Name)
	})

	farms, err := model.Query[models.Farm]().
		With("production_cycles").
		WhereEq("team_id", team.ID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	categories, err := model.Query[models.ExpenseCategory]().
		WhereEq("team_id", team.ID).
		OrderBy("sort_order").OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	agreements, err := model.Query[models.InvestorAgreement]().
		With("investor", "farm", "production_cycle", "investor_comments").
		WhereEq("team_id", team.ID).
		OrderByDesc("created_at").OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	agreementIDs := make([]int64, len(agreements))
	agreementOwnerIDs := make([]string, len(agreements))
	for i, a := range agreements {
		agreementIDs[i] = a.ID
		agreementOwnerIDs[i] = strconv.FormatInt(a.ID, 10)
	}

	docsByAgreement, err := loadMediaByOwner(ctx, model.MorphName[models.InvestorAgreement](), models.InvestorAgreementDocumentsCollection, agreementOwnerIDs)
	if err != nil {
		return nil, err
	}

	pendingCounts := map[int64]int{}
	if len(agreementIDs) > 0 {
		reqs, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereIn("investor_agreement_id", agreementIDs).
			WhereIn("status", []string{
				enums.ApprovalRequestStatusPending.String(),
				enums.ApprovalRequestStatusClarificationRequested.String(),
			}).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range reqs {
			pendingCounts[r.InvestorAgreementID]++
		}
	}

	totalPendingApprovals, err := model.Query[models.ApprovalRequest]().
		WhereEq("team_id", team.ID).
		WhereIn("status", []string{
			enums.ApprovalRequestStatusPending.String(),
			enums.ApprovalRequestStatusClarificationRequested.String(),
		}).
		Count(ctx)
	if err != nil {
		return nil, err
	}

	userMap, err := loadCommentAuthors(ctx, agreements)
	if err != nil {
		return nil, err
	}

	committedByCurrencyMap := map[string]struct{ committed, funded int64 }{}
	activeCount := 0
	draftCount := 0
	questionCount := 0
	agreementPayloads := make([]map[string]any, 0, len(agreements))
	for _, a := range agreements {
		st := enums.InvestorAgreementStatus(a.Status)
		if st == enums.InvestorAgreementStatusActive {
			activeCount++
		} else if st == enums.InvestorAgreementStatusDraft {
			draftCount++
		}
		if st == enums.InvestorAgreementStatusActive || st == enums.InvestorAgreementStatusCompleted {
			totals := committedByCurrencyMap[a.Currency]
			totals.committed += a.AmountCommittedMinor
			totals.funded += a.AmountFundedMinor
			committedByCurrencyMap[a.Currency] = totals
		}
		questionCount += len(a.InvestorComments)

		payload := agreementPayload(team, a, docsByAgreement[strconv.FormatInt(a.ID, 10)], true)
		commentPayloads, err := buildCommentPayloads(ctx, team, a, a.InvestorComments, userMap)
		if err != nil {
			return nil, err
		}
		payload["comments"] = commentPayloads
		payload["pendingApprovalsCount"] = pendingCounts[a.ID]
		agreementPayloads = append(agreementPayloads, payload)
	}

	currencies := make([]string, 0, len(committedByCurrencyMap))
	for c := range committedByCurrencyMap {
		currencies = append(currencies, c)
	}
	sort.Strings(currencies)
	committedByCurrency := make([]map[string]any, 0, len(currencies))
	for _, c := range currencies {
		t := committedByCurrencyMap[c]
		committedByCurrency = append(committedByCurrency, map[string]any{
			"currency":  c,
			"committed": support.ToDecimal(t.committed),
			"funded":    support.ToDecimal(t.funded),
		})
	}

	invQuery := model.Query[models.TeamInvitation]().
		WhereEq("team_id", team.ID).
		WhereNull("accepted_at").
		WhereEq("role", enums.TeamRoleInvestor.String())
	if !permissions.CanCreateInvitation && !permissions.CanCancelInvitation {
		invQuery = invQuery.WhereNull("phone")
	}
	invitations, err := invQuery.OrderByDesc("created_at").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	svc := services.From(ctx)
	cfg := config.From(ctx)
	appURL := ""
	if cfg != nil {
		appURL = cfg.App.URL
	}
	var pilotHost, allowedNumber string
	var phoneLoginEnabled bool
	if svc != nil {
		pilotHost = svc.PhoneLogin.PilotHost
		allowedNumber = svc.PhoneLogin.AllowedNumber
		phoneLoginEnabled = svc.Infobip.Enabled()
	}

	pendingInvites := make([]map[string]any, 0, len(invitations))
	for _, inv := range invitations {
		var phoneURL *string
		if inv.Phone != nil && *inv.Phone != "" && pilotHost != "" {
			u := support.PilotInvitationURL(pilotHost, inv.Code, appURL)
			phoneURL = &u
		}
		pendingInvites = append(pendingInvites, map[string]any{
			"code":      inv.Code,
			"email":     inv.Email,
			"phone":     inv.Phone,
			"phoneUrl":  phoneURL,
			"createdAt": formatISO(&inv.CreatedAt),
		})
	}

	var callingCode *string
	if code, ok := support.PhoneCallingCodeForRecipient(allowedNumber); ok {
		callingCode = &code
	}
	var phoneCountries any
	if pilotHost != "" {
		phoneCountries = support.PilotPhoneCountries()
	}

	investorPayloads := make([]map[string]any, 0, len(investorUsers))
	for _, u := range investorUsers {
		investorPayloads = append(investorPayloads, map[string]any{
			"id":    u.ID,
			"name":  u.Name,
			"email": u.Email,
		})
	}

	farmPayloads := make([]map[string]any, 0, len(farms))
	for _, f := range farms {
		cycles := make([]map[string]any, 0, len(f.ProductionCycles))
		sortedCycles := append([]models.ProductionCycle(nil), f.ProductionCycles...)
		sort.Slice(sortedCycles, func(i, j int) bool {
			return sortedCycles[i].ID > sortedCycles[j].ID
		})
		for _, c := range sortedCycles {
			cycles = append(cycles, map[string]any{
				"id":   c.ID,
				"name": c.Name,
			})
		}
		farmPayloads = append(farmPayloads, map[string]any{
			"id":               f.ID,
			"name":             f.Name,
			"farmType":         f.FarmType,
			"productionCycles": cycles,
		})
	}

	categoryPayloads := make([]map[string]any, 0, len(categories))
	for _, c := range categories {
		categoryPayloads = append(categoryPayloads, map[string]any{
			"id":                       c.ID,
			"name":                     c.Name,
			"slug":                     c.Slug,
			"requiresInvestorApproval": c.RequiresInvestorApproval,
		})
	}

	return map[string]any{
		"permissions":      permissions,
		"approvalSettings": approvalSettings,
		"investors":        investorPayloads,
		"farms":            farmPayloads,
		"categories":       categoryPayloads,
		"agreements":       agreementPayloads,
		"summary": map[string]any{
			"investorCount":        len(investorUsers),
			"activeAgreementCount": activeCount,
			"draftAgreementCount":  draftCount,
			"pendingApprovalCount": totalPendingApprovals,
			"questionCount":        questionCount,
			"committedByCurrency":  committedByCurrency,
		},
		"inviteContext": map[string]any{
			"availableRoles":             enums.TeamRoleAssignable(),
			"callingCode":                callingCode,
			"phoneCountries":             phoneCountries,
			"phoneLoginEnabled":          phoneLoginEnabled,
			"pendingInvestorInvitations": pendingInvites,
		},
		"options": investorOptions(),
	}, nil
}

// BuildApprovalsPageData mirrors BuildInvestorPageData::approvals.
func BuildApprovalsPageData(ctx context.Context, team models.Team, user models.User) (map[string]any, error) {
	permissions, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}

	requests, err := model.Query[models.ApprovalRequest]().
		With("investor_agreement.investor", "investor_agreement.farm", "clarification_replies.author").
		WhereEq("team_id", team.ID).
		OrderByDesc("created_at").OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	counts := map[string]int{
		"total":                  len(requests),
		"pending":                0,
		"clarificationRequested": 0,
		"approved":               0,
		"rejected":               0,
	}
	payloads := make([]map[string]any, 0, len(requests))
	for _, req := range requests {
		switch enums.ApprovalRequestStatus(req.Status) {
		case enums.ApprovalRequestStatusPending:
			counts["pending"]++
		case enums.ApprovalRequestStatusClarificationRequested:
			counts["clarificationRequested"]++
		case enums.ApprovalRequestStatusApproved:
			counts["approved"]++
		case enums.ApprovalRequestStatusRejected:
			counts["rejected"]++
		}
		p, err := approvalRequestPayload(ctx, team, req, &user)
		if err != nil {
			return nil, err
		}
		payloads = append(payloads, p)
	}

	return map[string]any{
		"permissions":      permissions,
		"approvalRequests": payloads,
		"counts":           counts,
		"options":          investorOptions(),
	}, nil
}

// BuildPortalPageData mirrors BuildInvestorPageData::portal.
func BuildPortalPageData(ctx context.Context, team models.Team, user models.User) (map[string]any, error) {
	permissions, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}

	agreements, err := model.Query[models.InvestorAgreement]().
		With("investor", "farm", "production_cycle", "approval_requests.clarification_replies.author", "investor_comments.author").
		WhereEq("team_id", team.ID).
		WhereEq("investor_id", user.ID).
		WhereIn("status", []string{
			enums.InvestorAgreementStatusActive.String(),
			enums.InvestorAgreementStatusCompleted.String(),
		}).
		OrderByDesc("created_at").OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	agreementOwnerIDs := make([]string, len(agreements))
	for i, a := range agreements {
		agreementOwnerIDs[i] = strconv.FormatInt(a.ID, 10)
	}
	docsByAgreement, err := loadMediaByOwner(ctx, model.MorphName[models.InvestorAgreement](), models.InvestorAgreementDocumentsCollection, agreementOwnerIDs)
	if err != nil {
		return nil, err
	}

	payloads := make([]map[string]any, 0, len(agreements))
	for _, a := range agreements {
		item, err := buildPortalAgreementPayload(ctx, team, a, docsByAgreement[strconv.FormatInt(a.ID, 10)])
		if err != nil {
			return nil, err
		}
		payloads = append(payloads, item)
	}

	return map[string]any{
		"permissions": permissions,
		"agreements":  payloads,
		"options": map[string]any{
			"commentSubjectTypes": []map[string]string{
				{"value": "expense", "label": "Expense"},
				{"value": "funding_phase", "label": "Funding phase"},
				{"value": "activity", "label": "Activity"},
				{"value": "harvest", "label": "Harvest"},
				{"value": "sale", "label": "Sale"},
				{"value": "distribution", "label": "Distribution"},
			},
		},
	}, nil
}

func buildPortalAgreementPayload(ctx context.Context, team models.Team, agreement models.InvestorAgreement, docs []medialibrary.Media) (map[string]any, error) {
	approved := enums.InvestorVisibilityStatusApproved.String()

	phases, err := model.Query[models.FundingPhase]().
		With("production_cycle").
		WhereEq("team_id", team.ID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("investor_visibility_status", approved).
		OrderBy("expected_on").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	expenses, err := model.Query[models.Expense]().
		With("expense_category", "farm_activity").
		WhereEq("team_id", team.ID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("investor_visibility_status", approved).
		OrderByDesc("incurred_on").OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	transfers, err := model.Query[models.ExternalTransfer]().
		WhereEq("team_id", team.ID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("investor_visibility_status", approved).
		OrderByDesc("transferred_on").OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	harvests, err := model.Query[models.HarvestRecord]().
		With("commodity").
		WhereEq("team_id", team.ID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("investor_visibility_status", approved).
		OrderByDesc("harvested_on").OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	distributions, err := model.Query[models.DistributionRecord]().
		With("sale_record").
		WhereEq("team_id", team.ID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("investor_visibility_status", approved).
		OrderByDesc("calculated_at").OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	approvedSaleIDsFromDist := make([]int64, 0, len(distributions))
	for _, d := range distributions {
		approvedSaleIDsFromDist = append(approvedSaleIDsFromDist, d.SaleRecordID)
	}
	salesQuery := model.Query[models.SaleRecord]().
		With("commodity").
		WhereEq("team_id", team.ID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereGroup(func(q *model.Builder[models.SaleRecord]) *model.Builder[models.SaleRecord] {
			q = q.WhereEq("investor_visibility_status", approved)
			if len(approvedSaleIDsFromDist) > 0 {
				q = q.OrWhereGroup(func(inner *model.Builder[models.SaleRecord]) *model.Builder[models.SaleRecord] {
					return inner.WhereIn("id", approvedSaleIDsFromDist)
				})
			}
			return q
		}).
		OrderByDesc("sold_on").OrderByDesc("id")
	sales, err := salesQuery.Get(ctx)
	if err != nil {
		return nil, err
	}

	actQuery := model.Query[models.FarmActivity]().
		WhereEq("team_id", team.ID).
		WhereEq("farm_id", agreement.FarmID).
		OrderByDesc("activity_date").OrderByDesc("id")
	if agreement.ProductionCycleID != nil {
		actQuery = actQuery.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
	}
	allActivities, err := actQuery.Get(ctx)
	if err != nil {
		return nil, err
	}
	actOwnerIDs := make([]string, len(allActivities))
	for i, act := range allActivities {
		actOwnerIDs[i] = strconv.FormatInt(act.ID, 10)
	}
	actMedia, err := loadMediaByOwner(ctx, model.MorphName[models.FarmActivity](), models.FarmActivityEvidenceCollection, actOwnerIDs)
	if err != nil {
		return nil, err
	}
	sharedActivities := make([]models.FarmActivity, 0, 20)
	for _, act := range allActivities {
		hasVisiblePhoto := false
		for _, m := range actMedia[strconv.FormatInt(act.ID, 10)] {
			vis, _ := m.CustomProperty("visibility")
			visStr, _ := vis.(string)
			if visStr == media.VisibilityInvestorVisible && containsMIME(investorPhotoMIMEs, m.MIMEType) {
				hasVisiblePhoto = true
				break
			}
		}
		if act.InvestorSafeSummary != nil || hasVisiblePhoto {
			sharedActivities = append(sharedActivities, act)
			if len(sharedActivities) >= 20 {
				break
			}
		}
	}

	taskQuery := model.Query[models.FarmTask]().
		WhereEq("team_id", team.ID).
		WhereEq("farm_id", agreement.FarmID).
		WhereEq("investor_visible", true).
		OrderByDesc("due_on").
		Limit(20)
	if agreement.ProductionCycleID != nil {
		taskQuery = taskQuery.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
	}
	tasks, err := taskQuery.Get(ctx)
	if err != nil {
		return nil, err
	}

	planChanges, err := model.Query[models.ProductionPlanChange]().
		WhereEq("team_id", team.ID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("investor_visibility_status", approved).
		OrderByDesc("created_at").OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	var releasedMinor, spentMinor, saleNetMinor, capitalRecoveredMinor, investorShareMinor, farmShareMinor int64
	for _, p := range phases {
		if p.Currency == agreement.Currency {
			releasedMinor += p.ExternallyReleasedAmountMinor
		}
	}
	for _, e := range expenses {
		if e.Currency == agreement.Currency {
			spentMinor += e.AmountMinor
		}
	}
	for _, s := range sales {
		if s.Currency == agreement.Currency {
			saleNetMinor += s.NetAmountMinor
		}
	}
	for _, d := range distributions {
		if d.Currency == agreement.Currency {
			capitalRecoveredMinor += d.CapitalRecoveredMinor
			investorShareMinor += d.InvestorShareMinor
			farmShareMinor += d.FarmShareMinor
		}
	}
	unrecovered := max(int64(0), agreement.AmountFundedMinor-capitalRecoveredMinor)
	balance := max(int64(0), releasedMinor-spentMinor)

	var cycleSnapshot any
	if agreement.ProductionCycle != nil {
		snap, snapErr := BuildCycleSnapshot(ctx, *agreement.ProductionCycle)
		if snapErr != nil {
			return nil, snapErr
		}
		cycleSnapshot = snap
	}

	expOwnerIDs := make([]string, len(expenses))
	for i, e := range expenses {
		expOwnerIDs[i] = strconv.FormatInt(e.ID, 10)
	}
	expMedia, err := loadMediaByOwner(ctx, model.MorphName[models.Expense](), models.ExpenseReceiptsCollection, expOwnerIDs)
	if err != nil {
		return nil, err
	}

	transferOwnerIDs := make([]string, len(transfers))
	for i, t := range transfers {
		transferOwnerIDs[i] = strconv.FormatInt(t.ID, 10)
	}
	transferMedia, err := loadMediaByOwner(ctx, model.MorphName[models.ExternalTransfer](), models.ExternalTransferProofCollection, transferOwnerIDs)
	if err != nil {
		return nil, err
	}

	harvestOwnerIDs := make([]string, len(harvests))
	for i, h := range harvests {
		harvestOwnerIDs[i] = strconv.FormatInt(h.ID, 10)
	}
	harvestMedia, err := loadMediaByOwner(ctx, model.MorphName[models.HarvestRecord](), models.HarvestRecordEvidenceCollection, harvestOwnerIDs)
	if err != nil {
		return nil, err
	}

	saleOwnerIDs := make([]string, len(sales))
	for i, s := range sales {
		saleOwnerIDs[i] = strconv.FormatInt(s.ID, 10)
	}
	saleMedia, err := loadMediaByOwner(ctx, model.MorphName[models.SaleRecord](), models.SaleRecordEvidenceCollection, saleOwnerIDs)
	if err != nil {
		return nil, err
	}

	expensePayloads := make([]map[string]any, 0, len(expenses))
	for _, e := range expenses {
		catName := ""
		if e.ExpenseCategory != nil {
			catName = e.ExpenseCategory.Name
		}
		desc := e.Description
		if e.FarmActivity != nil && e.FarmActivity.InvestorSafeSummary != nil && *e.FarmActivity.InvestorSafeSummary != "" {
			desc = *e.FarmActivity.InvestorSafeSummary
		}
		expensePayloads = append(expensePayloads, map[string]any{
			"id":           e.ID,
			"incurredOn":   e.IncurredOn.String(),
			"categoryName": catName,
			"description":  desc,
			"amount":       support.ToDecimal(e.AmountMinor),
			"currency":     e.Currency,
			"status":       e.Status,
			"receipts":     mediaPayloads(team, expMedia[strconv.FormatInt(e.ID, 10)]),
		})
	}

	transferPayloads := make([]map[string]any, 0, len(transfers))
	for _, t := range transfers {
		transferPayloads = append(transferPayloads, map[string]any{
			"id":            t.ID,
			"direction":     t.Direction,
			"transferType":  t.TransferType,
			"status":        t.Status,
			"amount":        support.ToDecimal(t.AmountMinor),
			"currency":      t.Currency,
			"transferredOn": t.TransferredOn.String(),
			"proof":         mediaPayloads(team, transferMedia[strconv.FormatInt(t.ID, 10)]),
		})
	}

	harvestPayloads := make([]map[string]any, 0, len(harvests))
	for _, h := range harvests {
		commName := ""
		if h.Commodity != nil {
			commName = h.Commodity.Name
		}
		harvestPayloads = append(harvestPayloads, map[string]any{
			"id":            h.ID,
			"harvestedOn":   h.HarvestedOn.String(),
			"commodityName": commName,
			"stage":         h.Stage,
			"stageLabel":    enums.HarvestStage(h.Stage).Label(),
			"quantity":      h.Quantity.String(),
			"quantityUnit":  h.QuantityUnit,
			"qualityNotes":  h.QualityNotes,
			"status":        h.Status,
			"statusLabel":   enums.HarvestRecordStatus(h.Status).Label(),
			"evidence":      mediaPayloads(team, harvestMedia[strconv.FormatInt(h.ID, 10)]),
		})
	}

	salePayloads := make([]map[string]any, 0, len(sales))
	for _, s := range sales {
		commName := ""
		if s.Commodity != nil {
			commName = s.Commodity.Name
		}
		salePayloads = append(salePayloads, map[string]any{
			"id":                 s.ID,
			"soldOn":             s.SoldOn.String(),
			"buyerName":          s.BuyerName,
			"commodityName":      commName,
			"quantity":           s.Quantity.String(),
			"quantityUnit":       s.QuantityUnit,
			"grossAmount":        support.ToDecimal(s.GrossAmountMinor),
			"deductionAmount":    support.ToDecimal(s.DeductionAmountMinor),
			"netAmount":          support.ToDecimal(s.NetAmountMinor),
			"currency":           s.Currency,
			"paymentStatus":      s.PaymentStatus,
			"paymentStatusLabel": enums.SalePaymentStatus(s.PaymentStatus).Label(),
			"evidence":           mediaPayloads(team, saleMedia[strconv.FormatInt(s.ID, 10)]),
		})
	}

	distPayloads := make([]map[string]any, 0, len(distributions))
	for _, d := range distributions {
		buyer := ""
		if d.SaleRecord != nil {
			buyer = d.SaleRecord.BuyerName
		}
		distPayloads = append(distPayloads, map[string]any{
			"id":                 d.ID,
			"saleRecordId":       d.SaleRecordID,
			"buyerName":          buyer,
			"saleNetAmount":      support.ToDecimal(d.SaleNetAmountMinor),
			"capitalRecovered":   support.ToDecimal(d.CapitalRecoveredMinor),
			"unrecoveredCapital": support.ToDecimal(d.UnrecoveredCapitalMinor),
			"netProfit":          support.ToDecimal(d.NetProfitMinor),
			"investorShare":      support.ToDecimal(d.InvestorShareMinor),
			"farmShare":          support.ToDecimal(d.FarmShareMinor),
			"currency":           d.Currency,
			"status":             d.Status,
			"statusLabel":        enums.DistributionStatus(d.Status).Label(),
			"calculatedAt":       formatISO(&d.CalculatedAt),
		})
	}

	activityPayloads := make([]map[string]any, 0, len(sharedActivities))
	for _, act := range sharedActivities {
		title := act.ActivityType
		if act.InvestorSafeSummary == nil {
			title = "Shared field photos"
		}
		ev := make([]map[string]any, 0)
		for _, m := range actMedia[strconv.FormatInt(act.ID, 10)] {
			if !act.SharesEvidenceWithInvestors(m) {
				continue
			}
			base := media.MediaPayload(m, middleware.TeamPath(team.Slug, "investor-evidence/"+strconv.FormatInt(m.ID, 10)))
			if containsMIME(investorPhotoMIMEs, m.MIMEType) {
				base["thumbnailUrl"] = middleware.TeamPath(team.Slug, "investor-evidence/"+strconv.FormatInt(m.ID, 10)) + "?thumb=1"
				base["previewUrl"] = middleware.TeamPath(team.Slug, "investor-evidence/"+strconv.FormatInt(m.ID, 10)) + "?preview=1"
			} else {
				base["thumbnailUrl"] = nil
				base["previewUrl"] = nil
			}
			ev = append(ev, base)
		}
		activityPayloads = append(activityPayloads, map[string]any{
			"id":           act.ID,
			"activityDate": act.ActivityDate.String(),
			"activityType": title,
			"summary":      act.InvestorSafeSummary,
			"status":       act.Status,
			"evidence":     ev,
			"agreementId":  agreement.ID,
		})
	}

	taskPayloads := make([]map[string]any, 0, len(tasks))
	for _, t := range tasks {
		dueOn := t.DueOn.String()
		taskPayloads = append(taskPayloads, map[string]any{
			"id":           t.ID,
			"title":        t.Title,
			"activityType": t.ActivityType,
			"status":       t.Status,
			"dueOn":        &dueOn,
			"nextActivity": t.Description,
		})
	}

	planChangePayloads := make([]map[string]any, 0, len(planChanges))
	for _, pc := range planChanges {
		planChangePayloads = append(planChangePayloads, map[string]any{
			"id":         pc.ID,
			"changeType": pc.ChangeType,
			"reason":     pc.Reason,
			"impact":     pc.Impact,
			"summary":    pc.InvestorSafeSummary,
			"createdAt":  formatISO(&pc.CreatedAt),
		})
	}

	aiSummaries, err := loadPublishedAiSummaries(ctx, agreement)
	if err != nil {
		return nil, err
	}

	timeline, err := buildFundingTimeline(ctx, team, agreement, phases, expenses, expMedia)
	if err != nil {
		return nil, err
	}

	sortedReqs := append([]models.ApprovalRequest(nil), agreement.ApprovalRequests...)
	sort.Slice(sortedReqs, func(i, j int) bool {
		if !sortedReqs[i].CreatedAt.Equal(sortedReqs[j].CreatedAt) {
			return sortedReqs[i].CreatedAt.After(sortedReqs[j].CreatedAt)
		}
		return sortedReqs[i].ID > sortedReqs[j].ID
	})
	reqPayloads := make([]map[string]any, 0, len(sortedReqs))
	for _, req := range sortedReqs {
		req.InvestorAgreement = &agreement
		p, err := approvalRequestPayload(ctx, team, req, nil)
		if err != nil {
			return nil, err
		}
		reqPayloads = append(reqPayloads, p)
	}

	commentPayloads, err := buildCommentPayloads(ctx, team, agreement, agreement.InvestorComments, nil)
	if err != nil {
		return nil, err
	}

	out := agreementPayload(team, agreement, docs, false)
	out["summary"] = map[string]any{
		"releasedMinor":           releasedMinor,
		"spentMinor":              spentMinor,
		"balanceMinor":            balance,
		"saleNetMinor":            saleNetMinor,
		"capitalRecoveredMinor":   capitalRecoveredMinor,
		"unrecoveredCapitalMinor": unrecovered,
		"investorShareMinor":      investorShareMinor,
		"farmShareMinor":          farmShareMinor,
		"released":                support.ToDecimal(releasedMinor),
		"spent":                   support.ToDecimal(spentMinor),
		"balance":                 support.ToDecimal(balance),
		"saleNet":                 support.ToDecimal(saleNetMinor),
		"capitalRecovered":        support.ToDecimal(capitalRecoveredMinor),
		"unrecoveredCapital":      support.ToDecimal(unrecovered),
		"investorShare":           support.ToDecimal(investorShareMinor),
		"farmShare":               support.ToDecimal(farmShareMinor),
	}
	out["cycleSnapshot"] = cycleSnapshot
	out["fundingTimeline"] = timeline
	out["expenses"] = expensePayloads
	out["externalTransfers"] = transferPayloads
	out["harvestRecords"] = harvestPayloads
	out["saleRecords"] = salePayloads
	out["distributionRecords"] = distPayloads
	out["aiSummaries"] = aiSummaries
	out["activities"] = activityPayloads
	out["tasks"] = taskPayloads
	out["planChanges"] = planChangePayloads
	out["approvalRequests"] = reqPayloads
	out["comments"] = commentPayloads
	return out, nil
}

// BuildPortfolioPageData mirrors BuildInvestorPageData::portfolio (for cross-workspace GET /my-investments).
func BuildPortfolioPageData(ctx context.Context, user models.User) (map[string]any, error) {
	memberships, err := model.Query[models.Membership]().
		With("team").
		WhereEq("user_id", user.ID).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	memberTeams := make(map[int64]models.Team, len(memberships))
	investorTeams := make([]models.Team, 0)
	teamIDs := make([]int64, 0, len(memberships))
	for _, m := range memberships {
		if m.Team == nil || m.Team.DeletedAt != nil {
			continue
		}
		memberTeams[m.Team.ID] = *m.Team
		teamIDs = append(teamIDs, m.Team.ID)
		if m.Role == enums.TeamRoleInvestor.String() {
			investorTeams = append(investorTeams, *m.Team)
		}
	}

	var agreements []models.InvestorAgreement
	if len(teamIDs) > 0 {
		raw, err := model.Query[models.InvestorAgreement]().
			With("team", "farm", "production_cycle", "approval_requests").
			WhereEq("investor_id", user.ID).
			WhereIn("team_id", teamIDs).
			WhereIn("status", []string{
				enums.InvestorAgreementStatusActive.String(),
				enums.InvestorAgreementStatusCompleted.String(),
			}).
			OrderByDesc("id").
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, a := range raw {
			if a.Team == nil || a.Team.DeletedAt != nil || a.Farm == nil || a.Farm.TeamID != a.TeamID {
				continue
			}
			canView, err := policies.HasTeamPermission(ctx, &user, a.Team, enums.TeamPermissionViewInvestorPortal)
			if err != nil {
				return nil, err
			}
			if canView {
				agreements = append(agreements, a)
			}
		}
	}

	agreementIDs := make([]int64, len(agreements))
	agreementTeamSet := make(map[int64]bool, len(agreements))
	for i, a := range agreements {
		agreementIDs[i] = a.ID
		agreementTeamSet[a.TeamID] = true
	}

	releasedByKey, spentByKey, recoveredByKey, shareByKey, err := portfolioFinancialMaps(ctx, agreementIDs)
	if err != nil {
		return nil, err
	}

	type currTotals struct {
		committed, funded, released, spent, recovered, share int64
	}
	totalsByCurr := map[string]*currTotals{}
	activeCount := 0
	attention := make([]map[string]any, 0)

	for _, a := range agreements {
		if a.Status == enums.InvestorAgreementStatusActive.String() {
			activeCount++
		}
		t := totalsByCurr[a.Currency]
		if t == nil {
			t = &currTotals{}
			totalsByCurr[a.Currency] = t
		}
		key := strconv.FormatInt(a.ID, 10) + ":" + a.Currency
		t.committed += a.AmountCommittedMinor
		t.funded += a.AmountFundedMinor
		t.released += releasedByKey[key]
		t.spent += spentByKey[key]
		t.recovered += recoveredByKey[key]
		t.share += shareByKey[key]

		for _, req := range a.ApprovalRequests {
			if req.Status != enums.ApprovalRequestStatusPending.String() || req.TeamID != a.TeamID {
				continue
			}
			if req.FarmID != nil && *req.FarmID != a.FarmID {
				continue
			}
			attention = append(attention, map[string]any{
				"requestId":      req.ID,
				"agreementId":    a.ID,
				"agreementTitle": a.Title,
				"farmName":       a.Farm.Name,
				"teamSlug":       a.Team.Slug,
				"label":          enums.ApprovalRequestType(req.RequestType).Label(),
				"amount":         support.ToDecimal(req.RequestedAmountMinor),
				"currency":       req.Currency,
				"requestedAt":    formatISO(&req.RequestedAt),
			})
		}
	}

	sort.Slice(attention, func(i, j int) bool {
		ri, _ := attention[i]["requestedAt"].(*string)
		rj, _ := attention[j]["requestedAt"].(*string)
		si, sj := "", ""
		if ri != nil {
			si = *ri
		}
		if rj != nil {
			sj = *rj
		}
		if si != sj {
			return si < sj
		}
		return attention[i]["requestId"].(int64) < attention[j]["requestId"].(int64)
	})

	type farmBucket struct {
		farm       models.Farm
		teamSlug   string
		agreements []models.InvestorAgreement
	}
	farmBuckets := map[int64]*farmBucket{}
	for _, a := range agreements {
		b := farmBuckets[a.FarmID]
		if b == nil {
			b = &farmBucket{farm: *a.Farm, teamSlug: a.Team.Slug}
			farmBuckets[a.FarmID] = b
		}
		b.agreements = append(b.agreements, a)
	}
	bucketList := make([]*farmBucket, 0, len(farmBuckets))
	for _, b := range farmBuckets {
		bucketList = append(bucketList, b)
	}
	sort.Slice(bucketList, func(i, j int) bool {
		return strings.ToLower(bucketList[i].farm.Name) < strings.ToLower(bucketList[j].farm.Name)
	})

	farmPayloads := make([]map[string]any, 0, len(bucketList))
	for _, b := range bucketList {
		agrItems := make([]map[string]any, 0, len(b.agreements))
		for _, a := range b.agreements {
			key := strconv.FormatInt(a.ID, 10) + ":" + a.Currency
			var fundingPct *int
			if a.AmountCommittedMinor > 0 {
				p := int((float64(a.AmountFundedMinor)/float64(a.AmountCommittedMinor))*100 + 0.5)
				fundingPct = &p
			}
			var cycleName *string
			var cyclePct *int
			if a.ProductionCycle != nil {
				cn := a.ProductionCycle.Name
				cycleName = &cn
				p := CalculateProgressPercent(ctx, *a.ProductionCycle, nil, nil)
				cyclePct = &p
			}
			pendingCount := 0
			for _, req := range a.ApprovalRequests {
				if req.Status == enums.ApprovalRequestStatusPending.String() && req.TeamID == a.TeamID && (req.FarmID == nil || *req.FarmID == a.FarmID) {
					pendingCount++
				}
			}
			latestAct, err := latestSharedActivity(ctx, a)
			if err != nil {
				return nil, err
			}
			var latestActivity any
			if latestAct != nil {
				latestActivity = latestAct
			}
			agrItems = append(agrItems, map[string]any{
				"id":                   a.ID,
				"title":                a.Title,
				"status":               a.Status,
				"statusLabel":          enums.InvestorAgreementStatus(a.Status).Label(),
				"currency":             a.Currency,
				"committed":            support.ToDecimal(a.AmountCommittedMinor),
				"funded":               support.ToDecimal(a.AmountFundedMinor),
				"fundingPercent":       fundingPct,
				"released":             support.ToDecimal(releasedByKey[key]),
				"spent":                support.ToDecimal(spentByKey[key]),
				"capitalRecovered":     support.ToDecimal(recoveredByKey[key]),
				"investorShare":        support.ToDecimal(shareByKey[key]),
				"productionCycleName":  cycleName,
				"cycleProgressPercent": cyclePct,
				"pendingDecisionCount": pendingCount,
				"latestActivity":       latestActivity,
			})
		}
		farmPayloads = append(farmPayloads, map[string]any{
			"id":            b.farm.ID,
			"name":          b.farm.Name,
			"farmType":      b.farm.FarmType,
			"farmTypeLabel": enums.FarmType(b.farm.FarmType).Label(),
			"teamSlug":      b.teamSlug,
			"agreements":    agrItems,
		})
	}

	draftTeamIDs, err := db.Table("investor_agreements").
		WhereEq("investor_id", user.ID).
		WhereEq("status", enums.InvestorAgreementStatusDraft.String()).
		Pluck[int64](ctx, "team_id")
	if err != nil {
		return nil, err
	}
	draftSet := make(map[int64]bool, len(draftTeamIDs))
	for _, id := range draftTeamIDs {
		draftSet[id] = true
	}

	sort.Slice(investorTeams, func(i, j int) bool {
		return strings.ToLower(investorTeams[i].Name) < strings.ToLower(investorTeams[j].Name)
	})
	pendingWorkspaces := make([]map[string]any, 0)
	for _, t := range investorTeams {
		if agreementTeamSet[t.ID] {
			continue
		}
		tCopy := t
		canView, err := policies.HasTeamPermission(ctx, &user, &tCopy, enums.TeamPermissionViewInvestorPortal)
		if err != nil {
			return nil, err
		}
		if !canView {
			continue
		}
		farmCount, err := db.Table("farms").WhereEq("team_id", t.ID).Count(ctx)
		if err != nil {
			return nil, err
		}
		pendingWorkspaces = append(pendingWorkspaces, map[string]any{
			"id":                t.ID,
			"name":              t.Name,
			"slug":              t.Slug,
			"farmsCount":        farmCount,
			"hasDraftAgreement": draftSet[t.ID],
		})
	}

	currencies := make([]string, 0, len(totalsByCurr))
	for c := range totalsByCurr {
		currencies = append(currencies, c)
	}
	sort.Strings(currencies)
	totalsList := make([]map[string]any, 0, len(currencies))
	for _, c := range currencies {
		t := totalsByCurr[c]
		var pct *int
		if t.committed > 0 {
			p := int((float64(t.funded)/float64(t.committed))*100 + 0.5)
			pct = &p
		}
		totalsList = append(totalsList, map[string]any{
			"currency":         c,
			"committed":        support.ToDecimal(t.committed),
			"funded":           support.ToDecimal(t.funded),
			"fundingPercent":   pct,
			"released":         support.ToDecimal(t.released),
			"spent":            support.ToDecimal(t.spent),
			"capitalRecovered": support.ToDecimal(t.recovered),
			"investorShare":    support.ToDecimal(t.share),
			"totalReturned":    support.ToDecimal(t.recovered + t.share),
		})
	}

	return map[string]any{
		"farms":             farmPayloads,
		"pendingWorkspaces": pendingWorkspaces,
		"attention":         attention,
		"summary": map[string]any{
			"farmCount":            len(farmPayloads),
			"agreementCount":       len(agreements),
			"activeAgreementCount": activeCount,
			"pendingDecisionCount": len(attention),
			"totalsByCurrency":     totalsList,
		},
	}, nil
}

func portfolioFinancialMaps(ctx context.Context, agreementIDs []int64) (released, spent, recovered, share map[string]int64, err error) {
	released = map[string]int64{}
	spent = map[string]int64{}
	recovered = map[string]int64{}
	share = map[string]int64{}
	if len(agreementIDs) == 0 {
		return released, spent, recovered, share, nil
	}
	approved := enums.InvestorVisibilityStatusApproved.String()

	phases, err := model.Query[models.FundingPhase]().
		WhereIn("investor_agreement_id", agreementIDs).
		WhereEq("investor_visibility_status", approved).
		Get(ctx)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, p := range phases {
		if p.InvestorAgreementID != nil {
			released[strconv.FormatInt(*p.InvestorAgreementID, 10)+":"+p.Currency] += p.ExternallyReleasedAmountMinor
		}
	}

	expenses, err := model.Query[models.Expense]().
		WhereIn("investor_agreement_id", agreementIDs).
		WhereEq("investor_visibility_status", approved).
		Get(ctx)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, e := range expenses {
		if e.InvestorAgreementID != nil {
			spent[strconv.FormatInt(*e.InvestorAgreementID, 10)+":"+e.Currency] += e.AmountMinor
		}
	}

	dists, err := model.Query[models.DistributionRecord]().
		WhereIn("investor_agreement_id", agreementIDs).
		WhereEq("investor_visibility_status", approved).
		Get(ctx)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, d := range dists {
		key := strconv.FormatInt(d.InvestorAgreementID, 10) + ":" + d.Currency
		recovered[key] += d.CapitalRecoveredMinor
		share[key] += d.InvestorShareMinor
	}
	return released, spent, recovered, share, nil
}

func latestSharedActivity(ctx context.Context, a models.InvestorAgreement) (map[string]any, error) {
	q := model.Query[models.FarmActivity]().
		WhereEq("team_id", a.TeamID).
		WhereEq("farm_id", a.FarmID).
		OrderByDesc("activity_date").OrderByDesc("id")
	if a.ProductionCycleID != nil {
		q = q.WhereEq("production_cycle_id", *a.ProductionCycleID)
	}
	acts, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(acts) == 0 {
		return nil, nil
	}
	ownerIDs := make([]string, len(acts))
	for i, act := range acts {
		ownerIDs[i] = strconv.FormatInt(act.ID, 10)
	}
	mMap, err := loadMediaByOwner(ctx, model.MorphName[models.FarmActivity](), models.FarmActivityEvidenceCollection, ownerIDs)
	if err != nil {
		return nil, err
	}
	for _, act := range acts {
		if act.InvestorSafeSummary != nil {
			return map[string]any{"title": act.ActivityType, "date": act.ActivityDate.String()}, nil
		}
		for _, m := range mMap[strconv.FormatInt(act.ID, 10)] {
			vis, _ := m.CustomProperty("visibility")
			visStr, _ := vis.(string)
			if visStr == media.VisibilityInvestorVisible && containsMIME(investorPhotoMIMEs, m.MIMEType) {
				return map[string]any{"title": "Shared field photos", "date": act.ActivityDate.String()}, nil
			}
		}
	}
	return nil, nil
}

func buildFundingTimeline(
	ctx context.Context,
	team models.Team,
	agreement models.InvestorAgreement,
	sharedPhases []models.FundingPhase,
	sharedExpenses []models.Expense,
	expMedia map[string][]medialibrary.Media,
) ([]map[string]any, error) {
	phaseByID := make(map[int64]models.FundingPhase, len(sharedPhases))
	for _, p := range sharedPhases {
		phaseByID[p.ID] = p
	}
	requestByPhase := make(map[int64]models.ApprovalRequest)

	reqs := append([]models.ApprovalRequest(nil), agreement.ApprovalRequests...)
	sort.Slice(reqs, func(i, j int) bool { return reqs[i].ID < reqs[j].ID })
	for _, req := range reqs {
		if req.RequestType != enums.ApprovalRequestTypeFundingRelease.String() || req.TeamID != agreement.TeamID {
			continue
		}
		if req.SubjectType == nil || *req.SubjectType != model.MorphName[models.FundingPhase]() || req.SubjectID == nil {
			continue
		}
		p, err := model.Query[models.FundingPhase]().
			With("production_cycle").
			WhereEq("id", *req.SubjectID).
			WhereEq("team_id", agreement.TeamID).
			WhereEq("investor_agreement_id", agreement.ID).
			First(ctx)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return nil, err
		}
		if req.FarmID != nil && *req.FarmID != agreement.FarmID {
			continue
		}
		phaseByID[p.ID] = p
		requestByPhase[p.ID] = req
	}

	phaseOwnerIDs := make([]string, 0, len(phaseByID))
	for id := range phaseByID {
		phaseOwnerIDs = append(phaseOwnerIDs, strconv.FormatInt(id, 10))
	}
	phaseMedia, err := loadMediaByOwner(ctx, model.MorphName[models.FundingPhase](), models.FundingPhaseEvidenceCollection, phaseOwnerIDs)
	if err != nil {
		return nil, err
	}

	expensesByPhase := map[int64][]models.Expense{}
	for _, e := range sharedExpenses {
		if e.FundingPhaseID != nil && e.TeamID == agreement.TeamID && e.FarmID == agreement.FarmID {
			expensesByPhase[*e.FundingPhaseID] = append(expensesByPhase[*e.FundingPhaseID], e)
		}
	}
	for id := range expensesByPhase {
		list := expensesByPhase[id]
		sort.Slice(list, func(i, j int) bool { return list[i].IncurredOn.Before(list[j].IncurredOn) })
		expensesByPhase[id] = list
	}

	phaseList := make([]models.FundingPhase, 0, len(phaseByID))
	for _, p := range phaseByID {
		if p.TeamID == agreement.TeamID && p.FarmID == agreement.FarmID {
			phaseList = append(phaseList, p)
		}
	}
	sort.Slice(phaseList, func(i, j int) bool {
		di, dj := "", ""
		if phaseList[i].ExpectedOn != nil {
			di = phaseList[i].ExpectedOn.String()
		}
		if phaseList[j].ExpectedOn != nil {
			dj = phaseList[j].ExpectedOn.String()
		}
		if di != dj {
			return di < dj
		}
		return phaseList[i].ID < phaseList[j].ID
	})

	type cycleGroup struct {
		cycleID    *int64
		cycleName  *string
		season     *string
		milestones []map[string]any
	}
	groupOrder := make([]int64, 0)
	groups := map[int64]*cycleGroup{}
	for _, p := range phaseList {
		cycle := p.ProductionCycle
		if cycle == nil {
			cycle = agreement.ProductionCycle
		}
		if cycle != nil && (cycle.TeamID != agreement.TeamID || cycle.FarmID != agreement.FarmID) {
			continue
		}
		var cycleKey int64
		var cycleID *int64
		var cycleName, season *string
		if cycle != nil {
			cycleKey = cycle.ID
			id := cycle.ID
			cycleID = &id
			name := cycle.Name
			cycleName = &name
			season = cycle.Season
		}
		g := groups[cycleKey]
		if g == nil {
			g = &cycleGroup{cycleID: cycleID, cycleName: cycleName, season: season, milestones: []map[string]any{}}
			groups[cycleKey] = g
			groupOrder = append(groupOrder, cycleKey)
		}

		events := make([]map[string]any, 0)
		if req, hasReq := requestByPhase[p.ID]; hasReq {
			canDL := req.Status == enums.ApprovalRequestStatusPending.String() ||
				req.Status == enums.ApprovalRequestStatusApproved.String() ||
				req.Status == enums.ApprovalRequestStatusClarificationRequested.String()
			files := []map[string]any{}
			if canDL {
				files = mediaPayloads(team, phaseMedia[strconv.FormatInt(p.ID, 10)])
			}
			events = append(events, map[string]any{
				"id":       "request",
				"label":    "Funding requested",
				"detail":   nil,
				"date":     formatISO(&req.RequestedAt),
				"amount":   support.ToDecimal(req.RequestedAmountMinor),
				"currency": req.Currency,
				"files":    files,
			})
			label := enums.ApprovalRequestStatus(req.Status).Label()
			if req.Status == enums.ApprovalRequestStatusPending.String() {
				label = "Awaiting investor decision"
			}
			var decAmt *string
			if req.Status == enums.ApprovalRequestStatusApproved.String() && req.ApprovedAmountMinor != nil {
				s := support.ToDecimal(*req.ApprovedAmountMinor)
				decAmt = &s
			}
			events = append(events, map[string]any{
				"id":       "decision",
				"label":    label,
				"detail":   nil,
				"date":     formatISO(req.DecidedAt),
				"amount":   decAmt,
				"currency": req.Currency,
				"files":    []map[string]any{},
			})
		}

		if p.InvestorVisibilityStatus == enums.InvestorVisibilityStatusApproved.String() && p.ExternallyReleasedAmountMinor > 0 {
			var relDate *string
			if p.ReleasedOn != nil {
				s := p.ReleasedOn.String()
				relDate = &s
			}
			events = append(events, map[string]any{
				"id":       "release",
				"label":    "Release recorded",
				"detail":   nil,
				"date":     relDate,
				"amount":   support.ToDecimal(p.ExternallyReleasedAmountMinor),
				"currency": p.Currency,
				"files":    []map[string]any{},
			})
		}

		for _, exp := range expensesByPhase[p.ID] {
			detail := exp.Description
			if exp.FarmActivity != nil && exp.FarmActivity.InvestorSafeSummary != nil && *exp.FarmActivity.InvestorSafeSummary != "" {
				detail = *exp.FarmActivity.InvestorSafeSummary
			}
			events = append(events, map[string]any{
				"id":       "expense-" + strconv.FormatInt(exp.ID, 10),
				"label":    "Expense recorded",
				"detail":   detail,
				"date":     exp.IncurredOn.String(),
				"amount":   support.ToDecimal(exp.AmountMinor),
				"currency": exp.Currency,
				"files":    mediaPayloads(team, expMedia[strconv.FormatInt(exp.ID, 10)]),
			})
		}

		var expOn *string
		if p.ExpectedOn != nil {
			s := p.ExpectedOn.String()
			expOn = &s
		}
		g.milestones = append(g.milestones, map[string]any{
			"id":         p.ID,
			"name":       p.Name,
			"milestone":  p.Milestone,
			"expectedOn": expOn,
			"events":     events,
		})
	}

	out := make([]map[string]any, 0, len(groupOrder))
	for _, key := range groupOrder {
		g := groups[key]
		out = append(out, map[string]any{
			"cycleId":    g.cycleID,
			"cycleName":  g.cycleName,
			"season":     g.season,
			"milestones": g.milestones,
		})
	}
	return out, nil
}

func loadPublishedAiSummaries(ctx context.Context, agreement models.InvestorAgreement) ([]map[string]any, error) {
	summaries, err := model.Query[models.AiSummary]().
		WhereEq("team_id", agreement.TeamID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("type", "investor_progress").
		WhereEq("status", "published").
		WhereNotNull("final_text").
		WhereNotNull("published_at").
		OrderByDesc("published_at").OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0)
	for _, s := range summaries {
		current, err := IsSummaryCurrent(ctx, s, agreement)
		if err != nil {
			return nil, err
		}
		if !current {
			continue
		}
		text := ""
		if s.FinalText != nil {
			text = *s.FinalText
		}
		out = append(out, map[string]any{
			"id":          s.ID,
			"text":        text,
			"html":        support.RenderSummaryMarkdownString(text),
			"publishedAt": formatISO(s.PublishedAt),
		})
	}
	return out, nil
}

func approvalRequestPayload(ctx context.Context, team models.Team, req models.ApprovalRequest, requester *models.User) (map[string]any, error) {
	var (
		agreementTitle string
		farmName       string
		investorName   string
		phase          *models.FundingPhase
		expense        *models.Expense
		subjectLabel   = "General agreement"
		expenseDesc    *string
		milestone      *string
		expectedOn     *string
		milestoneEv    = []map[string]any{}
		editablePID    *int64
	)
	if req.InvestorAgreement != nil {
		agreementTitle = req.InvestorAgreement.Title
		if req.InvestorAgreement.Farm != nil {
			farmName = req.InvestorAgreement.Farm.Name
		}
		if req.InvestorAgreement.Investor != nil {
			investorName = req.InvestorAgreement.Investor.Name
		}
	}

	if req.SubjectType != nil && req.SubjectID != nil {
		switch *req.SubjectType {
		case model.MorphName[models.Expense]():
			e, err := model.Query[models.Expense]().With("expense_category").WhereEq("id", *req.SubjectID).First(ctx)
			if err == nil {
				expense = &e
				subjectLabel = "Expense"
				if e.ExpenseCategory != nil && e.ExpenseCategory.Name != "" {
					subjectLabel = e.ExpenseCategory.Name
				}
				if e.TeamID == req.TeamID && e.InvestorAgreementID != nil && *e.InvestorAgreementID == req.InvestorAgreementID {
					d := e.Description
					expenseDesc = &d
				}
			}
		case model.MorphName[models.FundingPhase]():
			p, err := model.Query[models.FundingPhase]().WhereEq("id", *req.SubjectID).First(ctx)
			if err == nil {
				phase = &p
				subjectLabel = p.Name
				if p.TeamID == req.TeamID && p.InvestorAgreementID != nil && *p.InvestorAgreementID == req.InvestorAgreementID {
					milestone = p.Milestone
					if p.ExpectedOn != nil {
						s := p.ExpectedOn.String()
						expectedOn = &s
					}
					mediaMap, _ := loadMediaByOwner(ctx, model.MorphName[models.FundingPhase](), models.FundingPhaseEvidenceCollection, []string{strconv.FormatInt(p.ID, 10)})
					milestoneEv = mediaPayloads(team, mediaMap[strconv.FormatInt(p.ID, 10)])
					if requester != nil && req.RequestType == enums.ApprovalRequestTypeFundingRelease.String() &&
						(req.Status == enums.ApprovalRequestStatusPending.String() || req.Status == enums.ApprovalRequestStatusClarificationRequested.String()) &&
						p.Status == enums.FundingPhaseStatusRequested.String() && p.ExternallyReleasedAmountMinor == 0 {
						canFin, _ := policies.HasTeamPermission(ctx, requester, &team, enums.TeamPermissionManageFinance)
						if canFin {
							pid := p.ID
							editablePID = &pid
						}
					}
				}
			}
		case model.MorphName[models.DistributionRecord]():
			d, err := model.Query[models.DistributionRecord]().With("sale_record").WhereEq("id", *req.SubjectID).First(ctx)
			if err == nil {
				buyer := ""
				if d.SaleRecord != nil {
					buyer = d.SaleRecord.BuyerName
				}
				subjectLabel = "Distribution for " + buyer
			}
		case model.MorphName[models.HarvestRecord]():
			h, err := model.Query[models.HarvestRecord]().With("commodity").WhereEq("id", *req.SubjectID).First(ctx)
			if err == nil {
				comm := ""
				if h.Commodity != nil {
					comm = h.Commodity.Name
				}
				subjectLabel = comm + " harvest"
			}
		case model.MorphName[models.SaleRecord]():
			s, err := model.Query[models.SaleRecord]().WhereEq("id", *req.SubjectID).First(ctx)
			if err == nil {
				subjectLabel = "Sale to " + s.BuyerName
			}
		case model.MorphName[models.ExternalTransfer]():
			t, err := model.Query[models.ExternalTransfer]().WhereEq("id", *req.SubjectID).First(ctx)
			if err == nil {
				subjectLabel = t.TransferType
			}
		case model.MorphName[models.ProductionPlanChange]():
			pc, err := model.Query[models.ProductionPlanChange]().WhereEq("id", *req.SubjectID).First(ctx)
			if err == nil {
				subjectLabel = enums.ProductionPlanChangeType(pc.ChangeType).Label()
			}
		default:
			subjectLabel = "Record"
		}
	}

	var approvedAmt *string
	if req.ApprovedAmountMinor != nil {
		s := support.ToDecimal(*req.ApprovedAmountMinor)
		approvedAmt = &s
	}

	canReply := false
	if requester != nil && req.Status == enums.ApprovalRequestStatusClarificationRequested.String() {
		canReply, _ = CanReplyToClarification(ctx, requester, &team)
	}

	replies := make([]map[string]any, 0)
	sortedReplies := append([]models.InvestorComment(nil), req.ClarificationReplies...)
	sort.Slice(sortedReplies, func(i, j int) bool { return sortedReplies[i].ID < sortedReplies[j].ID })
	for _, r := range sortedReplies {
		if r.TeamID != req.TeamID || r.InvestorAgreementID != req.InvestorAgreementID {
			continue
		}
		var authorName *string
		if r.Author != nil {
			n := r.Author.Name
			authorName = &n
		}
		replies = append(replies, map[string]any{
			"id":         r.ID,
			"authorName": authorName,
			"body":       r.Body,
			"createdAt":  formatISO(&r.CreatedAt),
		})
	}

	var aiRisk any
	if req.AIRiskAssessment != nil {
		aiRisk = req.AIRiskAssessment.V
	}

	return map[string]any{
		"id":                      req.ID,
		"investorAgreementId":     req.InvestorAgreementID,
		"agreementTitle":          agreementTitle,
		"farmName":                farmName,
		"investorName":            investorName,
		"requestType":             req.RequestType,
		"requestTypeLabel":        enums.ApprovalRequestType(req.RequestType).Label(),
		"triggerType":             req.TriggerType,
		"triggerTypeLabel":        enums.ApprovalTriggerType(req.TriggerType).Label(),
		"status":                  req.Status,
		"statusLabel":             enums.ApprovalRequestStatus(req.Status).Label(),
		"requestedAmount":         support.ToDecimal(req.RequestedAmountMinor),
		"approvedAmount":          approvedAmt,
		"currency":                req.Currency,
		"subjectLabel":            subjectLabel,
		"expenseDescription":      expenseDesc,
		"milestone":               milestone,
		"expectedOn":              expectedOn,
		"milestoneEvidence":       milestoneEv,
		"requesterComment":        req.RequesterComment,
		"decisionComment":         req.DecisionComment,
		"aiRiskAssessment":        aiRisk,
		"reviewToken":             ComputeReviewToken(req, phase, expense),
		"editableFundingPhaseId":  editablePID,
		"canReplyToClarification": canReply,
		"clarificationReplies":    replies,
		"requestedAt":             formatISO(&req.RequestedAt),
		"decidedAt":               formatISO(req.DecidedAt),
	}, nil
}

func agreementPayload(team models.Team, a models.InvestorAgreement, docs []medialibrary.Media, includeInternal bool) map[string]any {
	var investorName string
	var investorEmail *string
	if a.Investor != nil {
		investorName = a.Investor.Name
		investorEmail = a.Investor.Email
	}
	var farmName, farmType string
	if a.Farm != nil {
		farmName = a.Farm.Name
		farmType = a.Farm.FarmType
	}
	var cycleName *string
	if a.ProductionCycle != nil {
		n := a.ProductionCycle.Name
		cycleName = &n
	}
	var internalNotes *string
	if includeInternal {
		internalNotes = a.InternalNotes
	}
	var startsOn, endsOn *string
	if a.StartsOn != nil {
		s := a.StartsOn.String()
		startsOn = &s
	}
	if a.EndsOn != nil {
		s := a.EndsOn.String()
		endsOn = &s
	}

	return map[string]any{
		"id":                            a.ID,
		"title":                         a.Title,
		"investorId":                    a.InvestorID,
		"investorName":                  investorName,
		"investorEmail":                 investorEmail,
		"farmId":                        a.FarmID,
		"farmName":                      farmName,
		"farmType":                      farmType,
		"farmTypeLabel":                 enums.FarmType(farmType).Label(),
		"productionCycleId":             a.ProductionCycleID,
		"productionCycleName":           cycleName,
		"status":                        a.Status,
		"statusLabel":                   enums.InvestorAgreementStatus(a.Status).Label(),
		"currency":                      a.Currency,
		"amountCommittedMinor":          a.AmountCommittedMinor,
		"amountCommitted":               support.ToDecimal(a.AmountCommittedMinor),
		"amountFundedMinor":             a.AmountFundedMinor,
		"amountFunded":                  support.ToDecimal(a.AmountFundedMinor),
		"capitalRecoveryRule":           a.CapitalRecoveryRule,
		"capitalRecoveryRuleLabel":      enums.CapitalRecoveryRule(a.CapitalRecoveryRule).Label(),
		"investorProfitSharePercentage": a.InvestorProfitSharePercentage,
		"farmProfitSharePercentage":     a.FarmProfitSharePercentage,
		"fundingModel":                  a.FundingModel,
		"roleResponsibilities":          a.RoleResponsibilities,
		"publicNotes":                   a.PublicNotes,
		"internalNotes":                 internalNotes,
		"startsOn":                      startsOn,
		"endsOn":                        endsOn,
		"signedAt":                      formatISO(a.SignedAt),
		"documents":                     mediaPayloads(team, docs),
	}
}

func buildCommentPayloads(ctx context.Context, team models.Team, agreement models.InvestorAgreement, comments []models.InvestorComment, authorMap map[int64]models.User) ([]map[string]any, error) {
	sorted := append([]models.InvestorComment(nil), comments...)
	sort.Slice(sorted, func(i, j int) bool {
		if !sorted[i].CreatedAt.Equal(sorted[j].CreatedAt) {
			return sorted[i].CreatedAt.After(sorted[j].CreatedAt)
		}
		return sorted[i].ID > sorted[j].ID
	})

	out := make([]map[string]any, 0, len(sorted))
	for _, c := range sorted {
		authorName := ""
		if c.Author != nil {
			authorName = c.Author.Name
		} else if authorMap != nil {
			if u, ok := authorMap[c.AuthorID]; ok {
				authorName = u.Name
			}
		}
		out = append(out, map[string]any{
			"id":           c.ID,
			"authorId":     c.AuthorID,
			"authorName":   authorName,
			"isInvestor":   c.AuthorID == agreement.InvestorID,
			"body":         c.Body,
			"subjectLabel": resolveCommentSubjectLabel(ctx, c.SubjectType, c.SubjectID),
			"createdAt":    formatISO(&c.CreatedAt),
		})
	}
	return out, nil
}

func resolveCommentSubjectLabel(ctx context.Context, subjectType *string, subjectID *int64) string {
	if subjectType == nil || subjectID == nil {
		return "General agreement"
	}
	switch *subjectType {
	case model.MorphName[models.Expense]():
		e, err := model.Query[models.Expense]().With("expense_category").WhereEq("id", *subjectID).First(ctx)
		if err == nil && e.ExpenseCategory != nil {
			return e.ExpenseCategory.Name
		}
		return "Expense"
	case model.MorphName[models.FundingPhase]():
		p, err := model.Query[models.FundingPhase]().WhereEq("id", *subjectID).First(ctx)
		if err == nil {
			return p.Name
		}
	case model.MorphName[models.ExternalTransfer]():
		t, err := model.Query[models.ExternalTransfer]().WhereEq("id", *subjectID).First(ctx)
		if err == nil {
			return t.TransferType
		}
	case model.MorphName[models.FarmActivity]():
		a, err := model.Query[models.FarmActivity]().WhereEq("id", *subjectID).First(ctx)
		if err == nil {
			if a.InvestorSafeSummary == nil {
				return "Shared field photos"
			}
			return a.ActivityType
		}
	case model.MorphName[models.FarmTask]():
		t, err := model.Query[models.FarmTask]().WhereEq("id", *subjectID).First(ctx)
		if err == nil {
			return t.Title
		}
	case model.MorphName[models.ProductionPlanChange]():
		pc, err := model.Query[models.ProductionPlanChange]().WhereEq("id", *subjectID).First(ctx)
		if err == nil {
			return enums.ProductionPlanChangeType(pc.ChangeType).Label()
		}
	case model.MorphName[models.DistributionRecord]():
		d, err := model.Query[models.DistributionRecord]().With("sale_record").WhereEq("id", *subjectID).First(ctx)
		if err == nil {
			buyer := ""
			if d.SaleRecord != nil {
				buyer = d.SaleRecord.BuyerName
			}
			return "Distribution for " + buyer
		}
	case model.MorphName[models.SaleRecord]():
		s, err := model.Query[models.SaleRecord]().WhereEq("id", *subjectID).First(ctx)
		if err == nil {
			return "Sale to " + s.BuyerName
		}
	case model.MorphName[models.HarvestRecord]():
		h, err := model.Query[models.HarvestRecord]().With("commodity").WhereEq("id", *subjectID).First(ctx)
		if err == nil {
			comm := ""
			if h.Commodity != nil {
				comm = h.Commodity.Name
			}
			return comm + " harvest"
		}
	case model.MorphName[models.ApprovalRequest]():
		r, err := model.Query[models.ApprovalRequest]().WhereEq("id", *subjectID).First(ctx)
		if err == nil {
			return enums.ApprovalRequestType(r.RequestType).Label()
		}
	}
	return "Record"
}

func loadCommentAuthors(ctx context.Context, agreements []models.InvestorAgreement) (map[int64]models.User, error) {
	seen := map[int64]bool{}
	ids := make([]int64, 0)
	for _, a := range agreements {
		for _, c := range a.InvestorComments {
			if !seen[c.AuthorID] {
				seen[c.AuthorID] = true
				ids = append(ids, c.AuthorID)
			}
		}
	}
	out := make(map[int64]models.User, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	users, err := model.Query[models.User]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		out[u.ID] = u
	}
	return out, nil
}

func loadMediaByOwner(ctx context.Context, ownerType, collection string, ownerIDs []string) (map[string][]medialibrary.Media, error) {
	out := make(map[string][]medialibrary.Media, len(ownerIDs))
	if len(ownerIDs) == 0 {
		return out, nil
	}
	items, err := model.Query[medialibrary.Media]().
		WhereEq("owner_type", ownerType).
		WhereEq("collection_name", collection).
		WhereIn("owner_id", ownerIDs).
		OrderBy("order_column").OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		out[item.OwnerID] = append(out[item.OwnerID], item)
	}
	return out, nil
}

func mediaPayloads(team models.Team, items []medialibrary.Media) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, m := range items {
		url := middleware.TeamPath(team.Slug, "investor-evidence/"+strconv.FormatInt(m.ID, 10))
		out = append(out, media.MediaPayload(m, url))
	}
	return out
}

func containsMIME(list []string, target string) bool {
	lower := strings.ToLower(target)
	for _, m := range list {
		if m == lower {
			return true
		}
	}
	return false
}

func investorOptions() map[string]any {
	return map[string]any{
		"agreementStatuses":          enums.InvestorAgreementStatusOptions(),
		"capitalRecoveryRules":       enums.CapitalRecoveryRuleOptions(),
		"approvalRequestStatuses":    enums.ApprovalRequestStatusOptions(),
		"approvalRequestTypes":       enums.ApprovalRequestTypeOptions(),
		"approvalTriggerTypes":       enums.ApprovalTriggerTypeOptions(),
		"investorVisibilityStatuses": enums.InvestorVisibilityStatusOptions(),
	}
}
