import { router } from '@inertiajs/react';
import { ArrowDown, LoaderCircle, RefreshCw } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { applyAppUpdate, checkForAppUpdate } from '@/lib/appUpdates';

const PULL_THRESHOLD = 72;
const MAX_PULL_DISTANCE = 112;

type StandaloneNavigator = Navigator & {
    standalone?: boolean;
};

function shouldEnableCustomPullToRefresh(): boolean {
    if (typeof window === 'undefined' || typeof navigator === 'undefined') {
        return false;
    }

    const iosStandalone =
        (navigator as StandaloneNavigator).standalone === true;
    const isAppleTouch =
        /iPad|iPhone|iPod/i.test(navigator.userAgent) ||
        (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
    const isStandaloneDisplay = window.matchMedia?.(
        '(display-mode: standalone)',
    ).matches;

    return iosStandalone || (isStandaloneDisplay && isAppleTouch);
}

function hasOpenModalOrSheet(): boolean {
    return Boolean(
        document.querySelector(
            '[role="dialog"], dialog[open], [data-slot="sheet-content"][data-state="open"]',
        ),
    );
}

export function PwaPullToRefresh() {
    const [isRefreshing, setIsRefreshing] = useState(false);
    const [pullDistance, setPullDistance] = useState(0);
    const isTrackingRef = useRef(false);
    const isRefreshingRef = useRef(false);
    const pullDistanceRef = useRef(0);
    const startYRef = useRef(0);

    useEffect(() => {
        if (!shouldEnableCustomPullToRefresh()) {
            return;
        }

        const triggerRefresh = async () => {
            if (isRefreshingRef.current) {
                return;
            }

            isRefreshingRef.current = true;
            setIsRefreshing(true);
            pullDistanceRef.current = PULL_THRESHOLD;
            setPullDistance(PULL_THRESHOLD);

            try {
                const hasUpdate = await checkForAppUpdate({
                    force: true,
                    prompt: false,
                });

                if (hasUpdate) {
                    await applyAppUpdate();

                    return;
                }
            } catch {
                // Fall through to reloading current Inertia props when offline/unavailable.
            }

            router.reload({
                onFinish: () => {
                    isRefreshingRef.current = false;
                    pullDistanceRef.current = 0;
                    setIsRefreshing(false);
                    setPullDistance(0);
                },
            });
        };

        const onTouchStart = (event: TouchEvent) => {
            if (
                isRefreshingRef.current ||
                event.touches.length !== 1 ||
                window.scrollY > 0 ||
                hasOpenModalOrSheet()
            ) {
                isTrackingRef.current = false;

                return;
            }

            startYRef.current = event.touches[0].clientY;
            isTrackingRef.current = true;
            pullDistanceRef.current = 0;
            setPullDistance(0);
        };

        const onTouchMove = (event: TouchEvent) => {
            if (!isTrackingRef.current || event.touches.length !== 1) {
                return;
            }

            if (window.scrollY > 0) {
                isTrackingRef.current = false;
                pullDistanceRef.current = 0;
                setPullDistance(0);

                return;
            }

            const delta = event.touches[0].clientY - startYRef.current;

            if (delta <= 0) {
                pullDistanceRef.current = 0;
                setPullDistance(0);

                return;
            }

            const nextDistance = Math.min(delta * 0.55, MAX_PULL_DISTANCE);
            pullDistanceRef.current = nextDistance;
            setPullDistance(nextDistance);
        };

        const onTouchEnd = () => {
            if (!isTrackingRef.current) {
                return;
            }

            isTrackingRef.current = false;

            if (pullDistanceRef.current >= PULL_THRESHOLD) {
                void triggerRefresh();

                return;
            }

            pullDistanceRef.current = 0;
            setPullDistance(0);
        };

        window.addEventListener('touchstart', onTouchStart, { passive: true });
        window.addEventListener('touchmove', onTouchMove, { passive: true });
        window.addEventListener('touchend', onTouchEnd, { passive: true });
        window.addEventListener('touchcancel', onTouchEnd, { passive: true });

        return () => {
            window.removeEventListener('touchstart', onTouchStart);
            window.removeEventListener('touchmove', onTouchMove);
            window.removeEventListener('touchend', onTouchEnd);
            window.removeEventListener('touchcancel', onTouchEnd);
        };
    }, []);

    const isVisible = isRefreshing || pullDistance > 12;

    if (!isVisible) {
        return null;
    }

    const isReadyToRelease = pullDistance >= PULL_THRESHOLD;
    const indicatorOffset = isRefreshing ? 16 : Math.min(pullDistance - 28, 36);

    return (
        <div
            aria-live="polite"
            className="pointer-events-none fixed inset-x-0 top-[env(safe-area-inset-top)] z-50 flex justify-center transition-transform duration-150"
            style={{ transform: `translateY(${indicatorOffset}px)` }}
        >
            <div className="flex items-center gap-2 rounded-full border bg-background/95 px-3.5 py-1.5 text-xs font-medium text-foreground shadow-md backdrop-blur-sm">
                {isRefreshing ? (
                    <LoaderCircle className="size-3.5 animate-spin text-primary" />
                ) : isReadyToRelease ? (
                    <RefreshCw className="size-3.5 text-primary" />
                ) : (
                    <ArrowDown className="size-3.5 text-muted-foreground" />
                )}
                <span>
                    {isRefreshing
                        ? 'Refreshing…'
                        : isReadyToRelease
                          ? 'Release to refresh'
                          : 'Pull to refresh'}
                </span>
            </div>
        </div>
    );
}

export default PwaPullToRefresh;
