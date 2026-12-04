<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import {
    Archive,
    ArchiveRestore,
    BellOff,
    Check,
    CheckCheck,
    ClipboardList,
    Clock,
    Wallet,
} from 'lucide-vue-next';
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { read } from '@/routes/notifications';
import type { NotificationEntry, SnoozePreset } from '@/types/ui';

const props = withDefaults(
    defineProps<{
        entry: NotificationEntry;
        team: string;
        compact?: boolean;
        busy?: boolean;
        mode?: 'inbox' | 'snoozed' | 'archived';
    }>(),
    {
        compact: false,
        busy: false,
        mode: 'inbox',
    },
);

const emit = defineEmits<{
    'toggle-read': [id: number];
    archive: [id: number];
    unarchive: [id: number];
    snooze: [id: number, preset: SnoozePreset];
    unsnooze: [id: number];
    navigate: [];
}>();

const dateFormat = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
});

const statusBadgeClasses = computed(() => {
    switch (props.entry.statusTone) {
        case 'success':
            return 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300';
        case 'warning':
            return 'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300';
        case 'destructive':
            return '';
        default:
            return '';
    }
});

const statusBadgeVariant = computed(() =>
    props.entry.statusTone === 'destructive' ? 'destructive' : 'outline',
);

const snoozeOptions: Array<{ preset: SnoozePreset; label: string }> = [
    { preset: '1h', label: '1 hour' },
    { preset: '3h', label: '3 hours' },
    { preset: 'tomorrow', label: 'Tomorrow 9:00 AM' },
    { preset: 'next_week', label: 'Next week' },
];
</script>

<template>
    <li
        class="group flex items-start justify-between gap-2 transition-colors hover:bg-muted/50"
        :class="compact ? 'px-3 py-2.5' : 'px-4 py-4'"
    >
        <Link
            as="button"
            :href="read([team, entry.id])"
            class="flex min-w-0 flex-1 items-start gap-3 rounded-md text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            @click="emit('navigate')"
        >
            <span
                class="mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg border"
                :class="
                    entry.category === 'finance'
                        ? 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300'
                        : 'border-primary/20 bg-primary/10 text-primary'
                "
                aria-hidden="true"
            >
                <Wallet v-if="entry.category === 'finance'" class="size-4" />
                <ClipboardList v-else class="size-4" />
            </span>

            <span class="min-w-0 flex-1 space-y-1">
                <span class="flex flex-wrap items-center gap-2">
                    <span
                        aria-hidden="true"
                        class="size-2 shrink-0 rounded-full"
                        :class="entry.readAt ? 'bg-transparent' : 'bg-primary'"
                    />
                    <span
                        class="text-sm leading-snug"
                        :class="entry.readAt ? 'font-normal' : 'font-semibold'"
                    >
                        <span v-if="!entry.readAt" class="sr-only"
                            >Unread. </span
                        >{{ entry.title }}
                    </span>
                    <Badge
                        v-if="entry.statusLabel"
                        :variant="statusBadgeVariant"
                        :class="statusBadgeClasses"
                    >
                        {{ entry.statusLabel }}
                    </Badge>
                </span>

                <span
                    v-if="entry.summary"
                    class="block truncate text-xs text-muted-foreground"
                >
                    {{ entry.summary }}
                </span>

                <span
                    class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted-foreground"
                >
                    <time v-if="entry.createdAt" :datetime="entry.createdAt">
                        {{ dateFormat.format(new Date(entry.createdAt)) }}
                    </time>
                    <span
                        v-if="mode === 'snoozed' && entry.snoozedUntil"
                        class="inline-flex items-center gap-1 text-amber-700 dark:text-amber-300"
                    >
                        <Clock class="size-3" aria-hidden="true" />
                        Until
                        {{ dateFormat.format(new Date(entry.snoozedUntil)) }}
                    </span>
                </span>
            </span>
        </Link>

        <div class="flex shrink-0 items-center gap-1 pt-0.5">
            <Button
                v-if="mode !== 'archived'"
                type="button"
                variant="ghost"
                size="icon-sm"
                :disabled="busy"
                :title="entry.readAt ? 'Mark as unread' : 'Mark as read'"
                :aria-label="
                    entry.readAt
                        ? 'Mark notification as unread'
                        : 'Mark notification as read'
                "
                @click="emit('toggle-read', entry.id)"
            >
                <Check v-if="entry.readAt" class="size-3.5" />
                <CheckCheck v-else class="size-3.5 text-primary" />
            </Button>

            <Button
                v-if="mode === 'snoozed'"
                type="button"
                variant="ghost"
                size="icon-sm"
                :disabled="busy"
                title="Move back to inbox"
                aria-label="Unsnooze notification"
                @click="emit('unsnooze', entry.id)"
            >
                <BellOff class="size-3.5" />
            </Button>

            <DropdownMenu v-else-if="mode === 'inbox'">
                <DropdownMenuTrigger as-child>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        :disabled="busy"
                        title="Snooze notification"
                        aria-label="Snooze notification"
                    >
                        <Clock class="size-3.5" />
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" class="w-44">
                    <DropdownMenuItem
                        v-for="option in snoozeOptions"
                        :key="option.preset"
                        @select="emit('snooze', entry.id, option.preset)"
                    >
                        {{ option.label }}
                    </DropdownMenuItem>
                </DropdownMenuContent>
            </DropdownMenu>

            <Button
                v-if="mode === 'archived'"
                type="button"
                variant="ghost"
                size="icon-sm"
                :disabled="busy"
                title="Restore to inbox"
                aria-label="Restore notification"
                @click="emit('unarchive', entry.id)"
            >
                <ArchiveRestore class="size-3.5" />
            </Button>
            <Button
                v-else
                type="button"
                variant="ghost"
                size="icon-sm"
                :disabled="busy"
                title="Archive notification"
                aria-label="Archive notification"
                @click="emit('archive', entry.id)"
            >
                <Archive class="size-3.5" />
            </Button>
        </div>
    </li>
</template>
