<!DOCTYPE html>
<html lang="{{ str_replace('_', '-', app()->getLocale()) }}"  @class(['dark' => ($appearance ?? 'system') == 'dark'])>
    <head>
        <meta charset="utf-8">
        <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">

        @php
            $previewTitle = 'Farmwell — Farm Management & Investor Reporting';
            $previewDescription = 'Manage poultry, crop and fish operations, track farm finances, and share progress with investors in one workspace.';
            $previewImageAlt = 'Farmwell. Manage your farm. Keep investors informed. Rows of crops at sunrise.';
            $previewOrigin = rtrim(config('app.url'), '/');
            $previewRoute = match (true) {
                request()->routeIs('login') => 'login',
                request()->routeIs('register') => 'register',
                request()->routeIs('phone-login.show') => 'phone-login.show',
                default => 'home',
            };
            $previewUrl = $previewOrigin.route($previewRoute, absolute: false);
            $previewImage = $previewOrigin.'/farmwell-social.jpg';
        @endphp

        <meta name="description" content="{{ $previewDescription }}">
        <meta property="og:type" content="website">
        <meta property="og:site_name" content="Farmwell">
        <meta property="og:title" content="{{ $previewTitle }}">
        <meta property="og:description" content="{{ $previewDescription }}">
        <meta property="og:url" content="{{ $previewUrl }}">
        <meta property="og:image" content="{{ $previewImage }}">
        <meta property="og:image:type" content="image/jpeg">
        <meta property="og:image:width" content="1200">
        <meta property="og:image:height" content="630">
        <meta property="og:image:alt" content="{{ $previewImageAlt }}">
        <meta name="twitter:card" content="summary_large_image">
        <meta name="twitter:title" content="{{ $previewTitle }}">
        <meta name="twitter:description" content="{{ $previewDescription }}">
        <meta name="twitter:image" content="{{ $previewImage }}">
        <meta name="twitter:image:alt" content="{{ $previewImageAlt }}">

        <meta name="mobile-web-app-capable" content="yes">
        <meta name="apple-mobile-web-app-capable" content="yes">
        <meta name="apple-mobile-web-app-status-bar-style" content="black-translucent">
        <meta name="apple-mobile-web-app-title" content="Farmwell">
        <meta name="theme-color" content="#1b4d3e" media="(prefers-color-scheme: light)">
        <meta name="theme-color" content="#0f2920" media="(prefers-color-scheme: dark)">
        @if (filled($appVersion = app(\App\Http\Middleware\HandleInertiaRequests::class)->version(request())))
            <meta name="app-version" content="{{ $appVersion }}">
        @endif
        <link rel="manifest" href="/manifest.webmanifest" crossorigin="use-credentials">

        {{-- Inline script to detect system dark mode preference and apply it immediately --}}
        <script>
            (function() {
                const appearance = '{{ $appearance ?? "system" }}';

                if (appearance === 'system') {
                    const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;

                    if (prefersDark) {
                        document.documentElement.classList.add('dark');
                    }
                }
            })();
        </script>

        {{-- Inline style to set the HTML background color based on our theme in app.css --}}
        <style>
            html {
                background-color: oklch(1 0 0);
            }

            html.dark {
                background-color: oklch(0.145 0 0);
            }
        </style>

        <link rel="icon" href="/favicon.ico?v=2" sizes="any">
        <link rel="icon" href="/favicon.svg?v=2" type="image/svg+xml">
        <link rel="apple-touch-icon" href="/apple-touch-icon.png?v=2">

        @fonts

        @if ($page['component'] !== 'Welcome' && ! str_starts_with($page['component'], 'auth/'))
            <link rel="modulepreload" href="{{ Vite::asset('resources/js/layouts/AppLayout.vue') }}">
        @endif
        @vite(['resources/css/app.css', 'resources/js/app.ts', "resources/js/pages/{$page['component']}.vue"])
        <x-inertia::head>
            <title>{{ config('app.name', 'Farmwell') }}</title>
        </x-inertia::head>
    </head>
    <body class="font-sans antialiased">
        <x-inertia::app />
        <aside
            id="farmwell-install"
            aria-label="Install Farmwell"
            hidden
            class="fixed inset-x-3 bottom-[calc(env(safe-area-inset-bottom)+5rem)] z-50 mx-auto max-w-sm rounded-xl border bg-background p-4 text-foreground shadow-lg md:bottom-4"
        >
            <div class="flex items-center gap-3">
                <img src="/farmwell-192.png" alt="" width="40" height="40" loading="lazy" decoding="async" fetchpriority="low" class="rounded-lg">
                <div>
                    <p class="font-semibold">Install Farmwell</p>
                    <p class="text-sm text-muted-foreground">Open it from your home screen.</p>
                </div>
            </div>
            <div class="mt-3 flex justify-end gap-2">
                <button type="button" data-dismiss class="rounded-md px-3 py-2 text-sm font-medium hover:bg-muted">
                    Not now
                </button>
                <button type="button" data-install class="rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90">
                    Install
                </button>
            </div>
        </aside>
    </body>
</html>
