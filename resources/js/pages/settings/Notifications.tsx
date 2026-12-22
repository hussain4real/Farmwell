import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/react';
import {
    BellOff,
    Clock,
    Globe,
    MessageSquare,
    PauseCircle,
    Play,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Heading } from '@/components/common/Heading';
import { InputError } from '@/components/common/InputError';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    bindDevicePush,
    DeviceBindingError,
    devicePushErrorMessage,
    diagnoseDevicePush,
    hasCurrentPushSubscription,
    pushEndpointHash,
    readyPushManager,
} from '@/lib/deviceNotifications';
import { isStandaloneApp } from '@/lib/installApp';
import { readXsrfToken } from '@/lib/offlineLogQueue';
import { routes } from '@/routes';
import type {
    NotificationPreferencesData,
    PausePreset,
    WhatsappNotificationChannelStatus,
} from '@/types/ui';

type NotificationsSettingsProps = {
    financeEmailEnabled: boolean;
    operationsEmailEnabled: boolean;
    hasVerifiedEmail: boolean;
    vapidPublicKey: string | null;
    deviceEndpointHash: string | null;
    preferences: NotificationPreferencesData;
    timezones: string[];
    whatsapp: WhatsappNotificationChannelStatus;
};

const pausePresets: Array<{ preset: PausePreset; label: string }> = [
    { preset: '30m', label: '30 minutes' },
    { preset: '1h', label: '1 hour' },
    { preset: '2h', label: '2 hours' },
    { preset: 'tomorrow', label: 'Until tomorrow 9 AM' },
];

const pauseDateFormat = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
});

export default function NotificationSettings({
    financeEmailEnabled,
    operationsEmailEnabled,
    hasVerifiedEmail,
    vapidPublicKey,
    deviceEndpointHash,
    preferences,
    timezones,
    whatsapp,
}: NotificationsSettingsProps) {
    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Notification settings',
                    href: routes.settings.notifications.edit(),
                },
            ],
        });
    }, []);

    const form = useForm({
        finance_email_enabled: financeEmailEnabled,
        operations_email_enabled: operationsEmailEnabled,
        finance_push_enabled: preferences.channels.finance.push,
        operations_push_enabled: preferences.channels.operations.push,
        finance_whatsapp_enabled: preferences.channels.finance.whatsapp,
        operations_whatsapp_enabled: preferences.channels.operations.whatsapp,
        quiet_hours_enabled: preferences.quietHours.enabled,
        quiet_hours_start: preferences.quietHours.start,
        quiet_hours_end: preferences.quietHours.end,
        notification_timezone: preferences.timezone,
    });

    const [deviceHash, setDeviceHash] = useState<string | null>(
        deviceEndpointHash,
    );
    const [prevPropHash, setPrevPropHash] = useState<string | null>(
        deviceEndpointHash,
    );

    if (deviceEndpointHash !== prevPropHash) {
        setPrevPropHash(deviceEndpointHash);
        setDeviceHash(deviceEndpointHash);
    }

    const [hasSubscription, setHasSubscription] = useState(false);
    const [checking, setChecking] = useState(true);
    const [supported, setSupported] = useState(false);
    const [installFirst, setInstallFirst] = useState(false);
    const [busy, setBusy] = useState(false);
    const [pauseBusy, setPauseBusy] = useState(false);
    const [allTimezonesLoaded, setAllTimezonesLoaded] = useState(false);
    const [feedback, setFeedback] = useState('');
    const [offerPushTest, setOfferPushTest] = useState(false);
    const [pushTestResult, setPushTestResult] = useState('');
    const [denied, setDenied] = useState(false);
    const [pushManager, setPushManager] = useState<PushManager | null>(null);
    const busyRef = useRef(false);

    useEffect(() => {
        busyRef.current = busy;
    }, [busy]);

    const deviceBound = Boolean(deviceHash);

    const visibleTimezones = useMemo(() => {
        if (allTimezonesLoaded) {
            return timezones;
        }

        return Array.from(new Set([form.data.notification_timezone, 'UTC']));
    }, [allTimezonesLoaded, form.data.notification_timezone, timezones]);

    const available =
        supported && Boolean(vapidPublicKey) && !installFirst && !denied;

    const refreshDevice = useCallback(async () => {
        if (busyRef.current || typeof window === 'undefined') {
            return;
        }

        const appleMobile =
            /iPad|iPhone|iPod/i.test(navigator.userAgent) ||
            (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
        const nextInstallFirst = appleMobile && !isStandaloneApp();
        const nextSupported =
            window.isSecureContext &&
            'serviceWorker' in navigator &&
            'PushManager' in window &&
            'Notification' in window;
        const nextDenied =
            nextSupported && Notification.permission === 'denied';
        const nextAvailable =
            nextSupported &&
            Boolean(vapidPublicKey) &&
            !nextInstallFirst &&
            !nextDenied;

        setInstallFirst(nextInstallFirst);
        setSupported(nextSupported);
        setDenied(nextDenied);
        setChecking(true);

        try {
            if (nextAvailable) {
                const manager = await readyPushManager(navigator.serviceWorker);
                setPushManager(manager);
            }

            const subscribed =
                nextSupported &&
                deviceHash !== null &&
                Notification.permission === 'granted' &&
                (await hasCurrentPushSubscription(
                    navigator.serviceWorker,
                    deviceHash,
                ));
            setHasSubscription(subscribed);
        } catch {
            setHasSubscription(false);
        } finally {
            setChecking(false);
        }
    }, [deviceHash, vapidPublicKey]);

    useEffect(() => {
        const timer = window.setTimeout(() => {
            void refreshDevice();
            setAllTimezonesLoaded(true);
        }, 0);

        const onFocus = () => {
            void refreshDevice();
        };

        window.addEventListener('focus', onFocus);

        return () => {
            window.clearTimeout(timer);
            window.removeEventListener('focus', onFocus);
        };
    }, [refreshDevice]);

    const handleSubmitPreferences = (event: FormEvent) => {
        event.preventDefault();
        form.patch(routes.settings.notifications.update(), {
            preserveScroll: true,
        });
    };

    const detectBrowserTimezone = () => {
        setAllTimezonesLoaded(true);
        const resolved = Intl.DateTimeFormat().resolvedOptions().timeZone;

        if (resolved && timezones.includes(resolved)) {
            form.setData('notification_timezone', resolved);
        }
    };

    const submitPause = (preset: PausePreset) => {
        setPauseBusy(true);
        router.post(
            routes.settings.notifications.pause(),
            { preset },
            {
                preserveScroll: true,
                onFinish: () => setPauseBusy(false),
            },
        );
    };

    const submitResume = () => {
        setPauseBusy(true);
        router.delete(routes.settings.notifications.resume(), {
            preserveScroll: true,
            onFinish: () => setPauseBusy(false),
        });
    };

    const updateBinding = async (
        method: 'POST' | 'DELETE',
        body?: PushSubscriptionJSON,
    ) => {
        const response = await fetch(
            method === 'POST'
                ? routes.settings.notifications.subscribe()
                : routes.settings.notifications.unsubscribe(),
            {
                method,
                credentials: 'same-origin',
                redirect: 'error',
                headers: {
                    Accept: 'application/json',
                    'Content-Type': 'application/json',
                    'X-XSRF-TOKEN': readXsrfToken(),
                },
                body: body ? JSON.stringify(body) : undefined,
            },
        ).catch(() => {
            throw new DeviceBindingError(0);
        });

        if (response.status !== 204) {
            throw new DeviceBindingError(response.status);
        }
    };

    const setDeviceEnabled = async (enable: boolean) => {
        if (busy || checking) {
            return;
        }

        setBusy(true);
        setFeedback('');
        setOfferPushTest(false);
        setPushTestResult('');
        let failureMessage =
            'Could not update notification permission. Check your browser’s notification settings.';

        try {
            if (!enable) {
                await updateBinding('DELETE');
                setDeviceHash(null);
                setHasSubscription(false);
                failureMessage =
                    'Farmwell turned off push alerts. Reopen the app to refresh the browser subscription.';

                if (supported) {
                    const registration =
                        await navigator.serviceWorker.getRegistration();
                    const subscription =
                        await registration?.pushManager.getSubscription();
                    await subscription?.unsubscribe();
                }

                setFeedback('Push notifications turned off for this device.');

                return;
            }

            if (!available || !vapidPublicKey || !pushManager) {
                return;
            }

            failureMessage =
                'Your browser could not register this device for push. Check its notification settings and try again.';
            const subscription = await bindDevicePush(
                pushManager,
                vapidPublicKey,
                (body) => updateBinding('POST', body),
            );

            setDeviceHash(await pushEndpointHash(subscription.endpoint));
            setHasSubscription(true);
            setFeedback('Push notifications turned on for this device.');
        } catch (error) {
            setDenied(supported && Notification.permission === 'denied');
            setFeedback(devicePushErrorMessage(error, failureMessage));
            setOfferPushTest(
                enable &&
                    'locks' in navigator &&
                    error instanceof DOMException &&
                    error.name === 'AbortError',
            );
        } finally {
            setBusy(false);
        }
    };

    const testBrowserPush = async () => {
        if (busy || !vapidPublicKey) {
            return;
        }

        setBusy(true);
        setPushTestResult('');

        try {
            const result = await navigator.locks.request(
                'farmwell-push-check',
                { ifAvailable: true },
                (lock) =>
                    lock
                        ? diagnoseDevicePush(
                              navigator.serviceWorker,
                              vapidPublicKey,
                              Notification.permission,
                          )
                        : 'A push test is already running in another Farmwell tab.',
            );
            setPushTestResult(result);
        } catch (error) {
            setPushTestResult(
                devicePushErrorMessage(
                    error,
                    'The browser could not complete the isolated push test.',
                ),
            );
        } finally {
            setBusy(false);
        }
    };

    return (
        <div className="space-y-8">
            <Head title="Notification settings" />
            <Heading
                title="Notification settings"
                description="Control channels, quiet hours, pause windows, and device push alerts."
            />

            <section
                className="space-y-3 rounded-xl border bg-card p-4"
                aria-labelledby="pause-alerts-heading"
            >
                <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="space-y-1">
                        <h2
                            id="pause-alerts-heading"
                            className="flex items-center gap-2 text-base font-semibold"
                        >
                            <PauseCircle
                                className="size-4 text-muted-foreground"
                                aria-hidden="true"
                            />
                            Pause notifications
                        </h2>
                        <p className="text-sm text-muted-foreground">
                            Temporarily mute email and push alerts without
                            missing in-app inbox updates.
                        </p>
                    </div>
                    {preferences.pausedUntil && (
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={pauseBusy}
                            onClick={submitResume}
                        >
                            <Play className="size-3.5" aria-hidden="true" />
                            Resume now
                        </Button>
                    )}
                </div>

                {preferences.pausedUntil ? (
                    <div
                        role="status"
                        className="flex items-center gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm text-amber-900 dark:text-amber-200"
                    >
                        <BellOff
                            className="size-4 shrink-0"
                            aria-hidden="true"
                        />
                        <span>
                            Notifications are paused until{' '}
                            <strong>
                                {pauseDateFormat.format(
                                    new Date(preferences.pausedUntil),
                                )}
                            </strong>
                            .
                        </span>
                    </div>
                ) : (
                    <div className="flex flex-wrap gap-2">
                        {pausePresets.map((item) => (
                            <Button
                                key={item.preset}
                                type="button"
                                variant="outline"
                                size="sm"
                                disabled={pauseBusy}
                                onClick={() => submitPause(item.preset)}
                            >
                                {item.label}
                            </Button>
                        ))}
                    </div>
                )}
            </section>

            <form className="space-y-6" onSubmit={handleSubmitPreferences}>
                <section
                    className="space-y-4 rounded-xl border bg-card p-4"
                    aria-labelledby="channels-heading"
                >
                    <div className="space-y-1">
                        <h2
                            id="channels-heading"
                            className="text-base font-semibold"
                        >
                            Delivery channels
                        </h2>
                        <p className="text-sm text-muted-foreground">
                            Choose where Farmwell delivers workspace alerts.
                            {!hasVerifiedEmail &&
                                ' Verify your email address to enable email alerts.'}
                            {whatsapp.enabled && !whatsapp.linked && (
                                <>
                                    {' '}
                                    <Link
                                        href={routes.profile.edit()}
                                        className="font-medium text-primary underline underline-offset-2"
                                    >
                                        Link WhatsApp
                                    </Link>{' '}
                                    in Profile settings to receive WhatsApp
                                    alerts.
                                </>
                            )}
                        </p>
                    </div>

                    <div className="overflow-x-auto">
                        <table className="w-full text-left text-sm">
                            <thead>
                                <tr className="border-b text-xs text-muted-foreground">
                                    <th
                                        scope="col"
                                        className="py-2 pr-4 font-medium"
                                    >
                                        Category
                                    </th>
                                    <th
                                        scope="col"
                                        className="px-3 py-2 text-center font-medium"
                                    >
                                        In-app
                                    </th>
                                    <th
                                        scope="col"
                                        className="px-3 py-2 text-center font-medium"
                                    >
                                        Email
                                    </th>
                                    <th
                                        scope="col"
                                        className="px-3 py-2 text-center font-medium"
                                    >
                                        Push
                                    </th>
                                    {whatsapp.enabled && (
                                        <th
                                            scope="col"
                                            className="py-2 pl-3 text-center font-medium"
                                        >
                                            WhatsApp
                                        </th>
                                    )}
                                </tr>
                            </thead>
                            <tbody className="divide-y">
                                <tr>
                                    <td className="py-3 pr-4">
                                        <p className="font-medium">Finance</p>
                                        <p className="text-xs text-muted-foreground">
                                            Approval requests, funding releases,
                                            and budget decisions.
                                        </p>
                                        <InputError
                                            message={
                                                form.errors
                                                    .finance_email_enabled ||
                                                form.errors
                                                    .finance_push_enabled ||
                                                form.errors
                                                    .finance_whatsapp_enabled
                                            }
                                        />
                                    </td>
                                    <td className="px-3 py-3 text-center">
                                        <Badge variant="secondary">
                                            Always on
                                        </Badge>
                                    </td>
                                    <td className="px-3 py-3 text-center">
                                        <input
                                            type="checkbox"
                                            role="switch"
                                            aria-label="Finance email alerts"
                                            checked={
                                                form.data.finance_email_enabled
                                            }
                                            disabled={
                                                !hasVerifiedEmail ||
                                                form.processing
                                            }
                                            onChange={(e) =>
                                                form.setData(
                                                    'finance_email_enabled',
                                                    e.target.checked,
                                                )
                                            }
                                            className="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                        />
                                    </td>
                                    <td className="px-3 py-3 text-center">
                                        <input
                                            type="checkbox"
                                            role="switch"
                                            aria-label="Finance push alerts"
                                            checked={
                                                form.data.finance_push_enabled
                                            }
                                            disabled={form.processing}
                                            onChange={(e) =>
                                                form.setData(
                                                    'finance_push_enabled',
                                                    e.target.checked,
                                                )
                                            }
                                            className="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                        />
                                    </td>
                                    {whatsapp.enabled && (
                                        <td className="py-3 pl-3 text-center">
                                            <input
                                                type="checkbox"
                                                role="switch"
                                                aria-label="Finance WhatsApp alerts"
                                                checked={
                                                    form.data
                                                        .finance_whatsapp_enabled
                                                }
                                                disabled={
                                                    !whatsapp.linked ||
                                                    form.processing
                                                }
                                                onChange={(e) =>
                                                    form.setData(
                                                        'finance_whatsapp_enabled',
                                                        e.target.checked,
                                                    )
                                                }
                                                className="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                            />
                                        </td>
                                    )}
                                </tr>

                                <tr>
                                    <td className="py-3 pr-4">
                                        <p className="font-medium">
                                            Farm operations
                                        </p>
                                        <p className="text-xs text-muted-foreground">
                                            Assigned tasks, task reminders, and
                                            daily operational digests.
                                        </p>
                                        <InputError
                                            message={
                                                form.errors
                                                    .operations_email_enabled ||
                                                form.errors
                                                    .operations_push_enabled ||
                                                form.errors
                                                    .operations_whatsapp_enabled
                                            }
                                        />
                                    </td>
                                    <td className="px-3 py-3 text-center">
                                        <Badge variant="secondary">
                                            Always on
                                        </Badge>
                                    </td>
                                    <td className="px-3 py-3 text-center">
                                        <input
                                            type="checkbox"
                                            role="switch"
                                            aria-label="Farm operations email alerts"
                                            checked={
                                                form.data
                                                    .operations_email_enabled
                                            }
                                            disabled={
                                                !hasVerifiedEmail ||
                                                form.processing
                                            }
                                            onChange={(e) =>
                                                form.setData(
                                                    'operations_email_enabled',
                                                    e.target.checked,
                                                )
                                            }
                                            className="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                        />
                                    </td>
                                    <td className="px-3 py-3 text-center">
                                        <input
                                            type="checkbox"
                                            role="switch"
                                            aria-label="Farm operations push alerts"
                                            checked={
                                                form.data
                                                    .operations_push_enabled
                                            }
                                            disabled={form.processing}
                                            onChange={(e) =>
                                                form.setData(
                                                    'operations_push_enabled',
                                                    e.target.checked,
                                                )
                                            }
                                            className="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                        />
                                    </td>
                                    {whatsapp.enabled && (
                                        <td className="py-3 pl-3 text-center">
                                            <input
                                                type="checkbox"
                                                role="switch"
                                                aria-label="Farm operations WhatsApp alerts"
                                                checked={
                                                    form.data
                                                        .operations_whatsapp_enabled
                                                }
                                                disabled={
                                                    !whatsapp.linked ||
                                                    form.processing
                                                }
                                                onChange={(e) =>
                                                    form.setData(
                                                        'operations_whatsapp_enabled',
                                                        e.target.checked,
                                                    )
                                                }
                                                className="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                            />
                                        </td>
                                    )}
                                </tr>
                            </tbody>
                        </table>
                    </div>

                    {whatsapp.enabled && whatsapp.linked && (
                        <p className="flex items-start gap-2 text-xs text-muted-foreground">
                            <MessageSquare
                                className="mt-0.5 size-3.5 shrink-0"
                                aria-hidden="true"
                            />
                            <span>
                                WhatsApp alerts send to{' '}
                                <strong>{whatsapp.maskedPhone}</strong>.
                                {!whatsapp.templateConfigured &&
                                    ' Messages deliver automatically within 24 hours of your last WhatsApp chat with Farmwell.'}
                            </span>
                        </p>
                    )}
                </section>

                <section
                    className="space-y-4 rounded-xl border bg-card p-4"
                    aria-labelledby="quiet-hours-heading"
                >
                    <div className="flex items-start justify-between gap-4">
                        <div className="space-y-1">
                            <h2
                                id="quiet-hours-heading"
                                className="flex items-center gap-2 text-base font-semibold"
                            >
                                <Clock
                                    className="size-4 text-muted-foreground"
                                    aria-hidden="true"
                                />
                                Quiet hours
                            </h2>
                            <p className="text-sm text-muted-foreground">
                                Defer outbound{' '}
                                {whatsapp.enabled
                                    ? 'email, push, and WhatsApp'
                                    : 'email and push'}{' '}
                                deliveries until quiet hours end in your
                                timezone.
                            </p>
                        </div>

                        <label className="flex items-center gap-2 text-sm font-medium">
                            <input
                                type="checkbox"
                                role="switch"
                                aria-label="Enable quiet hours"
                                checked={form.data.quiet_hours_enabled}
                                disabled={form.processing}
                                onChange={(e) =>
                                    form.setData(
                                        'quiet_hours_enabled',
                                        e.target.checked,
                                    )
                                }
                                className="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                            />
                            Enabled
                        </label>
                    </div>

                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <label
                                htmlFor="quiet-hours-start"
                                className="block text-sm font-medium"
                            >
                                Start time
                            </label>
                            <input
                                id="quiet-hours-start"
                                type="time"
                                value={form.data.quiet_hours_start}
                                disabled={
                                    !form.data.quiet_hours_enabled ||
                                    form.processing
                                }
                                onChange={(e) =>
                                    form.setData(
                                        'quiet_hours_start',
                                        e.target.value,
                                    )
                                }
                                className="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs disabled:opacity-50"
                            />
                            <InputError
                                message={form.errors.quiet_hours_start}
                            />
                        </div>

                        <div className="space-y-1.5">
                            <label
                                htmlFor="quiet-hours-end"
                                className="block text-sm font-medium"
                            >
                                End time
                            </label>
                            <input
                                id="quiet-hours-end"
                                type="time"
                                value={form.data.quiet_hours_end}
                                disabled={
                                    !form.data.quiet_hours_enabled ||
                                    form.processing
                                }
                                onChange={(e) =>
                                    form.setData(
                                        'quiet_hours_end',
                                        e.target.value,
                                    )
                                }
                                className="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs disabled:opacity-50"
                            />
                            <InputError message={form.errors.quiet_hours_end} />
                        </div>
                    </div>

                    <div className="space-y-1.5">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <label
                                htmlFor="notification-timezone"
                                className="flex items-center gap-1.5 text-sm font-medium"
                            >
                                <Globe
                                    className="size-3.5 text-muted-foreground"
                                    aria-hidden="true"
                                />
                                Timezone
                            </label>
                            <button
                                type="button"
                                className="text-xs font-medium text-primary hover:underline"
                                onClick={detectBrowserTimezone}
                            >
                                Use my browser timezone
                            </button>
                        </div>
                        <select
                            id="notification-timezone"
                            value={form.data.notification_timezone}
                            disabled={form.processing}
                            onChange={(e) =>
                                form.setData(
                                    'notification_timezone',
                                    e.target.value,
                                )
                            }
                            onFocus={() => setAllTimezonesLoaded(true)}
                            onPointerDown={() => setAllTimezonesLoaded(true)}
                            className="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs"
                        >
                            {visibleTimezones.map((tz) => (
                                <option key={tz} value={tz}>
                                    {tz}
                                </option>
                            ))}
                        </select>
                        <InputError
                            message={form.errors.notification_timezone}
                        />
                    </div>
                </section>

                <div className="flex flex-wrap items-center gap-3">
                    <Button
                        type="submit"
                        disabled={form.processing || !form.isDirty}
                    >
                        Save preferences
                    </Button>
                    {form.recentlySuccessful && (
                        <p
                            role="status"
                            className="text-sm text-muted-foreground"
                        >
                            Notification preferences saved.
                        </p>
                    )}
                </div>
            </form>

            <section
                className="space-y-3 border-t pt-6"
                aria-labelledby="device-alerts-heading"
            >
                <h2
                    id="device-alerts-heading"
                    className="text-base font-semibold"
                >
                    Device notifications
                </h2>
                {installFirst ? (
                    <p className="text-sm text-muted-foreground">
                        Use Share → Add to Home Screen, then open Farmwell from
                        your Home Screen to enable push notifications.
                    </p>
                ) : denied ? (
                    <p className="text-sm text-muted-foreground">
                        Notifications are blocked. Allow them in your browser or
                        device settings.
                    </p>
                ) : !supported || !vapidPublicKey ? (
                    <p className="text-sm text-muted-foreground">
                        Push notifications are unavailable on this device.
                    </p>
                ) : !checking && !pushManager ? (
                    <p className="text-sm text-muted-foreground">
                        Farmwell could not start notifications on this device.
                        Retry setup or reload the app.
                    </p>
                ) : (
                    <p className="text-sm text-muted-foreground">
                        Get finance and task alerts on this device when Farmwell
                        is closed.
                    </p>
                )}

                {!checking && (
                    <div className="flex flex-wrap gap-2">
                        {available && !pushManager ? (
                            <Button
                                type="button"
                                variant="outline"
                                onClick={() => {
                                    void refreshDevice();
                                }}
                            >
                                Retry setup
                            </Button>
                        ) : available && !hasSubscription ? (
                            <Button
                                type="button"
                                variant="outline"
                                disabled={busy}
                                onClick={() => {
                                    void setDeviceEnabled(true);
                                }}
                            >
                                {deviceBound
                                    ? 'Reconnect this device'
                                    : 'Enable on this device'}
                            </Button>
                        ) : null}

                        {deviceBound && (
                            <Button
                                type="button"
                                variant="outline"
                                disabled={busy}
                                onClick={() => {
                                    void setDeviceEnabled(false);
                                }}
                            >
                                Turn off on this device
                            </Button>
                        )}
                    </div>
                )}

                {feedback && (
                    <p role="status" className="text-sm">
                        {feedback}
                    </p>
                )}

                {offerPushTest && (
                    <div className="space-y-2">
                        <p className="text-sm text-muted-foreground">
                            Test a temporary push subscription on this phone.
                            Farmwell removes it after the test.
                        </p>
                        <Button
                            type="button"
                            variant="outline"
                            disabled={busy}
                            onClick={() => {
                                void testBrowserPush();
                            }}
                        >
                            {busy ? 'Testing…' : 'Test browser push'}
                        </Button>
                        {pushTestResult && (
                            <p role="status" className="text-sm">
                                {pushTestResult}
                            </p>
                        )}
                    </div>
                )}
            </section>
        </div>
    );
}
