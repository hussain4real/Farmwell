<?php

namespace App\Actions\Teams;

use App\Enums\TeamRole;
use App\Models\Team;
use App\Models\TeamSetting;

class ResolveInvestorMode
{
    public const SettingGroup = 'workspace';

    public const SettingKey = 'investor_mode';

    public function __construct(private ResolveWorkspacePlan $resolveWorkspacePlan) {}

    public function handle(Team $team): bool
    {
        if (! $this->resolveWorkspacePlan->handle($team)->allowsInvestorMode()) {
            return false;
        }

        $setting = $team->relationLoaded('settings')
            ? $team->settings->first(static fn (TeamSetting $item): bool => $item->setting_group === self::SettingGroup && $item->setting_key === self::SettingKey)
            : $team->settings()
                ->where('setting_group', self::SettingGroup)
                ->where('setting_key', self::SettingKey)
                ->first();

        if ($setting !== null && array_key_exists('enabled', $setting->value)) {
            return (bool) $setting->value['enabled'];
        }

        return Team::query()->whereKey($team->id)->where(fn ($query) => $query
            ->has('investorAgreements')
            ->orHas('approvalRequests')
            ->orWhereHas('memberships', fn ($members) => $members->where('role', TeamRole::Investor->value))
            ->orWhereHas('invitations', fn ($invitations) => $invitations
                ->whereNull('accepted_at')
                ->where('role', TeamRole::Investor->value)))
            ->exists();
    }
}
