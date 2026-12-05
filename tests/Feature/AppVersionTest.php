<?php

test('app version endpoint returns uncached json version', function () {
    $response = $this->getJson('/app-version');

    $response
        ->assertOk()
        ->assertJsonStructure(['version']);

    expect((string) $response->headers->get('Cache-Control'))
        ->toContain('no-store');
});
