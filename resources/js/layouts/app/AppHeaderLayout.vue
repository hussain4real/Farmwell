<script setup lang="ts">
import { defineAsyncComponent } from 'vue';
import AppContent from '@/components/AppContent.vue';
import AppHeader from '@/components/AppHeader.vue';
import AppShell from '@/components/AppShell.vue';
import PlatformImpersonationBanner from '@/components/PlatformImpersonationBanner.vue';
import type { BreadcrumbItem } from '@/types';

const Toaster = defineAsyncComponent(
    () => import('@/components/ui/sonner/Sonner.vue'),
);
const PwaPullToRefresh = defineAsyncComponent(
    () => import('@/components/PwaPullToRefresh.vue'),
);

type Props = {
    breadcrumbs?: BreadcrumbItem[];
};

withDefaults(defineProps<Props>(), {
    breadcrumbs: () => [],
});
</script>

<template>
    <AppShell variant="header">
        <AppHeader :breadcrumbs="breadcrumbs" />
        <PlatformImpersonationBanner />
        <AppContent variant="header">
            <slot />
        </AppContent>
        <PwaPullToRefresh />
        <Toaster />
    </AppShell>
</template>
