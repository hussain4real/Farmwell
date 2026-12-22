import { Sprout } from 'lucide-react';

export function AppLogo() {
    return (
        <>
            <div className="flex aspect-square size-9 items-center justify-center rounded-lg bg-[#214d40] text-white">
                <Sprout className="size-5" />
            </div>
            <div className="ml-2 grid flex-1 text-left">
                <span className="truncate text-base leading-tight font-semibold tracking-tight">
                    Farmwell
                </span>
                <span className="truncate text-xs text-muted-foreground">
                    Farm management
                </span>
            </div>
        </>
    );
}

export default AppLogo;
