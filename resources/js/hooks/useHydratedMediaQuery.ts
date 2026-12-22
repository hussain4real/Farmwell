import { useEffect, useState } from 'react';

export function useHydratedMediaQuery(query: string): boolean {
    const [matches, setMatches] = useState(false);

    useEffect(() => {
        if (typeof window === 'undefined' || !window.matchMedia) {
            return;
        }

        const mediaQueryList = window.matchMedia(query);
        const update = () => setMatches(mediaQueryList.matches);
        update();
        mediaQueryList.addEventListener('change', update);

        return () => {
            mediaQueryList.removeEventListener('change', update);
        };
    }, [query]);

    return matches;
}
