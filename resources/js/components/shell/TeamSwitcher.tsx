import { router, usePage } from '@inertiajs/react';
import { Check, ChevronsUpDown, Plus, Users } from 'lucide-react';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useHydratedMediaQuery } from '@/hooks/useHydratedMediaQuery';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type { Team } from '@/types';
import { CreateTeamModal } from './CreateTeamModal';

export type TeamSwitcherProps = {
    inHeader?: boolean;
};

export function TeamSwitcher({ inHeader = false }: TeamSwitcherProps) {
    const page = usePage();
    const isMobile = useHydratedMediaQuery('(max-width: 767px)');
    const currentTeam = page.props.currentTeam ?? null;
    const teams = page.props.teams ?? [];

    const menuContentClass = inHeader
        ? 'w-64'
        : 'w-(--radix-dropdown-menu-trigger-width) min-w-64 rounded-lg';
    const teamItemClass = inHeader
        ? 'cursor-pointer gap-2'
        : 'cursor-pointer gap-2 p-2';
    const checkIconClass = inHeader ? 'ml-auto size-4' : 'ml-auto h-4 w-4';
    const plusIconClass = inHeader ? 'size-4' : 'h-4 w-4';

    const switchTeam = (team: Team) => {
        const previousTeamSlug = currentTeam?.slug;

        router.post(
            routes.teams.switch(team.slug),
            {},
            {
                onFinish: () => {
                    if (!previousTeamSlug || typeof window === 'undefined') {
                        router.reload();

                        return;
                    }

                    const currentUrl = `${window.location.pathname}${window.location.search}${window.location.hash}`;
                    const segment = `/${previousTeamSlug}`;

                    if (
                        currentUrl === segment ||
                        currentUrl.startsWith(`${segment}/`) ||
                        currentUrl.startsWith(`${segment}?`) ||
                        currentUrl.startsWith(`${segment}#`)
                    ) {
                        router.visit(
                            currentUrl.replace(segment, `/${team.slug}`),
                            { replace: true },
                        );

                        return;
                    }

                    router.reload();
                },
            },
        );
    };

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button
                    data-test="team-switcher-trigger"
                    variant="ghost"
                    className={
                        inHeader
                            ? 'h-8 gap-1 px-2'
                            : 'w-full justify-start px-2 has-[>svg]:px-2 data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground'
                    }
                >
                    <Users
                        className={
                            inHeader
                                ? 'hidden'
                                : 'hidden size-4 shrink-0 group-data-[collapsible=icon]:block'
                        }
                    />
                    <div
                        className={
                            inHeader
                                ? 'grid flex-1 text-left text-sm leading-tight'
                                : 'grid flex-1 text-left text-sm leading-tight group-data-[collapsible=icon]:hidden'
                        }
                    >
                        <span
                            className={
                                inHeader
                                    ? 'max-w-[120px] truncate font-medium'
                                    : 'truncate font-semibold'
                            }
                        >
                            {currentTeam?.name ?? 'Select team'}
                        </span>
                    </div>
                    <ChevronsUpDown
                        className={
                            inHeader
                                ? 'size-4 opacity-50'
                                : 'ml-auto group-data-[collapsible=icon]:hidden'
                        }
                    />
                </Button>
            </DropdownMenuTrigger>

            <DropdownMenuContent
                className={menuContentClass}
                side={inHeader ? undefined : isMobile ? 'bottom' : 'right'}
                align={inHeader ? 'end' : 'start'}
                sideOffset={inHeader ? undefined : 4}
            >
                <DropdownMenuLabel className="text-xs text-muted-foreground">
                    Farms
                </DropdownMenuLabel>
                {teams.map((team) => (
                    <DropdownMenuItem
                        key={team.id}
                        data-test="team-switcher-item"
                        className={cn(teamItemClass)}
                        onSelect={() => switchTeam(team)}
                    >
                        <span className="truncate">{team.name}</span>
                        {team.role === 'investor' && (
                            <span className="rounded-full bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-950/70 dark:text-emerald-300">
                                Investor
                            </span>
                        )}
                        {currentTeam?.id === team.id && (
                            <Check className={checkIconClass} />
                        )}
                    </DropdownMenuItem>
                ))}
                <DropdownMenuSeparator />
                <CreateTeamModal>
                    <DropdownMenuItem
                        data-test="team-switcher-new-team"
                        className={teamItemClass}
                        onSelect={(event) => event.preventDefault()}
                    >
                        <Plus className={plusIconClass} />
                        <span className="text-muted-foreground">New Farm</span>
                    </DropdownMenuItem>
                </CreateTeamModal>
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

export default TeamSwitcher;
