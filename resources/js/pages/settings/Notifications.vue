<script setup lang="ts">
import { Head, useForm } from '@inertiajs/vue3';
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import Heading from '@/components/Heading.vue';
import InputError from '@/components/InputError.vue';
import { Button } from '@/components/ui/button';
import { hasCurrentPushSubscription } from '@/lib/deviceNotifications';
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
    deviceSubscribed: boolean;
}>();
const email = useForm({
    finance_email_enabled: props.financeEmailEnabled,
    operations_email_enabled: props.operationsEmailEnabled,
});
const deviceBound = ref(props.deviceSubscribed);
const hasSubscription = ref(false);
const checking = ref(true);
const supported = ref(false);
const installFirst = ref(false);
const busy = ref(false);
const feedback = ref('');
const denied = ref(false);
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
    () => props.deviceSubscribed,
    (value) => {
        deviceBound.value = value;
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
        hasSubscription.value =
            supported.value &&
            deviceBound.value &&
            Notification.permission === 'granted' &&
            (await hasCurrentPushSubscription(navigator.serviceWorker));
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
    );

    if (response.status !== 204) {
        throw new Error('Could not save the device preference.');
    }
}

async function setDeviceEnabled(enable: boolean) {
    if (busy.value || checking.value) {
        return;
    }

    busy.value = true;
    feedback.value = '';

    try {
        if (!enable) {
            await updateBinding('DELETE');
            deviceBound.value = false;
            hasSubscription.value = false;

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

        if (!available.value || !props.vapidPublicKey) {
            return;
        }

        const permission = await Notification.requestPermission();
        denied.value = permission === 'denied';

        if (permission !== 'granted') {
            feedback.value =
                'Allow notifications in your browser settings to receive device alerts.';

            return;
        }

        await navigator.serviceWorker.register('/sw.js');
        const registration = await navigator.serviceWorker.ready;
        const previous = await registration.pushManager.getSubscription();
        await previous?.unsubscribe();
        const subscription = await registration.pushManager.subscribe({
            userVisibleOnly: true,
            applicationServerKey: props.vapidPublicKey,
        });

        try {
            await updateBinding('POST', subscription.toJSON());
        } catch (error) {
            await subscription.unsubscribe();

            throw error;
        }

        deviceBound.value = true;
        hasSubscription.value = true;
        feedback.value = 'Push notifications turned on for this device.';
    } catch {
        feedback.value =
            'Could not finish updating this device. Check your connection and try again.';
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
            <p v-else class="text-sm text-muted-foreground">
                Get finance and task alerts on this device when Farmwell is
                closed.
            </p>
            <div v-if="!checking" class="flex flex-wrap gap-2">
                <Button
                    v-if="available && !hasSubscription"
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
        </section>
    </div>
</template>
