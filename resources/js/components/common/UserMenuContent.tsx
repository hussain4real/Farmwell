import { Link, router } from '@inertiajs/react';
import { LogOut, Settings } from 'lucide-react';
import {
    DropdownMenuGroup,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
} from '@/components/ui/dropdown-menu';
import { clearAssistantDrafts } from '@/lib/assistantUi';
import { routes } from '@/routes';
import type { User } from '@/types';
import { UserInfo } from './UserInfo';

export type UserMenuContentProps = {
    user: User;
    onSelect?: () => void;
};

export function UserMenuContent({ user, onSelect }: UserMenuContentProps) {
    const handleLogout = () => {
        clearAssistantDrafts();
        onSelect?.();
        router.flushAll();
    };

    return (
        <>
            <DropdownMenuLabel className="p-0 font-normal">
                <div className="flex items-center gap-2 px-1 py-1.5 text-left text-sm">
                    <UserInfo user={user} showEmail />
                </div>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
                <DropdownMenuItem asChild>
                    <Link
                        className="block w-full cursor-pointer"
                        href={routes.profile.edit()}
                        prefetch
                        onClick={() => onSelect?.()}
                    >
                        <Settings className="mr-2 h-4 w-4" />
                        Settings
                    </Link>
                </DropdownMenuItem>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuItem asChild>
                <Link
                    className="block w-full cursor-pointer"
                    href={routes.logout()}
                    method="post"
                    as="button"
                    data-test="logout-button"
                    onClick={handleLogout}
                >
                    <LogOut className="mr-2 h-4 w-4" />
                    Log out
                </Link>
            </DropdownMenuItem>
        </>
    );
}

export default UserMenuContent;
