<script setup lang="ts">
import { Head, useForm } from '@inertiajs/vue3';
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue';
import Heading from '@/components/Heading.vue';
import InputError from '@/components/InputError.vue';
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
import {
    edit,
    update,
    subscribe,
    unsubscribe,
} from '@/routes/settings/notifications';

defineOptions({
    layout: { breadcrumbs: [{ title: 'Notification settings', href: edit() }] },
});
const props = defineProps<{
    financeEmailEnabled: boolean;
    operationsEmailEnabled: boolean;
    hasVerifiedEmail: boolean;
    vapidPublicKey: string | null;
    deviceEndpointHash: string | null;
}>();
const email = useForm({
    finance_email_enabled: props.financeEmailEnabled,
    operations_email_enabled: props.operationsEmailEnabled,
});
const deviceHash = ref(props.deviceEndpointHash);
const deviceBound = computed(() => Boolean(deviceHash.value));
const hasSubscription = ref(false);
const checking = ref(true);
const supported = ref(false);
const installFirst = ref(false);
const busy = ref(false);
const feedback = ref('');
const offerPushTest = ref(false);
const pushTestResult = ref('');
const denied = ref(false);
const pushManager = shallowRef<PushManager>();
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
    void refreshDevice();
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
            description="Choose how Farmwell reaches you outside the app."
        />
        <form
            class="space-y-4"
            @submit.prevent="
                email.patch(update.url(), { preserveScroll: true })
            "
        >
            <fieldset
                class="space-y-3"
                :disabled="!hasVerifiedEmail || email.processing"
            >
                <legend class="text-base font-semibold">Email alerts</legend>
                <p
                    v-if="!hasVerifiedEmail"
                    class="text-sm text-muted-foreground"
                >
                    Email alerts require a verified email address.
                </p>
                <label class="flex items-center gap-3">
                    <input
                        v-model="email.finance_email_enabled"
                        type="checkbox"
                        switch
                        role="switch"
                        class="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                    />
                    Finance
                </label>
                <InputError :message="email.errors.finance_email_enabled" />
                <label class="flex items-center gap-3">
                    <input
                        v-model="email.operations_email_enabled"
                        type="checkbox"
                        switch
                        role="switch"
                        class="size-4 accent-primary focus-visible:outline-2 focus-visible:outline-offset-4"
                    />
                    Farm operations
                </label>
                <InputError :message="email.errors.operations_email_enabled" />
            </fieldset>
            <Button
                v-if="hasVerifiedEmail"
                type="submit"
                :disabled="email.processing || !email.isDirty"
                >Save email preferences</Button
            >
            <p v-if="email.recentlySuccessful" role="status" class="text-sm">
                Email preferences saved.
            </p>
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
