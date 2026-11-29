<?php

use App\Models\Team;
use Illuminate\Support\Env;
use Inertia\Testing\AssertableInertia as Assert;

test('default application and sender names use Farmwell when branding variables are absent', function () {
    $environment = Env::getRepository();
    $keys = ['APP_NAME', 'MAIL_FROM_NAME', 'LOG_SLACK_USERNAME'];
    $previous = [];

    foreach ($keys as $key) {
        $previous[$key] = $environment->get($key);
        $environment->clear($key);
    }

    try {
        $app = require config_path('app.php');
        $mail = require config_path('mail.php');
        $logging = require config_path('logging.php');

        expect($app['name'])->toBe('Farmwell')
            ->and($mail['from']['name'])->toBe('Farmwell')
            ->and($logging['channels']['slack']['username'])->toBe('Farmwell');

        config(['app.name' => $app['name']]);
        $this->withoutVite()
            ->get(route('login'))
            ->assertOk()
            ->assertSee('<title>Farmwell</title>', false)
            ->assertInertia(fn (Assert $page) => $page->where('name', 'Farmwell'));
    } finally {
        foreach ($previous as $key => $value) {
            if ($value !== null) {
                $environment->set($key, $value);
            }
        }
    }
});

test('social crawlers receive Farmwell preview metadata and a matching image', function () {
    config(['app.url' => 'https://farmwell.test']);

    $this->withoutVite()
        ->get('https://farmwell.test/?utm_source=social')
        ->assertOk()
        ->assertSee('<meta property="og:title" content="Farmwell — Farm Management &amp; Investor Reporting">', false)
        ->assertSee('<meta property="og:description" content="Manage poultry, crop and fish operations, track farm finances, and share progress with investors in one workspace.">', false)
        ->assertSee('<meta property="og:url" content="https://farmwell.test/">', false)
        ->assertSee('<meta property="og:image" content="https://farmwell.test/farmwell-social.jpg">', false)
        ->assertSee('<meta property="og:image:width" content="1200">', false)
        ->assertSee('<meta property="og:image:height" content="630">', false)
        ->assertSee('<meta name="twitter:card" content="summary_large_image">', false)
        ->assertSee('<meta name="twitter:image" content="https://farmwell.test/farmwell-social.jpg">', false);

    [$width, $height, $type] = getimagesize(public_path('farmwell-social.jpg'));

    expect([$width, $height, $type])->toBe([1200, 630, IMAGETYPE_JPEG]);
});

test('shared workspace links redirect guests to a public branded preview', function () {
    config(['app.url' => 'https://farmwell.test']);

    $team = Team::factory()->create(['slug' => 'private-orchard']);

    $this->withoutVite()
        ->get('https://farmwell.test'.route('finance.index', $team, absolute: false))
        ->assertRedirect('https://farmwell.test/login');

    $this->get('https://farmwell.test/login')
        ->assertOk()
        ->assertSee('<meta property="og:url" content="https://farmwell.test/login">', false)
        ->assertSee('<meta property="og:image" content="https://farmwell.test/farmwell-social.jpg">', false)
        ->assertDontSee('private-orchard');
});

test('the full workspace phone host includes the preview after the home redirect', function () {
    config([
        'app.url' => 'https://farmwell.test',
        'services.phone_login.pilot_host' => 'farmwell.test',
        'services.phone_login.full_workspace' => true,
    ]);

    $this->withoutVite()->followingRedirects()
        ->get('https://farmwell.test/')
        ->assertOk()
        ->assertSee('<meta property="og:url" content="https://farmwell.test/login">', false)
        ->assertSee('<meta property="og:image" content="https://farmwell.test/farmwell-social.jpg">', false);
});
