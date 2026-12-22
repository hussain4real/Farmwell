import type { ReactNode } from 'react';
import { cn } from '@/lib/utils';

export type DataTableColumn<T> = {
    key: string;
    header: ReactNode;
    align?: 'left' | 'center' | 'right';
    className?: string;
    headerClassName?: string;
    cell: (row: T, index: number) => ReactNode;
};

export type DataTableProps<T> = {
    rows: T[];
    columns: DataTableColumn<T>[];
    getRowKey: (row: T, index: number) => string | number;
    emptyState?: ReactNode;
    className?: string;
    caption?: string;
};

const alignClasses: Record<'left' | 'center' | 'right', string> = {
    left: 'text-left',
    center: 'text-center',
    right: 'text-right',
};

export function DataTable<T>({
    rows,
    columns,
    getRowKey,
    emptyState,
    className,
    caption,
}: DataTableProps<T>) {
    if (rows.length === 0 && emptyState) {
        return <>{emptyState}</>;
    }

    return (
        <div
            className={cn(
                'overflow-hidden rounded-xl border bg-card shadow-xs',
                className,
            )}
        >
            <div className="overflow-x-auto">
                <table className="w-full caption-bottom text-sm">
                    {caption && (
                        <caption className="sr-only">{caption}</caption>
                    )}
                    <thead className="border-b bg-muted/40">
                        <tr>
                            {columns.map((column) => (
                                <th
                                    key={column.key}
                                    scope="col"
                                    className={cn(
                                        'px-4 py-3 text-xs font-medium whitespace-nowrap text-muted-foreground',
                                        alignClasses[column.align ?? 'left'],
                                        column.headerClassName,
                                    )}
                                >
                                    {column.header}
                                </th>
                            ))}
                        </tr>
                    </thead>
                    <tbody className="divide-y">
                        {rows.map((row, rowIndex) => (
                            <tr
                                key={getRowKey(row, rowIndex)}
                                className="transition-colors hover:bg-muted/30"
                            >
                                {columns.map((column) => (
                                    <td
                                        key={column.key}
                                        className={cn(
                                            'px-4 py-3 align-middle',
                                            alignClasses[
                                                column.align ?? 'left'
                                            ],
                                            column.className,
                                        )}
                                    >
                                        {column.cell(row, rowIndex)}
                                    </td>
                                ))}
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>
        </div>
    );
}

export default DataTable;
