<?php

use App\Actions\Finance\RecordExpense;
use App\Actions\Investors\BuildInvestorStatement;
use App\Ai\Agents\FarmwellAssistant;
use App\Ai\Exceptions\SafeToolException;
use App\Ai\Tools\Concerns\InteractsWithFarmwellContext;
use App\Ai\Tools\RecordExpenseTool;
use App\Ai\Tools\SendWhatsappReportPdfTool;
use App\Enums\TeamRole;
use App\Listeners\LogFailedAiTool;
use App\Models\ExpenseCategory;
use App\Models\Farm;
use App\Models\InvestorAgreement;
use App\Models\Team;
use App\Models\User;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Validator;
use Illuminate\Validation\ValidationException;
use Laravel\Ai\Approvals\PendingApproval;
use Laravel\Ai\Events\ToolFailed;
use Laravel\Ai\Responses\AgentResponse;
use Laravel\Ai\Tools\Request as ToolRequest;

test('safely helper returns result, preserves validation and safe exceptions, and wraps unexpected errors', function () {
    $team = Team::factory()->pro()->create();
    $user = User::factory()->create();

    $harness = new class($team, $user)
    {
        use InteractsWithFarmwellContext;

        /**
         * @param  Closure(): string  $callback
         */
        public function runSafely(Closure $callback, ?string $fallback = null): string
        {
            return $fallback === null
                ? $this->safely($callback)
                : $this->safely($callback, $fallback);
        }
    };

    expect($harness->runSafely(fn (): string => '{"ok":true}'))->toBe('{"ok":true}');

    $validationException = new ValidationException(Validator::make([], ['amount' => 'required']));
    expect(fn (): string => $harness->runSafely(fn (): string => throw $validationException))
        ->toThrow(ValidationException::class);

    $safeException = new SafeToolException('Already sanitized error.');
    expect(fn (): string => $harness->runSafely(fn (): string => throw $safeException))
        ->toThrow(SafeToolException::class, 'Already sanitized error.');

    $rootCause = new RuntimeException('SQLSTATE[08006] postgres://secret:pass@db.internal:5432/app');
    try {
        $harness->runSafely(fn (): string => throw $rootCause, 'Custom safe message.');
        $this->fail('Expected SafeToolException to be thrown.');
    } catch (SafeToolException $exception) {
        expect($exception->getMessage())->toBe('Custom safe message.')
            ->and($exception->getPrevious())->toBe($rootCause);
    }
});

test('tool failed listener logs structured metadata without argument values or raw exception messages', function () {
    $team = Team::factory()->pro()->create();
    $user = User::factory()->create();
    $agent = new FarmwellAssistant($team, $user);
    $tool = new RecordExpenseTool($team, $user);
    $listener = new LogFailedAiTool;

    Log::spy();

    $wrapped = new SafeToolException(
        'Unable to complete that action right now. Please try again.',
        previous: new RuntimeException('Sensitive database connection string leak'),
    );

    $listener->handle(new ToolFailed(
        invocationId: 'inv-1',
        toolInvocationId: 'tool-inv-1',
        agent: $agent,
        tool: $tool,
        arguments: ['amount' => '5000', 'secret_note' => 'top-secret-value'],
        exception: $wrapped,
        time: 12.345,
    ));

    $direct = new InvalidArgumentException('Raw internal detail');
    $listener->handle(new ToolFailed(
        invocationId: 'inv-2',
        toolInvocationId: 'tool-inv-2',
        agent: $agent,
        tool: $tool,
        arguments: ['farm_id' => 7],
        exception: $direct,
        time: 4.56,
    ));

    Log::shouldHaveReceived('warning')->twice();

    Log::shouldHaveReceived('warning')->withArgs(function (string $message, array $context): bool {
        return $message === 'AI tool execution failed.'
            && $context['agent'] === FarmwellAssistant::class
            && $context['tool'] === RecordExpenseTool::class
            && $context['exception'] === RuntimeException::class
            && $context['duration_ms'] === 12.3
            && $context['invocation_id'] === 'inv-1'
            && $context['tool_invocation_id'] === 'tool-inv-1'
            && $context['argument_keys'] === ['amount', 'secret_note']
            && ! in_array('top-secret-value', $context, true);
    });

    Log::shouldHaveReceived('warning')->withArgs(function (string $message, array $context): bool {
        return $message === 'AI tool execution failed.'
            && $context['exception'] === InvalidArgumentException::class
            && $context['duration_ms'] === 4.6
            && $context['argument_keys'] === ['farm_id'];
    });
});

test('approved tool failure is caught gracefully during approval resume without leaking internal details', function () {
    $team = Team::factory()->pro()->create();
    $owner = User::factory()->create();
    $team->members()->attach($owner, ['role' => TeamRole::Owner->value]);
    $owner->switchTeam($team);

    $farm = Farm::factory()->for($team)->create(['name' => 'Green Valley']);
    $category = ExpenseCategory::factory()->for($team)->create(['name' => 'Feed']);

    $pendingApproval = new PendingApproval(
        id: 'call_expense_fail_1',
        tool: 'RecordExpenseTool',
        arguments: [
            'farm_id' => $farm->id,
            'expense_category_id' => $category->id,
            'amount' => '8500.00',
            'description' => 'Starter feed',
            'incurred_on' => now()->toDateString(),
        ],
        reason: 'Record expense of 8500.00: Starter feed',
    );

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([$pendingApproval]),
        'I could not save that expense right now. Please try again in a moment.',
    ]);

    $this->mock(RecordExpense::class)
        ->shouldReceive('handle')
        ->once()
        ->andThrow(new RuntimeException('SQLSTATE[08006] postgres://postgres:supersecret@db.internal:5432/farmwell'));

    Log::spy();

    $this->actingAs($owner);

    $initialResponse = $this->postJson(route('assistant.messages.store', $team), [
        'message' => 'Record 8500 starter feed expense today',
    ])->assertOk();

    $initialLines = preg_split("/\r\n|\n|\r/", $initialResponse->streamedContent()) ?: [];
    $initialEvents = [];
    foreach ($initialLines as $line) {
        if (str_starts_with($line, 'data: ') && $line !== 'data: [DONE]') {
            $initialEvents[] = json_decode(substr($line, 6), true, flags: JSON_THROW_ON_ERROR);
        }
    }

    $conversationId = collect($initialEvents)->firstWhere('type', 'conversation')['conversation_id'] ?? null;
    expect($conversationId)->toBeString();

    $resumeResponse = $this->postJson(route('assistant.approvals.store', [$team, $conversationId]), [
        'decisions' => [
            'call_expense_fail_1' => ['action' => 'approve'],
        ],
    ])->assertOk();

    $rawStream = $resumeResponse->streamedContent();
    $resumeLines = preg_split("/\r\n|\n|\r/", $rawStream) ?: [];
    $resumeEvents = [];
    foreach ($resumeLines as $line) {
        if (str_starts_with($line, 'data: ') && $line !== 'data: [DONE]') {
            $resumeEvents[] = json_decode(substr($line, 6), true, flags: JSON_THROW_ON_ERROR);
        }
    }

    $toolResult = collect($resumeEvents)->firstWhere('type', 'tool_result');
    $streamText = collect($resumeEvents)
        ->where('type', 'text_delta')
        ->pluck('delta')
        ->implode('');

    expect($toolResult)->not->toBeNull()
        ->and($toolResult['successful'])->toBeFalse()
        ->and($toolResult['result'])->toContain('Unable to complete that action right now. Please try again.')
        ->and($rawStream)->not->toContain('SQLSTATE')
        ->and($rawStream)->not->toContain('supersecret')
        ->and($streamText)->toContain('I could not save that expense right now.');

    $persistedMessage = DB::table('agent_conversation_messages')
        ->where('conversation_id', $conversationId)
        ->where('role', 'assistant')
        ->latest('created_at')
        ->first();

    expect($persistedMessage)->not->toBeNull()
        ->and((string) $persistedMessage->steps)->toContain('"failed":true')
        ->and((string) $persistedMessage->steps)->not->toContain('SQLSTATE')
        ->and((string) $persistedMessage->steps)->not->toContain('supersecret');

    Log::shouldHaveReceived('warning')->once()->withArgs(function (string $message, array $context): bool {
        return $message === 'AI tool execution failed.'
            && $context['tool'] === RecordExpenseTool::class
            && $context['exception'] === RuntimeException::class;
    });
});

test('whatsapp pdf report tool wraps unexpected renderer failures in a safe exception', function () {
    $team = Team::factory()->pro()->create();
    $owner = User::factory()->create();
    $investor = User::factory()->create();
    $team->members()->attach($owner, ['role' => TeamRole::Owner->value]);
    $team->members()->attach($investor, ['role' => TeamRole::Investor->value]);
    $farm = Farm::factory()->for($team)->create();

    InvestorAgreement::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'investor_id' => $investor->id,
        'created_by_id' => $owner->id,
        'title' => 'Palm Agreement',
        'starts_on' => now()->subMonth()->toDateString(),
    ]);

    $this->mock(BuildInvestorStatement::class)
        ->shouldReceive('render')
        ->once()
        ->andThrow(new RuntimeException('dompdf binary trace /var/www/secret'));

    $tool = new SendWhatsappReportPdfTool($team, $owner, '97455500090');

    try {
        $tool->handle(new ToolRequest(['report_type' => 'investor_statement']));
        $this->fail('Expected SafeToolException to be thrown.');
    } catch (SafeToolException $exception) {
        expect($exception->getMessage())->toBe('Unable to generate or send the PDF report right now. Please try again shortly.')
            ->and($exception->getPrevious()?->getMessage())->toBe('dompdf binary trace /var/www/secret');
    }
});
