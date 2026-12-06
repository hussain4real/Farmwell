<?php

namespace App\Listeners;

use App\Actions\Ai\CalculateAiUsageCost;
use App\Ai\Contracts\HasUsageContext;
use App\Enums\AiUsageFeature;
use App\Models\AiUsageEvent;
use App\Support\PlatformImpersonation;
use Illuminate\Support\Str;
use Laravel\Ai\Classification;
use Laravel\Ai\Events\AgentFailed;
use Laravel\Ai\Events\AgentPrompted;
use Laravel\Ai\Events\AgentStreamed;
use Laravel\Ai\Events\ClassificationFailed;
use Laravel\Ai\Events\Classified;
use Laravel\Ai\Events\Classifying;
use Laravel\Ai\Events\PromptingAgent;
use Throwable;

class RecordAiUsage
{
    /**
     * Start timestamps keyed by invocation ID, using monotonic hrtime nanoseconds.
     *
     * @var array<string, int>
     */
    private array $startedAt = [];

    /**
     * Stack of active classification usage contexts.
     *
     * @var list<array{team_id: ?int, user_id: ?int, feature: AiUsageFeature, classifier_class: string, metadata: array<string, mixed>}>
     */
    private array $classificationContexts = [];

    public function __construct(
        private CalculateAiUsageCost $calculator,
    ) {}

    /**
     * @param  array<string, mixed>  $metadata
     */
    public function pushClassificationContext(
        AiUsageFeature $feature,
        ?int $teamId = null,
        ?int $userId = null,
        string $classifierClass = '',
        array $metadata = [],
    ): void {
        $this->classificationContexts[] = [
            'team_id' => $teamId,
            'user_id' => $userId,
            'feature' => $feature,
            'classifier_class' => $classifierClass !== '' ? $classifierClass : Classification::class,
            'metadata' => $metadata,
        ];
    }

    public function popClassificationContext(): void
    {
        array_pop($this->classificationContexts);
    }

    public function handleStarting(PromptingAgent $event): void
    {
        $this->markInvocationStarted($event->invocationId);
    }

    public function handleClassificationStarting(Classifying $event): void
    {
        $this->markInvocationStarted($event->invocationId);
    }

    public function handleCompleted(AgentPrompted $event): void
    {
        $this->safelyRecord(function () use ($event): void {
            $durationMs = $this->consumeDurationMs($event->invocationId);
            $agent = $event->prompt->agent;
            $context = $agent instanceof HasUsageContext
                ? $agent->usageContext()
                : ['team_id' => null, 'user_id' => null, 'feature' => AiUsageFeature::Other, 'metadata' => []];

            $response = $event->response;
            $provider = $this->calculator->normalizeProvider(
                (string) ($response->meta->provider ?: $event->prompt->provider->name()),
            );
            $model = (string) ($response->meta->model ?: $event->prompt->model);

            $usage = $response->usage;
            $inputTokens = max(0, (int) $usage->inputTokens);
            $outputTokens = max(0, (int) $usage->outputTokens);
            $cacheReadTokens = max(0, (int) ($usage->cacheReadInputTokens ?? 0));
            $cacheWriteTokens = max(0, (int) ($usage->cacheWriteInputTokens ?? 0));
            $reasoningTokens = max(0, (int) ($usage->reasoningTokens ?? 0));

            $cost = $this->calculator->calculate(
                provider: $provider,
                model: $model,
                inputTokens: $inputTokens,
                outputTokens: $outputTokens,
                cacheReadTokens: $cacheReadTokens,
                cacheWriteTokens: $cacheWriteTokens,
                reasoningTokens: $reasoningTokens,
            );

            $toolNames = array_values(array_unique(array_filter(array_map(
                static fn (object $call): string => (string) ($call->name ?? ''),
                $response->toolCalls->all(),
            ))));

            $metadata = [
                ...($context['metadata'] ?? []),
                ...($toolNames !== [] ? ['tools' => $toolNames] : []),
            ];

            AiUsageEvent::query()->firstOrCreate(
                ['invocation_id' => $event->invocationId],
                [
                    'team_id' => $context['team_id'],
                    'user_id' => $context['user_id'],
                    'impersonator_id' => $this->resolveImpersonatorId(),
                    'feature' => $context['feature'],
                    'agent_class' => $agent::class,
                    'provider' => $provider !== '' ? $provider : 'openai',
                    'model' => $model !== '' ? $model : 'unknown',
                    'conversation_id' => $response->conversationId,
                    'status' => $response->hasPendingApprovals() ? 'paused' : 'completed',
                    'is_streamed' => $event instanceof AgentStreamed,
                    'steps_count' => max(1, $response->steps->count()),
                    'tool_calls_count' => $response->toolCalls->count(),
                    'input_tokens' => $inputTokens,
                    'uncached_input_tokens' => $cost['uncached_input_tokens'],
                    'cache_read_tokens' => $cacheReadTokens,
                    'cache_write_tokens' => $cacheWriteTokens,
                    'output_tokens' => $outputTokens,
                    'reasoning_tokens' => $reasoningTokens,
                    'total_tokens' => $inputTokens + $outputTokens,
                    'input_cost_microdollars' => $cost['input_cost_microdollars'],
                    'output_cost_microdollars' => $cost['output_cost_microdollars'],
                    'cache_cost_microdollars' => $cost['cache_cost_microdollars'],
                    'cost_microdollars' => $cost['cost_microdollars'],
                    'pricing_status' => $cost['pricing_status'],
                    'duration_ms' => $durationMs,
                    'error_message' => null,
                    'metadata' => $metadata !== [] ? $metadata : null,
                    'occurred_at' => now(),
                ],
            );
        });
    }

    public function handleFailed(AgentFailed $event): void
    {
        $this->safelyRecord(function () use ($event): void {
            $durationMs = $this->consumeDurationMs($event->invocationId);
            $agent = $event->prompt->agent;
            $context = $agent instanceof HasUsageContext
                ? $agent->usageContext()
                : ['team_id' => null, 'user_id' => null, 'feature' => AiUsageFeature::Other, 'metadata' => []];

            $provider = $this->calculator->normalizeProvider($event->prompt->provider->name());
            $model = $event->prompt->model;

            AiUsageEvent::query()->firstOrCreate(
                ['invocation_id' => $event->invocationId],
                [
                    'team_id' => $context['team_id'],
                    'user_id' => $context['user_id'],
                    'impersonator_id' => $this->resolveImpersonatorId(),
                    'feature' => $context['feature'],
                    'agent_class' => $agent::class,
                    'provider' => $provider !== '' ? $provider : 'openai',
                    'model' => $model !== '' ? $model : 'unknown',
                    'conversation_id' => null,
                    'status' => 'failed',
                    'is_streamed' => false,
                    'steps_count' => 1,
                    'tool_calls_count' => 0,
                    'input_tokens' => 0,
                    'uncached_input_tokens' => 0,
                    'cache_read_tokens' => 0,
                    'cache_write_tokens' => 0,
                    'output_tokens' => 0,
                    'reasoning_tokens' => 0,
                    'total_tokens' => 0,
                    'input_cost_microdollars' => 0,
                    'output_cost_microdollars' => 0,
                    'cache_cost_microdollars' => 0,
                    'cost_microdollars' => 0,
                    'pricing_status' => 'priced',
                    'duration_ms' => $durationMs,
                    'error_message' => Str::limit(trim($event->exception->getMessage()), 255),
                    'metadata' => ($context['metadata'] ?? []) !== [] ? $context['metadata'] : null,
                    'occurred_at' => now(),
                ],
            );
        });
    }

    public function handleClassificationCompleted(Classified $event): void
    {
        $this->safelyRecord(function () use ($event): void {
            $durationMs = $this->consumeDurationMs($event->invocationId);
            $context = $this->currentClassificationContext();
            $response = $event->response;
            $provider = $this->calculator->normalizeProvider(
                (string) ($response->meta->provider ?: $event->provider->name()),
            );
            $model = (string) ($response->meta->model ?: $event->model);

            $usage = $response->usage;
            $inputTokens = max(0, (int) $usage->inputTokens);
            $outputTokens = max(0, (int) $usage->outputTokens);
            $cacheReadTokens = max(0, (int) ($usage->cacheReadInputTokens ?? 0));
            $cacheWriteTokens = max(0, (int) ($usage->cacheWriteInputTokens ?? 0));
            $reasoningTokens = max(0, (int) ($usage->reasoningTokens ?? 0));

            $cost = $this->calculator->calculate(
                provider: $provider,
                model: $model,
                inputTokens: $inputTokens,
                outputTokens: $outputTokens,
                cacheReadTokens: $cacheReadTokens,
                cacheWriteTokens: $cacheWriteTokens,
                reasoningTokens: $reasoningTokens,
            );

            $metadata = [
                ...$context['metadata'],
                'question_count' => count($event->prompt->questions),
            ];

            AiUsageEvent::query()->firstOrCreate(
                ['invocation_id' => $event->invocationId],
                [
                    'team_id' => $context['team_id'],
                    'user_id' => $context['user_id'],
                    'impersonator_id' => $this->resolveImpersonatorId(),
                    'feature' => $context['feature'],
                    'agent_class' => $context['classifier_class'],
                    'provider' => $provider !== '' ? $provider : 'gemini',
                    'model' => $model !== '' ? $model : 'gemini-decision-1',
                    'conversation_id' => null,
                    'status' => 'completed',
                    'is_streamed' => false,
                    'steps_count' => 1,
                    'tool_calls_count' => 0,
                    'input_tokens' => $inputTokens,
                    'uncached_input_tokens' => $cost['uncached_input_tokens'],
                    'cache_read_tokens' => $cacheReadTokens,
                    'cache_write_tokens' => $cacheWriteTokens,
                    'output_tokens' => $outputTokens,
                    'reasoning_tokens' => $reasoningTokens,
                    'total_tokens' => $inputTokens + $outputTokens,
                    'input_cost_microdollars' => $cost['input_cost_microdollars'],
                    'output_cost_microdollars' => $cost['output_cost_microdollars'],
                    'cache_cost_microdollars' => $cost['cache_cost_microdollars'],
                    'cost_microdollars' => $cost['cost_microdollars'],
                    'pricing_status' => $cost['pricing_status'],
                    'duration_ms' => $durationMs,
                    'error_message' => null,
                    'metadata' => $metadata !== [] ? $metadata : null,
                    'occurred_at' => now(),
                ],
            );
        });
    }

    public function handleClassificationFailed(ClassificationFailed $event): void
    {
        $this->safelyRecord(function () use ($event): void {
            $durationMs = $this->consumeDurationMs($event->invocationId);
            $context = $this->currentClassificationContext();
            $provider = $this->calculator->normalizeProvider($event->provider->name());

            AiUsageEvent::query()->firstOrCreate(
                ['invocation_id' => $event->invocationId],
                [
                    'team_id' => $context['team_id'],
                    'user_id' => $context['user_id'],
                    'impersonator_id' => $this->resolveImpersonatorId(),
                    'feature' => $context['feature'],
                    'agent_class' => $context['classifier_class'],
                    'provider' => $provider !== '' ? $provider : 'gemini',
                    'model' => $event->model !== '' ? $event->model : 'gemini-decision-1',
                    'conversation_id' => null,
                    'status' => 'failed',
                    'is_streamed' => false,
                    'steps_count' => 1,
                    'tool_calls_count' => 0,
                    'input_tokens' => 0,
                    'uncached_input_tokens' => 0,
                    'cache_read_tokens' => 0,
                    'cache_write_tokens' => 0,
                    'output_tokens' => 0,
                    'reasoning_tokens' => 0,
                    'total_tokens' => 0,
                    'input_cost_microdollars' => 0,
                    'output_cost_microdollars' => 0,
                    'cache_cost_microdollars' => 0,
                    'cost_microdollars' => 0,
                    'pricing_status' => 'priced',
                    'duration_ms' => $durationMs,
                    'error_message' => Str::limit(trim($event->exception->getMessage()), 255),
                    'metadata' => $context['metadata'] !== [] ? $context['metadata'] : null,
                    'occurred_at' => now(),
                ],
            );
        });
    }

    private function markInvocationStarted(string $invocationId): void
    {
        if (count($this->startedAt) >= 200) {
            array_shift($this->startedAt);
        }

        $this->startedAt[$invocationId] = hrtime(true);
    }

    private function safelyRecord(callable $callback): void
    {
        try {
            $callback();
        } catch (Throwable $exception) {
            report($exception);
        }
    }

    /**
     * @return array{team_id: ?int, user_id: ?int, feature: AiUsageFeature, classifier_class: string, metadata: array<string, mixed>}
     */
    private function currentClassificationContext(): array
    {
        if ($this->classificationContexts === []) {
            return [
                'team_id' => null,
                'user_id' => null,
                'feature' => AiUsageFeature::Other,
                'classifier_class' => Classification::class,
                'metadata' => [],
            ];
        }

        return $this->classificationContexts[array_key_last($this->classificationContexts)];
    }

    private function consumeDurationMs(string $invocationId): ?int
    {
        $started = $this->startedAt[$invocationId] ?? null;
        unset($this->startedAt[$invocationId]);

        if ($started === null) {
            return null;
        }

        return max(0, (int) round((hrtime(true) - $started) / 1_000_000));
    }

    private function resolveImpersonatorId(): ?int
    {
        if (! app()->bound('request')) {
            return null;
        }

        $request = request();
        if (! $request->hasSession()) {
            return null;
        }

        $context = PlatformImpersonation::context($request);

        return $context !== null ? $context['impersonator_id'] : null;
    }
}
