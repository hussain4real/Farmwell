package enums

import "slices"

type PlatformRole string

const (
	PlatformRoleSuperAdmin PlatformRole = "super_admin"
)

var allPlatformRoles = []PlatformRole{
	PlatformRoleSuperAdmin,
}

func PlatformRoleValues() []PlatformRole {
	return cloneSlice(allPlatformRoles)
}

func PlatformRoleStringValues() []string {
	return stringValues(allPlatformRoles)
}

func PlatformRoleOptions() []Option {
	return buildOptions(allPlatformRoles, PlatformRole.Label)
}

func (r PlatformRole) String() string {
	return string(r)
}

func (r PlatformRole) Valid() bool {
	return r == PlatformRoleSuperAdmin
}

func (r PlatformRole) Label() string {
	if r == PlatformRoleSuperAdmin {
		return "Super Admin"
	}

	return ""
}

type TeamPermission string

const (
	TeamPermissionUpdateTeam                 TeamPermission = "team:update"
	TeamPermissionDeleteTeam                 TeamPermission = "team:delete"
	TeamPermissionAddMember                  TeamPermission = "member:add"
	TeamPermissionUpdateMember               TeamPermission = "member:update"
	TeamPermissionRemoveMember               TeamPermission = "member:remove"
	TeamPermissionCreateInvitation           TeamPermission = "invitation:create"
	TeamPermissionCancelInvitation           TeamPermission = "invitation:cancel"
	TeamPermissionManageSettings             TeamPermission = "settings:manage"
	TeamPermissionViewAuditEvents            TeamPermission = "audit-events:view"
	TeamPermissionViewFarmOperations         TeamPermission = "farm-operations:view"
	TeamPermissionManageFarmOperations       TeamPermission = "farm-operations:manage"
	TeamPermissionManageFieldWork            TeamPermission = "field-work:manage"
	TeamPermissionViewFinance                TeamPermission = "finance:view"
	TeamPermissionManageFinance              TeamPermission = "finance:manage"
	TeamPermissionViewInvestorPortal         TeamPermission = "investor-portal:view"
	TeamPermissionViewInvestorAgreements     TeamPermission = "investor-agreements:view"
	TeamPermissionManageInvestorAgreements   TeamPermission = "investor-agreements:manage"
	TeamPermissionViewApprovalRequests       TeamPermission = "approval-requests:view"
	TeamPermissionManageApprovalRequests     TeamPermission = "approval-requests:manage"
)

var allTeamPermissions = []TeamPermission{
	TeamPermissionUpdateTeam,
	TeamPermissionDeleteTeam,
	TeamPermissionAddMember,
	TeamPermissionUpdateMember,
	TeamPermissionRemoveMember,
	TeamPermissionCreateInvitation,
	TeamPermissionCancelInvitation,
	TeamPermissionManageSettings,
	TeamPermissionViewAuditEvents,
	TeamPermissionViewFarmOperations,
	TeamPermissionManageFarmOperations,
	TeamPermissionManageFieldWork,
	TeamPermissionViewFinance,
	TeamPermissionManageFinance,
	TeamPermissionViewInvestorPortal,
	TeamPermissionViewInvestorAgreements,
	TeamPermissionManageInvestorAgreements,
	TeamPermissionViewApprovalRequests,
	TeamPermissionManageApprovalRequests,
}

func TeamPermissionValues() []TeamPermission {
	return cloneSlice(allTeamPermissions)
}

func TeamPermissionStringValues() []string {
	return stringValues(allTeamPermissions)
}

func TeamPermissionOptions() []Option {
	return buildOptions(allTeamPermissions, TeamPermission.Label)
}

func (p TeamPermission) String() string {
	return string(p)
}

func (p TeamPermission) Valid() bool {
	return slices.Contains(allTeamPermissions, p)
}

func (p TeamPermission) Label() string {
	switch p {
	case TeamPermissionUpdateTeam:
		return "Update team"
	case TeamPermissionDeleteTeam:
		return "Delete team"
	case TeamPermissionAddMember:
		return "Add member"
	case TeamPermissionUpdateMember:
		return "Update member"
	case TeamPermissionRemoveMember:
		return "Remove member"
	case TeamPermissionCreateInvitation:
		return "Create invitation"
	case TeamPermissionCancelInvitation:
		return "Cancel invitation"
	case TeamPermissionManageSettings:
		return "Manage settings"
	case TeamPermissionViewAuditEvents:
		return "View audit events"
	case TeamPermissionViewFarmOperations:
		return "View farm operations"
	case TeamPermissionManageFarmOperations:
		return "Manage farm operations"
	case TeamPermissionManageFieldWork:
		return "Manage field work"
	case TeamPermissionViewFinance:
		return "View finance"
	case TeamPermissionManageFinance:
		return "Manage finance"
	case TeamPermissionViewInvestorPortal:
		return "View investor portal"
	case TeamPermissionViewInvestorAgreements:
		return "View investor agreements"
	case TeamPermissionManageInvestorAgreements:
		return "Manage investor agreements"
	case TeamPermissionViewApprovalRequests:
		return "View approval requests"
	case TeamPermissionManageApprovalRequests:
		return "Manage approval requests"
	default:
		return ""
	}
}

type TeamRole string

const (
	TeamRoleOwner    TeamRole = "owner"
	TeamRoleAdmin    TeamRole = "admin"
	TeamRoleMember   TeamRole = "member"
	TeamRoleOperator TeamRole = "operator"
	TeamRoleInvestor TeamRole = "investor"
)

var allTeamRoles = []TeamRole{
	TeamRoleOwner,
	TeamRoleAdmin,
	TeamRoleMember,
	TeamRoleOperator,
	TeamRoleInvestor,
}

var adminTeamPermissions = []TeamPermission{
	TeamPermissionUpdateTeam,
	TeamPermissionCreateInvitation,
	TeamPermissionCancelInvitation,
	TeamPermissionManageSettings,
	TeamPermissionViewFarmOperations,
	TeamPermissionManageFarmOperations,
	TeamPermissionManageFieldWork,
	TeamPermissionViewFinance,
	TeamPermissionManageFinance,
	TeamPermissionViewInvestorAgreements,
	TeamPermissionManageInvestorAgreements,
	TeamPermissionViewApprovalRequests,
	TeamPermissionManageApprovalRequests,
}

func TeamRoleValues() []TeamRole {
	return cloneSlice(allTeamRoles)
}

func TeamRoleStringValues() []string {
	return stringValues(allTeamRoles)
}

func TeamRoleOptions() []Option {
	return buildOptions(allTeamRoles, TeamRole.Label)
}

func TeamRoleAssignable() []Option {
	out := make([]Option, 0, len(allTeamRoles)-1)
	for _, r := range allTeamRoles {
		if r == TeamRoleOwner {
			continue
		}
		out = append(out, Option{Value: string(r), Label: r.Label()})
	}

	return out
}

func (r TeamRole) String() string {
	return string(r)
}

func (r TeamRole) Valid() bool {
	switch r {
	case TeamRoleOwner, TeamRoleAdmin, TeamRoleMember, TeamRoleOperator, TeamRoleInvestor:
		return true
	default:
		return false
	}
}

func (r TeamRole) Label() string {
	switch r {
	case TeamRoleOwner:
		return "Owner"
	case TeamRoleAdmin:
		return "Admin"
	case TeamRoleMember:
		return "Member"
	case TeamRoleOperator:
		return "Operator"
	case TeamRoleInvestor:
		return "Investor"
	default:
		return ""
	}
}

func (r TeamRole) Permissions() []TeamPermission {
	switch r {
	case TeamRoleOwner:
		return cloneSlice(allTeamPermissions)
	case TeamRoleAdmin:
		return cloneSlice(adminTeamPermissions)
	case TeamRoleMember:
		return []TeamPermission{TeamPermissionViewFarmOperations}
	case TeamRoleOperator:
		return []TeamPermission{TeamPermissionManageFieldWork}
	case TeamRoleInvestor:
		return []TeamPermission{TeamPermissionViewInvestorPortal}
	default:
		return nil
	}
}

func (r TeamRole) HasPermission(permission TeamPermission) bool {
	return slices.Contains(r.Permissions(), permission)
}

func (r TeamRole) Level() int {
	switch r {
	case TeamRoleOwner:
		return 3
	case TeamRoleAdmin:
		return 2
	case TeamRoleMember, TeamRoleOperator:
		return 1
	case TeamRoleInvestor:
		return 0
	default:
		return -1
	}
}

func (r TeamRole) IsAtLeast(other TeamRole) bool {
	return r.Level() >= other.Level()
}

type WhatsappIntakeStatus string

const (
	WhatsappIntakeStatusPending            WhatsappIntakeStatus = "pending"
	WhatsappIntakeStatusConverted          WhatsappIntakeStatus = "converted"
	WhatsappIntakeStatusRejected           WhatsappIntakeStatus = "rejected"
	WhatsappIntakeStatusNeedsClarification WhatsappIntakeStatus = "needs_clarification"
)

var allWhatsappIntakeStatuses = []WhatsappIntakeStatus{
	WhatsappIntakeStatusPending,
	WhatsappIntakeStatusConverted,
	WhatsappIntakeStatusRejected,
	WhatsappIntakeStatusNeedsClarification,
}

func WhatsappIntakeStatusValues() []WhatsappIntakeStatus {
	return cloneSlice(allWhatsappIntakeStatuses)
}

func WhatsappIntakeStatusStringValues() []string {
	return stringValues(allWhatsappIntakeStatuses)
}

func WhatsappIntakeStatusOptions() []Option {
	return buildOptions(allWhatsappIntakeStatuses, WhatsappIntakeStatus.Label)
}

func (s WhatsappIntakeStatus) String() string {
	return string(s)
}

func (s WhatsappIntakeStatus) Valid() bool {
	switch s {
	case WhatsappIntakeStatusPending,
		WhatsappIntakeStatusConverted,
		WhatsappIntakeStatusRejected,
		WhatsappIntakeStatusNeedsClarification:
		return true
	default:
		return false
	}
}

func (s WhatsappIntakeStatus) Label() string {
	switch s {
	case WhatsappIntakeStatusPending:
		return "Pending review"
	case WhatsappIntakeStatusConverted:
		return "Converted"
	case WhatsappIntakeStatusRejected:
		return "Rejected"
	case WhatsappIntakeStatusNeedsClarification:
		return "Needs clarification"
	default:
		return ""
	}
}

type WorkspacePlan string

const (
	WorkspacePlanStarter  WorkspacePlan = "starter"
	WorkspacePlanPro      WorkspacePlan = "pro"
	WorkspacePlanInvestor WorkspacePlan = "investor"
)

var allWorkspacePlans = []WorkspacePlan{
	WorkspacePlanStarter,
	WorkspacePlanPro,
	WorkspacePlanInvestor,
}

type WorkspacePlanSummary struct {
	Key                    string `json:"key"`
	Label                  string `json:"label"`
	Description            string `json:"description"`
	MaxFarms               *int   `json:"maxFarms"`
	MaxMembers             *int   `json:"maxMembers"`
	AllowsPhoneInvitations bool   `json:"allowsPhoneInvitations"`
	AllowsAiSummaries      bool   `json:"allowsAiSummaries"`
	AllowsInvestorMode     bool   `json:"allowsInvestorMode"`
	AllowsAssistant        bool   `json:"allowsAssistant"`
}

type WorkspacePlanOption struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

func WorkspacePlanValues() []WorkspacePlan {
	return cloneSlice(allWorkspacePlans)
}

func WorkspacePlanStringValues() []string {
	return stringValues(allWorkspacePlans)
}

func WorkspacePlanOptions() []WorkspacePlanOption {
	out := make([]WorkspacePlanOption, len(allWorkspacePlans))
	for i, p := range allWorkspacePlans {
		out[i] = WorkspacePlanOption{
			Value:       string(p),
			Label:       p.Label(),
			Description: p.Description(),
		}
	}

	return out
}

func (p WorkspacePlan) String() string {
	return string(p)
}

func (p WorkspacePlan) Valid() bool {
	switch p {
	case WorkspacePlanStarter, WorkspacePlanPro, WorkspacePlanInvestor:
		return true
	default:
		return false
	}
}

func (p WorkspacePlan) Label() string {
	switch p {
	case WorkspacePlanStarter:
		return "Starter (Free)"
	case WorkspacePlanPro:
		return "Pro Farm"
	case WorkspacePlanInvestor:
		return "Investor / Pilot"
	default:
		return ""
	}
}

func (p WorkspacePlan) Description() string {
	switch p {
	case WorkspacePlanStarter:
		return "1 farm, up to 2 email team members, daily operations, stock & health logs."
	case WorkspacePlanPro:
		return "Unlimited farms and team members, plus SMS phone login invitations."
	case WorkspacePlanInvestor:
		return "Full platform including Investor Portal, approvals, statements, and AI summaries."
	default:
		return ""
	}
}

func (p WorkspacePlan) MaxFarms() *int {
	if p == WorkspacePlanStarter {
		v := 1
		return &v
	}

	return nil
}

func (p WorkspacePlan) MaxMembers() *int {
	if p == WorkspacePlanStarter {
		v := 2
		return &v
	}

	return nil
}

func (p WorkspacePlan) AllowsPhoneInvitations() bool {
	return p == WorkspacePlanPro || p == WorkspacePlanInvestor
}

func (p WorkspacePlan) AllowsAiSummaries() bool {
	return p == WorkspacePlanInvestor
}

func (p WorkspacePlan) AllowsInvestorMode() bool {
	return p == WorkspacePlanInvestor
}

func (p WorkspacePlan) AllowsAssistant() bool {
	return p == WorkspacePlanPro || p == WorkspacePlanInvestor
}

func (p WorkspacePlan) Summary() WorkspacePlanSummary {
	return WorkspacePlanSummary{
		Key:                    string(p),
		Label:                  p.Label(),
		Description:            p.Description(),
		MaxFarms:               p.MaxFarms(),
		MaxMembers:             p.MaxMembers(),
		AllowsPhoneInvitations: p.AllowsPhoneInvitations(),
		AllowsAiSummaries:      p.AllowsAiSummaries(),
		AllowsInvestorMode:     p.AllowsInvestorMode(),
		AllowsAssistant:        p.AllowsAssistant(),
	}
}
