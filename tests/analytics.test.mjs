import assert from 'node:assert/strict';
import test from 'node:test';
import {
    initializeAnalytics,
    normalizeGaMeasurementId,
    normalizeGtmContainerId,
    resolveAnalyticsTitle,
    sanitizeAnalyticsLocation,
    sanitizeAnalyticsReferrer,
} from '../resources/js/lib/analytics.ts';

test('normalizeGaMeasurementId accepts valid GA4 IDs and rejects invalid values', () => {
    assert.equal(normalizeGaMeasurementId('G-BS508JY87X'), 'G-BS508JY87X');
    assert.equal(normalizeGaMeasurementId('  G-ABCD1234  '), 'G-ABCD1234');
    assert.equal(normalizeGaMeasurementId(''), '');
    assert.equal(normalizeGaMeasurementId(undefined), '');
    assert.equal(normalizeGaMeasurementId('UA-12345-1'), '');
    assert.equal(normalizeGaMeasurementId("G-BAD'<script>"), '');
    assert.equal(normalizeGaMeasurementId('g-bs508jy87x'), '');
});

test('normalizeGtmContainerId accepts valid GTM container IDs and rejects invalid values', () => {
    assert.equal(normalizeGtmContainerId('GTM-MQJ2SB7C'), 'GTM-MQJ2SB7C');
    assert.equal(normalizeGtmContainerId('  GTM-ABCD1234  '), 'GTM-ABCD1234');
    assert.equal(normalizeGtmContainerId(''), '');
    assert.equal(normalizeGtmContainerId(undefined), '');
    assert.equal(normalizeGtmContainerId('G-BS508JY87X'), '');
    assert.equal(normalizeGtmContainerId("GTM-BAD'<script>"), '');
    assert.equal(normalizeGtmContainerId('gtm-mqj2sb7c'), '');
});

test('sanitizeAnalyticsLocation keeps allowlisted params and redacts PII, tokens, and team slugs', () => {
    assert.deepEqual(
        sanitizeAnalyticsLocation(
            '/pricing?utm_source=whatsapp&utm_campaign=launch&plan=pro&email=user@example.com&phone=+2348012345678&token=secret&code=123456&signature=abc&reference=ref_1&trxref=tx_1&search=maize&q=feed&_gl=1*abc#details',
            'https://app.farmwell.app',
        ),
        {
            pagePath:
                '/pricing?utm_source=whatsapp&utm_campaign=launch&plan=pro',
            pageLocation:
                'https://app.farmwell.app/pricing?utm_source=whatsapp&utm_campaign=launch&plan=pro',
        },
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/reset-password/super-secret-token-value',
            'https://app.farmwell.app',
        ).pagePath,
        '/reset-password/[redacted]',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/verify-email/42/abcdef1234567890?expires=9999&signature=sig',
            'https://app.farmwell.app',
        ).pagePath,
        '/verify-email/[redacted]',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/email/verify/42/abcdef1234567890?expires=9999&signature=sig',
            'https://app.farmwell.app',
        ).pagePath,
        '/email/verify/[redacted]',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/invitations/invite-token-12345',
            'https://app.farmwell.app',
        ).pagePath,
        '/invitations/[redacted]',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/team-invitations/invite-token-12345',
            'https://app.farmwell.app',
        ).pagePath,
        '/team-invitations/[redacted]',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/accept-invitation/invite-token-12345',
            'https://app.farmwell.app',
        ).pagePath,
        '/accept-invitation/[redacted]',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/jane-doe-s-team/dashboard?tab=overview',
            'https://app.farmwell.app',
        ).pagePath,
        '/[team]/dashboard?tab=overview',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/jane-doe-s-team/farms/12',
            'https://app.farmwell.app',
        ).pagePath,
        '/[team]/farms/12',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/settings/teams/jane-doe-s-team',
            'https://app.farmwell.app',
        ).pagePath,
        '/settings/teams/[team]',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/platform/workspaces/jane-doe-s-team/plan',
            'https://app.farmwell.app',
        ).pagePath,
        '/platform/workspaces/[team]/plan',
    );

    assert.equal(
        sanitizeAnalyticsLocation(
            '/jane-doe-s-team/farms/550e8400-e29b-41d4-a716-446655440000/reports/user%40example.com/abcdefghijklmnopqrstuvwxyz123456',
            'https://app.farmwell.app',
        ).pagePath,
        '/[team]/farms/[redacted]/reports/[redacted]/[redacted]',
    );
});

test('sanitizeAnalyticsReferrer redacts same-origin tokens and team slugs and trims external referrers to origin', () => {
    assert.equal(sanitizeAnalyticsReferrer('', 'https://app.farmwell.app'), '');
    assert.equal(
        sanitizeAnalyticsReferrer('javascript:alert(1)', 'https://app.farmwell.app'),
        '',
    );
    assert.equal(
        sanitizeAnalyticsReferrer(
            'https://app.farmwell.app/reset-password/super-secret-token?email=user@example.com',
            'https://app.farmwell.app',
        ),
        'https://app.farmwell.app/reset-password/[redacted]',
    );
    assert.equal(
        sanitizeAnalyticsReferrer(
            'https://app.farmwell.app/jane-doe-s-team/dashboard?tab=overview',
            'https://app.farmwell.app',
        ),
        'https://app.farmwell.app/[team]/dashboard?tab=overview',
    );
    assert.equal(
        sanitizeAnalyticsReferrer(
            'https://farmwell.app/pricing?utm_source=email&token=secret',
            'https://app.farmwell.app',
        ),
        'https://farmwell.app/pricing?utm_source=email',
    );
    assert.equal(
        sanitizeAnalyticsReferrer(
            'https://external.example/private/path?token=abc',
            'https://app.farmwell.app',
        ),
        'https://external.example/',
    );
});

test('resolveAnalyticsTitle returns static non-user-derived titles', () => {
    assert.equal(resolveAnalyticsTitle('Welcome'), 'Farmwell');
    assert.equal(resolveAnalyticsTitle('Dashboard'), 'Dashboard - Farmwell');
    assert.equal(resolveAnalyticsTitle('teams/Edit'), 'Team settings - Farmwell');
    assert.equal(resolveAnalyticsTitle('farms/Show'), 'Farm details - Farmwell');
    assert.equal(resolveAnalyticsTitle('cycles/Show'), 'Cycle details - Farmwell');
    assert.equal(resolveAnalyticsTitle('custom/View'), 'custom/View - Farmwell');
    assert.equal(resolveAnalyticsTitle("Jane Doe's Team"), 'Farmwell');
    assert.equal(resolveAnalyticsTitle(undefined), 'Farmwell');
});

test('initializeAnalytics tracks sanitized paths and component-derived titles without reading document.title', () => {
    const handlers = new Map();
    const router = {
        on(event, callback) {
            handlers.set(event, callback);
        },
    };
    const pending = [];
    const calls = [];
    const win = {
        location: { origin: 'https://app.farmwell.app' },
        document: {
            title: "Jane Doe's Team - Farmwell",
            referrer:
                'https://app.farmwell.app/reset-password/super-secret-token?email=user@example.com',
        },
        gtag: (...args) => calls.push(args),
    };

    initializeAnalytics(router, {
        getWindow: () => win,
        schedule: (cb) => pending.push(cb),
    });

    const onNavigate = handlers.get('navigate');
    assert.equal(typeof onNavigate, 'function');

    // Initial load navigate event
    onNavigate({
        detail: {
            page: {
                component: 'teams/Edit',
                url: '/settings/teams/jane-doe-s-team?utm_source=homepage&email=ignored@example.com',
                props: { gaMeasurementId: 'G-BS508JY87X' },
            },
        },
    });
    pending.shift()();

    // Subsequent SPA navigation to team workspace route
    onNavigate({
        detail: {
            page: {
                component: 'Dashboard',
                url: '/jane-doe-s-team/dashboard?tab=overview&token=secret',
                props: { gaMeasurementId: 'G-BS508JY87X' },
            },
        },
    });
    pending.shift()();

    // Disabled / invalid IDs and missing gtag safely no-op
    onNavigate({
        detail: {
            page: {
                component: 'Dashboard',
                url: '/ignored',
                props: { gaMeasurementId: '' },
            },
        },
    });
    onNavigate({
        detail: {
            page: {
                component: 'Dashboard',
                url: '/ignored',
                props: { gaMeasurementId: 'UA-99999-1' },
            },
        },
    });
    assert.equal(pending.length, 0);

    delete win.gtag;
    onNavigate({
        detail: {
            page: {
                component: 'Dashboard',
                url: '/no-gtag',
                props: { gaMeasurementId: 'G-BS508JY87X' },
            },
        },
    });
    pending.shift()();

    assert.deepEqual(calls, [
        [
            'set',
            {
                page_location:
                    'https://app.farmwell.app/settings/teams/[team]?utm_source=homepage',
                page_path: '/settings/teams/[team]?utm_source=homepage',
                page_title: 'Team settings - Farmwell',
                page_referrer: 'https://app.farmwell.app/reset-password/[redacted]',
            },
        ],
        [
            'event',
            'page_view',
            {
                page_location:
                    'https://app.farmwell.app/settings/teams/[team]?utm_source=homepage',
                page_path: '/settings/teams/[team]?utm_source=homepage',
                page_title: 'Team settings - Farmwell',
                page_referrer: 'https://app.farmwell.app/reset-password/[redacted]',
                send_to: 'G-BS508JY87X',
            },
        ],
        [
            'set',
            {
                page_location:
                    'https://app.farmwell.app/[team]/dashboard?tab=overview',
                page_path: '/[team]/dashboard?tab=overview',
                page_title: 'Dashboard - Farmwell',
                page_referrer:
                    'https://app.farmwell.app/settings/teams/[team]?utm_source=homepage',
            },
        ],
        [
            'event',
            'page_view',
            {
                page_location:
                    'https://app.farmwell.app/[team]/dashboard?tab=overview',
                page_path: '/[team]/dashboard?tab=overview',
                page_title: 'Dashboard - Farmwell',
                page_referrer:
                    'https://app.farmwell.app/settings/teams/[team]?utm_source=homepage',
                send_to: 'G-BS508JY87X',
            },
        ],
    ]);
});

test('initializeAnalytics loads GTM in-place on public entry and reloads only on protected exit', () => {
    const handlers = new Map();
    const router = {
        on(event, callback) {
            handlers.set(event, callback);
        },
    };
    const scheduled = [];
    let reloadCount = 0;
    const calls = [];
    const insertedScripts = [];
    const appendedScripts = [];
    const existingScript = {
        async: false,
        src: '/existing.js',
        parentNode: {
            insertBefore: (node, ref) => {
                insertedScripts.push({ node, ref });
            },
        },
    };
    const win = {
        __FARMWELL_GTM_LOADED__: true,
        dataLayer: [],
        location: {
            origin: 'https://app.farmwell.app',
            reload: () => {
                reloadCount += 1;
            },
        },
        document: {
            referrer: '',
            createElement: () => ({ async: false, src: '' }),
            getElementsByTagName: () => [existingScript],
            head: {
                appendChild: (node) => {
                    appendedScripts.push(node);
                },
            },
        },
        gtag: (...args) => calls.push(args),
    };

    initializeAnalytics(router, {
        getWindow: () => win,
        schedule: (cb) => scheduled.push(cb),
    });

    const onNavigate = handlers.get('navigate');

    // Public -> public keeps GTM loaded without reload or duplicate injection.
    onNavigate({
        detail: {
            page: {
                component: 'Pricing',
                url: '/pricing',
                props: {
                    gaMeasurementId: 'G-BS508JY87X',
                    gtmContainerId: 'GTM-MQJ2SB7C',
                },
            },
        },
    });
    assert.equal(reloadCount, 0);
    assert.equal(insertedScripts.length, 0);
    assert.equal(appendedScripts.length, 0);
    assert.equal(scheduled.length, 1);
    scheduled.shift()();
    assert.equal(calls.length, 2);

    // Public -> authenticated/protected triggers a full reload and skips GA4 before reload.
    onNavigate({
        detail: {
            page: {
                component: 'Dashboard',
                url: '/jane-doe-s-team/dashboard',
                props: {
                    gaMeasurementId: 'G-BS508JY87X',
                    gtmContainerId: '',
                },
            },
        },
    });
    assert.equal(reloadCount, 1);
    assert.equal(scheduled.length, 0);

    // Non-GTM runtime never reloads or injects GTM on protected pages.
    win.__FARMWELL_GTM_LOADED__ = false;
    onNavigate({
        detail: {
            page: {
                component: 'Dashboard',
                url: '/jane-doe-s-team/dashboard',
                props: {
                    gaMeasurementId: 'G-BS508JY87X',
                    gtmContainerId: '',
                },
            },
        },
    });
    assert.equal(reloadCount, 1);
    assert.equal(insertedScripts.length, 0);
    assert.equal(scheduled.length, 1);
    scheduled.shift()();

    // Non-GTM -> public (e.g. password reset redirecting to /login?method=email or logout -> /)
    // loads GTM in-place without reloading so flash messages stay intact, and tracks GA4.
    onNavigate({
        detail: {
            page: {
                component: 'auth/Login',
                url: '/login?method=email',
                props: {
                    gaMeasurementId: 'G-BS508JY87X',
                    gtmContainerId: 'GTM-MQJ2SB7C',
                },
            },
        },
    });
    assert.equal(reloadCount, 1);
    assert.equal(win.__FARMWELL_GTM_LOADED__, true);
    assert.equal(insertedScripts.length, 1);
    assert.equal(insertedScripts[0].ref, existingScript);
    assert.equal(insertedScripts[0].node.async, true);
    assert.equal(
        insertedScripts[0].node.src,
        'https://www.googletagmanager.com/gtm.js?id=GTM-MQJ2SB7C',
    );
    assert.equal(win.dataLayer.length, 1);
    assert.equal(win.dataLayer[0].event, 'gtm.js');
    assert.equal(typeof win.dataLayer[0]['gtm.start'], 'number');
    assert.equal(scheduled.length, 1);
    scheduled.shift()();

    // Subsequent public -> public navigation does not inject a second script or duplicate gtm.js event.
    onNavigate({
        detail: {
            page: {
                component: 'Welcome',
                url: '/',
                props: {
                    gaMeasurementId: 'G-BS508JY87X',
                    gtmContainerId: 'GTM-MQJ2SB7C',
                },
            },
        },
    });
    assert.equal(reloadCount, 1);
    assert.equal(insertedScripts.length, 1);
    assert.equal(win.dataLayer.length, 1);
    assert.equal(scheduled.length, 1);
    scheduled.shift()();

    // Subsequent public -> protected navigation after dynamic load triggers reload to tear down GTM.
    onNavigate({
        detail: {
            page: {
                component: 'Dashboard',
                url: '/jane-doe-s-team/dashboard',
                props: {
                    gaMeasurementId: 'G-BS508JY87X',
                    gtmContainerId: '',
                },
            },
        },
    });
    assert.equal(reloadCount, 2);
    assert.equal(scheduled.length, 0);
});
