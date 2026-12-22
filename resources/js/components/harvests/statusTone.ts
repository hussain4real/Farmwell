import type { StatusBadgeTone } from '@/components/common';

export function harvestStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'sold':
        case 'completed':
        case 'verified':
            return 'success';
        case 'recorded':
        case 'partially_sold':
            return 'info';
        case 'spoiled':
        case 'cancelled':
            return 'danger';
        default:
            return 'secondary';
    }
}

export function salePaymentStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'paid':
        case 'settled':
            return 'success';
        case 'partial':
        case 'pending':
            return 'warning';
        case 'overdue':
        case 'cancelled':
        case 'failed':
            return 'danger';
        default:
            return 'secondary';
    }
}

export function distributionStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'approved':
        case 'distributed':
        case 'paid':
            return 'success';
        case 'calculated':
        case 'pending_approval':
        case 'pending':
            return 'warning';
        case 'rejected':
        case 'cancelled':
            return 'danger';
        default:
            return 'secondary';
    }
}
