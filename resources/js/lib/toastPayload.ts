import type { FlashToastAction, FlashToastData } from '../types/ui';

export function isSafeSameOriginUrl(
    rawUrl: string,
    currentOrigin: string,
): boolean {
    const trimmed = rawUrl.trim();

    if (!trimmed || trimmed.startsWith('//')) {
        return false;
    }

    try {
        const parsed = new URL(trimmed, currentOrigin);

        return (
            parsed.origin === currentOrigin &&
            (parsed.protocol === 'http:' || parsed.protocol === 'https:')
        );
    } catch {
        return false;
    }
}

export function invokeToastAction(
    action: FlashToastAction,
    visit: (
        url: string,
        options: {
            method: 'get' | 'post' | 'put' | 'patch' | 'delete';
            data?: FlashToastData;
            preserveScroll: boolean;
        },
    ) => void,
    onAction?: () => void,
    currentOrigin = typeof window !== 'undefined' ? window.location.origin : '',
): boolean {
    if (onAction) {
        onAction();

        return true;
    }

    if (!currentOrigin || !isSafeSameOriginUrl(action.url, currentOrigin)) {
        return false;
    }

    visit(action.url, {
        method: action.method ?? 'get',
        data: action.data,
        preserveScroll: action.preserveScroll ?? true,
    });

    return true;
}
