export type ReportGeneration = {
    status: 'queued' | 'generating' | 'ready' | 'failed';
    failure_message: string | null;
};

export function isReportPending(status: ReportGeneration['status']): boolean {
    return status === 'queued' || status === 'generating';
}
