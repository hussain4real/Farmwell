<?php

namespace App\Ai\Data;

final readonly class AssistantRoutingDecision
{
    /**
     * @param  'fast'|'flagship'  $tier
     * @param  list<string>|null  $domains
     * @param  array<string, mixed>  $metadata
     */
    public function __construct(
        public ?string $model,
        public string $tier,
        public ?array $domains = null,
        public bool $readOnly = false,
        public bool $flaggedOutOfScope = false,
        public bool $flaggedPromptInjection = false,
        public ?string $reaction = null,
        public array $metadata = [],
    ) {}

    public static function default(?string $model = null): self
    {
        return new self(
            model: $model,
            tier: 'flagship',
            domains: null,
            readOnly: false,
        );
    }

    public function allowsDomain(string ...$candidateDomains): bool
    {
        if ($this->domains === null) {
            return true;
        }

        return array_intersect($candidateDomains, $this->domains) !== [];
    }
}
