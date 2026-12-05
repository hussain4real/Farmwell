<script setup lang="ts">
import { defineAsyncComponent } from 'vue';
import AppContent from '@/components/AppContent.vue';
import AppShell from '@/components/AppShell.vue';
import AppSidebar from '@/components/AppSidebar.vue';
import AppSidebarHeader from '@/components/AppSidebarHeader.vue';
import FarmwellAssistantDrawer from '@/components/assistant/FarmwellAssistantDrawer.vue';
import MobileQuickActionBar from '@/components/farm/MobileQuickActionBar.vue';
import OfflineStatusBar from '@/components/farm/OfflineStatusBar.vue';
import PlatformAccessBanner from '@/components/PlatformAccessBanner.vue';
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
    <AppShell variant="sidebar">
        <AppSidebar />
        <AppContent
            variant="sidebar"
            class="overflow-x-clip pb-[calc(5.25rem+env(safe-area-inset-bottom))] md:pb-0"
        >
            <AppSidebarHeader :breadcrumbs="breadcrumbs">
                <template #actions>
                    <FarmwellAssistantDrawer />
                </template>
            </AppSidebarHeader>
            <PlatformImpersonationBanner />
            <PlatformAccessBanner />
            <OfflineStatusBar />
            <slot />
        </AppContent>
        <MobileQuickActionBar />
        <PwaPullToRefresh />
        <Toaster />
    </AppShell>
</template>
