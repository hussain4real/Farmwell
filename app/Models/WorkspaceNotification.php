<?php

namespace App\Models;

use App\Actions\Notifications\SendWorkspaceWhatsapp;
use App\Support\NotificationPreferences;
use Illuminate\Database\Eloquent\Attributes\Fillable;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Carbon;

/**
 * @property array<string, mixed> $context
 * @property Carbon|null $read_at
 * @property Carbon|null $archived_at
 * @property Carbon|null $snoozed_until
 */
#[Fillable(['team_id', 'user_id', 'kind', 'event_key', 'subject_id', 'context', 'read_at', 'archived_at', 'snoozed_until'])]
class WorkspaceNotification extends Model
{
    protected function casts(): array
    {
        return [
            'context' => 'array',
            'read_at' => 'datetime',
            'archived_at' => 'datetime',
            'snoozed_until' => 'datetime',
        ];
    }

    public function category(): string
    {
        return str_starts_with($this->kind, 'approval.')
            ? NotificationPreferences::CategoryFinance
            : NotificationPreferences::CategoryOperations;
    }

    public function isSnoozed(): bool
    {
        return $this->snoozed_until !== null && $this->snoozed_until->isFuture();
    }

    public function emailsEnabledFor(User $user): bool
    {
        return filled($user->email)
            && $user->hasVerifiedEmail()
            && $user->notificationPreferences()->emailEnabled($this->category());
    }

    public function pushEnabledFor(User $user): bool
    {
        return $user->notificationPreferences()->pushEnabled($this->category());
    }

    public function whatsappEnabledFor(User $user): bool
    {
        return (bool) config('services.whatsapp_cloud.enabled')
            && $user->notificationPreferences()->whatsappEnabled($this->category())
            && SendWorkspaceWhatsapp::resolveRecipient($user) !== null;
    }
}
