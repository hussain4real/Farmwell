<?php

use App\Enums\TeamRole;
use App\Http\Middleware\HandleInertiaRequests;
use App\Models\Team;
use App\Models\User;
use Illuminate\Http\Request;
use Inertia\Support\Header;
use Inertia\Testing\AssertableInertia as Assert;

beforeEach(function () {
    $this->withoutVite();
});

test('guests are redirected to the login page', function () {
    $user = User::factory()->create();
    $team = $user->currentTeam;

    $response = $this->get(route('dashboard'));
    $response->assertRedirect(route('login'));
});

test('authenticated users can visit the dashboard', function () {
    $user = User::factory()->create();
    $team = $user->currentTeam;

    $response = $this
        ->actingAs($user)
        ->get(route('dashboard'));

    $response
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Dashboard')
            ->where('stats.farms', 0)
            ->where('stats.activities', 0)
            ->missing('farms')
        );
});

test('dashboard financial insights load after the operating overview', function () {
    $user = User::factory()->create();

    $this->actingAs($user)
        ->get(route('dashboard'))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Dashboard')
            ->has('farmHighlights')
            ->missing('auth.user.team_memberships')
            ->missing('auth.user.current_team')
            ->missing('alerts')
            ->missing('quickLogInventory')
            ->missing('latestActivities')
            ->missing('upcomingTasks')
            ->missing('financeSummary')
            ->missing('harvestSummary')
            ->loadDeferredProps('dashboard-operations', fn (Assert $operations) => $operations
                ->where('alerts.overdueTasks', 0)
                ->has('quickLogInventory', 0)
                ->missing('stats'))
            ->reloadOnly(['latestActivities', 'upcomingTasks'], fn (Assert $feed) => $feed
                ->has('latestActivities', 0)
                ->has('upcomingTasks', 0)
                ->missing('stats'))
            ->loadDeferredProps('dashboard-finance', fn (Assert $insights) => $insights
                ->where('financeSummary.budgeted', '0.00')
                ->where('harvestSummary.saleNet', '0.00')
                ->missing('farmHighlights')
                ->missing('stats')));
});

test('operators cannot request the deferred dashboard financial insights', function () {
    $owner = User::factory()->create();
    $operator = User::factory()->create();
    $team = $owner->currentTeam;
    $team->members()->attach($operator, ['role' => TeamRole::Operator->value]);

    $this->actingAs($operator)
        ->get(route('dashboard', ['current_team' => $team]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->where('permissions.canViewFinance', false)
            ->reloadOnly(['financeSummary', 'harvestSummary'], fn (Assert $insights) => $insights
                ->where('financeSummary', null)
                ->where('harvestSummary', null)));
});

test('a dashboard partial request from another workspace does not switch the active workspace', function () {
    $user = User::factory()->create();
    $originalTeam = $user->currentTeam;
    $activeTeam = Team::factory()->create();
    $activeTeam->members()->attach($user, ['role' => TeamRole::Owner->value]);
    $user->switchTeam($activeTeam);

    $url = route('dashboard', ['current_team' => $originalTeam]);
    $version = app(HandleInertiaRequests::class)->version(Request::create($url));

    $this->actingAs($user)
        ->get($url, [
            Header::INERTIA => 'true',
            Header::VERSION => $version ?? '',
            Header::PARTIAL_COMPONENT => 'Dashboard',
            Header::PARTIAL_ONLY => 'latestActivities',
        ])
        ->assertOk()
        ->assertJsonPath('props.latestActivities', []);

    expect($user->fresh()->current_team_id)->toBe($activeTeam->id);
});

test('unverified users are redirected to the email verification prompt', function () {
    $user = User::factory()->unverified()->create();

    $response = $this
        ->actingAs($user)
        ->get(route('dashboard'));

    $response->assertRedirect(route('verification.notice'));
});
