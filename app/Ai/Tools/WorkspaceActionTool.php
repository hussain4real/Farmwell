<?php

namespace App\Ai\Tools;

use App\Ai\RunWorkspaceToolRoute;
use App\Ai\Tools\Concerns\InteractsWithFarmwellContext;
use App\Models\Team;
use App\Models\User;
use BackedEnum;
use Illuminate\Contracts\JsonSchema\JsonSchema;
use Illuminate\JsonSchema\Types\Type;
use Laravel\Ai\Approvals\Approval;
use Laravel\Ai\Concerns\InteractsWithApprovals;
use Laravel\Ai\Contracts\Approvable;
use Laravel\Ai\Contracts\Tool;
use Laravel\Ai\Tools\Request;

class WorkspaceActionTool implements Approvable, Tool
{
    use InteractsWithApprovals;
    use InteractsWithFarmwellContext;

    /**
     * @param  list<string>  $abilities
     * @param  array<string, array{type: string, required?: bool, fields?: array<string, mixed>}>  $fields
     * @param  array<string, string>  $fixedParameters
     */
    public function __construct(
        protected Team $team,
        protected User $user,
        private string $toolName,
        private string $label,
        private string $route,
        private array $abilities,
        private array $fields,
        private array $fixedParameters = [],
    ) {}

    public function name(): string
    {
        return $this->toolName;
    }

    public function description(): string
    {
        return $this->label.'. Use live workspace lookups for record IDs and retain current required values on edits.';
    }

    protected function needsApproval(Request $request): Approval
    {
        return Approval::required($this->label);
    }

    public function handle(Request $request): string
    {
        return $this->safely(function () use ($request): string {
            if (! $this->user->canAny($this->abilities, $this->team)) {
                return $this->encodeResult(['error' => 'You do not have permission for this operation.']);
            }

            $arguments = $request->all();
            if (! $this->containsOnlyDeclaredFields($arguments, $this->fields)) {
                return $this->encodeResult(['error' => 'The operation contains unsupported form fields.']);
            }

            $result = app(RunWorkspaceToolRoute::class)->handle(
                $this->team, $this->user, $this->route, $arguments, $this->fixedParameters,
            );

            if ($result['saved'] ?? false) {
                $this->recordAssistantAudit('workspace_operation', metadata: ['operation' => $this->toolName]);
            }

            return $this->encodeResult($result);
        });
    }

    /** @return array<string, Type> */
    public function schema(JsonSchema $schema): array
    {
        return $this->schemaFields($schema, $this->fields);
    }

    /**
     * @param  array<string, array{type: string, required?: bool, fields?: array<string, mixed>}>  $fields
     * @return array<string, Type>
     */
    private function schemaFields(JsonSchema $schema, array $fields): array
    {
        $properties = [];

        foreach ($fields as $name => $field) {
            $type = $field['type'];
            $property = match ($type) {
                'integer' => $schema->integer(),
                'number' => $schema->number(),
                'money' => $schema->string()->description('Decimal amount in major currency units, such as 1250.50'),
                'boolean' => $schema->boolean(),
                'ids' => $schema->array()->items($schema->integer()),
                'object' => $schema->object($this->schemaFields($schema, $field['fields'] ?? [])),
                'rows' => $schema->array()->items($schema->object($this->schemaFields($schema, $field['fields']))),
                'date' => $schema->string()->description('Date in YYYY-MM-DD format'),
                'datetime' => $schema->string()->description('ISO 8601 date and time with the local UTC offset'),
                default => is_subclass_of($type, BackedEnum::class)
                    ? $schema->string()->enum(array_column($type::cases(), 'value'))
                    : $schema->string(),
            };

            $properties[$name] = ($field['required'] ?? false) ? $property->required() : $property;
        }

        return $properties;
    }

    /**
     * @param  array<string, mixed>  $arguments
     * @param  array<string, array{type: string, required?: bool, fields?: array<string, mixed>}>  $fields
     */
    private function containsOnlyDeclaredFields(array $arguments, array $fields): bool
    {
        foreach ($arguments as $name => $value) {
            if (! isset($fields[$name])) {
                return false;
            }

            $field = $fields[$name];
            if ($value !== null && isset($field['fields'])) {
                if (! is_array($value)) {
                    return false;
                }

                $rows = $field['type'] === 'rows' ? $value : [$value];
                foreach ($rows as $row) {
                    if (! is_array($row) || ! $this->containsOnlyDeclaredFields($row, $field['fields'])) {
                        return false;
                    }
                }
            }
        }

        return true;
    }
}
