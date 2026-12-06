<?php

use App\Actions\Ai\CalculateAiUsageCost;
use App\Ai\ClassificationRunner;
use App\Enums\AiUsageFeature;
use App\Models\AiUsageEvent;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\Farm;
use App\Models\Team;
use App\Models\User;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Storage;
use Laravel\Ai\Classification;
use Laravel\Ai\Classification\Boolean;
use Laravel\Ai\Enums\Lab;
use Laravel\Ai\Responses\ClassificationResponse;
use Laravel\Ai\Responses\Data\BooleanAnswer;
use Laravel\Ai\Responses\Data\Meta;
use Laravel\Ai\Responses\Data\TextUsage;

beforeEach(function () {
    $this->withoutVite();
    Http::preventStrayRequests();
});

test('classification events log usage to AiUsageEvent with fallback gemini-decision-1 pricing', function () {
    $team = Team::factory()->create();
    $user = User::factory()->create();

    Classification::fake([
        static fn () => new ClassificationResponse(
            answers: ['is_urgent' => new BooleanAnswer(0.92)],
            usage: new TextUsage(inputTokens: 1_000_000, outputTokens: 0),
            meta: new Meta(Lab::Gemini->value, 'gemini-decision-1'),
        ),
    ]);

    $response = app(ClassificationRunner::class)->run(
        classification: Classification::of('Mortality spike in pond 2')->question('is_urgent', new Boolean('Is this urgent?')),
        feature: AiUsageFeature::WhatsappIntakeTriage,
        teamId: $team->id,
        userId: $user->id,
        classifierClass: 'App\\Ai\\Classifiers\\TriageWhatsappIntake',
        metadata: ['whatsapp_intake_id' => 42],
    );

    expect($response)->not->toBeNull();
    expect($response->answer('is_urgent')->isTrue())->toBeTrue();

    $event = AiUsageEvent::query()->sole();
    expect($event->team_id)->toBe($team->id)
        ->and($event->user_id)->toBe($user->id)
        ->and($event->feature)->toBe(AiUsageFeature::WhatsappIntakeTriage)
        ->and($event->agent_class)->toBe('App\\Ai\\Classifiers\\TriageWhatsappIntake')
        ->and($event->provider)->toBe('gemini')
        ->and($event->model)->toBe('gemini-decision-1')
        ->and($event->status)->toBe('completed')
        ->and($event->input_tokens)->toBe(1_000_000)
        ->and($event->output_tokens)->toBe(0)
        ->and($event->pricing_status)->toBe('priced')
        ->and($event->cost_microdollars)->toBe(100_000)
        ->and($event->metadata)->toMatchArray([
            'whatsapp_intake_id' => 42,
            'question_count' => 1,
        ]);
});

test('classification runner respects disabled kill switch when not faked', function () {
    config()->set('ai.classification.enabled', false);

    $response = app(ClassificationRunner::class)->run(
        classification: Classification::of('Test input')->question('ok', new Boolean('Is ok?')),
        feature: AiUsageFeature::AssistantRouting,
    );

    expect($response)->toBeNull();
    expect(AiUsageEvent::query()->count())->toBe(0);
});

test('classification runner fails open and logs failed usage when classification throws', function () {
    $team = Team::factory()->create();

    Classification::fake([
        static function (): never {
            throw new RuntimeException('Gemini Decisions API timed out');
        },
    ]);

    $response = app(ClassificationRunner::class)->run(
        classification: Classification::of('Test input')->question('ok', new Boolean('Is ok?')),
        feature: AiUsageFeature::AssistantRouting,
        teamId: $team->id,
    );

    expect($response)->toBeNull();

    $event = AiUsageEvent::query()->sole();
    expect($event->status)->toBe('failed')
        ->and($event->feature)->toBe(AiUsageFeature::AssistantRouting)
        ->and($event->error_message)->toContain('Gemini Decisions API timed out');
});

test('cost calculator provides fallback pricing for gemini-decision-1 and leaves unknown models unpriced', function () {
    $calculator = app(CalculateAiUsageCost::class);

    $decisionCost = $calculator->calculate('google', 'gemini-decision-1', 500_000, 0);
    expect($decisionCost['pricing_status'])->toBe('priced')
        ->and($decisionCost['input_cost_microdollars'])->toBe(50_000)
        ->and($decisionCost['output_cost_microdollars'])->toBe(0)
        ->and($decisionCost['cost_microdollars'])->toBe(50_000);

    $unknownCost = $calculator->calculate('gemini', 'unknown-custom-model', 500_000, 0);
    expect($unknownCost['pricing_status'])->toBe('unpriced')
        ->and($unknownCost['cost_microdollars'])->toBe(0);
});

test('imageAttachmentFor returns null when file is missing on disk and direct classification uses default context', function () {
    Storage::fake('farmwell_private');

    $team = Team::factory()->create();
    $farm = Farm::factory()->create(['team_id' => $team->id]);
    $category = ExpenseCategory::factory()->create(['team_id' => $team->id]);
    $expense = Expense::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'expense_category_id' => $category->id,
    ]);

    $missingMedia = $expense->addMedia(UploadedFile::fake()->image('missing.png', 20, 20))
        ->toMediaCollection(Expense::ReceiptsCollection, 'farmwell_private');
    Storage::disk('farmwell_private')->delete($missingMedia->getPathRelativeToRoot());

    expect(ClassificationRunner::imageAttachmentFor($missingMedia))->toBeNull();

    Classification::fake([
        ['ok' => new BooleanAnswer(0.8)],
    ]);

    Classification::of('Direct check')->question('ok', new Boolean('Ok?'))->classify();

    $event = AiUsageEvent::query()->sole();
    expect($event->feature)->toBe(AiUsageFeature::Other)
        ->and($event->agent_class)->toBe(Classification::class);
});
