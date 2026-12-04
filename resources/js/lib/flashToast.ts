import { router } from '@inertiajs/vue3';
import { toast } from 'vue-sonner';
import type { ExternalToast } from 'vue-sonner';
import { invokeToastAction } from '@/lib/toastPayload';
import type { FlashToast } from '@/types/ui';

export function showToast(
    data: FlashToast,
    onAction?: () => void,
): string | number {
    const options: ExternalToast = {};

    if (data.description) {
        options.description = data.description;
    }

    if (typeof data.duration === 'number') {
        options.duration = data.duration;
    }

    if (data.action) {
        const action = data.action;
        options.action = {
            label: action.label,
            onClick: () => {
                invokeToastAction(
                    action,
                    (url, visitOptions) => {
                        router.visit(url, visitOptions);
                    },
                    onAction,
                );
            },
        };
    }

    if (data.cancel) {
        options.cancel = {
            label: data.cancel.label,
            onClick: () => {},
        };
    }

    return toast[data.type](data.message, options);
}

export function trackToast<T>(
    promise: Promise<T>,
    messages: {
        loading: string;
        success: string | ((data: T) => string);
        error: string | ((error: unknown) => string);
    },
): ReturnType<typeof toast.promise<T>> {
    return toast.promise(promise, messages);
}

export function initializeFlashToast(): void {
    router.on('flash', (event) => {
        const flash = (event as CustomEvent).detail?.flash;
        const data = flash?.toast as FlashToast | undefined;

        if (!data) {
            return;
        }

        showToast(data);
    });
}
