package enums

type BudgetStatus string

const (
	BudgetStatusDraft    BudgetStatus = "draft"
	BudgetStatusApproved BudgetStatus = "approved"
	BudgetStatusClosed   BudgetStatus = "closed"
)

var allBudgetStatuses = []BudgetStatus{
	BudgetStatusDraft,
	BudgetStatusApproved,
	BudgetStatusClosed,
}

func BudgetStatusValues() []BudgetStatus {
	return cloneSlice(allBudgetStatuses)
}

func BudgetStatusStringValues() []string {
	return stringValues(allBudgetStatuses)
}

func BudgetStatusOptions() []Option {
	return buildOptions(allBudgetStatuses, BudgetStatus.Label)
}

func (s BudgetStatus) String() string {
	return string(s)
}

func (s BudgetStatus) Valid() bool {
	switch s {
	case BudgetStatusDraft, BudgetStatusApproved, BudgetStatusClosed:
		return true
	default:
		return false
	}
}

func (s BudgetStatus) Label() string {
	switch s {
	case BudgetStatusDraft:
		return "Draft"
	case BudgetStatusApproved:
		return "Approved"
	case BudgetStatusClosed:
		return "Closed"
	default:
		return ""
	}
}

type ExpenseStatus string

const (
	ExpenseStatusDraft      ExpenseStatus = "draft"
	ExpenseStatusSubmitted  ExpenseStatus = "submitted"
	ExpenseStatusApproved   ExpenseStatus = "approved"
	ExpenseStatusRejected   ExpenseStatus = "rejected"
	ExpenseStatusReconciled ExpenseStatus = "reconciled"
	ExpenseStatusDisputed   ExpenseStatus = "disputed"
	ExpenseStatusVoided     ExpenseStatus = "voided"
)

var allExpenseStatuses = []ExpenseStatus{
	ExpenseStatusDraft,
	ExpenseStatusSubmitted,
	ExpenseStatusApproved,
	ExpenseStatusRejected,
	ExpenseStatusReconciled,
	ExpenseStatusDisputed,
	ExpenseStatusVoided,
}

var spendableExpenseStatuses = []ExpenseStatus{
	ExpenseStatusDraft,
	ExpenseStatusSubmitted,
	ExpenseStatusApproved,
	ExpenseStatusReconciled,
}

func ExpenseStatusValues() []ExpenseStatus {
	return cloneSlice(allExpenseStatuses)
}

func ExpenseStatusStringValues() []string {
	return stringValues(allExpenseStatuses)
}

func ExpenseStatusOptions() []Option {
	return buildOptions(allExpenseStatuses, ExpenseStatus.Label)
}

func ExpenseStatusSpendable() []ExpenseStatus {
	return cloneSlice(spendableExpenseStatuses)
}

func ExpenseStatusSpendableValues() []string {
	return stringValues(spendableExpenseStatuses)
}

func (s ExpenseStatus) String() string {
	return string(s)
}

func (s ExpenseStatus) Valid() bool {
	switch s {
	case ExpenseStatusDraft,
		ExpenseStatusSubmitted,
		ExpenseStatusApproved,
		ExpenseStatusRejected,
		ExpenseStatusReconciled,
		ExpenseStatusDisputed,
		ExpenseStatusVoided:
		return true
	default:
		return false
	}
}

func (s ExpenseStatus) Label() string {
	switch s {
	case ExpenseStatusDraft:
		return "Draft"
	case ExpenseStatusSubmitted:
		return "Submitted"
	case ExpenseStatusApproved:
		return "Approved"
	case ExpenseStatusRejected:
		return "Rejected"
	case ExpenseStatusReconciled:
		return "Reconciled"
	case ExpenseStatusDisputed:
		return "Disputed"
	case ExpenseStatusVoided:
		return "Voided"
	default:
		return ""
	}
}

type ExternalTransferDirection string

const (
	ExternalTransferDirectionIncoming ExternalTransferDirection = "incoming"
	ExternalTransferDirectionOutgoing ExternalTransferDirection = "outgoing"
)

var allExternalTransferDirections = []ExternalTransferDirection{
	ExternalTransferDirectionIncoming,
	ExternalTransferDirectionOutgoing,
}

func ExternalTransferDirectionValues() []ExternalTransferDirection {
	return cloneSlice(allExternalTransferDirections)
}

func ExternalTransferDirectionStringValues() []string {
	return stringValues(allExternalTransferDirections)
}

func ExternalTransferDirectionOptions() []Option {
	return buildOptions(allExternalTransferDirections, ExternalTransferDirection.Label)
}

func (d ExternalTransferDirection) String() string {
	return string(d)
}

func (d ExternalTransferDirection) Valid() bool {
	switch d {
	case ExternalTransferDirectionIncoming, ExternalTransferDirectionOutgoing:
		return true
	default:
		return false
	}
}

func (d ExternalTransferDirection) Label() string {
	switch d {
	case ExternalTransferDirectionIncoming:
		return "Incoming"
	case ExternalTransferDirectionOutgoing:
		return "Outgoing"
	default:
		return ""
	}
}

type ExternalTransferStatus string

const (
	ExternalTransferStatusRecorded              ExternalTransferStatus = "recorded"
	ExternalTransferStatusProofAttached         ExternalTransferStatus = "proof_attached"
	ExternalTransferStatusPendingReconciliation ExternalTransferStatus = "pending_reconciliation"
	ExternalTransferStatusReconciled            ExternalTransferStatus = "reconciled"
	ExternalTransferStatusDisputed              ExternalTransferStatus = "disputed"
	ExternalTransferStatusVoided                ExternalTransferStatus = "voided"
)

var allExternalTransferStatuses = []ExternalTransferStatus{
	ExternalTransferStatusRecorded,
	ExternalTransferStatusProofAttached,
	ExternalTransferStatusPendingReconciliation,
	ExternalTransferStatusReconciled,
	ExternalTransferStatusDisputed,
	ExternalTransferStatusVoided,
}

func ExternalTransferStatusValues() []ExternalTransferStatus {
	return cloneSlice(allExternalTransferStatuses)
}

func ExternalTransferStatusStringValues() []string {
	return stringValues(allExternalTransferStatuses)
}

func ExternalTransferStatusOptions() []Option {
	return buildOptions(allExternalTransferStatuses, ExternalTransferStatus.Label)
}

func (s ExternalTransferStatus) String() string {
	return string(s)
}

func (s ExternalTransferStatus) Valid() bool {
	switch s {
	case ExternalTransferStatusRecorded,
		ExternalTransferStatusProofAttached,
		ExternalTransferStatusPendingReconciliation,
		ExternalTransferStatusReconciled,
		ExternalTransferStatusDisputed,
		ExternalTransferStatusVoided:
		return true
	default:
		return false
	}
}

func (s ExternalTransferStatus) Label() string {
	switch s {
	case ExternalTransferStatusRecorded:
		return "Recorded"
	case ExternalTransferStatusProofAttached:
		return "Proof attached"
	case ExternalTransferStatusPendingReconciliation:
		return "Pending reconciliation"
	case ExternalTransferStatusReconciled:
		return "Reconciled"
	case ExternalTransferStatusDisputed:
		return "Disputed"
	case ExternalTransferStatusVoided:
		return "Voided"
	default:
		return ""
	}
}

type FundingPhaseStatus string

const (
	FundingPhaseStatusDraft              FundingPhaseStatus = "draft"
	FundingPhaseStatusRequested          FundingPhaseStatus = "requested"
	FundingPhaseStatusApproved           FundingPhaseStatus = "approved"
	FundingPhaseStatusReleasedExternally FundingPhaseStatus = "released_externally"
	FundingPhaseStatusPartiallySpent     FundingPhaseStatus = "partially_spent"
	FundingPhaseStatusComplete           FundingPhaseStatus = "complete"
	FundingPhaseStatusReconciled         FundingPhaseStatus = "reconciled"
	FundingPhaseStatusClosed             FundingPhaseStatus = "closed"
)

var allFundingPhaseStatuses = []FundingPhaseStatus{
	FundingPhaseStatusDraft,
	FundingPhaseStatusRequested,
	FundingPhaseStatusApproved,
	FundingPhaseStatusReleasedExternally,
	FundingPhaseStatusPartiallySpent,
	FundingPhaseStatusComplete,
	FundingPhaseStatusReconciled,
	FundingPhaseStatusClosed,
}

func FundingPhaseStatusValues() []FundingPhaseStatus {
	return cloneSlice(allFundingPhaseStatuses)
}

func FundingPhaseStatusStringValues() []string {
	return stringValues(allFundingPhaseStatuses)
}

func FundingPhaseStatusOptions() []Option {
	return buildOptions(allFundingPhaseStatuses, FundingPhaseStatus.Label)
}

func (s FundingPhaseStatus) String() string {
	return string(s)
}

func (s FundingPhaseStatus) Valid() bool {
	switch s {
	case FundingPhaseStatusDraft,
		FundingPhaseStatusRequested,
		FundingPhaseStatusApproved,
		FundingPhaseStatusReleasedExternally,
		FundingPhaseStatusPartiallySpent,
		FundingPhaseStatusComplete,
		FundingPhaseStatusReconciled,
		FundingPhaseStatusClosed:
		return true
	default:
		return false
	}
}

func (s FundingPhaseStatus) Label() string {
	switch s {
	case FundingPhaseStatusDraft:
		return "Draft"
	case FundingPhaseStatusRequested:
		return "Requested"
	case FundingPhaseStatusApproved:
		return "Approved"
	case FundingPhaseStatusReleasedExternally:
		return "Released externally"
	case FundingPhaseStatusPartiallySpent:
		return "Partially spent"
	case FundingPhaseStatusComplete:
		return "Complete"
	case FundingPhaseStatusReconciled:
		return "Reconciled"
	case FundingPhaseStatusClosed:
		return "Closed"
	default:
		return ""
	}
}

type SalePaymentStatus string

const (
	SalePaymentStatusPending       SalePaymentStatus = "pending"
	SalePaymentStatusPartiallyPaid SalePaymentStatus = "partially_paid"
	SalePaymentStatusPaid          SalePaymentStatus = "paid"
	SalePaymentStatusReconciled    SalePaymentStatus = "reconciled"
)

var allSalePaymentStatuses = []SalePaymentStatus{
	SalePaymentStatusPending,
	SalePaymentStatusPartiallyPaid,
	SalePaymentStatusPaid,
	SalePaymentStatusReconciled,
}

func SalePaymentStatusValues() []SalePaymentStatus {
	return cloneSlice(allSalePaymentStatuses)
}

func SalePaymentStatusStringValues() []string {
	return stringValues(allSalePaymentStatuses)
}

func SalePaymentStatusOptions() []Option {
	return buildOptions(allSalePaymentStatuses, SalePaymentStatus.Label)
}

func (s SalePaymentStatus) String() string {
	return string(s)
}

func (s SalePaymentStatus) Valid() bool {
	switch s {
	case SalePaymentStatusPending,
		SalePaymentStatusPartiallyPaid,
		SalePaymentStatusPaid,
		SalePaymentStatusReconciled:
		return true
	default:
		return false
	}
}

func (s SalePaymentStatus) Label() string {
	switch s {
	case SalePaymentStatusPending:
		return "Pending"
	case SalePaymentStatusPartiallyPaid:
		return "Partially paid"
	case SalePaymentStatusPaid:
		return "Paid"
	case SalePaymentStatusReconciled:
		return "Reconciled"
	default:
		return ""
	}
}

type TransferReconciliationStatus string

const (
	TransferReconciliationStatusMatched          TransferReconciliationStatus = "matched"
	TransferReconciliationStatusPartiallyMatched TransferReconciliationStatus = "partially_matched"
	TransferReconciliationStatusUnmatched        TransferReconciliationStatus = "unmatched"
)

var allTransferReconciliationStatuses = []TransferReconciliationStatus{
	TransferReconciliationStatusMatched,
	TransferReconciliationStatusPartiallyMatched,
	TransferReconciliationStatusUnmatched,
}

func TransferReconciliationStatusValues() []TransferReconciliationStatus {
	return cloneSlice(allTransferReconciliationStatuses)
}

func TransferReconciliationStatusStringValues() []string {
	return stringValues(allTransferReconciliationStatuses)
}

func TransferReconciliationStatusOptions() []Option {
	return buildOptions(allTransferReconciliationStatuses, TransferReconciliationStatus.Label)
}

func (s TransferReconciliationStatus) String() string {
	return string(s)
}

func (s TransferReconciliationStatus) Valid() bool {
	switch s {
	case TransferReconciliationStatusMatched,
		TransferReconciliationStatusPartiallyMatched,
		TransferReconciliationStatusUnmatched:
		return true
	default:
		return false
	}
}

func (s TransferReconciliationStatus) Label() string {
	switch s {
	case TransferReconciliationStatusMatched:
		return "Matched"
	case TransferReconciliationStatusPartiallyMatched:
		return "Partially matched"
	case TransferReconciliationStatusUnmatched:
		return "Unmatched"
	default:
		return ""
	}
}
