import { parseInlineMarkdown } from '@/lib/assistantMarkdown';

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

const ASSISTANT_DRAFT_STORAGE_PREFIX = 'farmwell:assistant:draft:';
const ASSISTANT_DRAFT_STORAGE_VERSION = 'v2';

export type AssistantDraftAuthIdentity = {
    userId?: number | string | null;
    impersonationId?: string | null;
    platformAccessId?: string | null;
};

export function assistantDraftAuthScope(
    auth: AssistantDraftAuthIdentity | null | undefined,
): string | null {
    if (auth?.userId === null || auth?.userId === undefined) {
        return null;
    }

    const userId = String(auth.userId).trim();

    if (!userId) {
        return null;
    }

    return [
        encodeURIComponent(userId),
        encodeURIComponent(auth.impersonationId ?? ''),
        encodeURIComponent(auth.platformAccessId ?? ''),
    ].join(':');
}

export function assistantDraftStorageKey(
    teamSlug: string,
    authScope: string,
): string {
    return `${ASSISTANT_DRAFT_STORAGE_PREFIX}${ASSISTANT_DRAFT_STORAGE_VERSION}:${authScope}:${teamSlug}`;
}

export function readAssistantDraft(
    teamSlug: string | null | undefined,
    authScope: string | null | undefined,
): string {
    if (!teamSlug || !authScope || typeof window === 'undefined') {
        return '';
    }

    try {
        const storage = window.sessionStorage;

        if (!storage) {
            return '';
        }

        return (
            storage.getItem(assistantDraftStorageKey(teamSlug, authScope)) ?? ''
        );
    } catch {
        return '';
    }
}

export function writeAssistantDraft(
    teamSlug: string | null | undefined,
    authScope: string | null | undefined,
    value: string,
): void {
    if (!teamSlug || !authScope || typeof window === 'undefined') {
        return;
    }

    try {
        const storage = window.sessionStorage;

        if (!storage) {
            return;
        }

        const key = assistantDraftStorageKey(teamSlug, authScope);

        if (value) {
            storage.setItem(key, value);
        } else {
            storage.removeItem(key);
        }
    } catch {
        // Ignore storage quota or privacy-mode errors
    }
}

const PENDING_ATTACHMENT_HANDOFF_TTL_MS = 30_000;

type PendingAttachmentHandoffEntry = {
    teamSlug: string;
    authScope: string;
    files: File[];
    preserveNewConversation: boolean;
    expiresAt: number;
};

let pendingAttachmentHandoff: PendingAttachmentHandoffEntry | null = null;

export function stashAssistantNavigationHandoff(
    teamSlug: string | null | undefined,
    authScope: string | null | undefined,
    payload: { files?: File[]; preserveNewConversation?: boolean },
): void {
    const files = payload.files ?? [];
    const preserveNewConversation = payload.preserveNewConversation === true;

    if (
        !teamSlug ||
        !authScope ||
        (files.length === 0 && !preserveNewConversation)
    ) {
        pendingAttachmentHandoff = null;

        return;
    }

    pendingAttachmentHandoff = {
        teamSlug,
        authScope,
        files: [...files],
        preserveNewConversation,
        expiresAt: Date.now() + PENDING_ATTACHMENT_HANDOFF_TTL_MS,
    };
}

export function consumeAssistantNavigationHandoff(
    teamSlug: string | null | undefined,
    authScope: string | null | undefined,
): { files: File[]; preserveNewConversation: boolean } {
    const entry = pendingAttachmentHandoff;

    if (!entry) {
        return { files: [], preserveNewConversation: false };
    }

    if (Date.now() > entry.expiresAt) {
        pendingAttachmentHandoff = null;

        return { files: [], preserveNewConversation: false };
    }

    if (!teamSlug || !authScope) {
        return { files: [], preserveNewConversation: false };
    }

    if (entry.authScope !== authScope) {
        pendingAttachmentHandoff = null;

        return { files: [], preserveNewConversation: false };
    }

    if (entry.teamSlug !== teamSlug) {
        return { files: [], preserveNewConversation: false };
    }

    pendingAttachmentHandoff = null;

    return {
        files: entry.files,
        preserveNewConversation: entry.preserveNewConversation,
    };
}

export function stashAssistantAttachmentsHandoff(
    teamSlug: string | null | undefined,
    authScope: string | null | undefined,
    files: File[],
): void {
    stashAssistantNavigationHandoff(teamSlug, authScope, { files });
}

export function consumeAssistantAttachmentsHandoff(
    teamSlug: string | null | undefined,
    authScope: string | null | undefined,
): File[] {
    return consumeAssistantNavigationHandoff(teamSlug, authScope).files;
}

export function clearAssistantAttachmentsHandoff(
    keepAuthScope?: string | null,
): void {
    if (
        !keepAuthScope ||
        (pendingAttachmentHandoff &&
            pendingAttachmentHandoff.authScope !== keepAuthScope)
    ) {
        pendingAttachmentHandoff = null;
    }
}

export function clearAssistantDrafts(keepAuthScope?: string | null): void {
    clearAssistantAttachmentsHandoff(keepAuthScope);

    if (typeof window === 'undefined') {
        return;
    }

    try {
        const storage = window.sessionStorage;

        if (!storage) {
            return;
        }

        const keepPrefix = keepAuthScope
            ? `${ASSISTANT_DRAFT_STORAGE_PREFIX}${ASSISTANT_DRAFT_STORAGE_VERSION}:${keepAuthScope}:`
            : null;
        const keysToRemove: string[] = [];

        for (let i = 0; i < storage.length; i += 1) {
            const key = storage.key(i);

            if (!key || !key.startsWith(ASSISTANT_DRAFT_STORAGE_PREFIX)) {
                continue;
            }

            if (keepPrefix && key.startsWith(keepPrefix)) {
                continue;
            }

            keysToRemove.push(key);
        }

        for (const key of keysToRemove) {
            storage.removeItem(key);
        }
    } catch {
        // Ignore storage access errors in privacy mode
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
            if (typeof field.value === 'number') {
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

export const MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH = 120;

export type ConversationDateBucketKey =
    'today' | 'yesterday' | 'last_7_days' | 'older';

export type ConversationGroupLike = {
    id: string;
    title: string | null;
    updated_at: string | null;
};

export type ConversationDateGroup<T extends ConversationGroupLike> = {
    key: ConversationDateBucketKey;
    label: string;
    items: T[];
};

const CONVERSATION_DATE_BUCKETS: ReadonlyArray<{
    key: ConversationDateBucketKey;
    label: string;
}> = [
    { key: 'today', label: 'Today' },
    { key: 'yesterday', label: 'Yesterday' },
    { key: 'last_7_days', label: 'Last 7 days' },
    { key: 'older', label: 'Older' },
];

export function groupConversationsByDate<T extends ConversationGroupLike>(
    conversations: T[],
    now: Date = new Date(),
): ConversationDateGroup<T>[] {
    const startOfToday = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate(),
    );
    const startOfYesterday = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate() - 1,
    );
    const startOfLast7Days = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate() - 7,
    );

    const grouped: Record<ConversationDateBucketKey, T[]> = {
        today: [],
        yesterday: [],
        last_7_days: [],
        older: [],
    };

    for (const conversation of conversations) {
        if (!conversation.updated_at) {
            grouped.older.push(conversation);
            continue;
        }

        const updated = new Date(conversation.updated_at);

        if (Number.isNaN(updated.getTime())) {
            grouped.older.push(conversation);
            continue;
        }

        if (updated >= startOfToday) {
            grouped.today.push(conversation);
        } else if (updated >= startOfYesterday) {
            grouped.yesterday.push(conversation);
        } else if (updated >= startOfLast7Days) {
            grouped.last_7_days.push(conversation);
        } else {
            grouped.older.push(conversation);
        }
    }

    return CONVERSATION_DATE_BUCKETS.map((bucket) => ({
        key: bucket.key,
        label: bucket.label,
        items: grouped[bucket.key],
    })).filter((group) => group.items.length > 0);
}

export function filterConversationsByQuery<T extends ConversationGroupLike>(
    conversations: T[],
    query: string,
): T[] {
    const trimmed = query.trim().toLowerCase();

    if (!trimmed) {
        return conversations;
    }

    return conversations.filter((conversation) =>
        (conversation.title || 'Untitled conversation')
            .toLowerCase()
            .includes(trimmed),
    );
}

export function normalizeConversationTitle(raw: string): string {
    return raw.replace(/\s+/g, ' ').trim();
}

export function isImeComposingKeyEvent(event: {
    isComposing?: boolean;
    keyCode?: number;
    nativeEvent?: { isComposing?: boolean; keyCode?: number };
}): boolean {
    return Boolean(
        event.isComposing ||
        event.nativeEvent?.isComposing ||
        event.keyCode === 229 ||
        event.nativeEvent?.keyCode === 229,
    );
}

export function messageDayKey(iso: string | null | undefined): string | null {
    if (!iso) {
        return null;
    }

    const date = new Date(iso);

    if (Number.isNaN(date.getTime())) {
        return null;
    }

    const year = String(date.getFullYear());
    const month = String(date.getMonth() + 1).padStart(2, '0');
    const day = String(date.getDate()).padStart(2, '0');

    return `${year}-${month}-${day}`;
}

export function formatMessageDayDivider(
    iso: string | null | undefined,
    now: Date = new Date(),
): string | null {
    if (!iso) {
        return null;
    }

    const date = new Date(iso);

    if (Number.isNaN(date.getTime())) {
        return null;
    }

    const startOfToday = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate(),
    );
    const startOfYesterday = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate() - 1,
    );
    const startOfTarget = new Date(
        date.getFullYear(),
        date.getMonth(),
        date.getDate(),
    );

    if (startOfTarget.getTime() === startOfToday.getTime()) {
        return 'Today';
    }

    if (startOfTarget.getTime() === startOfYesterday.getTime()) {
        return 'Yesterday';
    }

    if (date.getFullYear() === now.getFullYear()) {
        return date.toLocaleDateString(undefined, {
            month: 'short',
            day: 'numeric',
        });
    }

    return date.toLocaleDateString(undefined, {
        month: 'short',
        day: 'numeric',
        year: 'numeric',
    });
}

export function formatMessageTime(iso: string | null | undefined): string {
    if (!iso) {
        return '';
    }

    const date = new Date(iso);

    if (Number.isNaN(date.getTime())) {
        return '';
    }

    return date.toLocaleTimeString(undefined, {
        hour: 'numeric',
        minute: '2-digit',
    });
}

export function stripInlineMarkdownForExport(cell: string): string {
    return parseInlineMarkdown(cell)
        .map((token) => (token.type === 'link' ? token.label : token.content))
        .join('')
        .trim();
}

export function neutralizeSpreadsheetCell(value: string): string {
    if (!value) {
        return '';
    }

    const trimmedStart = value.trimStart();

    if (/^[=+@\t\r]/.test(trimmedStart)) {
        return `'${value}`;
    }

    if (
        trimmedStart.startsWith('-') &&
        !/^-\d[\d,]*(?:\.\d+)?%?$/.test(trimmedStart.trim())
    ) {
        return `'${value}`;
    }

    return value;
}

function escapeCsvCell(raw: string): string {
    const safe = neutralizeSpreadsheetCell(stripInlineMarkdownForExport(raw));

    if (/[",\r\n]/.test(safe)) {
        return `"${safe.replace(/"/g, '""')}"`;
    }

    return safe;
}

export function serializeMarkdownTableToCsv(
    headers: string[],
    rows: ReadonlyArray<{ cells: string[] }>,
): string {
    const lines = [
        headers.map((header) => escapeCsvCell(header)).join(','),
        ...rows.map((row) =>
            headers
                .map((_, colIndex) => escapeCsvCell(row.cells[colIndex] ?? ''))
                .join(','),
        ),
    ];

    return lines.join('\r\n');
}

export function serializeMarkdownTableToTsv(
    headers: string[],
    rows: ReadonlyArray<{ cells: string[] }>,
): string {
    const formatCell = (raw: string): string => {
        const plain = stripInlineMarkdownForExport(raw)
            .replace(/[\t\r\n]+/g, ' ')
            .trim();

        return neutralizeSpreadsheetCell(plain);
    };

    const lines = [
        headers.map((header) => formatCell(header)).join('\t'),
        ...rows.map((row) =>
            headers
                .map((_, colIndex) => formatCell(row.cells[colIndex] ?? ''))
                .join('\t'),
        ),
    ];

    return lines.join('\n');
}

export function mergeDictationTranscript(
    baseText: string,
    spokenText: string,
): string {
    const spoken = spokenText.trim();

    if (!spoken) {
        return baseText;
    }

    if (!baseText) {
        return spoken;
    }

    return /\s$/.test(baseText)
        ? `${baseText}${spoken}`
        : `${baseText} ${spoken}`;
}

export function mapVoiceDictationError(errorCode: string): string | null {
    switch (errorCode) {
        case 'aborted':
            return null;
        case 'no-speech':
            return 'No speech detected. Try again.';
        case 'not-allowed':
        case 'service-not-allowed':
            return 'Microphone access was blocked. Allow microphone permission to dictate.';
        case 'audio-capture':
            return 'No microphone was found on this device.';
        case 'network':
            return 'Voice dictation needs an internet connection.';
        default:
            return 'Voice dictation stopped unexpectedly. Try again.';
    }
}
