package support

import "app/enums"

type TeamPermissions struct {
	CanUpdateTeam               bool `json:"canUpdateTeam"`
	CanDeleteTeam               bool `json:"canDeleteTeam"`
	CanAddMember                bool `json:"canAddMember"`
	CanUpdateMember             bool `json:"canUpdateMember"`
	CanRemoveMember             bool `json:"canRemoveMember"`
	CanCreateInvitation         bool `json:"canCreateInvitation"`
	CanCancelInvitation         bool `json:"canCancelInvitation"`
	CanManageSettings           bool `json:"canManageSettings"`
	CanViewAuditEvents          bool `json:"canViewAuditEvents"`
	CanViewFarmOperations       bool `json:"canViewFarmOperations"`
	CanManageFarmOperations     bool `json:"canManageFarmOperations"`
	CanManageFieldWork          bool `json:"canManageFieldWork"`
	CanViewFinance              bool `json:"canViewFinance"`
	CanManageFinance            bool `json:"canManageFinance"`
	CanViewInvestorPortal       bool `json:"canViewInvestorPortal"`
	CanViewInvestorAgreements   bool `json:"canViewInvestorAgreements"`
	CanManageInvestorAgreements bool `json:"canManageInvestorAgreements"`
	CanViewApprovalRequests     bool `json:"canViewApprovalRequests"`
	CanManageApprovalRequests   bool `json:"canManageApprovalRequests"`
}

func AllTeamPermissions() []enums.TeamPermission {
	return enums.TeamPermissionValues()
}

func RolePermissions(role enums.TeamRole) []enums.TeamPermission {
	return role.Permissions()
}

func RolePermissionMap() map[enums.TeamRole][]enums.TeamPermission {
	roles := enums.TeamRoleValues()
	out := make(map[enums.TeamRole][]enums.TeamPermission, len(roles))
	for _, r := range roles {
		out[r] = r.Permissions()
	}

	return out
}

func TeamPermissionsFromChecker(allows func(enums.TeamPermission) bool) TeamPermissions {
	if allows == nil {
		return TeamPermissions{}
	}

	return TeamPermissions{
		CanUpdateTeam:               allows(enums.TeamPermissionUpdateTeam),
		CanDeleteTeam:               allows(enums.TeamPermissionDeleteTeam),
		CanAddMember:                allows(enums.TeamPermissionAddMember),
		CanUpdateMember:             allows(enums.TeamPermissionUpdateMember),
		CanRemoveMember:             allows(enums.TeamPermissionRemoveMember),
		CanCreateInvitation:         allows(enums.TeamPermissionCreateInvitation),
		CanCancelInvitation:         allows(enums.TeamPermissionCancelInvitation),
		CanManageSettings:           allows(enums.TeamPermissionManageSettings),
		CanViewAuditEvents:          allows(enums.TeamPermissionViewAuditEvents),
		CanViewFarmOperations:       allows(enums.TeamPermissionViewFarmOperations),
		CanManageFarmOperations:     allows(enums.TeamPermissionManageFarmOperations),
		CanManageFieldWork:          allows(enums.TeamPermissionManageFieldWork),
		CanViewFinance:              allows(enums.TeamPermissionViewFinance),
		CanManageFinance:            allows(enums.TeamPermissionManageFinance),
		CanViewInvestorPortal:       allows(enums.TeamPermissionViewInvestorPortal),
		CanViewInvestorAgreements:   allows(enums.TeamPermissionViewInvestorAgreements),
		CanManageInvestorAgreements: allows(enums.TeamPermissionManageInvestorAgreements),
		CanViewApprovalRequests:     allows(enums.TeamPermissionViewApprovalRequests),
		CanManageApprovalRequests:   allows(enums.TeamPermissionManageApprovalRequests),
	}
}

func TeamPermissionsForRole(role enums.TeamRole) TeamPermissions {
	return TeamPermissionsFromChecker(role.HasPermission)
}

func TeamPermissionsForSet(permissions []enums.TeamPermission) TeamPermissions {
	allowed := make(map[enums.TeamPermission]bool, len(permissions))
	for _, p := range permissions {
		allowed[p] = true
	}

	return TeamPermissionsFromChecker(func(p enums.TeamPermission) bool {
		return allowed[p]
	})
}
