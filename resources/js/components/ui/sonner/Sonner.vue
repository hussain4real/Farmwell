<script setup lang="ts">
import { useAppearance } from '@/composables/useAppearance';
import { Toaster as SonnerPrimitive } from 'vue-sonner';
import 'vue-sonner/style.css';

const { appearance } = useAppearance();
</script>

<template>
    <SonnerPrimitive
        :theme="appearance"
        close-button
        class="toaster group"
        position="bottom-right"
        :toast-options="{
            classes: {
                actionButton:
                    '!bg-primary !text-primary-foreground hover:!bg-primary/90 !font-medium !rounded-md !px-2.5 !py-1 !text-xs',
                cancelButton:
                    '!bg-muted !text-muted-foreground hover:!bg-muted/80 !rounded-md !px-2.5 !py-1 !text-xs',
            },
        }"
        :style="{
            '--normal-bg': 'var(--popover)',
            '--normal-text': 'var(--popover-foreground)',
            '--normal-border': 'var(--border)',
        }"
    />
</template>
