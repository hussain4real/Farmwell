import type { Auth } from '@/types/auth';
import type { Team, TeamFeatures, TeamPermissions } from '@/types/teams';

// Extend ImportMeta interface for Vite...
declare module 'vite/client' {
    interface ImportMetaEnv {
        readonly VITE_APP_NAME: string;
        [key: string]: string | boolean | undefined;
    }

    interface ImportMeta {
        readonly env: ImportMetaEnv;
        readonly glob: <T>(pattern: string) => Record<string, () => Promise<T>>;
    }
}

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: {
            name: string;
            gaMeasurementId?: string;
            gtmContainerId?: string;
            status?: string | null;
            auth: Auth;
            sidebarOpen: boolean;
            canManagePlatform: boolean;
            platformAccess: {
                id: string;
                team_id: number;
                team_name: string;
                team_slug: string;
                reason: string;
                expires_at: number;
            } | null;
            platformImpersonation: {
                id: string;
                impersonator_id: number;
                impersonator_name: string;
                target_user_id: number;
                target_user_name: string;
                target_user_email: string | null;
                reason: string;
                started_at: number;
                expires_at: number;
            } | null;
            currentTeam: Team | null;
            currentTeamPermissions: TeamPermissions | null;
            currentTeamFeatures: TeamFeatures | null;
            teams: Team[];
            [key: string]: unknown;
        };
        layoutProps: {
            breadcrumbs?: Array<{ title: string; href: string }>;
            title?: string;
            description?: string;
        };
    }
}
