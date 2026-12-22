package enums

type ApprovalRequestStatus string

const (
	ApprovalRequestStatusPending                ApprovalRequestStatus = "pending"
	ApprovalRequestStatusApproved               ApprovalRequestStatus = "approved"
	ApprovalRequestStatusRejected               ApprovalRequestStatus = "rejected"
	ApprovalRequestStatusClarificationRequested ApprovalRequestStatus = "clarification_requested"
	ApprovalRequestStatusCancelled              ApprovalRequestStatus = "cancelled"
)

var allApprovalRequestStatuses = []ApprovalRequestStatus{
	ApprovalRequestStatusPending,
	ApprovalRequestStatusApproved,
	ApprovalRequestStatusRejected,
	ApprovalRequestStatusClarificationRequested,
	ApprovalRequestStatusCancelled,
}

func ApprovalRequestStatusValues() []ApprovalRequestStatus {
	return cloneSlice(allApprovalRequestStatuses)
}

func ApprovalRequestStatusStringValues() []string {
	return stringValues(allApprovalRequestStatuses)
}

func ApprovalRequestStatusOptions() []Option {
	return buildOptions(allApprovalRequestStatuses, ApprovalRequestStatus.Label)
}

func (s ApprovalRequestStatus) String() string {
	return string(s)
}

func (s ApprovalRequestStatus) Valid() bool {
	switch s {
	case ApprovalRequestStatusPending,
		ApprovalRequestStatusApproved,
		ApprovalRequestStatusRejected,
		ApprovalRequestStatusClarificationRequested,
		ApprovalRequestStatusCancelled:
		return true
	default:
		return false
	}
}

func (s ApprovalRequestStatus) Label() string {
	switch s {
	case ApprovalRequestStatusPending:
		return "Pending"
	case ApprovalRequestStatusApproved:
		return "Approved"
	case ApprovalRequestStatusRejected:
		return "Rejected"
	case ApprovalRequestStatusClarificationRequested:
		return "Clarification requested"
	case ApprovalRequestStatusCancelled:
		return "Cancelled"
	default:
		return ""
	}
}

type ApprovalRequestType string

const (
	ApprovalRequestTypeFundingRelease              ApprovalRequestType = "funding_release"
	ApprovalRequestTypeExpense                     ApprovalRequestType = "expense"
	ApprovalRequestTypeBudgetOverrun               ApprovalRequestType = "budget_overrun"
	ApprovalRequestTypePlanChange                  ApprovalRequestType = "plan_change"
	ApprovalRequestTypeDistributionAcknowledgement ApprovalRequestType = "distribution_acknowledgement"
)

var allApprovalRequestTypes = []ApprovalRequestType{
	ApprovalRequestTypeFundingRelease,
	ApprovalRequestTypeExpense,
	ApprovalRequestTypeBudgetOverrun,
	ApprovalRequestTypePlanChange,
	ApprovalRequestTypeDistributionAcknowledgement,
}

func ApprovalRequestTypeValues() []ApprovalRequestType {
	return cloneSlice(allApprovalRequestTypes)
}

func ApprovalRequestTypeStringValues() []string {
	return stringValues(allApprovalRequestTypes)
}

func ApprovalRequestTypeOptions() []Option {
	return buildOptions(allApprovalRequestTypes, ApprovalRequestType.Label)
}

func (t ApprovalRequestType) String() string {
	return string(t)
}

func (t ApprovalRequestType) Valid() bool {
	switch t {
	case ApprovalRequestTypeFundingRelease,
		ApprovalRequestTypeExpense,
		ApprovalRequestTypeBudgetOverrun,
		ApprovalRequestTypePlanChange,
		ApprovalRequestTypeDistributionAcknowledgement:
		return true
	default:
		return false
	}
}

func (t ApprovalRequestType) Label() string {
	switch t {
	case ApprovalRequestTypeFundingRelease:
		return "Funding release"
	case ApprovalRequestTypeExpense:
		return "Expense"
	case ApprovalRequestTypeBudgetOverrun:
		return "Budget overrun"
	case ApprovalRequestTypePlanChange:
		return "Plan change"
	case ApprovalRequestTypeDistributionAcknowledgement:
		return "Distribution acknowledgement"
	default:
		return ""
	}
}

type ApprovalTriggerType string

const (
	ApprovalTriggerTypeThreshold                   ApprovalTriggerType = "threshold"
	ApprovalTriggerTypeCategory                    ApprovalTriggerType = "category"
	ApprovalTriggerTypeFundingRelease              ApprovalTriggerType = "funding_release"
	ApprovalTriggerTypeBudgetOverrun               ApprovalTriggerType = "budget_overrun"
	ApprovalTriggerTypePlanChange                  ApprovalTriggerType = "plan_change"
	ApprovalTriggerTypeDistributionAcknowledgement ApprovalTriggerType = "distribution_acknowledgement"
	ApprovalTriggerTypeManual                      ApprovalTriggerType = "manual"
)

var allApprovalTriggerTypes = []ApprovalTriggerType{
	ApprovalTriggerTypeThreshold,
	ApprovalTriggerTypeCategory,
	ApprovalTriggerTypeFundingRelease,
	ApprovalTriggerTypeBudgetOverrun,
	ApprovalTriggerTypePlanChange,
	ApprovalTriggerTypeDistributionAcknowledgement,
	ApprovalTriggerTypeManual,
}

func ApprovalTriggerTypeValues() []ApprovalTriggerType {
	return cloneSlice(allApprovalTriggerTypes)
}

func ApprovalTriggerTypeStringValues() []string {
	return stringValues(allApprovalTriggerTypes)
}

func ApprovalTriggerTypeOptions() []Option {
	return buildOptions(allApprovalTriggerTypes, ApprovalTriggerType.Label)
}

func (t ApprovalTriggerType) String() string {
	return string(t)
}

func (t ApprovalTriggerType) Valid() bool {
	switch t {
	case ApprovalTriggerTypeThreshold,
		ApprovalTriggerTypeCategory,
		ApprovalTriggerTypeFundingRelease,
		ApprovalTriggerTypeBudgetOverrun,
		ApprovalTriggerTypePlanChange,
		ApprovalTriggerTypeDistributionAcknowledgement,
		ApprovalTriggerTypeManual:
		return true
	default:
		return false
	}
}

func (t ApprovalTriggerType) Label() string {
	switch t {
	case ApprovalTriggerTypeThreshold:
		return "Threshold"
	case ApprovalTriggerTypeCategory:
		return "Category"
	case ApprovalTriggerTypeFundingRelease:
		return "Funding release"
	case ApprovalTriggerTypeBudgetOverrun:
		return "Budget overrun"
	case ApprovalTriggerTypePlanChange:
		return "Plan change"
	case ApprovalTriggerTypeDistributionAcknowledgement:
		return "Distribution acknowledgement"
	case ApprovalTriggerTypeManual:
		return "Manual"
	default:
		return ""
	}
}

type CapitalRecoveryRule string

const (
	CapitalRecoveryRuleCapitalFirst CapitalRecoveryRule = "capital_first"
)

var allCapitalRecoveryRules = []CapitalRecoveryRule{
	CapitalRecoveryRuleCapitalFirst,
}

func CapitalRecoveryRuleValues() []CapitalRecoveryRule {
	return cloneSlice(allCapitalRecoveryRules)
}

func CapitalRecoveryRuleStringValues() []string {
	return stringValues(allCapitalRecoveryRules)
}

func CapitalRecoveryRuleOptions() []Option {
	return buildOptions(allCapitalRecoveryRules, CapitalRecoveryRule.Label)
}

func (r CapitalRecoveryRule) String() string {
	return string(r)
}

func (r CapitalRecoveryRule) Valid() bool {
	return r == CapitalRecoveryRuleCapitalFirst
}

func (r CapitalRecoveryRule) Label() string {
	if r == CapitalRecoveryRuleCapitalFirst {
		return "Capital first"
	}

	return ""
}

type DistributionStatus string

const (
	DistributionStatusPendingAcknowledgement DistributionStatus = "pending_acknowledgement"
	DistributionStatusAcknowledged           DistributionStatus = "acknowledged"
	DistributionStatusPaid                   DistributionStatus = "paid"
	DistributionStatusLossRecorded           DistributionStatus = "loss_recorded"
)

var allDistributionStatuses = []DistributionStatus{
	DistributionStatusPendingAcknowledgement,
	DistributionStatusAcknowledged,
	DistributionStatusPaid,
	DistributionStatusLossRecorded,
}

func DistributionStatusValues() []DistributionStatus {
	return cloneSlice(allDistributionStatuses)
}

func DistributionStatusStringValues() []string {
	return stringValues(allDistributionStatuses)
}

func DistributionStatusOptions() []Option {
	return buildOptions(allDistributionStatuses, DistributionStatus.Label)
}

func (s DistributionStatus) String() string {
	return string(s)
}

func (s DistributionStatus) Valid() bool {
	switch s {
	case DistributionStatusPendingAcknowledgement,
		DistributionStatusAcknowledged,
		DistributionStatusPaid,
		DistributionStatusLossRecorded:
		return true
	default:
		return false
	}
}

func (s DistributionStatus) Label() string {
	switch s {
	case DistributionStatusPendingAcknowledgement:
		return "Pending acknowledgement"
	case DistributionStatusAcknowledged:
		return "Acknowledged"
	case DistributionStatusPaid:
		return "Paid"
	case DistributionStatusLossRecorded:
		return "Loss recorded"
	default:
		return ""
	}
}

type InvestorAgreementStatus string

const (
	InvestorAgreementStatusDraft     InvestorAgreementStatus = "draft"
	InvestorAgreementStatusActive    InvestorAgreementStatus = "active"
	InvestorAgreementStatusSuspended InvestorAgreementStatus = "suspended"
	InvestorAgreementStatusCompleted InvestorAgreementStatus = "completed"
	InvestorAgreementStatusCancelled InvestorAgreementStatus = "cancelled"
)

var allInvestorAgreementStatuses = []InvestorAgreementStatus{
	InvestorAgreementStatusDraft,
	InvestorAgreementStatusActive,
	InvestorAgreementStatusSuspended,
	InvestorAgreementStatusCompleted,
	InvestorAgreementStatusCancelled,
}

func InvestorAgreementStatusValues() []InvestorAgreementStatus {
	return cloneSlice(allInvestorAgreementStatuses)
}

func InvestorAgreementStatusStringValues() []string {
	return stringValues(allInvestorAgreementStatuses)
}

func InvestorAgreementStatusOptions() []Option {
	return buildOptions(allInvestorAgreementStatuses, InvestorAgreementStatus.Label)
}

func (s InvestorAgreementStatus) String() string {
	return string(s)
}

func (s InvestorAgreementStatus) Valid() bool {
	switch s {
	case InvestorAgreementStatusDraft,
		InvestorAgreementStatusActive,
		InvestorAgreementStatusSuspended,
		InvestorAgreementStatusCompleted,
		InvestorAgreementStatusCancelled:
		return true
	default:
		return false
	}
}

func (s InvestorAgreementStatus) Label() string {
	switch s {
	case InvestorAgreementStatusDraft:
		return "Draft"
	case InvestorAgreementStatusActive:
		return "Active"
	case InvestorAgreementStatusSuspended:
		return "Suspended"
	case InvestorAgreementStatusCompleted:
		return "Completed"
	case InvestorAgreementStatusCancelled:
		return "Cancelled"
	default:
		return ""
	}
}

type InvestorVisibilityStatus string

const (
	InvestorVisibilityStatusPrivate                InvestorVisibilityStatus = "private"
	InvestorVisibilityStatusPendingApproval        InvestorVisibilityStatus = "pending_approval"
	InvestorVisibilityStatusApproved               InvestorVisibilityStatus = "approved"
	InvestorVisibilityStatusRejected               InvestorVisibilityStatus = "rejected"
	InvestorVisibilityStatusClarificationRequested InvestorVisibilityStatus = "clarification_requested"
)

var allInvestorVisibilityStatuses = []InvestorVisibilityStatus{
	InvestorVisibilityStatusPrivate,
	InvestorVisibilityStatusPendingApproval,
	InvestorVisibilityStatusApproved,
	InvestorVisibilityStatusRejected,
	InvestorVisibilityStatusClarificationRequested,
}

func InvestorVisibilityStatusValues() []InvestorVisibilityStatus {
	return cloneSlice(allInvestorVisibilityStatuses)
}

func InvestorVisibilityStatusStringValues() []string {
	return stringValues(allInvestorVisibilityStatuses)
}

func InvestorVisibilityStatusOptions() []Option {
	return buildOptions(allInvestorVisibilityStatuses, InvestorVisibilityStatus.Label)
}

func (s InvestorVisibilityStatus) String() string {
	return string(s)
}

func (s InvestorVisibilityStatus) Valid() bool {
	switch s {
	case InvestorVisibilityStatusPrivate,
		InvestorVisibilityStatusPendingApproval,
		InvestorVisibilityStatusApproved,
		InvestorVisibilityStatusRejected,
		InvestorVisibilityStatusClarificationRequested:
		return true
	default:
		return false
	}
}

func (s InvestorVisibilityStatus) Label() string {
	switch s {
	case InvestorVisibilityStatusPrivate:
		return "Private"
	case InvestorVisibilityStatusPendingApproval:
		return "Pending approval"
	case InvestorVisibilityStatusApproved:
		return "Approved"
	case InvestorVisibilityStatusRejected:
		return "Rejected"
	case InvestorVisibilityStatusClarificationRequested:
		return "Clarification requested"
	default:
		return ""
	}
}
