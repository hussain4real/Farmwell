<?php

namespace App\Support;

use App\Models\User;
use Carbon\Carbon;
use Carbon\CarbonImmutable;
use Carbon\CarbonInterface;

class NotificationPreferences
{
    public const string CategoryFinance = 'finance';

    public const string CategoryOperations = 'operations';

    public const string DefaultQuietStart = '22:00';

    public const string DefaultQuietEnd = '07:00';

    /**
     * @param  array<string, bool>  $emailChannels
     * @param  array<string, bool>  $pushChannels
     * @param  array<string, bool>  $whatsappChannels
     */
    private function __construct(
        private array $emailChannels,
        private array $pushChannels,
        private array $whatsappChannels,
        private bool $quietEnabled,
        private string $quietStart,
        private string $quietEnd,
        private string $userTimezone,
        private ?CarbonInterface $pausedUntilAt,
    ) {}

    public static function forUser(User $user): self
    {
        $prefs = is_array($user->notification_preferences) ? $user->notification_preferences : [];
        $channels = is_array($prefs['channels'] ?? null) ? $prefs['channels'] : [];
        $quiet = is_array($prefs['quiet_hours'] ?? null) ? $prefs['quiet_hours'] : [];

        $timezone = is_string($user->notification_timezone) && in_array($user->notification_timezone, timezone_identifiers_list(), true)
            ? $user->notification_timezone
            : 'UTC';

        $quietStart = is_string($quiet['start'] ?? null) && preg_match('/^\d{2}:\d{2}$/', $quiet['start']) === 1
            ? $quiet['start']
            : self::DefaultQuietStart;
        $quietEnd = is_string($quiet['end'] ?? null) && preg_match('/^\d{2}:\d{2}$/', $quiet['end']) === 1
            ? $quiet['end']
            : self::DefaultQuietEnd;

        $emailChannels = [
            self::CategoryFinance => (bool) $user->finance_email_enabled,
            self::CategoryOperations => (bool) $user->operations_email_enabled,
        ];

        $pushChannels = [
            self::CategoryFinance => (bool) ($channels[self::CategoryFinance]['push'] ?? true),
            self::CategoryOperations => (bool) ($channels[self::CategoryOperations]['push'] ?? true),
        ];

        $whatsappChannels = [
            self::CategoryFinance => (bool) ($channels[self::CategoryFinance]['whatsapp'] ?? false),
            self::CategoryOperations => (bool) ($channels[self::CategoryOperations]['whatsapp'] ?? false),
        ];

        return new self(
            emailChannels: $emailChannels,
            pushChannels: $pushChannels,
            whatsappChannels: $whatsappChannels,
            quietEnabled: (bool) ($quiet['enabled'] ?? false),
            quietStart: $quietStart,
            quietEnd: $quietEnd,
            userTimezone: $timezone,
            pausedUntilAt: $user->notifications_paused_until?->toImmutable()->utc(),
        );
    }

    public function emailEnabled(string $category): bool
    {
        return $this->emailChannels[$category] ?? true;
    }

    public function pushEnabled(string $category): bool
    {
        return $this->pushChannels[$category] ?? true;
    }

    public function whatsappEnabled(string $category): bool
    {
        return $this->whatsappChannels[$category] ?? false;
    }

    public function quietHoursEnabled(): bool
    {
        return $this->quietEnabled;
    }

    public function quietHoursStart(): string
    {
        return $this->quietStart;
    }

    public function quietHoursEnd(): string
    {
        return $this->quietEnd;
    }

    public function timezone(): string
    {
        return $this->userTimezone;
    }

    public function pausedUntil(): ?CarbonInterface
    {
        return $this->pausedUntilAt?->toImmutable();
    }

    public function isPaused(?CarbonInterface $at = null): bool
    {
        return $this->pausedUntilAt !== null && $this->pausedUntilAt->greaterThan($at ?? now());
    }

    public function nextDeliveryAt(?CarbonInterface $at = null): CarbonImmutable
    {
        $candidate = ($at ?? now())->toImmutable()->utc();

        if ($this->pausedUntilAt !== null && $this->pausedUntilAt->greaterThan($candidate)) {
            $candidate = $this->pausedUntilAt->toImmutable()->utc();
        }

        if (! $this->quietEnabled || $this->quietStart === $this->quietEnd) {
            return $candidate;
        }

        $local = $candidate->setTimezone($this->userTimezone);
        $currentMinutes = ($local->hour * 60) + $local->minute;
        $startMinutes = self::toMinutes($this->quietStart);
        $endMinutes = self::toMinutes($this->quietEnd);

        if ($startMinutes > $endMinutes) {
            if ($currentMinutes >= $startMinutes) {
                return $local->addDay()->setTimeFromTimeString($this->quietEnd)->utc();
            }

            if ($currentMinutes < $endMinutes) {
                return $local->setTimeFromTimeString($this->quietEnd)->utc();
            }
        } elseif ($currentMinutes >= $startMinutes && $currentMinutes < $endMinutes) {
            return $local->setTimeFromTimeString($this->quietEnd)->utc();
        }

        return $candidate;
    }

    public static function resolvePausePreset(string $preset, string $timezone, ?CarbonInterface $now = null): CarbonImmutable
    {
        $tz = in_array($timezone, timezone_identifiers_list(), true) ? $timezone : 'UTC';
        $base = ($now ?? now())->toImmutable()->utc();

        return match ($preset) {
            '30m' => $base->addMinutes(30),
            '1h' => $base->addHour(),
            '2h' => $base->addHours(2),
            default => $base->setTimezone($tz)->addDay()->setTime(9, 0)->utc(),
        };
    }

    public static function resolveSnoozePreset(string $preset, string $timezone, ?CarbonInterface $now = null): CarbonImmutable
    {
        $tz = in_array($timezone, timezone_identifiers_list(), true) ? $timezone : 'UTC';
        $base = ($now ?? now())->toImmutable()->utc();

        return match ($preset) {
            '1h' => $base->addHour(),
            '3h' => $base->addHours(3),
            'next_week' => $base->setTimezone($tz)->next(Carbon::MONDAY)->setTime(9, 0)->utc(),
            default => $base->setTimezone($tz)->addDay()->setTime(9, 0)->utc(),
        };
    }

    /**
     * @return array{
     *     channels: array{
     *         finance: array{inApp: true, email: bool, push: bool, whatsapp: bool},
     *         operations: array{inApp: true, email: bool, push: bool, whatsapp: bool},
     *     },
     *     quietHours: array{enabled: bool, start: string, end: string},
     *     timezone: string,
     *     pausedUntil: string|null,
     * }
     */
    public function toFrontendArray(): array
    {
        return [
            'channels' => [
                self::CategoryFinance => [
                    'inApp' => true,
                    'email' => $this->emailEnabled(self::CategoryFinance),
                    'push' => $this->pushEnabled(self::CategoryFinance),
                    'whatsapp' => $this->whatsappEnabled(self::CategoryFinance),
                ],
                self::CategoryOperations => [
                    'inApp' => true,
                    'email' => $this->emailEnabled(self::CategoryOperations),
                    'push' => $this->pushEnabled(self::CategoryOperations),
                    'whatsapp' => $this->whatsappEnabled(self::CategoryOperations),
                ],
            ],
            'quietHours' => [
                'enabled' => $this->quietEnabled,
                'start' => $this->quietStart,
                'end' => $this->quietEnd,
            ],
            'timezone' => $this->userTimezone,
            'pausedUntil' => $this->isPaused() ? $this->pausedUntilAt?->toISOString() : null,
        ];
    }

    private static function toMinutes(string $time): int
    {
        [$hours, $minutes] = array_map('intval', explode(':', $time));

        return ($hours * 60) + $minutes;
    }
}
