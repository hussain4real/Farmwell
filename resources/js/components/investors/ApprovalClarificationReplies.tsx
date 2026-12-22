import { DateDisplay } from '@/components/common/DateDisplay';
import type { InvestorApprovalRequest } from '@/types/investors';

export type ApprovalClarificationRepliesProps = {
    replies?: InvestorApprovalRequest['clarificationReplies'];
    className?: string;
};

export function ApprovalClarificationReplies({
    replies,
    className,
}: ApprovalClarificationRepliesProps) {
    if (!replies?.length) {
        return null;
    }

    return (
        <div
            className={`space-y-2 rounded-lg border p-3 ${className ?? ''}`.trim()}
        >
            <p className="text-xs font-medium text-muted-foreground">
                Clarification replies
            </p>
            <ul className="space-y-3">
                {replies.map((reply) => (
                    <li key={reply.id}>
                        <p className="text-xs font-medium">
                            {reply.authorName ?? 'Farm team'}
                            {reply.createdAt && (
                                <span className="text-muted-foreground">
                                    {' '}
                                    · <DateDisplay value={reply.createdAt} />
                                </span>
                            )}
                        </p>
                        <p className="mt-1 break-words whitespace-pre-wrap">
                            {reply.body}
                        </p>
                    </li>
                ))}
            </ul>
        </div>
    );
}

export default ApprovalClarificationReplies;
