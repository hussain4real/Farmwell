import { AlertCircle, Check, Copy, Download } from 'lucide-react';
import { Fragment, useEffect, useMemo, useRef, useState } from 'react';
import { parseAssistantMarkdown } from '@/lib/assistantMarkdown';
import type { MarkdownBlock, TableAlignment } from '@/lib/assistantMarkdown';
import {
    serializeMarkdownTableToCsv,
    serializeMarkdownTableToTsv,
} from '@/lib/assistantUi';
import { cn } from '@/lib/utils';
import { AssistantInlineTokens } from './AssistantInlineTokens';

export type AssistantMessageContentProps = {
    content: string;
    onNavigate?: () => void;
};

let lastCopyAnnouncement = '';

function legacyCopyText(text: string): boolean {
    if (typeof document === 'undefined') {
        return false;
    }

    const previousFocus = document.activeElement as HTMLElement | null;
    const field = Object.assign(document.createElement('textarea'), {
        value: text,
    });
    field.setAttribute('readonly', '');
    field.style.cssText = 'position:fixed;top:0;opacity:0;pointer-events:none';
    document.body.append(field);
    field.select();

    try {
        return document.execCommand('copy');
    } catch {
        return false;
    } finally {
        field.remove();
        previousFocus?.focus?.({ preventScroll: true });
    }
}

async function writeTextToClipboard(text: string): Promise<boolean> {
    if (!text) {
        return false;
    }

    try {
        if (typeof navigator !== 'undefined' && navigator.clipboard) {
            await navigator.clipboard.writeText(text);

            return true;
        }
    } catch {
        // Fall back to execCommand when Async Clipboard is unavailable or denied.
    }

    return legacyCopyText(text);
}

function downloadTableCsv(
    headers: string[],
    rows: ReadonlyArray<{ cells: string[] }>,
): void {
    if (typeof document === 'undefined' || typeof URL === 'undefined') {
        return;
    }

    const csv = `\uFEFF${serializeMarkdownTableToCsv(headers, rows)}`;
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = 'farmwell-table.csv';
    link.style.display = 'none';
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function CopyActionButton({
    text,
    ariaLabel,
    label,
    testId,
}: {
    text: string;
    ariaLabel: string;
    label?: string;
    testId: string;
}) {
    const [status, setStatus] = useState<'idle' | 'copied' | 'failed'>('idle');
    const [announcement, setAnnouncement] = useState('');
    const resetTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

    useEffect(() => {
        return () => {
            if (resetTimerRef.current) {
                clearTimeout(resetTimerRef.current);
            }
        };
    }, []);

    const handleCopy = async () => {
        if (resetTimerRef.current) {
            clearTimeout(resetTimerRef.current);
        }

        const ok = await writeTextToClipboard(text);
        let message = ok ? 'Copied' : 'Copy failed';

        if (message === lastCopyAnnouncement) {
            message = `${message}\u00A0`;
        }

        lastCopyAnnouncement = message;
        setStatus(ok ? 'copied' : 'failed');
        setAnnouncement(message);
        resetTimerRef.current = setTimeout(() => {
            setStatus('idle');
            setAnnouncement('');
        }, 2000);
    };

    return (
        <span className="relative inline-flex items-center">
            <button
                type="button"
                data-testid={testId}
                data-copied={status === 'copied' ? '' : undefined}
                data-failed={status === 'failed' ? '' : undefined}
                aria-label={ariaLabel}
                title={
                    status === 'copied'
                        ? 'Copied'
                        : status === 'failed'
                          ? 'Copy failed'
                          : ariaLabel
                }
                onClick={() => void handleCopy()}
                className={cn(
                    'inline-flex min-h-7 min-w-7 items-center justify-center gap-1 rounded-md border border-transparent px-1.5 text-[11px] font-medium text-muted-foreground transition-colors hover:border-border/70 hover:bg-background hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none',
                    status === 'copied' &&
                        'text-emerald-700 dark:text-emerald-300',
                    status === 'failed' && 'text-destructive',
                )}
            >
                {status === 'copied' ? (
                    <Check className="size-3.5" aria-hidden="true" />
                ) : status === 'failed' ? (
                    <AlertCircle className="size-3.5" aria-hidden="true" />
                ) : (
                    <Copy className="size-3.5" aria-hidden="true" />
                )}
                {label && (
                    <span>
                        {status === 'copied'
                            ? 'Copied'
                            : status === 'failed'
                              ? 'Failed'
                              : label}
                    </span>
                )}
            </button>
            <span className="sr-only" role="status">
                {announcement}
            </span>
        </span>
    );
}

function isNumericLookingCell(raw: string): boolean {
    const stripped = raw.replace(/[*_`]/g, '').trim();

    return /^(?:[₦$€£]|[A-Z]{3}\s)?[-+]?\d[\d,]*(?:\.\d+)?%?$/.test(stripped);
}

function cellAlignmentClass(
    alignment: TableAlignment | undefined,
    rawCell: string,
): string {
    if (alignment === 'right' || isNumericLookingCell(rawCell)) {
        return 'text-right tabular-nums whitespace-nowrap';
    }

    if (alignment === 'center') {
        return 'text-center';
    }

    return 'text-left';
}

function headerAlignmentClass(alignment: TableAlignment | undefined): string {
    if (alignment === 'right') {
        return 'text-right';
    }

    if (alignment === 'center') {
        return 'text-center';
    }

    return 'text-left';
}

function isHeadingSubtitlePair(
    blocks: MarkdownBlock[],
    index: number,
): boolean {
    const previous = index > 0 ? blocks[index - 1] : null;
    const current = blocks[index];

    if (
        !previous ||
        previous.type !== 'heading' ||
        current.type !== 'paragraph'
    ) {
        return false;
    }

    return (
        current.lines.length === 1 &&
        /^\*\*.+\*\*$/.test(current.lines[0].trim())
    );
}

export function AssistantMessageContent({
    content,
    onNavigate,
}: AssistantMessageContentProps) {
    const blocks = useMemo(() => parseAssistantMarkdown(content), [content]);

    return (
        <div className="space-y-2.5 text-[13.5px] leading-relaxed text-foreground">
            {blocks.map((block, blockIndex) => {
                if (block.type === 'heading' && block.level === 1) {
                    return (
                        <h1
                            key={blockIndex}
                            className="text-[15px] font-semibold tracking-tight text-foreground"
                        >
                            <AssistantInlineTokens
                                text={block.text}
                                onNavigate={onNavigate}
                            />
                        </h1>
                    );
                }

                if (block.type === 'heading' && block.level === 2) {
                    return (
                        <h2
                            key={blockIndex}
                            className="text-sm font-semibold tracking-tight text-foreground"
                        >
                            <AssistantInlineTokens
                                text={block.text}
                                onNavigate={onNavigate}
                            />
                        </h2>
                    );
                }

                if (block.type === 'heading') {
                    return (
                        <h3
                            key={blockIndex}
                            className="text-[13px] font-semibold tracking-tight text-foreground"
                        >
                            <AssistantInlineTokens
                                text={block.text}
                                onNavigate={onNavigate}
                            />
                        </h3>
                    );
                }

                if (block.type === 'table') {
                    const tsvText = serializeMarkdownTableToTsv(
                        block.headers,
                        block.rows,
                    );

                    return (
                        <div
                            key={blockIndex}
                            className="my-2 overflow-hidden rounded-xl border border-border/80 bg-background/70 shadow-xs dark:bg-background/40"
                        >
                            <div className="flex items-center justify-end gap-1 border-b border-border/70 bg-muted/45 px-2.5 py-1">
                                <CopyActionButton
                                    text={tsvText}
                                    ariaLabel="Copy table"
                                    label="Copy"
                                    testId="assistant-table-copy"
                                />
                                <button
                                    type="button"
                                    data-testid="assistant-table-csv"
                                    aria-label="Download table as CSV"
                                    title="Download CSV"
                                    onClick={() =>
                                        downloadTableCsv(
                                            block.headers,
                                            block.rows,
                                        )
                                    }
                                    className="inline-flex min-h-7 min-w-7 items-center justify-center gap-1 rounded-md border border-transparent px-1.5 text-[11px] font-medium text-muted-foreground transition-colors hover:border-border/70 hover:bg-background hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
                                >
                                    <Download
                                        className="size-3.5"
                                        aria-hidden="true"
                                    />
                                    <span>CSV</span>
                                </button>
                            </div>
                            <div
                                tabIndex={0}
                                role="region"
                                aria-label="Summary table"
                                className="overflow-x-auto focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
                            >
                                <table className="w-full border-separate border-spacing-0 text-xs">
                                    <thead className="sticky top-0 z-10 bg-muted/75 backdrop-blur-xs">
                                        <tr>
                                            {block.headers.map(
                                                (header, colIndex) => (
                                                    <th
                                                        key={colIndex}
                                                        scope="col"
                                                        className={cn(
                                                            'border-b border-border/80 px-3 py-2 text-[11px] font-medium tracking-wide text-muted-foreground uppercase',
                                                            headerAlignmentClass(
                                                                block
                                                                    .alignments[
                                                                    colIndex
                                                                ],
                                                            ),
                                                        )}
                                                    >
                                                        <AssistantInlineTokens
                                                            text={header}
                                                            allowLinks={false}
                                                            codeClass="rounded bg-muted px-1 py-0.5 font-mono text-[11px]"
                                                        />
                                                    </th>
                                                ),
                                            )}
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {block.rows.map((row, rowIndex) => {
                                            const isLast =
                                                rowIndex ===
                                                block.rows.length - 1;

                                            return (
                                                <tr
                                                    key={rowIndex}
                                                    className={cn(
                                                        row.highlighted
                                                            ? 'bg-primary/[0.08] font-semibold text-foreground dark:bg-primary/[0.15]'
                                                            : rowIndex % 2 === 1
                                                              ? 'bg-muted/20'
                                                              : undefined,
                                                    )}
                                                >
                                                    {row.cells.map(
                                                        (cell, colIndex) => {
                                                            if (
                                                                colIndex === 0
                                                            ) {
                                                                return (
                                                                    <th
                                                                        key={
                                                                            colIndex
                                                                        }
                                                                        scope="row"
                                                                        className={cn(
                                                                            'border-b border-border/50 px-3 py-2 text-left font-medium text-foreground/90',
                                                                            row.highlighted &&
                                                                                'font-semibold text-foreground',
                                                                            isLast &&
                                                                                'border-b-0',
                                                                        )}
                                                                    >
                                                                        <AssistantInlineTokens
                                                                            text={
                                                                                cell
                                                                            }
                                                                            onNavigate={
                                                                                onNavigate
                                                                            }
                                                                            codeClass="rounded bg-muted px-1 py-0.5 font-mono text-[11px]"
                                                                        />
                                                                    </th>
                                                                );
                                                            }

                                                            return (
                                                                <td
                                                                    key={
                                                                        colIndex
                                                                    }
                                                                    className={cn(
                                                                        'border-b border-border/50 px-3 py-2 text-foreground/90',
                                                                        cellAlignmentClass(
                                                                            block
                                                                                .alignments[
                                                                                colIndex
                                                                            ],
                                                                            cell,
                                                                        ),
                                                                        row.highlighted &&
                                                                            'font-semibold text-primary',
                                                                        isLast &&
                                                                            'border-b-0',
                                                                    )}
                                                                >
                                                                    <AssistantInlineTokens
                                                                        text={
                                                                            cell
                                                                        }
                                                                        onNavigate={
                                                                            onNavigate
                                                                        }
                                                                        codeClass="rounded bg-muted px-1 py-0.5 font-mono text-[11px]"
                                                                    />
                                                                </td>
                                                            );
                                                        },
                                                    )}
                                                </tr>
                                            );
                                        })}
                                    </tbody>
                                </table>
                            </div>
                        </div>
                    );
                }

                if (block.type === 'list' && block.ordered) {
                    return (
                        <ol
                            key={blockIndex}
                            className="list-decimal space-y-1.5 pl-5 marker:font-medium marker:text-primary"
                        >
                            {block.items.map((item, itemIndex) => (
                                <li key={itemIndex}>
                                    <AssistantInlineTokens
                                        text={item}
                                        onNavigate={onNavigate}
                                    />
                                </li>
                            ))}
                        </ol>
                    );
                }

                if (block.type === 'list') {
                    return (
                        <ul
                            key={blockIndex}
                            className="list-disc space-y-1.5 pl-5 marker:text-primary"
                        >
                            {block.items.map((item, itemIndex) => (
                                <li key={itemIndex}>
                                    <AssistantInlineTokens
                                        text={item}
                                        onNavigate={onNavigate}
                                    />
                                </li>
                            ))}
                        </ul>
                    );
                }

                if (block.type === 'blockquote') {
                    return (
                        <blockquote
                            key={blockIndex}
                            className="rounded-r-lg border-l-2 border-primary/50 bg-primary/[0.05] px-3 py-2 text-xs leading-relaxed text-foreground/90"
                        >
                            {block.lines.map((line, lineIndex) => (
                                <p key={lineIndex}>
                                    <AssistantInlineTokens
                                        text={line}
                                        onNavigate={onNavigate}
                                        codeClass="rounded bg-muted px-1 py-0.5 font-mono text-[11px]"
                                    />
                                </p>
                            ))}
                        </blockquote>
                    );
                }

                if (block.type === 'code') {
                    const langLabel = block.language.trim() || 'code';
                    const copyAriaLabel = block.language.trim()
                        ? `Copy ${block.language.trim()} code`
                        : 'Copy code';

                    return (
                        <div
                            key={blockIndex}
                            data-testid="assistant-code-block"
                            className="my-2 overflow-hidden rounded-lg border border-border/70 bg-muted/60"
                        >
                            <div className="flex items-center justify-between gap-2 border-b border-border/70 bg-muted/80 px-3 py-1">
                                <span className="font-mono text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                                    {langLabel}
                                </span>
                                <CopyActionButton
                                    text={block.code}
                                    ariaLabel={copyAriaLabel}
                                    label="Copy"
                                    testId="assistant-code-copy"
                                />
                            </div>
                            <pre
                                tabIndex={0}
                                className="overflow-x-auto p-3 font-mono text-xs text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
                            >
                                <code>{block.code}</code>
                            </pre>
                        </div>
                    );
                }

                if (block.type === 'divider') {
                    return <hr key={blockIndex} className="border-border/70" />;
                }

                return (
                    <p
                        key={blockIndex}
                        className={cn(
                            'text-foreground/90',
                            isHeadingSubtitlePair(blocks, blockIndex) &&
                                '-mt-1.5 text-xs text-muted-foreground',
                        )}
                    >
                        {block.lines.map((line, lineIndex) => (
                            <Fragment key={lineIndex}>
                                {lineIndex > 0 && <br />}
                                <AssistantInlineTokens
                                    text={line}
                                    onNavigate={onNavigate}
                                    strongClass="font-semibold text-foreground"
                                />
                            </Fragment>
                        ))}
                    </p>
                );
            })}
        </div>
    );
}

export default AssistantMessageContent;
