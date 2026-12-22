import { Fragment, useMemo } from 'react';
import { parseAssistantMarkdown } from '@/lib/assistantMarkdown';
import type { MarkdownBlock, TableAlignment } from '@/lib/assistantMarkdown';
import { cn } from '@/lib/utils';
import { AssistantInlineTokens } from './AssistantInlineTokens';

export type AssistantMessageContentProps = {
    content: string;
};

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
                            <AssistantInlineTokens text={block.text} />
                        </h1>
                    );
                }

                if (block.type === 'heading' && block.level === 2) {
                    return (
                        <h2
                            key={blockIndex}
                            className="text-sm font-semibold tracking-tight text-foreground"
                        >
                            <AssistantInlineTokens text={block.text} />
                        </h2>
                    );
                }

                if (block.type === 'heading') {
                    return (
                        <h3
                            key={blockIndex}
                            className="text-[13px] font-semibold tracking-tight text-foreground"
                        >
                            <AssistantInlineTokens text={block.text} />
                        </h3>
                    );
                }

                if (block.type === 'table') {
                    return (
                        <div
                            key={blockIndex}
                            tabIndex={0}
                            role="region"
                            aria-label="Summary table"
                            className="my-2 overflow-x-auto rounded-xl border border-border/80 bg-background/70 shadow-xs focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none dark:bg-background/40"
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
                                                            block.alignments[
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
                                            rowIndex === block.rows.length - 1;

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
                                                        if (colIndex === 0) {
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
                                                                        allowLinks={
                                                                            false
                                                                        }
                                                                        codeClass="rounded bg-muted px-1 py-0.5 font-mono text-[11px]"
                                                                    />
                                                                </th>
                                                            );
                                                        }

                                                        return (
                                                            <td
                                                                key={colIndex}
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
                                                                    text={cell}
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
                                    <AssistantInlineTokens text={item} />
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
                                    <AssistantInlineTokens text={item} />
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
                                        codeClass="rounded bg-muted px-1 py-0.5 font-mono text-[11px]"
                                    />
                                </p>
                            ))}
                        </blockquote>
                    );
                }

                if (block.type === 'code') {
                    return (
                        <pre
                            key={blockIndex}
                            className="overflow-x-auto rounded-lg border border-border/70 bg-muted/60 p-3 font-mono text-xs text-foreground"
                        >
                            <code>{block.code}</code>
                        </pre>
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
