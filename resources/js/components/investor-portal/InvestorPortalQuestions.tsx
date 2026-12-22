import { Form } from '@inertiajs/react';
import { MessageSquare } from 'lucide-react';
import { useMemo, useState } from 'react';
import { DateDisplay } from '@/components/common/DateDisplay';
import { Heading } from '@/components/common/Heading';
import { InputError } from '@/components/common/InputError';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { formatInvestorDate } from '@/lib/investor-portal';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type { InvestorPortalAgreement } from '@/types/investors';

type SubjectOption = {
    value: string;
    label: string;
    type: string;
    id: number;
};

export type InvestorPortalQuestionsProps = {
    agreement: InvestorPortalAgreement;
    currentTeamSlug: string;
};

export function InvestorPortalQuestions({
    agreement,
    currentTeamSlug,
}: InvestorPortalQuestionsProps) {
    const [selectedSubject, setSelectedSubject] = useState('');

    const subjectOptions = useMemo<SubjectOption[]>(() => {
        const items: SubjectOption[] = [];

        for (const group of agreement.fundingTimeline) {
            for (const milestone of group.milestones) {
                items.push({
                    value: `funding_phase:${milestone.id}`,
                    label: `Funding: ${milestone.name}`,
                    type: 'funding_phase',
                    id: milestone.id,
                });
            }
        }

        for (const expense of agreement.expenses) {
            items.push({
                value: `expense:${expense.id}`,
                label: `Expense: ${expense.categoryName} (${formatInvestorDate(expense.incurredOn)})`,
                type: 'expense',
                id: expense.id,
            });
        }

        for (const harvest of agreement.harvestRecords) {
            items.push({
                value: `harvest:${harvest.id}`,
                label: `Harvest: ${harvest.commodityName} (${formatInvestorDate(harvest.harvestedOn)})`,
                type: 'harvest',
                id: harvest.id,
            });
        }

        for (const sale of agreement.saleRecords) {
            items.push({
                value: `sale:${sale.id}`,
                label: `Sale: ${sale.buyerName} (${formatInvestorDate(sale.soldOn)})`,
                type: 'sale',
                id: sale.id,
            });
        }

        for (const distribution of agreement.distributionRecords) {
            items.push({
                value: `distribution:${distribution.id}`,
                label: `Distribution: ${distribution.buyerName}`,
                type: 'distribution',
                id: distribution.id,
            });
        }

        for (const activity of agreement.activities) {
            items.push({
                value: `activity:${activity.id}`,
                label: `Update: ${activity.activityType} (${formatInvestorDate(activity.activityDate)})`,
                type: 'activity',
                id: activity.id,
            });
        }

        return items;
    }, [agreement]);

    const parsedSubject = useMemo(() => {
        if (!selectedSubject) {
            return { type: '', id: '' };
        }

        const [type, id] = selectedSubject.split(':');

        return { type: type ?? '', id: id ?? '' };
    }, [selectedSubject]);

    return (
        <section className="space-y-4">
            <Heading
                variant="small"
                title="Questions"
                description="Send a question about this agreement or a specific record to the farm team."
            />

            {currentTeamSlug && (
                <Form
                    action={routes.investorComments.store(
                        currentTeamSlug,
                        agreement.id,
                    )}
                    method="post"
                    resetOnSuccess
                    onSuccess={() => setSelectedSubject('')}
                    className="grid gap-3 rounded-2xl border bg-card p-4 shadow-xs sm:p-5"
                >
                    {({ errors, processing }) => (
                        <>
                            {subjectOptions.length > 0 && (
                                <div className="grid gap-1.5">
                                    <Label
                                        htmlFor={`comment-subject-${agreement.id}`}
                                    >
                                        Related record (optional)
                                    </Label>
                                    <select
                                        id={`comment-subject-${agreement.id}`}
                                        value={selectedSubject}
                                        onChange={(event) =>
                                            setSelectedSubject(
                                                event.target.value,
                                            )
                                        }
                                        className="h-10 w-full rounded-md border bg-background px-3 text-sm"
                                    >
                                        <option value="">
                                            General agreement question
                                        </option>
                                        {subjectOptions.map((option) => (
                                            <option
                                                key={option.value}
                                                value={option.value}
                                            >
                                                {option.label}
                                            </option>
                                        ))}
                                    </select>
                                    {parsedSubject.type && (
                                        <input
                                            type="hidden"
                                            name="subject_type"
                                            value={parsedSubject.type}
                                        />
                                    )}
                                    {parsedSubject.id && (
                                        <input
                                            type="hidden"
                                            name="subject_id"
                                            value={parsedSubject.id}
                                        />
                                    )}
                                </div>
                            )}

                            <div className="grid gap-1.5">
                                <Label htmlFor={`comment-${agreement.id}`}>
                                    Question or note
                                </Label>
                                <textarea
                                    id={`comment-${agreement.id}`}
                                    rows={3}
                                    maxLength={2000}
                                    name="body"
                                    placeholder="Ask about a milestone, expense, yield, or update..."
                                    className="w-full rounded-md border bg-background px-3 py-2 text-sm"
                                    required
                                />
                                <InputError message={errors.body} />
                            </div>

                            <div>
                                <Button
                                    type="submit"
                                    disabled={processing}
                                    className="min-h-11 sm:min-h-9"
                                >
                                    <MessageSquare
                                        className="size-4"
                                        aria-hidden="true"
                                    />
                                    Send question
                                </Button>
                            </div>
                        </>
                    )}
                </Form>
            )}

            {agreement.comments.length > 0 ? (
                <div className="space-y-3">
                    {agreement.comments.map((comment) => (
                        <div
                            key={comment.id}
                            className="rounded-2xl border bg-card p-4 text-sm shadow-xs"
                        >
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <div className="flex flex-wrap items-center gap-2">
                                    <p className="font-semibold">
                                        {comment.authorName}
                                    </p>
                                    <Badge
                                        variant="outline"
                                        className={cn(
                                            comment.isInvestor === false &&
                                                'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-800/60 dark:bg-emerald-950/60 dark:text-emerald-200',
                                        )}
                                    >
                                        {comment.isInvestor === false
                                            ? 'Farm team'
                                            : 'Investor'}
                                    </Badge>
                                    <Badge variant="secondary">
                                        {comment.subjectLabel}
                                    </Badge>
                                </div>
                                {comment.createdAt && (
                                    <DateDisplay
                                        value={comment.createdAt}
                                        className="text-xs text-muted-foreground"
                                    />
                                )}
                            </div>
                            <p className="mt-2 break-words whitespace-pre-wrap">
                                {comment.body}
                            </p>
                        </div>
                    ))}
                </div>
            ) : (
                <p className="rounded-xl border border-dashed p-5 text-sm text-muted-foreground">
                    No questions recorded for this agreement yet.
                </p>
            )}
        </section>
    );
}

export default InvestorPortalQuestions;
