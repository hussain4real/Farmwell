export type RouteParam = string | number;

export type QueryValue =
    | string
    | number
    | boolean
    | null
    | undefined
    | Array<string | number | boolean>;

export type QueryParams = Record<string, QueryValue>;

function seg(value: RouteParam): string {
    return encodeURIComponent(String(value));
}

export function withQuery(path: string, query?: QueryParams): string {
    if (!query) {
        return path;
    }

    const params = new URLSearchParams();

    for (const [key, value] of Object.entries(query)) {
        if (value === undefined || value === null || value === '') {
            continue;
        }

        if (Array.isArray(value)) {
            for (const entry of value) {
                params.append(key, String(entry));
            }
        } else {
            params.set(key, String(value));
        }
    }

    const qs = params.toString();

    return qs ? `${path}?${qs}` : path;
}

function teamBase(team: RouteParam): string {
    return `/${seg(team)}`;
}

export const routes = {
    up: () => '/up',
    home: (query?: QueryParams) => withQuery('/', query),
    pricing: () => '/pricing',
    privacy: () => '/privacy',
    terms: () => '/terms',
    sitemap: () => '/sitemap.xml',
    appVersion: () => '/app-version',
    apiVersion: () => '/api/version',

    login: (query?: QueryParams) => withQuery('/login', query),
    loginStore: () => '/login',
    register: (query?: QueryParams) => withQuery('/register', query),
    registerStore: () => '/register',
    logout: () => '/logout',

    password: {
        request: () => '/forgot-password',
        email: () => '/forgot-password',
        reset: (token: RouteParam, query?: QueryParams) =>
            withQuery(`/reset-password/${seg(token)}`, query),
        update: () => '/reset-password',
        confirm: () => '/user/confirm-password',
        confirmStore: () => '/user/confirm-password',
        confirmation: () => '/user/confirmed-password-status',
    },

    twoFactor: {
        login: () => '/two-factor-challenge',
        loginStore: () => '/two-factor-challenge',
        enable: () => '/user/two-factor-authentication',
        confirm: () => '/user/confirmed-two-factor-authentication',
        disable: () => '/user/two-factor-authentication',
        qrCode: () => '/user/two-factor-qr-code',
        secretKey: () => '/user/two-factor-secret-key',
        recoveryCodes: () => '/user/two-factor-recovery-codes',
        regenerateRecoveryCodes: () => '/user/two-factor-recovery-codes',
    },

    passkeys: {
        index: () => '/user/passkeys',
        registerOptions: () => '/user/passkeys/options',
        store: () => '/user/passkeys',
        destroy: (passkey: RouteParam) => `/user/passkeys/${seg(passkey)}`,
        loginOptions: () => '/passkeys/login/options',
        login: () => '/passkeys/login',
    },

    phoneLogin: {
        show: (query?: QueryParams) => withQuery('/login/phone', query),
        send: () => '/login/phone/code',
        verify: () => '/login/phone/verify',
    },

    verification: {
        notice: () => '/email/verify',
        send: () => '/email/verification-notification',
        verify: (id: RouteParam, hash: RouteParam, query?: QueryParams) =>
            withQuery(`/email/verify/${seg(id)}/${seg(hash)}`, query),
    },

    invitations: {
        accept: (invitation: RouteParam) =>
            `/invitations/${seg(invitation)}/accept`,
    },

    settings: {
        index: () => '/settings',
        whatsappAssistant: {
            linkCode: () => '/settings/whatsapp-assistant/link-code',
            preferences: () => '/settings/whatsapp-assistant/preferences',
            destroy: () => '/settings/whatsapp-assistant',
        },
        notifications: {
            edit: () => '/settings/notifications',
            update: () => '/settings/notifications',
            pause: () => '/settings/notifications/pause',
            resume: () => '/settings/notifications/pause',
            subscribe: () => '/settings/notifications/device',
            unsubscribe: () => '/settings/notifications/device',
        },
    },

    profile: {
        edit: () => '/settings/profile',
        update: () => '/settings/profile',
        destroy: () => '/settings/profile',
    },

    security: {
        edit: () => '/settings/security',
    },

    userPassword: {
        update: () => '/settings/password',
    },

    appearance: {
        edit: () => '/settings/appearance',
    },

    teams: {
        index: () => '/settings/teams',
        store: () => '/settings/teams',
        edit: (team: RouteParam) => `/settings/teams/${seg(team)}`,
        update: (team: RouteParam) => `/settings/teams/${seg(team)}`,
        destroy: (team: RouteParam) => `/settings/teams/${seg(team)}`,
        switch: (team: RouteParam) => `/settings/teams/${seg(team)}/switch`,
        settings: {
            update: (
                team: RouteParam,
                settingGroup: RouteParam,
                settingKey: RouteParam,
            ) =>
                `/settings/teams/${seg(team)}/settings/${seg(settingGroup)}/${seg(settingKey)}`,
        },
        members: {
            update: (team: RouteParam, user: RouteParam) =>
                `/settings/teams/${seg(team)}/members/${seg(user)}`,
            destroy: (team: RouteParam, user: RouteParam) =>
                `/settings/teams/${seg(team)}/members/${seg(user)}`,
        },
        invitations: {
            store: (team: RouteParam) =>
                `/settings/teams/${seg(team)}/invitations`,
            destroy: (team: RouteParam, invitation: RouteParam) =>
                `/settings/teams/${seg(team)}/invitations/${seg(invitation)}`,
        },
    },

    platform: {
        index: (query?: QueryParams) => withQuery('/platform', query),
        aiUsage: {
            index: (query?: QueryParams) =>
                withQuery('/platform/ai-usage', query),
            export: (query?: QueryParams) =>
                withQuery('/platform/ai-usage/export', query),
            syncPricing: () => '/platform/ai-usage/sync-pricing',
            backfill: () => '/platform/ai-usage/backfill',
        },
        aiSettings: {
            test: () => '/platform/ai-settings/test',
            update: () => '/platform/ai-settings',
            reset: () => '/platform/ai-settings',
        },
        access: {
            store: () => '/platform/access',
            destroy: () => '/platform/access',
        },
        impersonate: {
            store: () => '/platform/impersonate',
            destroy: () => '/platform/impersonate',
        },
        farms: {
            store: () => '/platform/farms',
            update: (farm: RouteParam) => `/platform/farms/${seg(farm)}`,
            statusUpdate: (farm: RouteParam) =>
                `/platform/farms/${seg(farm)}/status`,
            destroy: (farm: RouteParam) => `/platform/farms/${seg(farm)}`,
        },
        users: {
            update: (user: RouteParam) => `/platform/users/${seg(user)}`,
        },
        memberships: {
            update: (user: RouteParam) =>
                `/platform/users/${seg(user)}/membership`,
        },
        workspaces: {
            planUpdate: (team: RouteParam) =>
                `/platform/workspaces/${seg(team)}/plan`,
        },
    },

    myInvestments: {
        index: (query?: QueryParams) => withQuery('/my-investments', query),
    },

    notifications: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/notifications`, query),
        count: (team: RouteParam) => `${teamBase(team)}/notifications/count`,
        recent: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/notifications/recent`, query),
        readAll: (team: RouteParam) =>
            `${teamBase(team)}/notifications/read-all`,
        open: (team: RouteParam, notification: RouteParam) =>
            `${teamBase(team)}/notifications/${seg(notification)}/open`,
        read: (team: RouteParam, notification: RouteParam) =>
            `${teamBase(team)}/notifications/${seg(notification)}/read`,
        toggleRead: (team: RouteParam, notification: RouteParam) =>
            `${teamBase(team)}/notifications/${seg(notification)}/toggle-read`,
        archive: (team: RouteParam, notification: RouteParam) =>
            `${teamBase(team)}/notifications/${seg(notification)}/archive`,
        unarchive: (team: RouteParam, notification: RouteParam) =>
            `${teamBase(team)}/notifications/${seg(notification)}/unarchive`,
        snooze: (team: RouteParam, notification: RouteParam) =>
            `${teamBase(team)}/notifications/${seg(notification)}/snooze`,
        unsnooze: (team: RouteParam, notification: RouteParam) =>
            `${teamBase(team)}/notifications/${seg(notification)}/unsnooze`,
    },

    dashboard: (team: RouteParam, query?: QueryParams) =>
        withQuery(`${teamBase(team)}/dashboard`, query),

    onboarding: {
        index: (team: RouteParam) => `${teamBase(team)}/onboarding`,
        store: (team: RouteParam) => `${teamBase(team)}/onboarding`,
    },

    sampleFarm: {
        store: (team: RouteParam) => `${teamBase(team)}/sample-farm`,
        destroy: (team: RouteParam) => `${teamBase(team)}/sample-farm`,
    },

    billing: {
        show: (team: RouteParam) => `${teamBase(team)}/billing`,
        trial: (team: RouteParam) => `${teamBase(team)}/billing/trial`,
        checkout: (team: RouteParam) => `${teamBase(team)}/billing/checkout`,
        callback: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/billing/callback`, query),
        manageLink: (team: RouteParam) =>
            `${teamBase(team)}/billing/manage-link`,
        cancel: (team: RouteParam) => `${teamBase(team)}/billing/cancel`,
    },

    farms: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/farms`, query),
        store: (team: RouteParam) => `${teamBase(team)}/farms`,
        show: (team: RouteParam, farm: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/farms/${seg(farm)}`, query),
        update: (team: RouteParam, farm: RouteParam) =>
            `${teamBase(team)}/farms/${seg(farm)}`,
        productionUnits: {
            store: (team: RouteParam, farm: RouteParam) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-units`,
            update: (
                team: RouteParam,
                farm: RouteParam,
                productionUnit: RouteParam,
            ) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-units/${seg(productionUnit)}`,
        },
        productionCycles: {
            store: (team: RouteParam, farm: RouteParam) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-cycles`,
            show: (
                team: RouteParam,
                farm: RouteParam,
                productionCycle: RouteParam,
                query?: QueryParams,
            ) =>
                withQuery(
                    `${teamBase(team)}/farms/${seg(farm)}/production-cycles/${seg(productionCycle)}`,
                    query,
                ),
            update: (
                team: RouteParam,
                farm: RouteParam,
                productionCycle: RouteParam,
            ) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-cycles/${seg(productionCycle)}`,
            summaryPdf: (
                team: RouteParam,
                farm: RouteParam,
                productionCycle: RouteParam,
                query?: QueryParams,
            ) =>
                withQuery(
                    `${teamBase(team)}/farms/${seg(farm)}/production-cycles/${seg(productionCycle)}/summary-pdf`,
                    query,
                ),
            quickEggSaleStore: (
                team: RouteParam,
                farm: RouteParam,
                productionCycle: RouteParam,
            ) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-cycles/${seg(productionCycle)}/quick-egg-sale`,
            productionLogsStore: (
                team: RouteParam,
                farm: RouteParam,
                productionCycle: RouteParam,
            ) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-cycles/${seg(productionCycle)}/production-logs`,
            productionLogsDestroy: (
                team: RouteParam,
                farm: RouteParam,
                productionCycle: RouteParam,
                productionLog: RouteParam,
            ) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-cycles/${seg(productionCycle)}/production-logs/${seg(productionLog)}`,
            gradeTransferStore: (
                team: RouteParam,
                farm: RouteParam,
                productionCycle: RouteParam,
            ) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-cycles/${seg(productionCycle)}/grade-transfer`,
            planChangesStore: (
                team: RouteParam,
                farm: RouteParam,
                productionCycle: RouteParam,
            ) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-cycles/${seg(productionCycle)}/plan-changes`,
            healthPresetsStore: (
                team: RouteParam,
                farm: RouteParam,
                productionCycle: RouteParam,
            ) =>
                `${teamBase(team)}/farms/${seg(farm)}/production-cycles/${seg(productionCycle)}/health-presets`,
        },
    },

    fieldDiary: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/field-diary`, query),
    },

    activityExports: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/field-diary/exports`, query),
        store: (team: RouteParam) => `${teamBase(team)}/field-diary/exports`,
        download: (team: RouteParam, reportArtifact: RouteParam) =>
            `${teamBase(team)}/field-diary/exports/${seg(reportArtifact)}`,
    },

    farmTasks: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/farm-tasks`, query),
        store: (team: RouteParam) => `${teamBase(team)}/farm-tasks`,
        updateStatus: (team: RouteParam, farmTask: RouteParam) =>
            `${teamBase(team)}/farm-tasks/${seg(farmTask)}/status`,
    },

    whatsappIntakes: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/whatsapp-intakes`, query),
        store: (team: RouteParam) => `${teamBase(team)}/whatsapp-intakes`,
        convert: (team: RouteParam, whatsappIntake: RouteParam) =>
            `${teamBase(team)}/whatsapp-intakes/${seg(whatsappIntake)}/convert`,
        reject: (team: RouteParam, whatsappIntake: RouteParam) =>
            `${teamBase(team)}/whatsapp-intakes/${seg(whatsappIntake)}/reject`,
    },

    commodities: {
        store: (team: RouteParam) => `${teamBase(team)}/commodities`,
    },

    farmActivities: {
        store: (team: RouteParam) => `${teamBase(team)}/farm-activities`,
    },

    farmEvidence: {
        show: (team: RouteParam, media: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/evidence/${seg(media)}`, query),
    },

    inventory: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/inventory`, query),
        store: (team: RouteParam) => `${teamBase(team)}/inventory`,
        update: (team: RouteParam, inventoryItem: RouteParam) =>
            `${teamBase(team)}/inventory/${seg(inventoryItem)}`,
        movementsStore: (team: RouteParam, inventoryItem: RouteParam) =>
            `${teamBase(team)}/inventory/${seg(inventoryItem)}/movements`,
    },

    health: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/health`, query),
        store: (team: RouteParam) => `${teamBase(team)}/health`,
        update: (team: RouteParam, healthEvent: RouteParam) =>
            `${teamBase(team)}/health/${seg(healthEvent)}`,
    },

    finance: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/finance`, query),
        settings: {
            currencyUpdate: (team: RouteParam) =>
                `${teamBase(team)}/finance/settings/currency`,
        },
        budgets: {
            index: (team: RouteParam, query?: QueryParams) =>
                withQuery(`${teamBase(team)}/finance/budgets`, query),
            store: (team: RouteParam) => `${teamBase(team)}/finance/budgets`,
            update: (team: RouteParam, budget: RouteParam) =>
                `${teamBase(team)}/finance/budgets/${seg(budget)}`,
        },
        budgetLines: {
            store: (team: RouteParam, budget: RouteParam) =>
                `${teamBase(team)}/finance/budgets/${seg(budget)}/lines`,
            update: (team: RouteParam, budget: RouteParam, line: RouteParam) =>
                `${teamBase(team)}/finance/budgets/${seg(budget)}/lines/${seg(line)}`,
        },
        budgetExports: {
            index: (
                team: RouteParam,
                budget: RouteParam,
                query?: QueryParams,
            ) =>
                withQuery(
                    `${teamBase(team)}/finance/budgets/${seg(budget)}/exports`,
                    query,
                ),
            store: (team: RouteParam, budget: RouteParam) =>
                `${teamBase(team)}/finance/budgets/${seg(budget)}/exports`,
            download: (
                team: RouteParam,
                budget: RouteParam,
                reportArtifact: RouteParam,
            ) =>
                `${teamBase(team)}/finance/budgets/${seg(budget)}/exports/${seg(reportArtifact)}`,
        },
        expenses: {
            index: (team: RouteParam, query?: QueryParams) =>
                withQuery(`${teamBase(team)}/finance/expenses`, query),
            store: (team: RouteParam) => `${teamBase(team)}/finance/expenses`,
            update: (team: RouteParam, expense: RouteParam) =>
                `${teamBase(team)}/finance/expenses/${seg(expense)}`,
            applySuggestedCategory: (team: RouteParam, expense: RouteParam) =>
                `${teamBase(team)}/finance/expenses/${seg(expense)}/suggested-category`,
        },
        fundingPhases: {
            index: (team: RouteParam, query?: QueryParams) =>
                withQuery(`${teamBase(team)}/finance/funding-phases`, query),
            store: (team: RouteParam) =>
                `${teamBase(team)}/finance/funding-phases`,
            update: (team: RouteParam, fundingPhase: RouteParam) =>
                `${teamBase(team)}/finance/funding-phases/${seg(fundingPhase)}`,
            submit: (team: RouteParam, fundingPhase: RouteParam) =>
                `${teamBase(team)}/finance/funding-phases/${seg(fundingPhase)}/submit`,
            release: (team: RouteParam, fundingPhase: RouteParam) =>
                `${teamBase(team)}/finance/funding-phases/${seg(fundingPhase)}/release`,
        },
        externalTransfers: {
            index: (team: RouteParam, query?: QueryParams) =>
                withQuery(
                    `${teamBase(team)}/finance/external-transfers`,
                    query,
                ),
            store: (team: RouteParam) =>
                `${teamBase(team)}/finance/external-transfers`,
            reconciliationsStore: (
                team: RouteParam,
                externalTransfer: RouteParam,
            ) =>
                `${teamBase(team)}/finance/external-transfers/${seg(externalTransfer)}/reconciliations`,
        },
        evidence: {
            show: (team: RouteParam, media: RouteParam, query?: QueryParams) =>
                withQuery(
                    `${teamBase(team)}/finance/evidence/${seg(media)}`,
                    query,
                ),
            reverify: (team: RouteParam, media: RouteParam) =>
                `${teamBase(team)}/finance/evidence/${seg(media)}/reverify`,
        },
    },

    harvests: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/harvests`, query),
        store: (team: RouteParam) => `${teamBase(team)}/harvests`,
        salesStore: (team: RouteParam) => `${teamBase(team)}/harvests/sales`,
        exports: {
            index: (team: RouteParam, query?: QueryParams) =>
                withQuery(`${teamBase(team)}/harvests/exports`, query),
            store: (team: RouteParam) => `${teamBase(team)}/harvests/exports`,
            download: (team: RouteParam, reportArtifact: RouteParam) =>
                `${teamBase(team)}/harvests/exports/${seg(reportArtifact)}`,
        },
        salesExports: {
            index: (team: RouteParam, query?: QueryParams) =>
                withQuery(`${teamBase(team)}/harvests/sales/exports`, query),
            store: (team: RouteParam) =>
                `${teamBase(team)}/harvests/sales/exports`,
            download: (team: RouteParam, reportArtifact: RouteParam) =>
                `${teamBase(team)}/harvests/sales/exports/${seg(reportArtifact)}`,
        },
        distributionExports: {
            index: (team: RouteParam, query?: QueryParams) =>
                withQuery(
                    `${teamBase(team)}/harvests/distributions/exports`,
                    query,
                ),
            store: (team: RouteParam) =>
                `${teamBase(team)}/harvests/distributions/exports`,
            download: (team: RouteParam, reportArtifact: RouteParam) =>
                `${teamBase(team)}/harvests/distributions/exports/${seg(reportArtifact)}`,
        },
    },

    investors: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/investors`, query),
        agreements: {
            store: (team: RouteParam) =>
                `${teamBase(team)}/investors/agreements`,
            update: (team: RouteParam, agreement: RouteParam) =>
                `${teamBase(team)}/investors/agreements/${seg(agreement)}`,
            documentsStore: (team: RouteParam, agreement: RouteParam) =>
                `${teamBase(team)}/investors/agreements/${seg(agreement)}/documents`,
        },
        approvalSettingsUpdate: (team: RouteParam) =>
            `${teamBase(team)}/investors/approval-settings`,
        approvals: {
            index: (team: RouteParam, query?: QueryParams) =>
                withQuery(`${teamBase(team)}/investors/approvals`, query),
            decisionsStore: (team: RouteParam, approvalRequest: RouteParam) =>
                `${teamBase(team)}/investors/approvals/${seg(approvalRequest)}/decisions`,
            repliesStore: (team: RouteParam, approvalRequest: RouteParam) =>
                `${teamBase(team)}/investors/approvals/${seg(approvalRequest)}/replies`,
        },
    },

    investorPortal: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/investor-portal`, query),
    },

    investorStatements: {
        index: (team: RouteParam, agreement: RouteParam, query?: QueryParams) =>
            withQuery(
                `${teamBase(team)}/investor-portal/${seg(agreement)}/statements`,
                query,
            ),
        store: (team: RouteParam, agreement: RouteParam) =>
            `${teamBase(team)}/investor-portal/${seg(agreement)}/statements`,
        download: (
            team: RouteParam,
            agreement: RouteParam,
            reportArtifact: RouteParam,
        ) =>
            `${teamBase(team)}/investor-portal/${seg(agreement)}/statements/${seg(reportArtifact)}`,
    },

    investorComments: {
        store: (team: RouteParam, agreement: RouteParam) =>
            `${teamBase(team)}/investor-agreements/${seg(agreement)}/comments`,
    },

    investorEvidence: {
        show: (team: RouteParam, media: RouteParam, query?: QueryParams) =>
            withQuery(
                `${teamBase(team)}/investor-evidence/${seg(media)}`,
                query,
            ),
    },

    assistant: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/assistant`, query),
        messagesStore: (team: RouteParam) =>
            `${teamBase(team)}/assistant/messages`,
        attachmentsShow: (
            team: RouteParam,
            message: RouteParam,
            index: RouteParam,
        ) =>
            `${teamBase(team)}/assistant/messages/${seg(message)}/attachments/${seg(index)}`,
        suggestionsIndex: (team: RouteParam, conversation: RouteParam) =>
            `${teamBase(team)}/assistant/conversations/${seg(conversation)}/suggestions`,
        approvalsStore: (team: RouteParam, conversation: RouteParam) =>
            `${teamBase(team)}/assistant/conversations/${seg(conversation)}/approvals`,
        conversationsIndex: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/assistant/conversations`, query),
        conversationsUpdate: (team: RouteParam, conversation: RouteParam) =>
            `${teamBase(team)}/assistant/conversations/${seg(conversation)}`,
        conversationsDestroy: (team: RouteParam, conversation: RouteParam) =>
            `${teamBase(team)}/assistant/conversations/${seg(conversation)}`,
    },

    aiSummaries: {
        index: (team: RouteParam, query?: QueryParams) =>
            withQuery(`${teamBase(team)}/ai-summaries`, query),
        store: (team: RouteParam) => `${teamBase(team)}/ai-summaries`,
        review: (team: RouteParam, aiSummary: RouteParam) =>
            `${teamBase(team)}/ai-summaries/${seg(aiSummary)}`,
        publish: (team: RouteParam, aiSummary: RouteParam) =>
            `${teamBase(team)}/ai-summaries/${seg(aiSummary)}/publish`,
        withdraw: (team: RouteParam, aiSummary: RouteParam) =>
            `${teamBase(team)}/ai-summaries/${seg(aiSummary)}/withdraw`,
    },

    webhooks: {
        whatsappVerify: () => '/webhooks/whatsapp',
        whatsappReceive: () => '/webhooks/whatsapp',
    },

    broadcasting: {
        auth: () => '/broadcasting/auth',
    },
} as const;

export default routes;
