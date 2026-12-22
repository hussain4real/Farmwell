import type { InertiaLinkProps } from '@inertiajs/react';
import { usePage } from '@inertiajs/react';
import { useCallback, useMemo } from 'react';
import { toUrl } from '@/lib/utils';

export type UseCurrentUrlReturn = {
    currentUrl: string;
    isCurrentUrl: (
        urlToCheck: NonNullable<InertiaLinkProps['href']>,
        currentUrl?: string,
        startsWith?: boolean,
    ) => boolean;
    isCurrentOrParentUrl: (
        urlToCheck: NonNullable<InertiaLinkProps['href']>,
        currentUrl?: string,
    ) => boolean;
    whenCurrentUrl: <T, F = null>(
        urlToCheck: NonNullable<InertiaLinkProps['href']>,
        ifTrue: T,
        ifFalse?: F,
    ) => T | F;
};

export function useCurrentUrl(): UseCurrentUrlReturn {
    const page = usePage();
    const currentUrl = useMemo(
        () =>
            new URL(
                page.url,
                typeof window !== 'undefined'
                    ? window.location.origin
                    : 'http://localhost',
            ).pathname,
        [page.url],
    );

    const isCurrentUrl = useCallback(
        (
            urlToCheck: NonNullable<InertiaLinkProps['href']>,
            overrideCurrentUrl?: string,
            startsWith: boolean = false,
        ) => {
            const urlToCompare = overrideCurrentUrl ?? currentUrl;
            const urlString = toUrl(urlToCheck);

            const comparePath = (path: string): boolean =>
                startsWith
                    ? urlToCompare.startsWith(path)
                    : path === urlToCompare;

            if (!urlString.startsWith('http')) {
                return comparePath(urlString);
            }

            try {
                const absoluteUrl = new URL(urlString);

                return comparePath(absoluteUrl.pathname);
            } catch {
                return false;
            }
        },
        [currentUrl],
    );

    const isCurrentOrParentUrl = useCallback(
        (
            urlToCheck: NonNullable<InertiaLinkProps['href']>,
            overrideCurrentUrl?: string,
        ) => {
            return isCurrentUrl(urlToCheck, overrideCurrentUrl, true);
        },
        [isCurrentUrl],
    );

    const whenCurrentUrl = useCallback(
        <T, F = null>(
            urlToCheck: NonNullable<InertiaLinkProps['href']>,
            ifTrue: T,
            ifFalse: F = null as F,
        ): T | F => {
            return isCurrentUrl(urlToCheck) ? ifTrue : ifFalse;
        },
        [isCurrentUrl],
    );

    return {
        currentUrl,
        isCurrentUrl,
        isCurrentOrParentUrl,
        whenCurrentUrl,
    };
}
