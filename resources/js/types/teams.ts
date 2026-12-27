export type TeamRole = 'owner' | 'admin' | 'member' | 'operator' | 'investor';

export type Team = {
    id: number;
    name: string;
    slug: string;
    isPersonal: boolean;
    role?: TeamRole;
    roleLabel?: string;
    isCurrent?: boolean;
};

export type TeamMember = {
    id: number;
    name: string;
    email: string | null;
    avatar?: string | null;
    role: TeamRole;
    role_label: string;
};

export type TeamInvitation = {
    phone: string | null;
    phone_url: string | null;
    code: string;
    email: string | null;
    role: TeamRole;
    role_label: string;
    created_at: string;
};

export type TeamPermissions = {
    canUpdateTeam: boolean;
    canDeleteTeam: boolean;
    canAddMember: boolean;
    canUpdateMember: boolean;
    canRemoveMember: boolean;
    canCreateInvitation: boolean;
    canCancelInvitation: boolean;
    canManageSettings: boolean;
    canViewAuditEvents: boolean;
    canViewFarmOperations: boolean;
    canManageFarmOperations: boolean;
    canManageFieldWork: boolean;
    canViewFinance: boolean;
    canManageFinance: boolean;
    canViewInvestorPortal: boolean;
    canViewInvestorAgreements: boolean;
    canManageInvestorAgreements: boolean;
    canViewApprovalRequests: boolean;
    canManageApprovalRequests: boolean;
};

export type RoleOption = {
    value: TeamRole;
    label: string;
};

export type WorkspacePlanSummary = {
    key: 'starter' | 'pro' | 'investor';
    label: string;
    description: string;
    maxFarms: number | null;
    maxMembers: number | null;
    allowsPhoneInvitations: boolean;
    allowsAiSummaries: boolean;
    allowsInvestorMode: boolean;
    allowsAssistant: boolean;
};

export type WorkspaceBillingSummary = {
    status:
        | 'trialing'
        | 'active'
        | 'non_renewing'
        | 'past_due'
        | 'canceled'
        | 'expired'
        | 'free';
    basePlan: 'starter' | 'pro' | 'investor';
    effectivePlan: 'starter' | 'pro' | 'investor';
    isTrialing: boolean;
    trialDaysRemaining: number;
    trialEndsAt: string | null;
    hasUsedTrial: boolean;
    billingInterval: 'monthly' | 'annual' | null;
    currentPeriodEnd: string | null;
    pastDue: boolean;
    starterAiUsed: number;
    starterAiLimit: number;
    canUseAssistant: boolean;
    paystackEnabled: boolean;
};

export type PublicPlanPrice = {
    key: 'starter' | 'pro' | 'investor';
    label: string;
    tagline: string;
    monthlyNgnMinor: number;
    annualNgnMinor: number;
    monthlyUsdDisplay: number;
    annualUsdDisplay: number;
    popular?: boolean;
    checkoutAvailableMonthly?: boolean;
    checkoutAvailableAnnual?: boolean;
};

export type PublicPricingCatalog = {
    trialDays: number;
    starterAiMonthlyLimit: number;
    supportEmail: string;
    whatsappSalesUrl: string | null;
    paystackEnabled: boolean;
    plans: PublicPlanPrice[];
};

export type BillingTransactionItem = {
    id: number;
    reference: string;
    plan: string;
    billingInterval: string;
    amountMinor: number;
    currency: string;
    status: string;
    paidAt: string | null;
    createdAt: string;
};

export type TeamFeatures = {
    investorMode: boolean;
    needsOnboarding: boolean;
    plan?: WorkspacePlanSummary;
    canAddFarm?: boolean;
    hasSampleFarm?: boolean;
    farmCount?: number;
    usedSeatCount?: number;
    billing?: WorkspaceBillingSummary;
};
