import { usePoll } from '@inertiajs/react';
import { useEffect } from 'react';

export function useQueuedPolling(prop: string, hasQueued: boolean): void {
    const { start, stop } = usePoll(
        5000,
        { only: [prop] },
        { autoStart: false, mode: 'rest' },
    );

    useEffect(() => {
        if (hasQueued) {
            start();
        } else {
            stop();
        }
    }, [hasQueued, start, stop]);
}
