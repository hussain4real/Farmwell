package enums

import "slices"

type BillingInterval string

const (
	BillingIntervalMonthly BillingInterval = "monthly"
	BillingIntervalAnnual  BillingInterval = "annual"
)

var allBillingIntervals = []BillingInterval{
	BillingIntervalMonthly,
	BillingIntervalAnnual,
}

func BillingIntervalValues() []BillingInterval {
	return cloneSlice(allBillingIntervals)
}

func BillingIntervalStringValues() []string {
	return stringValues(allBillingIntervals)
}

func BillingIntervalOptions() []Option {
	return buildOptions(allBillingIntervals, BillingInterval.Label)
}

func (i BillingInterval) String() string {
	return string(i)
}

func (i BillingInterval) Valid() bool {
	return slices.Contains(allBillingIntervals, i)
}

func (i BillingInterval) Label() string {
	switch i {
	case BillingIntervalMonthly:
		return "Monthly"
	case BillingIntervalAnnual:
		return "Annual"
	default:
		return ""
	}
}

type SubscriptionStatus string

const (
	SubscriptionStatusTrialing    SubscriptionStatus = "trialing"
	SubscriptionStatusActive      SubscriptionStatus = "active"
	SubscriptionStatusNonRenewing SubscriptionStatus = "non_renewing"
	SubscriptionStatusPastDue     SubscriptionStatus = "past_due"
	SubscriptionStatusCanceled    SubscriptionStatus = "canceled"
	SubscriptionStatusExpired     SubscriptionStatus = "expired"
)

var allSubscriptionStatuses = []SubscriptionStatus{
	SubscriptionStatusTrialing,
	SubscriptionStatusActive,
	SubscriptionStatusNonRenewing,
	SubscriptionStatusPastDue,
	SubscriptionStatusCanceled,
	SubscriptionStatusExpired,
}

func SubscriptionStatusValues() []SubscriptionStatus {
	return cloneSlice(allSubscriptionStatuses)
}

func SubscriptionStatusStringValues() []string {
	return stringValues(allSubscriptionStatuses)
}

func SubscriptionStatusOptions() []Option {
	return buildOptions(allSubscriptionStatuses, SubscriptionStatus.Label)
}

func (s SubscriptionStatus) String() string {
	return string(s)
}

func (s SubscriptionStatus) Valid() bool {
	return slices.Contains(allSubscriptionStatuses, s)
}

func (s SubscriptionStatus) Label() string {
	switch s {
	case SubscriptionStatusTrialing:
		return "Trialing"
	case SubscriptionStatusActive:
		return "Active"
	case SubscriptionStatusNonRenewing:
		return "Non-renewing"
	case SubscriptionStatusPastDue:
		return "Past due"
	case SubscriptionStatusCanceled:
		return "Canceled"
	case SubscriptionStatusExpired:
		return "Expired"
	default:
		return ""
	}
}

type BillingTransactionStatus string

const (
	BillingTransactionStatusPending   BillingTransactionStatus = "pending"
	BillingTransactionStatusSucceeded BillingTransactionStatus = "succeeded"
	BillingTransactionStatusFailed    BillingTransactionStatus = "failed"
)

var allBillingTransactionStatuses = []BillingTransactionStatus{
	BillingTransactionStatusPending,
	BillingTransactionStatusSucceeded,
	BillingTransactionStatusFailed,
}

func BillingTransactionStatusValues() []BillingTransactionStatus {
	return cloneSlice(allBillingTransactionStatuses)
}

func BillingTransactionStatusStringValues() []string {
	return stringValues(allBillingTransactionStatuses)
}

func BillingTransactionStatusOptions() []Option {
	return buildOptions(allBillingTransactionStatuses, BillingTransactionStatus.Label)
}

func (s BillingTransactionStatus) String() string {
	return string(s)
}

func (s BillingTransactionStatus) Valid() bool {
	return slices.Contains(allBillingTransactionStatuses, s)
}

func (s BillingTransactionStatus) Label() string {
	switch s {
	case BillingTransactionStatusPending:
		return "Pending"
	case BillingTransactionStatusSucceeded:
		return "Succeeded"
	case BillingTransactionStatusFailed:
		return "Failed"
	default:
		return ""
	}
}
