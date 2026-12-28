import assert from 'node:assert/strict';
import test from 'node:test';
import {
    initializeAnalytics,
    normalizeGaMeasurementId,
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

test('sanitizeAnalyticsLocation keeps allowlisted params and redacts PII and tokens', () => {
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
            '/farms/550e8400-e29b-41d4-a716-446655440000/reports/user%40example.com/abcdefghijklmnopqrstuvwxyz123456',
            'https://app.farmwell.app',
        ).pagePath,
        '/farms/[redacted]/reports/[redacted]/[redacted]',
    );
});

test('sanitizeAnalyticsReferrer redacts same-origin tokens and trims external referrers to origin', () => {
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

test('initializeAnalytics tracks initial and subsequent Inertia navigate events with updated titles', () => {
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
            title: 'Initial Title',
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
                url: '/?utm_source=homepage&email=ignored@example.com',
                props: { gaMeasurementId: 'G-BS508JY87X' },
            },
        },
    });
    win.document.title = 'Welcome - Farmwell';
    pending.shift()();

    // Subsequent SPA navigation
    onNavigate({
        detail: {
            page: {
                url: '/my-farm/dashboard?tab=overview&token=secret',
                props: { gaMeasurementId: 'G-BS508JY87X' },
            },
        },
    });
    win.document.title = 'Dashboard - Farmwell';
    pending.shift()();

    // Disabled / invalid IDs and missing gtag safely no-op
    onNavigate({
        detail: {
            page: {
                url: '/ignored',
                props: { gaMeasurementId: '' },
            },
        },
    });
    onNavigate({
        detail: {
            page: {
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
                page_location: 'https://app.farmwell.app/?utm_source=homepage',
                page_path: '/?utm_source=homepage',
                page_title: 'Welcome - Farmwell',
                page_referrer: 'https://app.farmwell.app/reset-password/[redacted]',
            },
        ],
        [
            'event',
            'page_view',
            {
                page_location: 'https://app.farmwell.app/?utm_source=homepage',
                page_path: '/?utm_source=homepage',
                page_title: 'Welcome - Farmwell',
                page_referrer: 'https://app.farmwell.app/reset-password/[redacted]',
                send_to: 'G-BS508JY87X',
            },
        ],
        [
            'set',
            {
                page_location:
                    'https://app.farmwell.app/my-farm/dashboard?tab=overview',
                page_path: '/my-farm/dashboard?tab=overview',
                page_title: 'Dashboard - Farmwell',
                page_referrer: 'https://app.farmwell.app/?utm_source=homepage',
            },
        ],
        [
            'event',
            'page_view',
            {
                page_location:
                    'https://app.farmwell.app/my-farm/dashboard?tab=overview',
                page_path: '/my-farm/dashboard?tab=overview',
                page_title: 'Dashboard - Farmwell',
                page_referrer: 'https://app.farmwell.app/?utm_source=homepage',
                send_to: 'G-BS508JY87X',
            },
        ],
    ]);
});
