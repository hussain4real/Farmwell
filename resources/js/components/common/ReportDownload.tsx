import { isReportPending } from '@/types/report';
import type { ReportGeneration } from '@/types/report';

export type ReportDownloadProps = {
    report: ReportGeneration;
    href: string;
    format: 'PDF' | 'XLSX';
};

export function ReportDownload({ report, href, format }: ReportDownloadProps) {
    return (
        <div className="text-sm" aria-live="polite">
            {report.status === 'ready' ? (
                <a href={href} className="underline">
                    Download {format}
                </a>
            ) : isReportPending(report.status) ? (
                <span className="text-muted-foreground">
                    {report.status === 'generating'
                        ? `Generating ${format}…`
                        : `Preparing ${format}…`}
                </span>
            ) : (
                <span className="text-destructive">
                    {report.failure_message ?? 'Generation failed.'}
                </span>
            )}
        </div>
    );
}

export default ReportDownload;
