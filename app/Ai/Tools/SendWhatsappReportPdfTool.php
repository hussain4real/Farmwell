<?php

namespace App\Ai\Tools;

use App\Actions\AiSummaries\InvestorSummaryEligibility;
use App\Actions\FarmOperations\BuildCycleSummaryExport;
use App\Actions\Investors\BuildInvestorStatement;
use App\Ai\Tools\Concerns\InteractsWithFarmwellContext;
use App\Enums\InvestorAgreementStatus;
use App\Enums\TeamRole;
use App\Models\InvestorAgreement;
use App\Models\ProductionCycle;
use App\Models\Team;
use App\Models\User;
use App\Services\WhatsappCloudClient;
use Illuminate\Contracts\JsonSchema\JsonSchema;
use Illuminate\JsonSchema\Types\Type;
use Illuminate\Support\Str;
use Laravel\Ai\Contracts\Tool;
use Laravel\Ai\Tools\Request;
use Spatie\LaravelPdf\Facades\Pdf;

class SendWhatsappReportPdfTool implements Tool
{
    use InteractsWithFarmwellContext;

    public function __construct(
        protected Team $team,
        protected User $user,
        protected string $recipientWaId,
    ) {}

    public function description(): string
    {
        return 'Generate and send a styled Farmwell PDF report (investor_statement or cycle_summary) directly into the user\'s WhatsApp chat.';
    }

    public function handle(Request $request): string
    {
        return $this->safely(
            fn (): string => match ($request['report_type'] ?? null) {
                'investor_statement' => $this->sendInvestorStatement($request),
                'cycle_summary' => $this->sendCycleSummary($request),
                default => $this->encodeResult(['error' => 'Unsupported report type. Use investor_statement or cycle_summary.']),
            },
            'Unable to generate or send the PDF report right now. Please try again shortly.',
        );
    }

    /**
     * @return array<string, Type>
     */
    public function schema(JsonSchema $schema): array
    {
        return [
            'report_type' => $schema->string()
                ->enum(['investor_statement', 'cycle_summary'])
                ->description('Which styled PDF report to generate and send to WhatsApp.')
                ->required(),
            'investor_agreement_id' => $schema->integer()
                ->description('Investor agreement ID for investor_statement when the workspace has multiple agreements.'),
            'production_cycle_id' => $schema->integer()
                ->description('Production cycle ID for cycle_summary when the workspace has multiple cycles.'),
            'period_start' => $schema->string()
                ->description('Optional statement start date (YYYY-MM-DD). Defaults to agreement start date or start of year.'),
            'period_end' => $schema->string()
                ->description('Optional statement end date (YYYY-MM-DD). Defaults to today.'),
        ];
    }

    private function sendInvestorStatement(Request $request): string
    {
        if (! $this->allows('viewInvestorPortal') && ! $this->allows('viewInvestorAgreements')) {
            return $this->encodeResult(['error' => 'Not authorized to view investor statements.']);
        }

        $investorOnly = ! $this->allows('viewInvestorAgreements') || $this->user->teamRole($this->team) === TeamRole::Investor;

        $query = InvestorAgreement::query()
            ->where('team_id', $this->team->id)
            ->whereIn('status', [InvestorAgreementStatus::Active, InvestorAgreementStatus::Completed])
            ->when($investorOnly, fn ($builder) => $builder->where('investor_id', $this->user->id));

        $agreementId = $request['investor_agreement_id'] ?? null;

        if (is_numeric($agreementId) && (int) $agreementId > 0) {
            $agreement = (clone $query)->find((int) $agreementId);
            if (! $agreement instanceof InvestorAgreement) {
                return $this->encodeResult(['error' => 'Investor agreement not found.']);
            }
        } else {
            $agreements = (clone $query)->orderBy('id')->get();
            if ($agreements->isEmpty()) {
                return $this->encodeResult(['error' => 'No active or completed investor agreements found.']);
            }

            if ($agreements->count() > 1) {
                return $this->encodeResult([
                    'error' => 'Multiple investor agreements exist. Specify investor_agreement_id.',
                    'agreements' => $agreements->map(static fn (InvestorAgreement $item): array => [
                        'id' => $item->id,
                        'title' => $item->title,
                    ])->all(),
                ]);
            }

            /** @var InvestorAgreement $agreement */
            $agreement = $agreements->first();
        }

        $start = $this->parseDateString($request['period_start'] ?? null)
            ?? ($agreement->starts_on?->toDateString() ?? now()->startOfYear()->toDateString());
        $end = $this->parseDateString($request['period_end'] ?? null) ?? now()->toDateString();

        if ($start > $end) {
            return $this->encodeResult(['error' => 'period_start must be on or before period_end.']);
        }

        $summaryText = app(InvestorSummaryEligibility::class)->forStatement($agreement, $start, $end)?->final_text;
        $html = app(BuildInvestorStatement::class)->render($agreement, $start, $end, $summaryText);
        $pdfBytes = base64_decode(Pdf::html($html)->driver('dompdf')->base64());

        $filename = Str::slug($agreement->title.'-statement-'.$start.'-to-'.$end).'.pdf';
        $caption = "📄 Investor Statement — {$agreement->title} ({$start} to {$end})";

        app(WhatsappCloudClient::class)->sendDocument($this->recipientWaId, $pdfBytes, $filename, $caption);

        return $this->encodeResult([
            'sent' => true,
            'report_type' => 'investor_statement',
            'filename' => $filename,
            'agreement' => $agreement->title,
            'period_start' => $start,
            'period_end' => $end,
        ]);
    }

    private function sendCycleSummary(Request $request): string
    {
        if (! $this->allows('viewFieldWork')) {
            return $this->encodeResult(['error' => 'Not authorized to view production cycle summaries.']);
        }

        $query = ProductionCycle::query()
            ->where('team_id', $this->team->id)
            ->with('farm');

        $cycleId = $request['production_cycle_id'] ?? null;

        if (is_numeric($cycleId) && (int) $cycleId > 0) {
            $cycle = (clone $query)->find((int) $cycleId);
            if (! $cycle instanceof ProductionCycle) {
                return $this->encodeResult(['error' => 'Production cycle not found.']);
            }
        } else {
            $cycles = (clone $query)->orderBy('id')->get();
            if ($cycles->isEmpty()) {
                return $this->encodeResult(['error' => 'No production cycles found in this workspace.']);
            }

            if ($cycles->count() > 1) {
                return $this->encodeResult([
                    'error' => 'Multiple production cycles exist. Specify production_cycle_id.',
                    'cycles' => $cycles->map(static fn (ProductionCycle $item): array => [
                        'id' => $item->id,
                        'name' => $item->name,
                        'farm_name' => $item->farm?->name,
                    ])->all(),
                ]);
            }

            /** @var ProductionCycle $cycle */
            $cycle = $cycles->first();
        }

        $farm = $cycle->farm;
        $summary = app(BuildCycleSummaryExport::class)->handle($this->team, $farm, $cycle, $this->user);
        $html = view('reports.cycle-summary', $summary)->render();
        $pdfBytes = base64_decode(Pdf::html($html)->driver('dompdf')->base64());

        $filename = Str::slug($farm->name.'-'.$cycle->name.'-summary').'.pdf';
        $caption = "📄 Cycle Summary — {$farm->name} ({$cycle->name})";

        app(WhatsappCloudClient::class)->sendDocument($this->recipientWaId, $pdfBytes, $filename, $caption);

        return $this->encodeResult([
            'sent' => true,
            'report_type' => 'cycle_summary',
            'filename' => $filename,
            'farm' => $farm->name,
            'cycle' => $cycle->name,
        ]);
    }
}
