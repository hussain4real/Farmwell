import { useCallback, useEffect, useState } from 'react';
import type { Appearance, ResolvedAppearance } from '@/types';

export type { Appearance, ResolvedAppearance };

export type UseAppearanceReturn = {
    appearance: Appearance;
    resolvedAppearance: ResolvedAppearance;
    updateAppearance: (value: Appearance) => void;
};

export function updateTheme(value: Appearance): void {
    if (typeof window === 'undefined') {
        return;
    }

    if (value === 'system') {
        const mediaQueryList = window.matchMedia(
            '(prefers-color-scheme: dark)',
        );
        const systemTheme = mediaQueryList.matches ? 'dark' : 'light';

        document.documentElement.classList.toggle(
            'dark',
            systemTheme === 'dark',
        );
    } else {
        document.documentElement.classList.toggle('dark', value === 'dark');
    }
}

const setCookie = (name: string, value: string, days = 365) => {
    if (typeof document === 'undefined') {
        return;
    }

    const maxAge = days * 24 * 60 * 60;

    document.cookie = `${name}=${value};path=/;max-age=${maxAge};SameSite=Lax`;
};

const mediaQuery = () => {
    if (typeof window === 'undefined') {
        return null;
    }

    return window.matchMedia('(prefers-color-scheme: dark)');
};

const getStoredAppearance = (): Appearance | null => {
    if (typeof window === 'undefined') {
        return null;
    }

    return localStorage.getItem('appearance') as Appearance | null;
};

const prefersDark = (): boolean => {
    if (typeof window === 'undefined') {
        return false;
    }

    return window.matchMedia('(prefers-color-scheme: dark)').matches;
};

let currentAppearance: Appearance = 'system';
const listeners = new Set<(value: Appearance) => void>();
let initialized = false;

const resolveAppearance = (value: Appearance): ResolvedAppearance => {
    if (value === 'system') {
        return prefersDark() ? 'dark' : 'light';
    }

    return value;
};

const notifyListeners = () => {
    for (const listener of listeners) {
        listener(currentAppearance);
    }
};

const handleSystemThemeChange = () => {
    const savedAppearance = getStoredAppearance() || 'system';
    updateTheme(savedAppearance);
    notifyListeners();
};

export function initializeTheme(): void {
    if (typeof window === 'undefined') {
        return;
    }

    const savedAppearance = getStoredAppearance();
    currentAppearance = savedAppearance || 'system';
    updateTheme(currentAppearance);

    if (!initialized) {
        initialized = true;
        mediaQuery()?.addEventListener('change', handleSystemThemeChange);
    }
}

export function useAppearance(): UseAppearanceReturn {
    const [appearance, setAppearance] = useState<Appearance>(() => {
        return currentAppearance;
    });
    const [resolvedAppearance, setResolvedAppearance] =
        useState<ResolvedAppearance>(() =>
            resolveAppearance(currentAppearance),
        );

    useEffect(() => {
        const saved = getStoredAppearance();

        if (saved && saved !== currentAppearance) {
            currentAppearance = saved;
        }

        const listener = (value: Appearance) => {
            setAppearance(value);
            setResolvedAppearance(resolveAppearance(value));
        };

        listeners.add(listener);
        listener(currentAppearance);

        return () => {
            listeners.delete(listener);
        };
    }, []);

    const updateAppearance = useCallback((value: Appearance) => {
        currentAppearance = value;
        localStorage.setItem('appearance', value);
        setCookie('appearance', value);
        updateTheme(value);
        notifyListeners();
    }, []);

    return {
        appearance,
        resolvedAppearance,
        updateAppearance,
    };
}
