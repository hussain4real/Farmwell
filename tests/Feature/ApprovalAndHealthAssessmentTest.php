<?php

use App\Actions\Health\BuildHealthPageData;
use App\Actions\Health\CreateHealthEvent;
use App\Actions\Investors\BuildInvestorPageData;
use App\Actions\Investors\CreateApprovalRequest;
use App\Ai\Classifiers\AssessApprovalRisk;
use App\Enums\ApprovalRequestType;
use App\Enums\ApprovalTriggerType;
use App\Enums\HealthEventStatus;
use App\Enums\HealthEventType;
use App\Enums\TeamRole;
use App\Jobs\AssessApprovalRiskJob;
use App\Jobs\AssessHealthEventJob;
use App\Models\ApprovalRequest;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\Farm;
use App\Models\InvestorAgreement;
use App\Models\Team;
use App\Models\User;
use Illuminate\Support\Facades\Http;
use Laravel\Ai\Classification;
use Laravel\Ai\Responses\Data\BooleanAnswer;
use Laravel\Ai\Responses\Data\ChoiceAnswer;
use Laravel\Ai\Responses\Data\ScoreAnswer;

beforeEach(function () {
    $this->withoutVite();
    Http::preventStrayRequests();
});

test('creating an approval request assesses financial risk and exposes aiRiskAssessment', function () {
    $team = Team::factory()->create();
    $owner = User::factory()->create();
    $investor = User::factory()->create();
    $team->members()->attach($owner, ['role' => TeamRole::Owner->value]);
    $team->members()->attach($investor, ['role' => TeamRole::Investor->value]);
    $owner->switchTeam($team);

    $farm = Farm::factory()->create(['team_id' => $team->id]);
    $category = ExpenseCategory::factory()->create(['team_id' => $team->id, 'name' => 'Veterinary']);
    $agreement = InvestorAgreement::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'investor_id' => $investor->id,
    ]);

    $expense = Expense::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'investor_agreement_id' => $agreement->id,
        'expense_category_id' => $category->id,
        'description' => 'Misc items',
        'amount_minor' => 950_000_00,
    ]);

    Classification::fake([
        [
            'risk_level' => new ScoreAnswer(2.4, [0.02, 0.13, 0.60, 0.25], ['Low', 'Moderate', 'Elevated', 'High'], 0.60),
            'category_mismatch' => new BooleanAnswer(0.85),
            'unusual_description' => new BooleanAnswer(0.88),
            'possible_split_expense' => new BooleanAnswer(0.79),
        ],
    ]);

    $approvalRequest = app(CreateApprovalRequest::class)->handle(
        team: $team,
        agreement: $agreement,
        actor: $owner,
        subject: $expense,
        requestType: ApprovalRequestType::Expense,
        triggerType: ApprovalTriggerType::Threshold,
        requestedAmountMinor: $expense->amount_minor,
        currency: $expense->currency,
        category: $category,
        thresholdAmountMinor: 500_000_00,
    );

    $approvalRequest->refresh();

    expect($approvalRequest->ai_risk_assessment)->toMatchArray([
        'risk_level' => 2,
        'risk_label' => 'Elevated',
        'flags' => ['category_mismatch', 'unusual_description', 'possible_split_expense'],
    ]);

    $approvalsData = app(BuildInvestorPageData::class)->approvals($team, $investor);
    $presented = collect($approvalsData['approvalRequests'])->firstWhere('id', $approvalRequest->id);

    expect($presented['aiRiskAssessment'])->toMatchArray([
        'risk_level' => 2,
        'risk_label' => 'Elevated',
    ]);
});

test('creating a health event assesses urgency, outbreak risk, and withdrawal risk', function () {
    $team = Team::factory()->create();
    $owner = User::factory()->create();
    $team->members()->attach($owner, ['role' => TeamRole::Owner->value]);
    $owner->switchTeam($team);

    $farm = Farm::factory()->create(['team_id' => $team->id]);

    Classification::fake([
        [
            'urgency' => new ScoreAnswer(2.7, [0.01, 0.05, 0.34, 0.60], ['Routine', 'Monitor', 'Urgent', 'Critical'], 0.60),
            'outbreak_risk' => new BooleanAnswer(0.91),
            'withdrawal_risk' => new BooleanAnswer(0.84),
            'suggested_event_type' => new ChoiceAnswer(
                HealthEventType::Medication->value,
                [
                    HealthEventType::Medication->value => 0.87,
                    HealthEventType::Vaccination->value => 0.13,
                ],
                0.87,
            ),
        ],
    ]);

    $event = app(CreateHealthEvent::class)->handle(
        team: $team,
        actor: $owner,
        attributes: [
            'farm_id' => $farm->id,
            'event_type' => HealthEventType::Medication->value,
            'title' => 'Oxytetracycline treatment for sudden gill rot',
            'product_name' => 'Oxytetracycline',
            'scheduled_on' => now()->toDateString(),
            'status' => HealthEventStatus::Scheduled->value,
            'affected_count' => 120,
            'notes' => 'Mortality rising rapidly in Pond B; withdrawal days not yet entered.',
        ],
    );

    $event->refresh();

    expect($event->ai_assessment)->toMatchArray([
        'urgency_level' => 3,
        'urgency_label' => 'Critical',
        'outbreak_risk' => true,
        'withdrawal_risk' => true,
        'suggested_event_type' => HealthEventType::Medication->value,
    ]);

    $healthData = app(BuildHealthPageData::class)->handle($team, $owner);
    $presented = collect($healthData['events'])->firstWhere('id', $event->id);

    expect($presented['aiAssessment'])->toMatchArray([
        'urgency_level' => 3,
        'urgency_label' => 'Critical',
        'outbreak_risk' => true,
        'withdrawal_risk' => true,
    ]);
});

test('approval and health assessment jobs ignore missing records and skip when classification is disabled', function () {
    AssessApprovalRiskJob::dispatchSync(999_999);
    AssessHealthEventJob::dispatchSync(999_999);

    config()->set('ai.classification.enabled', false);
    $approvalRequest = ApprovalRequest::factory()->create();
    app(AssessApprovalRisk::class)->handle($approvalRequest);
    expect($approvalRequest->fresh()->ai_risk_assessment)->toBeNull();
});
