<?php

namespace App\Ai\Tools;

use App\Ai\RunWorkspaceToolRoute;
use App\Ai\Tools\Concerns\InteractsWithFarmwellContext;
use App\Models\Team;
use App\Models\User;
use Illuminate\Contracts\JsonSchema\JsonSchema;
use Illuminate\JsonSchema\Types\Type;
use Illuminate\Support\Str;
use Laravel\Ai\Contracts\Tool;
use Laravel\Ai\Tools\Request;

class QueryWorkspaceTool implements Tool
{
    use InteractsWithFarmwellContext;

    /** @var array<string, list<string>> */
    private const array SnapshotSections = [
        'dashboard' => ['latestActivities', 'upcomingTasks'],
        'farms.index' => ['latestPlanChanges'],
        'farms.show' => ['recentLogs', 'recentActivities', 'openTasks', 'healthEvents'],
        'farms.production-cycles.show' => ['logs', 'inventoryMovements', 'planChanges'],
        'whatsapp-intakes.index' => ['pendingIntakes'],
        'inventory.index' => ['movements'],
        'health.index' => ['events'],
        'finance.index' => ['recentExpenses', 'recentTransfers'],
        'finance.expenses.index' => ['activities'],
        'finance.external-transfers.index' => ['expenses'],
        'harvests.index' => ['harvestRecords', 'saleRecords', 'distributionRecords'],
        'investor-portal.index' => ['agreements'],
    ];

    /** @var array<string, string> */
    private const array SourceSearchSections = [
        'field-diary.index' => 'latestActivities',
        'farm-tasks.index' => 'upcomingTasks',
        'finance.expenses.index' => 'expenses',
        'finance.external-transfers.index' => 'externalTransfers',
    ];

    /** @param array<string, array{string, list<string>, string, list<string>}> $queries */
    public function __construct(protected Team $team, protected User $user, private array $queries) {}

    public function description(): string
    {
        $resources = [];
        foreach ($this->queries as $resource => [, , , $sections]) {
            $resources[] = $resource.' ('.implode(', ', $sections).')';
        }

        return 'Read current records, totals, report status and form choices from the workspace. Available resources and sections: '
            .implode('; ', $resources).'. Use section and search for a narrower result. Browse reports and notifications by page. The notifications filter supports unread. Follow next_page when present. Counts in total_in_snapshot describe the web page sample only.';
    }

    public function handle(Request $request): string
    {
        return $this->safely(function () use ($request): string {
            $query = $this->queries[$request->string('resource')->toString()] ?? null;
            if ($query === null || ! $this->user->canAny($query[1], $this->team)) {
                return $this->encodeResult(['error' => 'You do not have access to this workspace resource.']);
            }

            [$route, , $component, $sections] = $query;
            if ($request->filled('section')) {
                $section = $request->string('section')->toString();
                if (! in_array($section, $sections, true)) {
                    return $this->encodeResult(['error' => 'That section is unavailable for this resource.', 'sections' => $sections]);
                }
                $sections = [$section];
            }

            $page = max(1, min(10000, $request->integer('page', 1)));
            $limit = max(1, min(20, $request->integer('limit', 10)));
            $search = Str::limit($request->string('search')->trim()->toString(), 150, '');

            $arguments = [
                ...$request->all(['farm_id', 'production_cycle_id', 'budget_id', 'investor_agreement_id', 'task', 'filter']),
                'page' => $page,
                'limit' => $limit,
                'search' => $search,
            ];

            $result = app(RunWorkspaceToolRoute::class)->handle($this->team, $this->user, $route, $arguments, component: $component, props: $sections);
            if (! isset($result['data'])) {
                return $this->encodeResult($result);
            }

            if ($route === 'farms.production-cycles.show') {
                $result['summary_pdf'] = route('farms.production-cycles.summary-pdf', [
                    'current_team' => $this->team,
                    'farm' => $arguments['farm_id'],
                    'production_cycle' => $arguments['production_cycle_id'],
                ], absolute: false);
            }

            $needle = Str::lower($search);
            $pagination = [];

            foreach ($result['data'] as $section => $records) {
                if (! is_array($records)) {
                    continue;
                }

                if (isset($records['data'], $records['current_page'])) {
                    if ($search !== '' && (self::SourceSearchSections[$route] ?? null) !== $section) {
                        return $this->encodeResult([
                            'error' => 'Search is unavailable for '.$section.'. Browse its pages to find the record.',
                            'section' => $section,
                        ]);
                    }

                    $result['data'][$section] = $this->reportLinks($route, $arguments, $records['data']);
                    $pagination[$section] = [
                        'page' => $records['current_page'],
                        'total' => $records['total'],
                        'next_page' => $records['next_page_url'] === null ? null : $page + 1,
                    ];

                    continue;
                }

                if (! array_is_list($records)) {
                    continue;
                }

                $records = match ($section) {
                    'approvalRequests' => array_map(fn (array $record): array => array_diff_key($record, ['reviewToken' => true]), $records),
                    'invitations' => array_map(fn (array $record): array => array_diff_key($record, ['phone_url' => true]), $records),
                    'summaries' => array_map(fn (array $record): array => array_diff_key($record, [
                        'source_snapshot' => true, 'generated_html' => true, 'final_html' => true,
                    ]), $records),
                    default => $records,
                };

                if ($needle !== '') {
                    $records = array_values(array_filter($records, fn ($record): bool => Str::contains(
                        Str::lower(json_encode($record, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE)), $needle,
                    )));
                }

                $offset = ($page - 1) * $limit;
                $result['data'][$section] = array_slice($records, $offset, $limit);
                $totalKey = in_array($section, self::SnapshotSections[$route] ?? [], true) ? 'total_in_snapshot' : 'total';
                $pagination[$section] = [
                    'page' => $page,
                    $totalKey => count($records),
                    'next_page' => count($records) > $offset + $limit ? $page + 1 : null,
                ];
            }

            if ($pagination !== []) {
                $result['pagination'] = $pagination;
            }

            return $this->encodeResult($result);
        });
    }

    /**
     * @param  array<string, mixed>  $arguments
     * @param  list<array<string, mixed>>  $records
     * @return list<array<string, mixed>>
     */
    private function reportLinks(string $route, array $arguments, array $records): array
    {
        if (! in_array($route, [
            'activity-exports.index', 'finance.budget-exports.index', 'harvests.exports.index',
            'harvests.sales.exports.index', 'harvests.distributions.exports.index', 'investor-statements.index',
        ], true)) {
            return $records;
        }

        $routeParameters = ['current_team' => $this->team];
        if ($route === 'finance.budget-exports.index') {
            $routeParameters['budget'] = $arguments['budget_id'];
        } elseif ($route === 'investor-statements.index') {
            $routeParameters['investor_agreement'] = $arguments['investor_agreement_id'];
        }

        return array_map(function (array $record) use ($route, $routeParameters): array {
            if (($record['status'] ?? null) === 'ready') {
                $record['download_url'] = route(Str::beforeLast($route, '.index').'.download', [
                    ...$routeParameters, 'report_artifact' => $record['id'],
                ], absolute: false);
            }

            return $record;
        }, $records);
    }

    /** @return array<string, Type> */
    public function schema(JsonSchema $schema): array
    {
        return [
            'resource' => $schema->string()->enum(array_keys($this->queries))->required(),
            'section' => $schema->string()->description('Optional section from the selected resource.'),
            'farm_id' => $schema->integer()->description('Required for farm and production_cycle.'),
            'production_cycle_id' => $schema->integer()->description('Required for production_cycle.'),
            'budget_id' => $schema->integer()->description('Required for budget_exports.'),
            'investor_agreement_id' => $schema->integer()->description('Required for investor_statements.'),
            'task' => $schema->integer()->description('Include a specific task by ID on the tasks resource.'),
            'filter' => $schema->string()->enum(['all', 'unread'])->description('Inbox filter for notifications.'),
            'search' => $schema->string()->description('Search records by name or other displayed text.'),
            'page' => $schema->integer()->min(1),
            'limit' => $schema->integer()->min(1)->max(20)->description('Number of items per page where supported.'),
        ];
    }
}
