import { usePage } from '@inertiajs/react';
import { ChevronsUpDown } from 'lucide-react';
import { UserInfo } from '@/components/common/UserInfo';
import { UserMenuContent } from '@/components/common/UserMenuContent';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import {
    SidebarMenu,
    SidebarMenuButton,
    SidebarMenuItem,
    useSidebar,
} from '@/components/ui/sidebar';

export function NavUser() {
    const page = usePage();
    const user = page.props.auth?.user;
    const currentTeam = page.props.currentTeam ?? null;
    const { isMobile, setOpenMobile, state } = useSidebar();

    if (!user) {
        return null;
    }

    const side = isMobile
        ? 'bottom'
        : state === 'collapsed'
          ? 'left'
          : 'bottom';

    return (
        <SidebarMenu>
            <SidebarMenuItem>
                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <SidebarMenuButton
                            size="lg"
                            className="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground"
                            data-test="sidebar-menu-button"
                        >
                            <UserInfo user={user} team={currentTeam} />
                            <ChevronsUpDown className="ml-auto size-4" />
                        </SidebarMenuButton>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent
                        className="w-(--radix-dropdown-menu-trigger-width) min-w-56 rounded-lg"
                        side={side}
                        align="end"
                        sideOffset={4}
                    >
                        <UserMenuContent
                            user={user}
                            onSelect={() => setOpenMobile(false)}
                        />
                    </DropdownMenuContent>
                </DropdownMenu>
            </SidebarMenuItem>
        </SidebarMenu>
    );
}

export default NavUser;
