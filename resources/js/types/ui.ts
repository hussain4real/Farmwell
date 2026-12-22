export type Appearance = 'light' | 'dark' | 'system';
export type ResolvedAppearance = 'light' | 'dark';

export type AppVariant = 'header' | 'sidebar';

export type FlashToastData = Record<
    string,
    string | number | boolean | null | undefined
>;

export type FlashToastAction = {
    label: string;
    url: string;
    method?: 'get' | 'post' | 'put' | 'patch' | 'delete';
    data?: FlashToastData;
    preserveScroll?: boolean;
};

export type FlashToast = {
    type: 'success' | 'info' | 'warning' | 'error';
    message: string;
    description?: string;
    duration?: number;
    action?: FlashToastAction;
    cancel?: {
        label: string;
    };
};

export type NotificationCategory = 'finance' | 'operations';
export type NotificationFilter = 'all' | 'unread' | 'snoozed' | 'archived';
export type SnoozePreset = '1h' | '3h' | 'tomorrow' | 'next_week';
export type PausePreset = '30m' | '1h' | '2h' | 'tomorrow';

export type NotificationEntry = {
    id: number;
    kind: string;
    category: NotificationCategory;
    title: string;
    summary: string | null;
    statusLabel: string | null;
    statusTone: 'success' | 'destructive' | 'warning' | 'secondary' | null;
    createdAt: string | null;
    readAt: string | null;
    archivedAt: string | null;
    snoozedUntil: string | null;
    isSnoozed: boolean;
};

export type NotificationPreferencesData = {
    channels: {
        finance: {
            inApp: true;
            email: boolean;
            push: boolean;
            whatsapp: boolean;
        };
        operations: {
            inApp: true;
            email: boolean;
            push: boolean;
            whatsapp: boolean;
        };
    };
    quietHours: {
        enabled: boolean;
        start: string;
        end: string;
    };
    timezone: string;
    pausedUntil: string | null;
};

export type WhatsappNotificationChannelStatus = {
    enabled: boolean;
    linked: boolean;
    maskedPhone: string | null;
    templateConfigured: boolean;
};

export type PaginationLink = {
    url: string | null;
    label: string;
    active: boolean;
};

export type Paginator<T> = {
    data: T[];
    total: number;
    per_page: number;
    current_page: number;
    last_page: number;
    from?: number | null;
    to?: number | null;
    path?: string;
    first_page_url?: string | null;
    last_page_url?: string | null;
    next_page_url?: string | null;
    prev_page_url?: string | null;
    links: PaginationLink[];
};
