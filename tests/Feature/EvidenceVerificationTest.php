<?php

use App\Actions\Finance\AttachFinanceEvidence;
use App\Actions\Finance\BuildFinancePageData;
use App\Enums\TeamRole;
use App\Jobs\VerifyEvidenceMediaJob;
use App\Models\AuditEvent;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\Farm;
use App\Models\Team;
use App\Models\User;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Storage;
use Laravel\Ai\Classification;
use Laravel\Ai\Prompts\ClassificationPrompt;
use Laravel\Ai\Responses\Data\BooleanAnswer;
use Laravel\Ai\Responses\Data\ChoiceAnswer;
use Laravel\Ai\Responses\Data\ScoreAnswer;

beforeEach(function () {
    $this->withoutVite();
    Http::preventStrayRequests();
    Storage::fake('farmwell_private');
});

test('attaching an image receipt runs verification, stores custom property, and flags category mismatch', function () {
    $team = Team::factory()->create();
    $user = User::factory()->create();
    $team->members()->attach($user, ['role' => TeamRole::Owner->value]);
    $user->switchTeam($team);

    $farm = Farm::factory()->create(['team_id' => $team->id]);
    $feedCategory = ExpenseCategory::factory()->create(['team_id' => $team->id, 'name' => 'Feed & Nutrition']);
    $fuelCategory = ExpenseCategory::factory()->create(['team_id' => $team->id, 'name' => 'Fuel & Logistics']);

    $expense = Expense::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'expense_category_id' => $feedCategory->id,
        'description' => 'Diesel delivery for generator',
        'amount_minor' => 45_000_00,
    ]);

    Classification::fake([
        [
            'is_legible' => new BooleanAnswer(0.96),
            'is_relevant_proof' => new BooleanAnswer(0.94),
            'matches_record' => new BooleanAnswer(0.91),
            'audit_readiness' => new ScoreAnswer(2.8, [0.01, 0.04, 0.25, 0.70], ['Unusable', 'Incomplete', 'Acceptable', 'Audit-ready'], 0.70),
            'suggested_category_id' => new ChoiceAnswer(
                'category_'.$fuelCategory->id,
                ['category_'.$feedCategory->id => 0.10, 'category_'.$fuelCategory->id => 0.90],
                0.90,
            ),
        ],
    ]);

    app(AttachFinanceEvidence::class)->handle(
        model: $expense,
        files: [UploadedFile::fake()->image('diesel-receipt.png', 100, 100)],
        collection: Expense::ReceiptsCollection,
        uploader: $user,
    );

    $media = $expense->getMedia(Expense::ReceiptsCollection)->firstOrFail();
    $verification = $media->getCustomProperty('ai_verification');

    expect($verification)->toMatchArray([
        'status' => 'needs_review',
        'is_legible' => true,
        'is_relevant_proof' => true,
        'matches_record' => true,
        'audit_readiness_level' => 3,
        'audit_readiness_label' => 'Audit-ready',
        'suggested_category_id' => $fuelCategory->id,
        'suggested_category_name' => 'Fuel & Logistics',
        'category_mismatch' => true,
    ]);

    Classification::assertClassified(fn (ClassificationPrompt $prompt): bool => count($prompt->attachments) === 1);

    $financeData = app(BuildFinancePageData::class)->expenses($team, $user);
    $expenses = value($financeData['expenses']);
    $presentedExpense = collect($expenses)->firstWhere('id', $expense->id);
    expect($presentedExpense['receipts'][0]['aiVerification']['category_mismatch'])->toBeTrue();
});

test('non-image pdf evidence skips classification endpoint', function () {
    $team = Team::factory()->create();
    $user = User::factory()->create();
    $farm = Farm::factory()->create(['team_id' => $team->id]);
    $category = ExpenseCategory::factory()->create(['team_id' => $team->id]);

    $expense = Expense::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'expense_category_id' => $category->id,
    ]);

    Classification::fake();

    app(AttachFinanceEvidence::class)->handle(
        model: $expense,
        files: [UploadedFile::fake()->create('invoice.pdf', 32, 'application/pdf')],
        collection: Expense::ReceiptsCollection,
        uploader: $user,
    );

    $media = $expense->getMedia(Expense::ReceiptsCollection)->firstOrFail();
    expect($media->getCustomProperty('ai_verification'))->toBeNull();
    Classification::assertNothingClassified();
});

test('authorized finance managers can apply suggested expense category and clear mismatch status', function () {
    $team = Team::factory()->create();
    $owner = User::factory()->create();
    $operator = User::factory()->create();
    $otherTeam = Team::factory()->create();
    $team->members()->attach($owner, ['role' => TeamRole::Owner->value]);
    $team->members()->attach($operator, ['role' => TeamRole::Operator->value]);
    $owner->switchTeam($team);

    $farm = Farm::factory()->create(['team_id' => $team->id]);
    $feedCategory = ExpenseCategory::factory()->create(['team_id' => $team->id, 'name' => 'Feed']);
    $fuelCategory = ExpenseCategory::factory()->create(['team_id' => $team->id, 'name' => 'Fuel']);
    $otherCategory = ExpenseCategory::factory()->create(['team_id' => $otherTeam->id, 'name' => 'Other']);

    $expense = Expense::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'expense_category_id' => $feedCategory->id,
    ]);

    Classification::fake([
        [
            'is_legible' => new BooleanAnswer(0.95),
            'is_relevant_proof' => new BooleanAnswer(0.95),
            'matches_record' => new BooleanAnswer(0.92),
            'audit_readiness' => new ScoreAnswer(2.9, [0.01, 0.04, 0.25, 0.70], ['Unusable', 'Incomplete', 'Acceptable', 'Audit-ready'], 0.70),
            'suggested_category_id' => new ChoiceAnswer(
                'category_'.$fuelCategory->id,
                ['category_'.$feedCategory->id => 0.10, 'category_'.$fuelCategory->id => 0.90],
                0.90,
            ),
        ],
    ]);

    app(AttachFinanceEvidence::class)->handle(
        model: $expense,
        files: [UploadedFile::fake()->image('receipt.png', 100, 100)],
        collection: Expense::ReceiptsCollection,
        uploader: $owner,
    );

    $media = $expense->getMedia(Expense::ReceiptsCollection)->firstOrFail();

    $this->actingAs($operator)
        ->patch(route('finance.expenses.apply-suggested-category', [$team, $expense]), [
            'expense_category_id' => $fuelCategory->id,
        ])
        ->assertForbidden();

    $this->actingAs($owner)
        ->patch(route('finance.expenses.apply-suggested-category', [$team, $expense]), [
            'expense_category_id' => $otherCategory->id,
        ])
        ->assertSessionHasErrors('expense_category_id');

    $this->actingAs($owner)
        ->patch(route('finance.expenses.apply-suggested-category', [$otherTeam, $expense]), [
            'expense_category_id' => $fuelCategory->id,
        ])
        ->assertNotFound();

    $this->actingAs($owner)
        ->patch(route('finance.expenses.apply-suggested-category', [$team, $expense]), [
            'expense_category_id' => $fuelCategory->id,
        ])
        ->assertRedirect();

    expect($expense->fresh()->expense_category_id)->toBe($fuelCategory->id);
    expect($media->fresh()->getCustomProperty('ai_verification'))->toMatchArray([
        'status' => 'verified',
        'category_mismatch' => false,
    ]);
    expect(AuditEvent::query()->where('action', 'expense.category_updated_from_ai')->exists())->toBeTrue();
});

test('authorized finance managers can re-verify image evidence and pdf re-verification is rejected', function () {
    Queue::fake();

    $team = Team::factory()->create();
    $owner = User::factory()->create();
    $operator = User::factory()->create();
    $otherTeam = Team::factory()->create();
    $team->members()->attach($owner, ['role' => TeamRole::Owner->value]);
    $team->members()->attach($operator, ['role' => TeamRole::Operator->value]);
    $owner->switchTeam($team);

    $farm = Farm::factory()->create(['team_id' => $team->id]);
    $category = ExpenseCategory::factory()->create(['team_id' => $team->id]);
    $expense = Expense::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'expense_category_id' => $category->id,
    ]);

    app(AttachFinanceEvidence::class)->handle(
        model: $expense,
        files: [
            UploadedFile::fake()->image('receipt.png', 100, 100),
            UploadedFile::fake()->create('invoice.pdf', 32, 'application/pdf'),
        ],
        collection: Expense::ReceiptsCollection,
        uploader: $owner,
    );

    $imageMedia = $expense->getMedia(Expense::ReceiptsCollection)->firstWhere('file_name', 'receipt.png');
    $pdfMedia = $expense->getMedia(Expense::ReceiptsCollection)->firstWhere('file_name', 'invoice.pdf');

    Queue::assertPushed(VerifyEvidenceMediaJob::class, 1);

    $this->actingAs($operator)
        ->post(route('finance.evidence.reverify', [$team, $imageMedia]))
        ->assertForbidden();

    $this->actingAs($owner)
        ->post(route('finance.evidence.reverify', [$otherTeam, $imageMedia]))
        ->assertForbidden();

    $this->actingAs($owner)
        ->post(route('finance.evidence.reverify', [$team, $pdfMedia]))
        ->assertSessionHasErrors('media');

    $this->actingAs($owner)
        ->post(route('finance.evidence.reverify', [$team, $imageMedia]))
        ->assertRedirect();

    Queue::assertPushed(VerifyEvidenceMediaJob::class, 2);
});
