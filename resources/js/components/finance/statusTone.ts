import type { StatusBadgeTone } from '@/components/common';
import { formatCurrency } from '@/lib/currency';

export function formatMinorCurrency(minor: number, currency: string): string {
    return formatCurrency((minor / 100).toFixed(2), currency);
}

export function budgetStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'active':
        case 'approved':
            return 'success';
        case 'draft':
            return 'secondary';
        case 'closed':
        case 'archived':
            return 'outline';
        default:
            return 'secondary';
    }
}

export function expenseStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'approved':
        case 'reconciled':
        case 'paid':
            return 'success';
        case 'submitted':
        case 'pending':
            return 'warning';
        case 'rejected':
        case 'void':
        case 'voided':
            return 'danger';
        default:
            return 'secondary';
    }
}

export function fundingPhaseStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'released':
        case 'partially_released':
        case 'completed':
            return 'success';
        case 'approved':
            return 'info';
        case 'requested':
        case 'submitted':
            return 'warning';
        case 'rejected':
        case 'cancelled':
            return 'danger';
        default:
            return 'secondary';
    }
}

export function transferStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'reconciled':
        case 'settled':
        case 'confirmed':
            return 'success';
        case 'recorded':
            return 'info';
        case 'disputed':
        case 'failed':
        case 'cancelled':
            return 'danger';
        default:
            return 'secondary';
    }
}

export function reconciliationStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'matched':
        case 'reconciled':
            return 'success';
        case 'partial':
        case 'pending':
            return 'warning';
        case 'disputed':
        case 'unmatched':
            return 'danger';
        default:
            return 'secondary';
    }
}

export function evidenceVerificationTone(
    status: 'verified' | 'needs_review' | 'flagged',
): StatusBadgeTone {
    switch (status) {
        case 'verified':
            return 'success';
        case 'needs_review':
            return 'warning';
        case 'flagged':
            return 'danger';
    }
}

export function visibilityStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'visible':
        case 'shared':
        case 'published':
            return 'info';
        case 'summary_only':
            return 'warning';
        default:
            return 'outline';
    }
}

export function appendFormFiles(
    formData: FormData,
    field: string,
    files: File[],
    multiple = true,
): void {
    if (files.length === 0) {
        return;
    }

    if (!multiple) {
        formData.append(field, files[0]);

        return;
    }

    for (const file of files) {
        formData.append(`${field}[]`, file);
    }
}

export function toFormData(
    fields: Record<string, string | number | boolean | null | undefined>,
): FormData {
    const formData = new FormData();

    for (const [key, value] of Object.entries(fields)) {
        if (value === undefined || value === null) {
            continue;
        }

        formData.append(key, String(value));
    }

    return formData;
}
