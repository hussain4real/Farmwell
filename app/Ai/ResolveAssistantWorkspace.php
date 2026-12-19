<?php

namespace App\Ai;

use App\Actions\Teams\ResolveWorkspacePlan;
use App\Ai\Data\AssistantWorkspaceResolution;
use App\Enums\TeamRole;
use App\Models\Farm;
use App\Models\InvestorAgreement;
use App\Models\Team;
use App\Models\User;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\Gate;

class ResolveAssistantWorkspace
{
    /** @var list<string> */
    private const array GenericContainerWords = [
        'farm', 'farms', 'workspace', 'workspaces', 'team', 'teams',
    ];

    /** @var list<string> */
    private const array DomainGenericWords = [
        'farm', 'farms', 'workspace', 'workspaces', 'team', 'teams',
        'agro', 'agriculture', 'enterprise', 'enterprises', 'ltd', 'limited', 'llc', 'inc',
        'fish', 'poultry', 'crop', 'crops', 'livestock', 'aquaculture', 'catfish',
        'broiler', 'broilers', 'layer', 'layers', 'dairy', 'pond', 'ponds',
        'ranch', 'orchard', 'estate', 'block', 'unit', 'house', 'pen',
        'the', 'and', 'for', 'of',
    ];

    /** @var list<string> */
    private const array CommonWords = [
        'green', 'blue', 'red', 'black', 'white', 'golden', 'silver',
        'river', 'valley', 'north', 'south', 'east', 'west',
        'lush', 'palm', 'royal', 'prime', 'first', 'star', 'spring', 'fresh',
        'good', 'best', 'main', 'active', 'current', 'other', 'another',
        'new', 'next', 'last', 'daily', 'total', 'full', 'whole',
        'check', 'show', 'open', 'view', 'list', 'find', 'help', 'send',
        'tell', 'give', 'switch', 'change', 'approvals', 'approval', 'pending',
        'updates', 'update', 'status', 'activities', 'activity', 'expenses',
        'expense', 'balance', 'tasks', 'task', 'logs', 'summary', 'report',
        'reports', 'statement', 'overview', 'budget', 'feed', 'feeding',
        'mortality', 'harvest', 'sales', 'stock', 'inventory', 'health',
        'water', 'eggs', 'record', 'please', 'about', 'from', 'with',
        'this', 'that', 'what', 'which', 'where', 'when', 'does', 'have',
        'been', 'today', 'yesterday', 'month', 'week', 'year', 'money',
        'paid', 'cost', 'price', 'plan', 'work', 'wait', 'hello', 'thank',
        'thanks', 'look', 'looks', 'leaves', 'leaf',
    ];

    /** @var list<string> */
    private const array Prepositions = [
        'on', 'for', 'in', 'at', 'about', 'from', 'of', 'to',
    ];

    /** @var list<string> */
    private const array ReferenceLeadingWords = [
        'on', 'for', 'in', 'at', 'about', 'from', 'of', 'to', 'by', 'with',
        'check', 'show', 'open', 'view', 'get', 'list', 'find', 'see',
        'rename', 'create', 'delete', 'remove', 'edit', 'update', 'manage',
        'invite', 'setup', 'configure', 'build', 'start', 'stop', 'close',
        'archive', 'restore', 'export', 'download', 'print', 'share',
        'reset', 'clear', 'link', 'connect', 'disconnect', 'enable', 'disable',
        'save', 'log', 'post', 'add', 'move', 'copy', 'assign', 'approve',
        'reject', 'decline', 'review', 'prepare', 'generate', 'calculate',
        'compare', 'summarize', 'into', 'as',
        'any', 'all', 'is', 'are', 'was', 'were', 'has', 'have', 'does', 'did', 'do', 'can',
        'what', 'which', 'how', 'where', 'when',
        'approvals', 'approval', 'updates', 'update', 'status', 'pending',
        'activities', 'activity', 'expenses', 'expense', 'balance', 'balances',
        'tasks', 'task', 'logs', 'log', 'record', 'records', 'summary',
        'report', 'reports', 'statement', 'overview', 'budget', 'budgets',
        'feed', 'feeding', 'mortality', 'harvest', 'harvests', 'sales',
        'stock', 'inventory', 'health', 'switch', 'change', 'use', 'go',
        'the', 'my', 'our', 'this', 'that', 'your', 'his', 'her', 'their', 'its',
        'a', 'an', 'new', 'next', 'other', 'another', 'current', 'active',
        'main', 'daily', 'total', 'full', 'whole', 'latest', 'recent',
        'today', 'yesterday', 'please', 'tell', 'me', 'us', 'give', 'send',
    ];

    /**
     * @return list<array{id: int, name: string, slug: string, role: string|null, farms: list<string>}>
     */
    public function availableWorkspacesFor(User $user, ResolveWorkspacePlan $plans): array
    {
        return $user->teams()
            ->orderBy('name')
            ->get()
            ->filter(static fn (Team $team): bool => $plans->handle($team)->allowsAssistant())
            ->map(fn (Team $team): array => [
                'id' => $team->id,
                'name' => $team->name,
                'slug' => $team->slug,
                'role' => $user->teamRole($team)?->value,
                'farms' => $this->authorizedFarmsForTeam($user, $team)->pluck('name')->values()->all(),
            ])
            ->values()
            ->all();
    }

    public function resolveForMessage(
        User $user,
        Team $currentTeam,
        string $message,
        ResolveWorkspacePlan $plans,
    ): AssistantWorkspaceResolution {
        if (trim($message) === '') {
            return new AssistantWorkspaceResolution('stay', team: $currentTeam);
        }

        return $this->resolve($user, $currentTeam, $message, $plans, explicitSwitch: false);
    }

    public function resolveExplicitSwitch(
        User $user,
        Team $currentTeam,
        string $query,
        ResolveWorkspacePlan $plans,
    ): AssistantWorkspaceResolution {
        return $this->resolve($user, $currentTeam, trim($query), $plans, explicitSwitch: true);
    }

    /**
     * @param  list<int>  $candidateTeamIds
     */
    public function resolveFromCandidates(
        User $user,
        array $candidateTeamIds,
        string $reply,
        ResolveWorkspacePlan $plans,
    ): ?Team {
        $trimmed = trim($reply);
        if ($trimmed === '' || $candidateTeamIds === []) {
            return null;
        }

        $teamsById = $user->teams()
            ->whereIn('teams.id', $candidateTeamIds)
            ->get()
            ->filter(static fn (Team $team): bool => $plans->handle($team)->allowsAssistant())
            ->keyBy('id');

        /** @var list<Team> $candidates */
        $candidates = [];
        foreach ($candidateTeamIds as $teamId) {
            $team = $teamsById->get($teamId);
            if ($team instanceof Team) {
                $candidates[] = $team;
            }
        }

        if ($candidates === []) {
            return null;
        }

        if (ctype_digit($trimmed)) {
            $index = (int) $trimmed;

            return $candidates[$index - 1] ?? null;
        }

        $normalized = $this->normalize($trimmed);
        $messageTokens = $this->tokenize($normalized);
        $winners = $this->topScoringTeams($candidates, $user, $normalized, $messageTokens, $trimmed, explicitSwitch: true, includeFarms: true);

        if (count($winners) === 1) {
            return $winners[0]['team'];
        }

        $meaningful = array_values(array_filter(
            $messageTokens,
            static fn (string $token): bool => ! in_array($token, self::GenericContainerWords, true),
        ));

        if ($meaningful === []) {
            return null;
        }

        $matched = [];
        foreach ($candidates as $candidate) {
            $labels = [$candidate->name];
            foreach ($this->authorizedFarmsForTeam($user, $candidate) as $farm) {
                $labels[] = $farm->name;
            }

            foreach ($labels as $label) {
                $targetTokens = $this->tokenize($this->normalize($label));
                if ($this->allTokensMatch($meaningful, $targetTokens)) {
                    $matched[] = $candidate;
                    break;
                }
            }
        }

        return count($matched) === 1 ? $matched[0] : null;
    }

    /**
     * @return Collection<int, Farm>
     */
    public function authorizedFarmsForTeam(User $user, Team $team): Collection
    {
        $gate = Gate::forUser($user);
        if ($gate->any(['viewFieldWork', 'viewFinance', 'viewInvestorAgreements'], $team)) {
            return Farm::query()
                ->where('team_id', $team->id)
                ->orderBy('name')
                ->get(['id', 'name']);
        }

        if (! $gate->allows('viewInvestorPortal', $team)) {
            return collect();
        }

        $role = $user->teamRole($team);
        $farmIds = InvestorAgreement::query()
            ->where('team_id', $team->id)
            ->when($role === TeamRole::Investor, static fn ($query) => $query->where('investor_id', $user->id))
            ->pluck('farm_id');

        return Farm::query()
            ->where('team_id', $team->id)
            ->whereIn('id', $farmIds)
            ->orderBy('name')
            ->get(['id', 'name']);
    }

    private function resolve(
        User $user,
        Team $currentTeam,
        string $message,
        ResolveWorkspacePlan $plans,
        bool $explicitSwitch,
    ): AssistantWorkspaceResolution {
        if (! $explicitSwitch) {
            $allScope = $this->detectAllWorkspacesScope($message);
            if ($allScope !== null) {
                return new AssistantWorkspaceResolution(
                    status: 'all_workspaces',
                    scope: $allScope,
                );
            }
        }

        $allTeams = $user->teams()->orderBy('name')->get();
        /** @var list<Team> $assistantTeams */
        $assistantTeams = [];
        /** @var list<Team> $restrictedTeams */
        $restrictedTeams = [];

        foreach ($allTeams as $candidate) {
            if ($plans->handle($candidate)->allowsAssistant()) {
                $assistantTeams[] = $candidate;
            } else {
                $restrictedTeams[] = $candidate;
            }
        }

        $explicitReference = $explicitSwitch ? $message : $this->extractExplicitReference($message);
        $normalizedMessage = $this->normalize($message);
        $messageTokens = $this->tokenize($normalizedMessage);

        $winners = $this->topScoringTeams(
            $assistantTeams,
            $user,
            $normalizedMessage,
            $messageTokens,
            $explicitReference,
            $explicitSwitch,
            includeFarms: true,
        );

        if (count($winners) === 1) {
            $winner = $winners[0];
            $status = $winner['team']->id === $currentTeam->id ? 'stay' : 'resolved';

            return new AssistantWorkspaceResolution(
                status: $status,
                team: $winner['team'],
                reference: $explicitReference,
                matchedFarmName: $winner['farm_name'],
            );
        }

        if (count($winners) > 1) {
            return new AssistantWorkspaceResolution(
                status: 'ambiguous',
                candidates: array_column($winners, 'team'),
                reference: $explicitReference ?? $message,
            );
        }

        if ($restrictedTeams !== []) {
            $restrictedWinners = $this->topScoringTeams(
                $restrictedTeams,
                $user,
                $normalizedMessage,
                $messageTokens,
                $explicitReference,
                $explicitSwitch,
                includeFarms: false,
            );

            if ($restrictedWinners !== []) {
                return new AssistantWorkspaceResolution(
                    status: 'plan_restricted',
                    team: $restrictedWinners[0]['team'],
                    reference: $explicitReference ?? $restrictedWinners[0]['team']->name,
                );
            }
        }

        if ($explicitReference !== null && $explicitReference !== '') {
            return new AssistantWorkspaceResolution(
                status: 'unmatched',
                reference: $explicitReference,
            );
        }

        return new AssistantWorkspaceResolution('stay', team: $currentTeam);
    }

    /**
     * @param  list<Team>  $teams
     * @param  list<string>  $messageTokens
     * @return list<array{team: Team, score: int, farm_name: string|null}>
     */
    private function topScoringTeams(
        array $teams,
        User $user,
        string $normalizedMessage,
        array $messageTokens,
        ?string $explicitReference,
        bool $explicitSwitch,
        bool $includeFarms,
    ): array {
        $bestScore = 0;
        /** @var list<array{team: Team, score: int, farm_name: string|null}> $winners */
        $winners = [];

        foreach ($teams as $team) {
            $targets = [['label' => $team->name, 'farm_name' => null]];

            if ($includeFarms) {
                foreach ($this->authorizedFarmsForTeam($user, $team) as $farm) {
                    $targets[] = ['label' => $farm->name, 'farm_name' => $farm->name];
                }
            }

            $scored = $this->scoreTargets($targets, $normalizedMessage, $messageTokens, $explicitReference, $explicitSwitch);
            if ($scored['score'] === 0) {
                continue;
            }

            if ($scored['score'] > $bestScore) {
                $bestScore = $scored['score'];
                $winners = [['team' => $team, 'score' => $scored['score'], 'farm_name' => $scored['farm_name']]];
            } elseif ($scored['score'] === $bestScore) {
                $winners[] = ['team' => $team, 'score' => $scored['score'], 'farm_name' => $scored['farm_name']];
            }
        }

        return $winners;
    }

    /**
     * @param  list<array{label: string, farm_name: string|null}>  $targets
     * @param  list<string>  $messageTokens
     * @return array{score: int, farm_name: string|null}
     */
    private function scoreTargets(
        array $targets,
        string $normalizedMessage,
        array $messageTokens,
        ?string $explicitReference,
        bool $explicitSwitch,
    ): array {
        $refTokens = $explicitReference !== null
            ? $this->tokenize($this->normalize($explicitReference))
            : [];
        $refDistinctive = $this->distinctiveTokens($refTokens);
        $refMeaningful = array_values(array_filter(
            $refTokens,
            static fn (string $token): bool => ! in_array($token, self::GenericContainerWords, true),
        ));

        $bestScore = 0;
        $bestFarm = null;

        foreach ($targets as $target) {
            $targetPhrase = $this->normalize($target['label']);
            $targetTokens = $this->tokenize($targetPhrase);
            $targetCoreTokens = array_values(array_filter(
                $targetTokens,
                static fn (string $token): bool => ! in_array($token, self::GenericContainerWords, true),
            ));
            $corePhrase = implode(' ', $targetCoreTokens);
            $targetDistinctive = $this->distinctiveTokens($targetTokens);
            $distinctivePhrase = implode(' ', $targetDistinctive);

            $genericMatchCount = 0;
            foreach ($targetTokens as $targetToken) {
                if (in_array($targetToken, self::DomainGenericWords, true) && ! in_array($targetToken, self::GenericContainerWords, true)) {
                    if ($this->tokenMatchesAny($targetToken, $messageTokens)) {
                        $genericMatchCount++;
                    }
                }
            }
            $genericBonus = min(10, $genericMatchCount * 5);

            $score = 0;

            if (strlen($targetPhrase) >= 3 && $this->containsPhrase($normalizedMessage, $targetPhrase)) {
                $score = 100;
            } elseif ($targetDistinctive !== [] && strlen($distinctivePhrase) >= 3 && $this->containsPhrase($normalizedMessage, $distinctivePhrase)) {
                $score = 85 + $genericBonus;
            } elseif ($targetDistinctive === [] && count($targetCoreTokens) >= 2 && strlen($corePhrase) >= 5 && $this->containsPhrase($normalizedMessage, $corePhrase)) {
                $score = 85;
            } elseif ($targetDistinctive !== [] && $this->allTokensMatch($targetDistinctive, $messageTokens)) {
                $score = 75 + $genericBonus;
            } elseif ($targetDistinctive === [] && count($targetCoreTokens) >= 2 && $this->allTokensMatch($targetCoreTokens, $messageTokens)) {
                $score = 75;
            } elseif (
                $refDistinctive !== []
                && $this->allTokensMatch($refMeaningful, $targetTokens)
                && $this->anyTokenMatches($refDistinctive, $targetDistinctive)
            ) {
                $score = 60 + $genericBonus;
            } elseif (! $explicitSwitch && $explicitReference === null) {
                $distinctiveMessageTokens = array_values(array_filter(
                    $messageTokens,
                    static fn (string $token): bool => strlen($token) >= 4
                        && ! in_array($token, self::DomainGenericWords, true)
                        && ! in_array($token, self::CommonWords, true),
                ));
                $longTargetDistinctive = array_values(array_filter(
                    $targetDistinctive,
                    static fn (string $token): bool => strlen($token) >= 4,
                ));

                if ($this->anyTokenMatches($distinctiveMessageTokens, $longTargetDistinctive)) {
                    $score = 55;
                }
            }

            if ($score > $bestScore) {
                $bestScore = $score;
                $bestFarm = $target['farm_name'];
            }
        }

        return ['score' => $bestScore, 'farm_name' => $bestFarm];
    }

    private function detectAllWorkspacesScope(string $message): ?string
    {
        $patterns = [
            '/\b(?:across\s+all|all\s+(?:of\s+)?(?:my|our)|every|any\s+of\s+(?:my|our)|which|list\s+(?:all\s+)?(?:my|our)|show\s+(?:all\s+)?(?:my|our))\s+(?:authorized\s+|accessible\s+)?(?:farms|workspaces)\b/i',
            '/\b(?:across|in)\s+all\s+(?:my\s+|our\s+)?(?:farms|workspaces)\b/i',
            '/\b(?:my|all)\s+(?:farms|workspaces)\s+(?:summary|overview|status|approvals|pending|tasks)\b/i',
        ];

        $matched = false;
        foreach ($patterns as $pattern) {
            if (preg_match($pattern, $message)) {
                $matched = true;
                break;
            }
        }

        if (! $matched) {
            return null;
        }

        if (preg_match('/\b(?:approval|approvals|approve|pending|clarification)\b/i', $message)) {
            return 'approvals';
        }

        if (preg_match('/\b(?:task|tasks|due|overdue)\b/i', $message)) {
            return 'tasks';
        }

        return 'overview';
    }

    private function extractExplicitReference(string $message): ?string
    {
        $patterns = [
            '/\b([A-Za-z0-9&\-]+(?:\s+[A-Za-z0-9&\-]+){0,3})\s*[\'’]s\s+((?:(?:fish|poultry|crop|livestock|catfish|broiler|layer|dairy)\s+)?(?:farm|farms|workspace|ranch|orchard|estate|pond|ponds))\b/iu' => true,
            '/\b([A-Za-z0-9&\-]+(?:\s+[A-Za-z0-9&\-]+){0,3})\s+(farm|farms|workspace|ranch|orchard|estate)\b/iu' => false,
        ];

        foreach ($patterns as $pattern => $isPossessive) {
            if (! preg_match($pattern, $message, $matches)) {
                continue;
            }

            $prefix = $this->cleanReferencePrefix($matches[1]);
            if ($prefix === null) {
                continue;
            }

            $suffix = trim($matches[2]);

            return $isPossessive ? "{$prefix}'s {$suffix}" : "{$prefix} {$suffix}";
        }

        return null;
    }

    private function cleanReferencePrefix(string $rawPrefix): ?string
    {
        $words = preg_split('/\s+/', trim($rawPrefix)) ?: [];

        $lastPrepositionIndex = -1;
        foreach ($words as $index => $word) {
            if (in_array(strtolower($word), self::Prepositions, true)) {
                $lastPrepositionIndex = $index;
            }
        }

        if ($lastPrepositionIndex >= 0) {
            $words = array_slice($words, $lastPrepositionIndex + 1);
        }

        while ($words !== [] && in_array(strtolower($words[0]), self::ReferenceLeadingWords, true)) {
            array_shift($words);
        }

        $prefix = trim(implode(' ', $words));
        if ($prefix === '') {
            return null;
        }

        $distinctive = $this->distinctiveTokens($this->tokenize($this->normalize($prefix)));

        return $distinctive !== [] ? $prefix : null;
    }

    private function normalize(string $value): string
    {
        $normalized = str_replace(['’', '`'], "'", $value);
        $normalized = (string) preg_replace("/\b([a-z0-9]+)'s\b/i", '$1', $normalized);
        $normalized = strtolower($normalized);
        $normalized = (string) preg_replace('/[^a-z0-9]+/', ' ', $normalized);

        return trim($normalized);
    }

    /**
     * @return list<string>
     */
    private function tokenize(string $normalized): array
    {
        if ($normalized === '') {
            return [];
        }

        return array_values(array_filter(
            explode(' ', $normalized),
            static fn (string $token): bool => strlen($token) >= 2,
        ));
    }

    /**
     * @param  list<string>  $tokens
     * @return list<string>
     */
    private function distinctiveTokens(array $tokens): array
    {
        return array_values(array_filter(
            $tokens,
            static fn (string $token): bool => ! in_array($token, self::DomainGenericWords, true)
                && ! in_array($token, self::CommonWords, true),
        ));
    }

    private function containsPhrase(string $haystack, string $phrase): bool
    {
        return str_contains(" {$haystack} ", " {$phrase} ");
    }

    /**
     * @param  list<string>  $requiredTokens
     * @param  list<string>  $poolTokens
     */
    private function allTokensMatch(array $requiredTokens, array $poolTokens): bool
    {
        foreach ($requiredTokens as $token) {
            if (! $this->tokenMatchesAny($token, $poolTokens)) {
                return false;
            }
        }

        return true;
    }

    /**
     * @param  list<string>  $leftTokens
     * @param  list<string>  $rightTokens
     */
    private function anyTokenMatches(array $leftTokens, array $rightTokens): bool
    {
        foreach ($leftTokens as $token) {
            if ($this->tokenMatchesAny($token, $rightTokens)) {
                return true;
            }
        }

        return false;
    }

    /**
     * @param  list<string>  $poolTokens
     */
    private function tokenMatchesAny(string $queryToken, array $poolTokens): bool
    {
        foreach ($poolTokens as $targetToken) {
            if ($this->tokensMatch($queryToken, $targetToken)) {
                return true;
            }
        }

        return false;
    }

    private function tokensMatch(string $queryToken, string $targetToken): bool
    {
        if ($queryToken === $targetToken) {
            return true;
        }

        if (
            strlen($queryToken) >= 3
            && strlen($targetToken) >= 5
            && ! in_array($queryToken, self::CommonWords, true)
            && str_starts_with($targetToken, $queryToken)
        ) {
            return true;
        }

        return strlen($queryToken) >= 4
            && strlen($targetToken) >= 4
            && $queryToken[0] === $targetToken[0]
            && ! in_array($queryToken, self::CommonWords, true)
            && ! in_array($targetToken, self::CommonWords, true)
            && levenshtein($queryToken, $targetToken) === 1;
    }
}
