import { Collapsible as RadixCollapsible } from 'radix-ui';
import type { ComponentProps } from 'react';

export function Collapsible(
    props: ComponentProps<typeof RadixCollapsible.Root>,
) {
    return <RadixCollapsible.Root data-slot="collapsible" {...props} />;
}

export function CollapsibleTrigger(
    props: ComponentProps<typeof RadixCollapsible.Trigger>,
) {
    return (
        <RadixCollapsible.Trigger
            data-slot="collapsible-trigger"
            {...props}
        />
    );
}

export function CollapsibleContent(
    props: ComponentProps<typeof RadixCollapsible.Content>,
) {
    return (
        <RadixCollapsible.Content
            data-slot="collapsible-content"
            {...props}
        />
    );
}
