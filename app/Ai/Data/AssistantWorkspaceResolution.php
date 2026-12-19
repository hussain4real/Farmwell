<?php

namespace App\Ai\Data;

use App\Models\Team;

readonly class AssistantWorkspaceResolution
{
    /**
     * @param  'stay'|'resolved'|'ambiguous'|'unmatched'|'plan_restricted'|'all_workspaces'  $status
     * @param  list<Team>  $candidates
     */
    public function __construct(
        public string $status,
        public ?Team $team = null,
        public array $candidates = [],
        public ?string $reference = null,
        public ?string $matchedFarmName = null,
        public ?string $scope = null,
    ) {}
}
