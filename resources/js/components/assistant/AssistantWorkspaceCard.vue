<script setup lang="ts">
import { ArrowRight, Compass, Lock, Sprout } from 'lucide-vue-next';
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';
import type {
    AssistantWorkspaceAction,
    AssistantWorkspaceOption,
} from '@/composables/useFarmwellAssistant';

const props = defineProps<{
    action: AssistantWorkspaceAction;
    disabled?: boolean;
}>();

const emit = defineEmits<{
    selectWorkspace: [
        workspace: AssistantWorkspaceOption,
        originalPrompt: string,
    ];
    switchWorkspace: [workspace: AssistantWorkspaceOption];
}>();

const otherAvailableWorkspaces = computed(() => {
    const action = props.action;

    if (action.type === 'clarification') {
        return [];
    }

    return action.available_workspaces.filter(
        (workspace) => workspace.slug !== action.active_workspace.slug,
    );
});

function formatRole(role: string | null | undefined): string {
    if (!role) {
        return '';
    }

    return role
        .replace(/_/g, ' ')
        .replace(/\b\w/g, (char) => char.toUpperCase());
}
</script>

<template>
    <div
        class="w-full max-w-[96%] overflow-hidden rounded-2xl border bg-card shadow-xs"
        :class="
            action.type === 'clarification' || action.type === 'all_workspaces'
                ? 'border-primary/30'
                : 'border-border/85'
        "
        data-testid="assistant-workspace-card"
    >
        <div
            class="flex items-center justify-between gap-2 border-b px-3.5 py-2.5"
            :class="
                action.type === 'clarification' ||
                action.type === 'all_workspaces'
                    ? 'border-primary/20 bg-primary/[0.06] dark:bg-primary/[0.12]'
                    : 'border-border/70 bg-muted/45 dark:bg-muted/25'
            "
        >
            <div class="flex min-w-0 items-center gap-2 text-xs font-semibold">
                <Compass
                    v-if="action.type === 'clarification'"
                    class="size-3.5 shrink-0 text-primary"
                    aria-hidden="true"
                />
                <Sprout
                    v-else-if="action.type === 'all_workspaces'"
                    class="size-3.5 shrink-0 text-primary"
                    aria-hidden="true"
                />
                <Lock
                    v-else
                    class="size-3.5 shrink-0 text-muted-foreground"
                    aria-hidden="true"
                />
                <span class="truncate text-foreground">
                    {{
                        action.type === 'clarification'
                            ? 'Choose workspace'
                            : action.type === 'all_workspaces'
                              ? 'All authorized workspaces'
                              : action.type === 'plan_restricted'
                                ? 'Assistant unavailable'
                                : 'Workspace access'
                    }}
                </span>
            </div>
            <Badge
                variant="outline"
                class="shrink-0 text-[10.5px]"
                :class="
                    action.type === 'clarification' ||
                    action.type === 'all_workspaces'
                        ? 'border-primary/30 bg-primary/10 text-primary'
                        : 'border-border bg-background/80 text-muted-foreground'
                "
            >
                {{
                    action.type === 'clarification'
                        ? `${action.candidates.length} matches`
                        : action.type === 'all_workspaces'
                          ? `${action.available_workspaces.length} workspaces`
                          : action.type === 'plan_restricted'
                            ? 'Plan restricted'
                            : 'Not found'
                }}
            </Badge>
        </div>

        <div
            v-if="action.type === 'clarification'"
            class="divide-y divide-border/60 p-1.5"
        >
            <button
                v-for="candidate in action.candidates"
                :key="candidate.id"
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-xl px-3 py-2.5 text-left transition-colors hover:bg-primary/[0.06] focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                :disabled="disabled"
                @click="
                    emit('selectWorkspace', candidate, action.original_prompt)
                "
            >
                <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-1.5">
                        <span class="text-xs font-semibold text-foreground">
                            {{ candidate.name }}
                        </span>
                        <Badge
                            v-if="candidate.role"
                            variant="outline"
                            class="border-border/70 bg-muted/40 px-1.5 py-0 text-[10px] font-normal text-muted-foreground"
                        >
                            {{ formatRole(candidate.role) }}
                        </Badge>
                    </div>
                    <p
                        v-if="candidate.farms && candidate.farms.length > 0"
                        class="mt-0.5 flex items-center gap-1 truncate text-[11px] text-muted-foreground"
                    >
                        <Sprout
                            class="size-3 shrink-0 text-primary/70"
                            aria-hidden="true"
                        />
                        <span class="truncate">{{
                            candidate.farms.join(' · ')
                        }}</span>
                    </p>
                </div>
                <ArrowRight
                    class="size-3.5 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:text-primary"
                    aria-hidden="true"
                />
            </button>
        </div>

        <div v-else class="space-y-2.5 px-3.5 py-3 text-xs">
            <p class="text-muted-foreground">
                Active workspace:
                <span class="font-medium text-foreground">
                    {{ action.active_workspace.name }}
                </span>
            </p>

            <div v-if="otherAvailableWorkspaces.length > 0" class="space-y-1.5">
                <p
                    class="text-[10.5px] font-medium tracking-wide text-muted-foreground uppercase"
                >
                    Switch to another workspace
                </p>
                <div class="flex flex-wrap gap-1.5">
                    <button
                        v-for="workspace in otherAvailableWorkspaces"
                        :key="workspace.id"
                        type="button"
                        class="inline-flex items-center gap-1.5 rounded-full border border-border/80 bg-background px-2.5 py-1 text-[11px] font-medium text-foreground transition-colors hover:border-primary/40 hover:bg-primary/[0.06] focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                        :disabled="disabled"
                        @click="emit('switchWorkspace', workspace)"
                    >
                        <Sprout
                            class="size-3 shrink-0 text-primary/80"
                            aria-hidden="true"
                        />
                        <span>{{ workspace.name }}</span>
                    </button>
                </div>
            </div>
        </div>
    </div>
</template>
