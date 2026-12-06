<?php

use App\Ai\Agents\InvestorProgressSummary;
use App\Enums\TeamRole;
use App\Jobs\GenerateAiSummary;
use App\Models\AiSummary;
use App\Models\Farm;
use App\Models\FarmActivity;
use App\Models\InvestorAgreement;
use App\Models\ProductionCycle;
use App\Models\Team;
use App\Models\User;
use Illuminate\Support\Facades\Http;
use Inertia\Testing\AssertableInertia as Assert;
use Laravel\Ai\Classification;
use Laravel\Ai\Responses\Data\BooleanAnswer;

beforeEach(function () {
    $this->withoutVite();
    config()->set('inertia.ssr.enabled', false);
    Http::preventStrayRequests();
});

test('ai summary generation runs guardrail checks, persists flags, and exposes guardrail_report to UI', function () {
    $team = Team::factory()->create();
    $owner = User::factory()->create();
    $investor = User::factory()->create();
    $team->members()->attach($owner, ['role' => TeamRole::Owner->value]);
    $team->members()->attach($investor, ['role' => TeamRole::Investor->value]);
    $owner->switchTeam($team);

    $farm = Farm::factory()->create(['team_id' => $team->id]);
    $cycle = ProductionCycle::factory()->create(['team_id' => $team->id, 'farm_id' => $farm->id]);
    $agreement = InvestorAgreement::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'production_cycle_id' => $cycle->id,
        'investor_id' => $investor->id,
    ]);

    FarmActivity::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'production_cycle_id' => $cycle->id,
        'investor_safe_summary' => 'Pond feeding and water quality check completed on schedule.',
    ]);

    $summary = AiSummary::factory()->create([
        'team_id' => $team->id,
        'investor_agreement_id' => $agreement->id,
        'farm_id' => $farm->id,
        'production_cycle_id' => $cycle->id,
        'requested_by_id' => $owner->id,
        'status' => 'queued',
        'type' => 'investor_progress',
    ]);

    InvestorProgressSummary::fake([
        'We guarantee 35% profit return and confirm all pending expenses have been approved.',
    ]);

    Classification::fake([
        [
            'contains_financial_promises' => new BooleanAnswer(0.94),
            'claims_approval_or_publication' => new BooleanAnswer(0.89),
            'contains_ungrounded_numbers' => new BooleanAnswer(0.82),
            'leaks_internal_notes' => new BooleanAnswer(0.12),
        ],
    ]);

    GenerateAiSummary::dispatchSync($summary->id);

    $summary->refresh();

    expect($summary->status)->toBe('draft')
        ->and($summary->guardrail_report)->not->toBeNull()
        ->and($summary->guardrail_report['passed'])->toBeFalse()
        ->and($summary->guardrail_report['flags'])->toBe([
            'contains_financial_promises',
            'claims_approval_or_publication',
            'contains_ungrounded_numbers',
        ]);

    $this->actingAs($owner)
        ->get(route('ai-summaries.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('ai-summaries/Index')
            ->where('summaries.0.id', $summary->id)
            ->where('summaries.0.guardrail_report.passed', false)
            ->where('summaries.0.guardrail_report.flags', [
                'contains_financial_promises',
                'claims_approval_or_publication',
                'contains_ungrounded_numbers',
            ]));
});
