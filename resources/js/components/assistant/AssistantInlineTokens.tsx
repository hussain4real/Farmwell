import { Link } from '@inertiajs/react';
import { Fragment } from 'react';
import type { MouseEvent } from 'react';
import {
    isInternalAppHref,
    parseInlineMarkdown,
} from '@/lib/assistantMarkdown';

export type AssistantInlineTokensProps = {
    text: string;
    allowLinks?: boolean;
    codeClass?: string;
    strongClass?: string;
    onNavigate?: () => void;
};

export function AssistantInlineTokens({
    text,
    allowLinks = true,
    codeClass = 'rounded bg-muted px-1 py-0.5 font-mono text-[12px]',
    strongClass = 'font-semibold',
    onNavigate,
}: AssistantInlineTokensProps) {
    const tokens = parseInlineMarkdown(text);

    return (
        <>
            {tokens.map((token, index) => {
                if (token.type === 'strong') {
                    return (
                        <strong key={index} className={strongClass}>
                            {token.content}
                        </strong>
                    );
                }

                if (token.type === 'em') {
                    return (
                        <em key={index} className="italic">
                            {token.content}
                        </em>
                    );
                }

                if (token.type === 'code') {
                    return (
                        <code key={index} className={codeClass}>
                            {token.content}
                        </code>
                    );
                }

                if (token.type === 'link' && allowLinks) {
                    if (isInternalAppHref(token.href)) {
                        return (
                            <Link
                                key={index}
                                href={token.href}
                                className="text-primary underline underline-offset-2 hover:text-primary/80"
                                onClick={(event: MouseEvent<Element>) => {
                                    if (
                                        !event.metaKey &&
                                        !event.ctrlKey &&
                                        !event.shiftKey &&
                                        !event.altKey &&
                                        event.button === 0
                                    ) {
                                        onNavigate?.();
                                    }
                                }}
                            >
                                {token.label}
                            </Link>
                        );
                    }

                    return (
                        <a
                            key={index}
                            href={token.href}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="text-primary underline underline-offset-2 hover:text-primary/80"
                        >
                            {token.label}
                        </a>
                    );
                }

                if (token.type === 'link') {
                    return <Fragment key={index}>{token.label}</Fragment>;
                }

                return <Fragment key={index}>{token.content}</Fragment>;
            })}
        </>
    );
}

export default AssistantInlineTokens;
