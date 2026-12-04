<?php

namespace App\Support;

use Inertia\Inertia;

class Toast
{
    /**
     * @param  array<string, mixed>|null  $actionPayload
     */
    private function __construct(
        private string $type,
        private string $message,
        private ?string $descriptionText = null,
        private ?int $durationMs = null,
        private ?array $actionPayload = null,
        private ?string $cancelLabel = null,
    ) {}

    public static function success(string $message): self
    {
        return new self('success', $message);
    }

    public static function info(string $message): self
    {
        return new self('info', $message);
    }

    public static function warning(string $message): self
    {
        return new self('warning', $message);
    }

    public static function error(string $message): self
    {
        return new self('error', $message);
    }

    public function description(string $description): self
    {
        $this->descriptionText = $description;

        return $this;
    }

    public function duration(int $milliseconds): self
    {
        $this->durationMs = $milliseconds;

        return $this;
    }

    /**
     * @param  array<string, mixed>  $data
     */
    public function action(
        string $label,
        string $url,
        string $method = 'get',
        array $data = [],
        bool $preserveScroll = true,
    ): self {
        $payload = [
            'label' => $label,
            'url' => $url,
            'method' => strtolower($method),
            'preserveScroll' => $preserveScroll,
        ];

        if ($data !== []) {
            $payload['data'] = $data;
        }

        $this->actionPayload = $payload;

        return $this;
    }

    public function cancel(string $label): self
    {
        $this->cancelLabel = $label;

        return $this;
    }

    /**
     * @return array<string, mixed>
     */
    public function toArray(): array
    {
        return array_filter([
            'type' => $this->type,
            'message' => $this->message,
            'description' => $this->descriptionText,
            'duration' => $this->durationMs,
            'action' => $this->actionPayload,
            'cancel' => $this->cancelLabel !== null ? ['label' => $this->cancelLabel] : null,
        ], fn (mixed $value): bool => $value !== null);
    }

    public function flash(): void
    {
        Inertia::flash('toast', $this->toArray());
    }
}
