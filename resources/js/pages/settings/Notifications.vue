<script setup lang="ts">
import { Head, Link, router, useForm } from '@inertiajs/vue3';
import {
    BellOff,
    Clock,
    Globe,
    MessageSquare,
    PauseCircle,
    Play,
} from 'lucide-vue-next';
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue';
import Heading from '@/components/Heading.vue';
import InputError from '@/components/InputError.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    bindDevicePush,
    DeviceBindingError,
    diagnoseDevicePush,
    devicePushErrorMessage,
    hasCurrentPushSubscription,
    pushEndpointHash,
    readyPushManager,
} from '@/lib/deviceNotifications';
import { isStandaloneApp } from '@/lib/installApp';
import { readXsrfToken } from '@/lib/offlineLogQueue';
import { edit as editProfile } from '@/routes/profile';
import {
    edit,
    pause,
    resume,
    subscribe,
    unsubscribe,
    update,
} from '@/routes/settings/notifications';
import type {
    NotificationPreferencesData,
    PausePreset,
    WhatsappNotificationChannelStatus,
} from '@/types/ui';

defineOptions({
    layout: { breadcrumbs: [{ title: 'Notification settings', href: edit() }] },
});

const props = defineProps<{
    financeEmailEnabled: boolean;
    operationsEmailEnabled: boolean;
    hasVerifiedEmail: boolean;
    vapidPublicKey: string | null;
    deviceEndpointHash: string | null;
    preferences: NotificationPreferencesData;
    timezones: string[];
    whatsapp: WhatsappNotificationChannelStatus;
}>();

const preferencesForm = useForm({
    finance_email_enabled: props.financeEmailEnabled,
    operations_email_enabled: props.operationsEmailEnabled,
    finance_push_enabled: props.preferences.channels.finance.push,
    operations_push_enabled: props.preferences.channels.operations.push,
    finance_whatsapp_enabled: props.preferences.channels.finance.whatsapp,
    operations_whatsapp_enabled: props.preferences.channels.operations.whatsapp,
    quiet_hours_enabled: props.preferences.quietHours.enabled,
    quiet_hours_start: props.preferences.quietHours.start,
    quiet_hours_end: props.preferences.quietHours.end,
    notification_timezone: props.preferences.timezone,
});

const deviceHash = ref(props.deviceEndpointHash);
const deviceBound = computed(() => Boolean(deviceHash.value));
const hasSubscription = ref(false);
const checking = ref(true);
const supported = ref(false);
const installFirst = ref(false);
const busy = ref(false);
const pauseBusy = ref(false);
const allTimezonesLoaded = ref(false);
const visibleTimezones = computed(() => {
    if (allTimezonesLoaded.value) {
        return props.timezones;
    }

    return Array.from(new Set([preferencesForm.notification_timezone, 'UTC']));
});
const feedback = ref('');
const offerPushTest = ref(false);
const pushTestResult = ref('');
const denied = ref(false);
const pushManager = shallowRef<PushManager>();

const pauseDateFormat = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
});

const pausePresets: Array<{ preset: PausePreset; label: string }> = [
    { preset: '30m', label: '30 minutes' },
    { preset: '1h', label: '1 hour' },
    { preset: '2h', label: '2 hours' },
    { preset: 'tomorrow', label: 'Until tomorrow 9 AM' },
];

const available = computed(
    () =>
        supported.value &&
        Boolean(props.vapidPublicKey) &&
        !installFirst.value &&
        !denied.value,
);

onMounted(() => {
    const appleMobile =
        /iPad|iPhone|iPod/i.test(navigator.userAgent) ||
        (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
    installFirst.value = appleMobile && !isStandaloneApp();
    supported.value =
        window.isSecureContext &&
        'serviceWorker' in navigator &&
        'PushManager' in window &&
        'Notification' in window;
    requestAnimationFrame(() => {
        setTimeout(() => {
            void refreshDevice();
            allTimezonesLoaded.value = true;
        }, 0);
    });
    window.addEventListener('focus', refreshDevice);
});
onUnmounted(() => window.removeEventListener('focus', refreshDevice));
watch(
    () => props.deviceEndpointHash,
    (value) => {
        deviceHash.value = value;
        void refreshDevice();
    },
);

function detectBrowserTimezone() {
    allTimezonesLoaded.value = true;
    const resolved = Intl.DateTimeFormat().resolvedOptions().timeZone;

    if (resolved && props.timezones.includes(resolved)) {
        preferencesForm.notification_timezone = resolved;
    }
}

function submitPause(preset: PausePreset) {
    pauseBusy.value = true;
    router.post(
        pause.url(),
        { preset },
        {
            preserveScroll: true,
            onFinish: () => {
                pauseBusy.value = false;
            },
        },
    );
}

function submitResume() {
    pauseBusy.value = true;
    router.delete(resume.url(), {
        preserveScroll: true,
        onFinish: () => {
            pauseBusy.value = false;
        },
    });
}

async function refreshDevice() {
    if (busy.value) {
        return;
    }

    checking.value = true;
    denied.value = supported.value && Notification.permission === 'denied';

    try {
        if (available.value) {
            pushManager.value = await readyPushManager(navigator.serviceWorker);
        }

        hasSubscription.value =
            supported.value &&
            deviceHash.value !== null &&
            Notification.permission === 'granted' &&
            (await hasCurrentPushSubscription(
                navigator.serviceWorker,
                deviceHash.value,
            ));
    } catch {
        hasSubscription.value = false;
    } finally {
        checking.value = false;
    }
}

async function updateBinding(
    method: 'POST' | 'DELETE',
    body?: PushSubscriptionJSON,
) {
    const response = await fetch(
        method === 'POST' ? subscribe.url() : unsubscribe.url(),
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
}

async function setDeviceEnabled(enable: boolean) {
    if (busy.value || checking.value) {
        return;
    }

    busy.value = true;
    feedback.value = '';
    offerPushTest.value = false;
    pushTestResult.value = '';
    let failureMessage =
        'Could not update notification permission. Check your browser’s notification settings.';

    try {
        if (!enable) {
            await updateBinding('DELETE');
            deviceHash.value = null;
            hasSubscription.value = false;
            failureMessage =
                'Farmwell turned off push alerts. Reopen the app to refresh the browser subscription.';

            if (supported.value) {
                const registration =
                    await navigator.serviceWorker.getRegistration();
                const subscription =
                    await registration?.pushManager.getSubscription();
                await subscription?.unsubscribe();
            }

            feedback.value = 'Push notifications turned off for this device.';

            return;
        }

        if (!available.value || !props.vapidPublicKey || !pushManager.value) {
            return;
        }

        failureMessage =
            'Your browser could not register this device for push. Check its notification settings and try again.';
        const subscription = await bindDevicePush(
            pushManager.value,
            props.vapidPublicKey,
            (body) => updateBinding('POST', body),
        );

        deviceHash.value = await pushEndpointHash(subscription.endpoint);
        hasSubscription.value = true;
        feedback.value = 'Push notifications turned on for this device.';
    } catch (error) {
        denied.value = supported.value && Notification.permission === 'denied';
        feedback.value = devicePushErrorMessage(error, failureMessage);
        offerPushTest.value =
            enable &&
            'locks' in navigator &&
            error instanceof DOMException &&
            error.name === 'AbortError';
    } finally {
        busy.value = false;
    }
}

async function testBrowserPush() {
    if (busy.value || !props.vapidPublicKey) {
        return;
    }

    busy.value = true;
    pushTestResult.value = '';
    const key = props.vapidPublicKey;

    try {
        pushTestResult.value = await navigator.locks.request(
            'farmwell-push-check',
            { ifAvailable: true },
            (lock) =>
                lock
                    ? diagnoseDevicePush(
                          navigator.serviceWorker,
                          key,
                          Notification.permission,
                      )
                    : 'A push test is already running in another Farmwell tab.',
        );
    } catch (error) {
        pushTestResult.value = devicePushErrorMessage(
            error,
            'The browser could not complete the isolated push test.',
        );
    } finally {
        busy.value = false;
    }
}
</script>

<template>
    <div class="space-y-8">
        <Head title="Notification settings" />
        <Heading
            title="Notification settings"
            description="Control channels, quiet hours, pause windows, and device push alerts."
        />

        <section
            class="space-y-3 rounded-xl border bg-card p-4"
            aria-labelledby="pause-alerts-heading"
        >
            <div class="flex items-start justify-between gap-3">
                <div class="space-y-1">
                    <h2
                        id="pause-alerts-heading"
                        class="flex items-center gap-2 text-base font-semibold"
                    >
                        <PauseCircle
                            class="size-4 text-muted-foreground"
                            aria-hidden="true"
                        />
                        Pause notifications
                    </h2>
                    <p class="text-sm text-muted-foreground">
                        Temporarily hold outbound
                        {{
                            whatsapp.enabled
                                ? 'email, push, and WhatsApp'
                                : 'email and push'
                        }}
                        deliveries. In-app alerts will still wait for you in the
                        inbox.
                    </p>
                </div>
            </div>

            <div
                v-if="preferences.pausedUntil"
                role="status"
                class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2.5 text-sm text-amber-900 dark:text-amber-200"
            >
                <span class="flex items-center gap-2">
                    <BellOff class="size-4 shrink-0" aria-hidden="true" />
                    Paused until
                    <strong>{{
                        pauseDateFormat.format(
                            new Date(preferences.pausedUntil),
                        )
                    }}</strong>
                </span>
                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    :disabled="pauseBusy"
                    @click="submitResume"
                >
                    <Play class="size-3.5" aria-hidden="true" />
                    Resume notifications
                </Button>
            </div>

            <div v-else class="flex flex-wrap gap-2">
                <Button
                    v-for="option in pausePresets"
                    :key="option.preset"
                    type="button"
                    variant="outline"
                    size="sm"
                    :disabled="pauseBusy"
                    @click="submitPause(option.preset)"
                >
                    {{ option.label }}
                </Button>
            </div>
        </section>

        <form
            class="space-y-6"
            @submit.prevent="
                preferencesForm.patch(update.url(), { preserveScroll: true })
            "
        >
            <section
                class="space-y-3 rounded-xl border bg-card p-4"
                aria-labelledby="channel-matrix-heading"
            >
                <div class="space-y-1">
                    <h2
                        id="channel-matrix-heading"
                        class="text-base font-semibold"
                    >
                        Delivery channels
                    </h2>
                    <p
                        v-if="!hasVerifiedEmail"
                        class="text-sm text-muted-foreground"
                    >
                        Email alerts require a verified email address.
                    </p>
                    <p
                        v-if="whatsapp.enabled && !whatsapp.linked"
                        class="text-sm text-muted-foreground"
                    >
                        WhatsApp alerts require a linked account.
                        <Link
                            :href="editProfile()"
                            class="font-medium text-primary underline underline-offset-4 hover:no-underline"
                        >
                            Connect WhatsApp in Profile settings
                        </Link>
                    </p>
                </div>

                <div class="overflow-x-auto">
                    <table class="w-full text-sm">
                        <thead>
                            <tr
                                class="border-b text-left text-xs font-medium text-muted-foreground uppercase"
                            >
                                <th class="py-2 pr-4">Category</th>
                                <th class="px-3 py-2 text-center">In-app</th>
                                <th class="px-3 py-2 text-center">Email</th>
                                <th class="px-3 py-2 text-center">Push</th>
                                <th
                                    v-if="whatsapp.enabled"
                                    class="py-2 pl-3 text-center"
                                >
                                    WhatsApp
                                </th>
                            </tr>
                        </thead>
                        <tbody class="divide-y">
                            <tr>
                                <td class="py-3 pr-4">
                                    <p class="font-medium">
                                        Finance &amp; approvals
                                    </p>
                                    <p class="text-xs text-muted-foreground">
                                        Funding releases, approval requests,
                                        clarifications, and decisions.
                                    </p>
                                    <InputError
                                        :message="
                                            preferencesForm.errors
                                                .finance_email_enabled ||
                                            preferencesForm.errors
                                                .finance_push_enabled ||
                                            preferencesForm.errors
                                                .finance_whatsapp_enabled
                                        "
                                    />
                                </td>
                                <td class="px-3 py-3 text-center">
                                    <Badge variant="secondary">Always on</Badge>
                                </td>
                                <td class="px-3 py-3 text-center">
                                    <input
                                        v-model="
                                            preferencesForm.finance_email_enabled
                                        "
                                        type="checkbox"
                                        switch
                                        role="switch"
                                        aria-label="Finance email alerts"
                                        :disabled="
                                            !hasVerifiedEmail ||
                                            preferencesForm.processing
                                        "
                                        class="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                    />
                                </td>
                                <td class="px-3 py-3 text-center">
                                    <input
                                        v-model="
                                            preferencesForm.finance_push_enabled
                                        "
                                        type="checkbox"
                                        switch
                                        role="switch"
                                        aria-label="Finance push alerts"
                                        :disabled="preferencesForm.processing"
                                        class="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                    />
                                </td>
                                <td
                                    v-if="whatsapp.enabled"
                                    class="py-3 pl-3 text-center"
                                >
                                    <input
                                        v-model="
                                            preferencesForm.finance_whatsapp_enabled
                                        "
                                        type="checkbox"
                                        switch
                                        role="switch"
                                        aria-label="Finance WhatsApp alerts"
                                        :disabled="
                                            !whatsapp.linked ||
                                            preferencesForm.processing
                                        "
                                        class="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                    />
                                </td>
                            </tr>

                            <tr>
                                <td class="py-3 pr-4">
                                    <p class="font-medium">Farm operations</p>
                                    <p class="text-xs text-muted-foreground">
                                        Assigned tasks, task reminders, and
                                        daily operational digests.
                                    </p>
                                    <InputError
                                        :message="
                                            preferencesForm.errors
                                                .operations_email_enabled ||
                                            preferencesForm.errors
                                                .operations_push_enabled ||
                                            preferencesForm.errors
                                                .operations_whatsapp_enabled
                                        "
                                    />
                                </td>
                                <td class="px-3 py-3 text-center">
                                    <Badge variant="secondary">Always on</Badge>
                                </td>
                                <td class="px-3 py-3 text-center">
                                    <input
                                        v-model="
                                            preferencesForm.operations_email_enabled
                                        "
                                        type="checkbox"
                                        switch
                                        role="switch"
                                        aria-label="Farm operations email alerts"
                                        :disabled="
                                            !hasVerifiedEmail ||
                                            preferencesForm.processing
                                        "
                                        class="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                    />
                                </td>
                                <td class="px-3 py-3 text-center">
                                    <input
                                        v-model="
                                            preferencesForm.operations_push_enabled
                                        "
                                        type="checkbox"
                                        switch
                                        role="switch"
                                        aria-label="Farm operations push alerts"
                                        :disabled="preferencesForm.processing"
                                        class="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                    />
                                </td>
                                <td
                                    v-if="whatsapp.enabled"
                                    class="py-3 pl-3 text-center"
                                >
                                    <input
                                        v-model="
                                            preferencesForm.operations_whatsapp_enabled
                                        "
                                        type="checkbox"
                                        switch
                                        role="switch"
                                        aria-label="Farm operations WhatsApp alerts"
                                        :disabled="
                                            !whatsapp.linked ||
                                            preferencesForm.processing
                                        "
                                        class="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                                    />
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>

                <p
                    v-if="whatsapp.enabled && whatsapp.linked"
                    class="flex items-start gap-2 text-xs text-muted-foreground"
                >
                    <MessageSquare
                        class="mt-0.5 size-3.5 shrink-0"
                        aria-hidden="true"
                    />
                    <span>
                        WhatsApp alerts send to
                        <strong>{{ whatsapp.maskedPhone }}</strong>.
                        <template v-if="!whatsapp.templateConfigured">
                            Messages deliver automatically within 24 hours of
                            your last WhatsApp chat with Farmwell.
                        </template>
                    </span>
                </p>
            </section>

            <section
                class="space-y-4 rounded-xl border bg-card p-4"
                aria-labelledby="quiet-hours-heading"
            >
                <div class="flex items-start justify-between gap-4">
                    <div class="space-y-1">
                        <h2
                            id="quiet-hours-heading"
                            class="flex items-center gap-2 text-base font-semibold"
                        >
                            <Clock
                                class="size-4 text-muted-foreground"
                                aria-hidden="true"
                            />
                            Quiet hours
                        </h2>
                        <p class="text-sm text-muted-foreground">
                            Defer outbound
                            {{
                                whatsapp.enabled
                                    ? 'email, push, and WhatsApp'
                                    : 'email and push'
                            }}
                            deliveries until quiet hours end in your timezone.
                        </p>
                    </div>

                    <label class="flex items-center gap-2 text-sm font-medium">
                        <input
                            v-model="preferencesForm.quiet_hours_enabled"
                            type="checkbox"
                            switch
                            role="switch"
                            aria-label="Enable quiet hours"
                            :disabled="preferencesForm.processing"
                            class="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                        />
                        Enabled
                    </label>
                </div>

                <div class="grid gap-4 sm:grid-cols-2">
                    <div class="space-y-1.5">
                        <label
                            for="quiet-hours-start"
                            class="block text-sm font-medium"
                            >Start time</label
                        >
                        <input
                            id="quiet-hours-start"
                            v-model="preferencesForm.quiet_hours_start"
                            type="time"
                            :disabled="
                                !preferencesForm.quiet_hours_enabled ||
                                preferencesForm.processing
                            "
                            class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs disabled:opacity-50"
                        />
                        <InputError
                            :message="preferencesForm.errors.quiet_hours_start"
                        />
                    </div>

                    <div class="space-y-1.5">
                        <label
                            for="quiet-hours-end"
                            class="block text-sm font-medium"
                            >End time</label
                        >
                        <input
                            id="quiet-hours-end"
                            v-model="preferencesForm.quiet_hours_end"
                            type="time"
                            :disabled="
                                !preferencesForm.quiet_hours_enabled ||
                                preferencesForm.processing
                            "
                            class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs disabled:opacity-50"
                        />
                        <InputError
                            :message="preferencesForm.errors.quiet_hours_end"
                        />
                    </div>
                </div>

                <div class="space-y-1.5">
                    <div
                        class="flex flex-wrap items-center justify-between gap-2"
                    >
                        <label
                            for="notification-timezone"
                            class="flex items-center gap-1.5 text-sm font-medium"
                        >
                            <Globe
                                class="size-3.5 text-muted-foreground"
                                aria-hidden="true"
                            />
                            Timezone
                        </label>
                        <button
                            type="button"
                            class="text-xs font-medium text-primary hover:underline"
                            @click="detectBrowserTimezone"
                        >
                            Use my browser timezone
                        </button>
                    </div>
                    <select
                        id="notification-timezone"
                        v-model="preferencesForm.notification_timezone"
                        :disabled="preferencesForm.processing"
                        class="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs"
                        @focus="allTimezonesLoaded = true"
                        @pointerdown="allTimezonesLoaded = true"
                    >
                        <option
                            v-for="tz in visibleTimezones"
                            :key="tz"
                            :value="tz"
                        >
                            {{ tz }}
                        </option>
                    </select>
                    <InputError
                        :message="preferencesForm.errors.notification_timezone"
                    />
                </div>
            </section>

            <div class="flex flex-wrap items-center gap-3">
                <Button
                    type="submit"
                    :disabled="
                        preferencesForm.processing || !preferencesForm.isDirty
                    "
                >
                    Save preferences
                </Button>
                <p
                    v-if="preferencesForm.recentlySuccessful"
                    role="status"
                    class="text-sm text-muted-foreground"
                >
                    Notification preferences saved.
                </p>
            </div>
        </form>

        <section
            class="space-y-3 border-t pt-6"
            aria-labelledby="device-alerts-heading"
        >
            <h2 id="device-alerts-heading" class="text-base font-semibold">
                Device notifications
            </h2>
            <p v-if="installFirst" class="text-sm text-muted-foreground">
                Use Share → Add to Home Screen, then open Farmwell from your
                Home Screen to enable push notifications.
            </p>
            <p v-else-if="denied" class="text-sm text-muted-foreground">
                Notifications are blocked. Allow them in your browser or device
                settings.
            </p>
            <p
                v-else-if="!supported || !vapidPublicKey"
                class="text-sm text-muted-foreground"
            >
                Push notifications are unavailable on this device.
            </p>
            <p
                v-else-if="!checking && !pushManager"
                class="text-sm text-muted-foreground"
            >
                Farmwell could not start notifications on this device. Retry
                setup or reload the app.
            </p>
            <p v-else class="text-sm text-muted-foreground">
                Get finance and task alerts on this device when Farmwell is
                closed.
            </p>
            <div v-if="!checking" class="flex flex-wrap gap-2">
                <Button
                    v-if="available && !pushManager"
                    type="button"
                    variant="outline"
                    @click="refreshDevice"
                    >Retry setup</Button
                >
                <Button
                    v-else-if="available && !hasSubscription"
                    type="button"
                    variant="outline"
                    :disabled="busy"
                    @click="setDeviceEnabled(true)"
                    >{{
                        deviceBound
                            ? 'Reconnect this device'
                            : 'Enable on this device'
                    }}</Button
                >
                <Button
                    v-if="deviceBound"
                    type="button"
                    variant="outline"
                    :disabled="busy"
                    @click="setDeviceEnabled(false)"
                    >Turn off on this device</Button
                >
            </div>
            <p role="status" class="text-sm">{{ feedback }}</p>
            <div v-if="offerPushTest" class="space-y-2">
                <p class="text-sm text-muted-foreground">
                    Test a temporary push subscription on this phone. Farmwell
                    removes it after the test.
                </p>
                <Button
                    type="button"
                    variant="outline"
                    :disabled="busy"
                    @click="testBrowserPush"
                    >{{ busy ? 'Testing…' : 'Test browser push' }}</Button
                >
                <p v-if="pushTestResult" role="status" class="text-sm">
                    {{ pushTestResult }}
                </p>
            </div>
        </section>
    </div>
</template>
