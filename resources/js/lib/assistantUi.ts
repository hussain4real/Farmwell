export const MAX_ASSISTANT_MESSAGE_LENGTH = 2000;

export const ASSISTANT_TOOL_DISPLAY_LABELS: Record<string, string> = {
    ListPendingApprovalsTool: 'Pending approvals',
    GetFinanceSummaryTool: 'Finance summary',
    GetInvestorSummaryTool: 'Investor summary',
    GetWorkspaceOverviewTool: 'Workspace overview',
    QueryWorkspaceTool: 'Workspace search',
    RecordExpenseTool: 'Record expense',
    CorrectExpenseTool: 'Correct expense',
    RecordFarmActivityTool: 'Record farm activity',
    RecordDailyLogTool: 'Record daily log',
    CreateFundingPhaseTool: 'Funding request',
    RecordFundingReleaseTool: 'Funding release',
    UpdateAgreementFundingTool: 'Agreement funding',
    UpdateFundingRequestTool: 'Update funding request',
    UpdateBudgetLineTool: 'Update budget line',
    CreateProductionCycleTool: 'Create production cycle',
    DecideApprovalRequestTool: 'Approval decision',
    DecideWorkspaceApprovalTool: 'Workspace approval',
    ReplyToClarificationTool: 'Clarification reply',
    SendWhatsappReportPdfTool: 'WhatsApp report PDF',
};

export type ToolCallSummaryLike = {
    id: string;
    name: string;
    successful: boolean;
    denied: boolean;
    answered: boolean;
};

export type ToolCallSummaryStats = {
    runningCall: ToolCallSummaryLike | null;
    completedCount: number;
    failedCount: number;
    allSucceeded: boolean;
    shouldCollapse: boolean;
};

export type ScrollMetrics = {
    scrollHeight: number;
    scrollTop: number;
    clientHeight: number;
};

export type ApprovalEditFieldLike = {
    path: string;
    label: string;
    value: unknown;
    reference: boolean;
};

/**
 * Counts Unicode code points (runes) to match Go's `len([]rune(message))` limit.
 */
export function countMessageChars(text: string): number {
    return Array.from(text).length;
}

/**
 * Returns true when the scroll viewport is within `thresholdPx` of the bottom edge.
 */
export function isViewportNearBottom(
    metrics: ScrollMetrics,
    thresholdPx = 80,
): boolean {
    return (
        metrics.scrollHeight - metrics.scrollTop - metrics.clientHeight <=
        thresholdPx
    );
}

/**
 * Updates or removes `conversation_id` on the current URL while preserving other params and hash.
 */
export function buildConversationPageUrl(
    currentHref: string,
    teamSlug: string,
    conversationId: string | null,
): string {
    const fallbackPath = `/${encodeURIComponent(teamSlug)}/assistant`;

    try {
        const parsed = new URL(currentHref, 'http://localhost');

        if (conversationId) {
            parsed.searchParams.set('conversation_id', conversationId);
        } else {
            parsed.searchParams.delete('conversation_id');
        }

        const search = parsed.searchParams.toString();

        return `${parsed.pathname}${search ? `?${search}` : ''}${parsed.hash}`;
    } catch {
        if (!conversationId) {
            return fallbackPath;
        }

        const params = new URLSearchParams({ conversation_id: conversationId });

        return `${fallbackPath}?${params.toString()}`;
    }
}

export function assistantDraftStorageKey(teamSlug: string): string {
    return `farmwell:assistant:draft:${teamSlug}`;
}

export function readAssistantDraft(
    teamSlug: string | null | undefined,
): string {
    if (
        !teamSlug ||
        typeof window === 'undefined' ||
        typeof window.sessionStorage === 'undefined'
    ) {
        return '';
    }

    try {
        return (
            window.sessionStorage.getItem(assistantDraftStorageKey(teamSlug)) ??
            ''
        );
    } catch {
        return '';
    }
}

export function writeAssistantDraft(
    teamSlug: string | null | undefined,
    value: string,
): void {
    if (
        !teamSlug ||
        typeof window === 'undefined' ||
        typeof window.sessionStorage === 'undefined'
    ) {
        return;
    }

    try {
        const key = assistantDraftStorageKey(teamSlug);

        if (value) {
            window.sessionStorage.setItem(key, value);
        } else {
            window.sessionStorage.removeItem(key);
        }
    } catch {
        // Ignore storage quota or privacy-mode errors
    }
}

export function formatAssistantToolLabel(name: string): string {
    if (ASSISTANT_TOOL_DISPLAY_LABELS[name]) {
        return ASSISTANT_TOOL_DISPLAY_LABELS[name];
    }

    return name
        .replace(/Tool$/, '')
        .replace(/([a-z])([A-Z])/g, '$1 $2')
        .trim();
}

export function summarizeToolCalls(
    calls: ToolCallSummaryLike[],
    streaming: boolean,
): ToolCallSummaryStats {
    const runningCall = streaming
        ? ([...calls].reverse().find((call) => !call.answered) ?? null)
        : null;
    const completedCalls = streaming
        ? calls.filter((call) => call.answered)
        : calls;
    const failedCount = completedCalls.filter(
        (call) => call.denied || !call.successful,
    ).length;
    const completedCount = completedCalls.length;

    return {
        runningCall,
        completedCount,
        failedCount,
        allSucceeded: failedCount === 0,
        shouldCollapse: completedCount >= 2 && !runningCall,
    };
}

function lastPathSegment(path: string): string {
    const parts = path.split('.');

    return parts[parts.length - 1] ?? path;
}

export function isDateField(path: string, value: unknown): boolean {
    const key = lastPathSegment(path);

    if (/(?:^date$|_date$)/i.test(key)) {
        return true;
    }

    return (
        typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value.trim())
    );
}

export function isNumericField(path: string, value: unknown): boolean {
    if (typeof value === 'number') {
        return true;
    }

    const key = lastPathSegment(path);

    return /(?:^amount$|_amount$|^quantity$|^count$)/i.test(key);
}

export function validateApprovalEditField(
    field: ApprovalEditFieldLike,
    rawValue: string,
    hasOptions: boolean,
): string | undefined {
    const trimmed = rawValue.trim();

    if (hasOptions) {
        if (
            field.value !== null &&
            field.value !== undefined &&
            field.value !== '' &&
            trimmed === ''
        ) {
            return `Select ${field.label.toLowerCase()}.`;
        }

        return undefined;
    }

    if (field.reference || typeof field.value === 'boolean') {
        return undefined;
    }

    if (field.value !== null && typeof field.value === 'object') {
        if (trimmed === '') {
            return `Enter valid JSON for ${field.label.toLowerCase()}.`;
        }

        try {
            JSON.parse(rawValue);
        } catch {
            return `Enter valid JSON for ${field.label.toLowerCase()}.`;
        }

        return undefined;
    }

    if (isDateField(field.path, field.value)) {
        if (trimmed !== '' && !/^\d{4}-\d{2}-\d{2}$/.test(trimmed)) {
            return 'Enter a valid date (YYYY-MM-DD).';
        }

        if (trimmed !== '') {
            const parsed = new Date(`${trimmed}T00:00:00Z`);

            if (
                Number.isNaN(parsed.getTime()) ||
                parsed.toISOString().slice(0, 10) !== trimmed
            ) {
                return 'Enter a valid calendar date.';
            }
        }

        return undefined;
    }

    if (isNumericField(field.path, field.value)) {
        if (trimmed === '') {
            if (
                typeof field.value === 'number' ||
                /(?:^amount$|_amount$)/i.test(lastPathSegment(field.path))
            ) {
                return `Enter a valid number for ${field.label.toLowerCase()}.`;
            }

            return undefined;
        }

        const cleaned = trimmed.replace(/,/g, '');
        const numeric = Number(cleaned);

        if (!Number.isFinite(numeric)) {
            return `Enter a valid number for ${field.label.toLowerCase()}.`;
        }

        return undefined;
    }

    return undefined;
}
