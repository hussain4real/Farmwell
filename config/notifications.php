<?php

return [
    'daily_schedule_enabled' => env('FARMWELL_DAILY_SCHEDULE_ENABLED', true),
    'vapid' => [
        'public_key' => env('WEB_PUSH_PUBLIC_KEY'),
        'private_key' => env('WEB_PUSH_PRIVATE_KEY'),
        'subject' => env('WEB_PUSH_SUBJECT', env('APP_URL')),
    ],
    'frozen_team_id' => env('FROZEN_TEAM_ID'),
    'frozen_team_slug' => env('FROZEN_TEAM_SLUG'),
];
