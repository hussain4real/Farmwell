import { DurableObject } from 'cloudflare:workers';

const queueWakeHeader = 'X-Farmwell-Wake-Queue';

function queueForVersion(env) {
    return env.FARMWELL_QUEUE.getByName(
        `staging-queue-${env.CF_VERSION_METADATA.id}`,
        { locationHint: 'weur' },
    );
}

function verificationActive(env) {
    const start = Number(env.PRODUCTION_VERIFICATION_STARTED_AT);
    const end = Number(env.PRODUCTION_VERIFICATION_UNTIL);

    return env.REHEARSAL_MODE === 'true' &&
        env.APP_URL === 'https://production-preview.farmwell.app' &&
        start > 0 && end > start && end - start <= 7200000 &&
        Date.now() >= start && Date.now() < end;
}

function databaseUrl(env) {
    const connection = new URL(env.DB_URL);
    connection.hostname = connection.hostname.replace('-pooler.', '.');

    return connection.toString();
}

function containerEnvironment(env) {
    return {
        APP_NAME: env.APP_NAME ?? 'Farmwell Staging',
        APP_ENV: 'production',
        APP_DEBUG: 'false',
        APP_TRUSTED_PROXIES: '*',
        APP_KEY: env.APP_KEY,
        APP_URL: env.APP_URL,
        DB_URL: databaseUrl(env),
        DATABASE_URL: databaseUrl(env),
        SESSION_DRIVER: 'database',
        SESSION_SECURE_COOKIE: 'true',
        ...(env.SESSION_COOKIE ? { SESSION_COOKIE: env.SESSION_COOKIE } : {}),
        CACHE_STORE: 'database',
        QUEUE_CONNECTION: 'database',
        FARMWELL_DAILY_SCHEDULE_ENABLED: env.QUEUE_HOUSEKEEPING_UTC_HOURS === '' ? 'false' : 'true',
        FROZEN_TEAM_ID: env.FROZEN_TEAM_ID ?? '',
        FROZEN_TEAM_SLUG: env.FROZEN_TEAM_SLUG ?? '',
        WEB_PUSH_SUBJECT: env.APP_URL,
        WEB_PUSH_PUBLIC_KEY: env.REHEARSAL_MODE === 'true' ? '' : env.WEB_PUSH_PUBLIC_KEY ?? '',
        WEB_PUSH_PRIVATE_KEY: env.REHEARSAL_MODE === 'true' ? '' : env.WEB_PUSH_PRIVATE_KEY ?? '',
        FARMWELL_PRIVATE_DISK: 'r2',
        AWS_ACCESS_KEY_ID: env.AWS_ACCESS_KEY_ID,
        AWS_SECRET_ACCESS_KEY: env.AWS_SECRET_ACCESS_KEY,
        AWS_DEFAULT_REGION: 'auto',
        AWS_ENDPOINT: env.AWS_ENDPOINT,
        AWS_BUCKET: env.AWS_BUCKET,
        MAIL_MAILER: env.REHEARSAL_MODE === 'true' && !verificationActive(env) ? 'log' : 'cloudflare',
        CLOUDFLARE_ACCOUNT_ID: env.CLOUDFLARE_ACCOUNT_ID,
        CLOUDFLARE_KEY: env.REHEARSAL_MODE === 'true' && !verificationActive(env) ? '' : env.CLOUDFLARE_KEY,
        CLOUDFLARE_API_TOKEN: env.REHEARSAL_MODE === 'true' && !verificationActive(env) ? '' : env.CLOUDFLARE_KEY,
        MAIL_FROM_ADDRESS: env.MAIL_FROM_ADDRESS ?? 'noreply@staging-mail.farmwell.app',
        MAIL_FROM_NAME: env.APP_NAME ?? 'Farmwell Staging',
        OPENAI_API_KEY: env.REHEARSAL_MODE === 'true' ? '' : env.OPENAI_API_KEY,
        GEMINI_API_KEY: env.REHEARSAL_MODE === 'true' ? '' : env.GEMINI_API_KEY ?? '',
        AI_PROVIDER: env.AI_PROVIDER ?? 'gemini',
        ...(env.AI_SUMMARY_MODEL ? { AI_SUMMARY_MODEL: env.AI_SUMMARY_MODEL } : {}),
        ...(env.AI_ASSISTANT_MODEL ? { AI_ASSISTANT_MODEL: env.AI_ASSISTANT_MODEL } : {}),
        ...(env.AI_ASSISTANT_FAST_MODEL ? { AI_ASSISTANT_FAST_MODEL: env.AI_ASSISTANT_FAST_MODEL } : {}),
        AI_CLASSIFICATION_ENABLED: env.REHEARSAL_MODE === 'true' ? 'false' : env.AI_CLASSIFICATION_ENABLED ?? 'true',
        ...(env.AI_CLASSIFICATION_PROVIDER ? { AI_CLASSIFICATION_PROVIDER: env.AI_CLASSIFICATION_PROVIDER } : {}),
        ...(env.AI_CLASSIFICATION_MODEL ? { AI_CLASSIFICATION_MODEL: env.AI_CLASSIFICATION_MODEL } : {}),
        OPENAI_STORE: 'false',
        WHATSAPP_CLOUD_ENABLED: env.REHEARSAL_MODE === 'true' ? 'false' : env.WHATSAPP_CLOUD_ENABLED ?? 'false',
        WHATSAPP_CLOUD_ACCESS_TOKEN: env.REHEARSAL_MODE === 'true' ? '' : env.WHATSAPP_CLOUD_ACCESS_TOKEN ?? '',
        WHATSAPP_CLOUD_PHONE_NUMBER_ID: env.REHEARSAL_MODE === 'true' ? '' : env.WHATSAPP_CLOUD_PHONE_NUMBER_ID ?? '',
        WHATSAPP_CLOUD_VERIFY_TOKEN: env.REHEARSAL_MODE === 'true' ? '' : env.WHATSAPP_CLOUD_VERIFY_TOKEN ?? '',
        WHATSAPP_CLOUD_APP_SECRET: env.REHEARSAL_MODE === 'true' ? '' : env.WHATSAPP_CLOUD_APP_SECRET ?? '',
        WHATSAPP_CLOUD_DISPLAY_PHONE: env.WHATSAPP_CLOUD_DISPLAY_PHONE ?? '',
        WHATSAPP_CLOUD_API_VERSION: env.WHATSAPP_CLOUD_API_VERSION ?? 'v25.0',
        ...(env.WHATSAPP_CLOUD_NOTIFICATION_TEMPLATE
            ? { WHATSAPP_CLOUD_NOTIFICATION_TEMPLATE: env.WHATSAPP_CLOUD_NOTIFICATION_TEMPLATE }
            : {}),
        ...(env.WHATSAPP_CLOUD_NOTIFICATION_TEMPLATE_LANGUAGE
            ? { WHATSAPP_CLOUD_NOTIFICATION_TEMPLATE_LANGUAGE: env.WHATSAPP_CLOUD_NOTIFICATION_TEMPLATE_LANGUAGE }
            : {}),
        PAYSTACK_SECRET_KEY: env.REHEARSAL_MODE === 'true' ? '' : env.PAYSTACK_SECRET_KEY ?? '',
        PAYSTACK_PUBLIC_KEY: env.REHEARSAL_MODE === 'true' ? '' : env.PAYSTACK_PUBLIC_KEY ?? '',
        PAYSTACK_WEBHOOK_SECRET: env.REHEARSAL_MODE === 'true' ? '' : env.PAYSTACK_WEBHOOK_SECRET ?? '',
        PAYSTACK_PLAN_PRO_MONTHLY: env.PAYSTACK_PLAN_PRO_MONTHLY ?? '',
        PAYSTACK_PLAN_PRO_ANNUAL: env.PAYSTACK_PLAN_PRO_ANNUAL ?? '',
        PAYSTACK_PLAN_INVESTOR_MONTHLY: env.PAYSTACK_PLAN_INVESTOR_MONTHLY ?? '',
        PAYSTACK_PLAN_INVESTOR_ANNUAL: env.PAYSTACK_PLAN_INVESTOR_ANNUAL ?? '',
        ...(env.PAYSTACK_BASE_URL ? { PAYSTACK_BASE_URL: env.PAYSTACK_BASE_URL } : {}),
        ...(env.BILLING_TRIAL_DAYS ? { BILLING_TRIAL_DAYS: env.BILLING_TRIAL_DAYS } : {}),
        ...(env.BILLING_STARTER_AI_MONTHLY_LIMIT ? { BILLING_STARTER_AI_MONTHLY_LIMIT: env.BILLING_STARTER_AI_MONTHLY_LIMIT } : {}),
        ...(env.BILLING_PRO_MONTHLY_NGN ? { BILLING_PRO_MONTHLY_NGN: env.BILLING_PRO_MONTHLY_NGN } : {}),
        ...(env.BILLING_PRO_ANNUAL_NGN ? { BILLING_PRO_ANNUAL_NGN: env.BILLING_PRO_ANNUAL_NGN } : {}),
        ...(env.BILLING_PRO_USD_DISPLAY ? { BILLING_PRO_USD_DISPLAY: env.BILLING_PRO_USD_DISPLAY } : {}),
        ...(env.BILLING_INVESTOR_MONTHLY_NGN ? { BILLING_INVESTOR_MONTHLY_NGN: env.BILLING_INVESTOR_MONTHLY_NGN } : {}),
        ...(env.BILLING_INVESTOR_ANNUAL_NGN ? { BILLING_INVESTOR_ANNUAL_NGN: env.BILLING_INVESTOR_ANNUAL_NGN } : {}),
        ...(env.BILLING_INVESTOR_USD_DISPLAY ? { BILLING_INVESTOR_USD_DISPLAY: env.BILLING_INVESTOR_USD_DISPLAY } : {}),
        ...(env.MARKETING_SUPPORT_EMAIL ? { MARKETING_SUPPORT_EMAIL: env.MARKETING_SUPPORT_EMAIL } : {}),
        ...(env.MARKETING_WHATSAPP_URL ? { MARKETING_WHATSAPP_URL: env.MARKETING_WHATSAPP_URL } : {}),
        GA_MEASUREMENT_ID: env.REHEARSAL_MODE === 'true' ? '' : env.GA_MEASUREMENT_ID ?? '',
        GTM_CONTAINER_ID: env.REHEARSAL_MODE === 'true' ? '' : env.GTM_CONTAINER_ID ?? '',
        LOG_CHANNEL: 'stderr',
    };
}

export class FarmwellWeb extends DurableObject {
    starting;
    healthy = false;

    async ready() {
        if (this.healthy && this.ctx.container.running && this.env.REHEARSAL_MODE !== 'true') {
            return { cold: false, http_ready_ms: 0, laravel_ready_ms: 0 };
        }

        this.starting ??= this.startAndWait()
            .then((timings) => {
                this.healthy = true;

                return timings;
            })
            .finally(() => {
                this.starting = undefined;
            });

        return this.starting;
    }

    async fetch(request) {
        const original = new URL(request.url);
        const target = new URL(request.url);
        target.protocol = 'http:';
        target.host = 'container';
        const forwarded = new Request(target, request);
        forwarded.headers.set('x-forwarded-host', original.host);
        forwarded.headers.set(
            'x-forwarded-proto',
            original.protocol.slice(0, -1),
        );
        forwarded.headers.set('X-Farmwell-Internal-Diagnostics', '1');
        forwarded.headers.delete('x-forwarded-port');
        forwarded.headers.delete('x-forwarded-for');

        if (request.headers.has('cf-connecting-ip')) {
            forwarded.headers.set('x-forwarded-for', request.headers.get('cf-connecting-ip'));
        }

        let response;

        try {
            response = await this.ctx.container.getTcpPort(80).fetch(forwarded);
        } catch (error) {
            this.healthy = false;

            throw error;
        }

        if (response.headers?.has('x-farmwell-error') || response.status >= 500) {
            const diagnostic = response.headers?.get('x-farmwell-error');

            if (response.status >= 500) {
                console.error('Farmwell container 500', {
                    status: response.status,
                    path: original.pathname,
                    error: diagnostic ?? 'no-diagnostic',
                });
            }

            const headers = new Headers(response.headers ?? undefined);
            headers.delete('x-farmwell-error');

            return new Response(response.body, {
                status: response.status,
                statusText: response.statusText,
                headers,
            });
        }

        return response;
    }

    async startAndWait() {
        const container = this.ctx.container;
        const startedAt = Date.now();
        const cold = !container.running;
        let httpReadyAt = cold ? undefined : startedAt;

        if (cold) {
            container.start({
                image: container.images.base,
                instance: this.env.WEB_CONTAINER_INSTANCE ?? 'basic',
                enableInternet: true,
                env: {
                    ...containerEnvironment(this.env),
                    PHONE_PILOT_HOST: this.env.PHONE_PILOT_HOST ?? '',
                    PHONE_PILOT_FULL_WORKSPACE: this.env.PHONE_PILOT_FULL_WORKSPACE ?? 'false',
                    PHONE_PILOT_SMS_DAILY_LIMIT: this.env.PHONE_PILOT_SMS_DAILY_LIMIT ?? '5',
                    PHONE_LOGIN_ENABLED: this.env.REHEARSAL_MODE === 'true' && !verificationActive(this.env) ? 'false' : (this.env.PHONE_LOGIN_ENABLED ?? 'false'),
                    PHONE_OTP_ALLOWED_NUMBER: this.env.PHONE_OTP_ALLOWED_NUMBER ?? '',
                    INFOBIP_BASE_URL: this.env.INFOBIP_BASE_URL ?? '',
                    INFOBIP_API_KEY: this.env.REHEARSAL_MODE === 'true' ? '' : (this.env.INFOBIP_API_KEY ?? ''),
                    INFOBIP_2FA_APP_ID: this.env.INFOBIP_2FA_APP_ID ?? '',
                    INFOBIP_2FA_MESSAGE_ID: this.env.INFOBIP_2FA_MESSAGE_ID ?? '',
                    PHONE_PILOT_NIGERIA_OTP_PROVIDER: this.env.PHONE_PILOT_NIGERIA_OTP_PROVIDER ?? 'infobip',
                    KUDISMS_API_KEY: this.env.REHEARSAL_MODE === 'true' && !verificationActive(this.env) ? '' : (this.env.KUDISMS_API_KEY ?? ''),
                    KUDISMS_SENDER_ID: this.env.KUDISMS_SENDER_ID ?? 'Farmwell',
                    KUDISMS_OTP_APP_CODE: this.env.KUDISMS_OTP_APP_CODE ?? '',
                    KUDISMS_OTP_TEMPLATE_CODE: this.env.KUDISMS_OTP_TEMPLATE_CODE ?? '',
                },
                entrypoint: ['sh', '-c', 'exec /var/www/html/farmwell serve --host 0.0.0.0 --port 80 >>/tmp/farmwell-web.log 2>&1'],
            });
        }

        const inactivityTimeoutMs = Number(this.env.WEB_INACTIVITY_TIMEOUT_MS) || 90000;
        await container.setInactivityTimeout(inactivityTimeoutMs);
        const port = container.getTcpPort(80);
        let startupFailure;
        let lastStatus;
        this.ctx.waitUntil(container.monitor().then(
            () => {
                this.healthy = false;
                startupFailure = 'Container exited during startup';
            },
            (error) => {
                this.healthy = false;
                startupFailure = `Container exited during startup: ${error.message}`;
            },
        ));

        for (let attempt = 0; attempt < 100; attempt++) {
            if (startupFailure) {
                throw new Error(startupFailure);
            }

            try {
                const response = await port.fetch(httpReadyAt === undefined ? 'http://container/favicon.svg' : 'http://container/up', {
                    signal: AbortSignal.timeout(1000),
                });
                await response.body?.cancel();
                lastStatus = response.status;

                if (response.ok) {
                    if (httpReadyAt === undefined) {
                        httpReadyAt = Date.now();
                        continue;
                    }

                    const timings = {
                        cold,
                        http_ready_ms: httpReadyAt - startedAt,
                        laravel_ready_ms: Date.now() - httpReadyAt,
                    };

                    if (this.env.STARTUP_TIMING_ENABLED === 'true') {
                        console.info('Farmwell readiness', timings);
                    }

                    return timings;
                }
            } catch {
                /* Wait for Farmwell server to start. */
            }

            await scheduler.wait(200);
        }

        throw new Error(`Farmwell container did not become ready (last status: ${lastStatus ?? 'unreachable'})`);
    }
}

function buildAssetCache(request, env) {
    const cache = globalThis.caches?.default;

    if (!cache || request.method !== 'GET' || env.REHEARSAL_MODE === 'true' || request.headers.has('Range')) {
        return undefined;
    }

    const url = new URL(request.url);

    if (url.search || !/^\/build\/assets\/[a-zA-Z0-9_.-]+-[a-zA-Z0-9_-]{8}\.(?:js|css|woff2)$/.test(url.pathname)) {
        return undefined;
    }

    return cache;
}

function cacheableBuildAsset(response) {
    const type = response.headers.get('Content-Type')?.split(';')[0].trim();
    const control = response.headers.get('Cache-Control') ?? '';
    const vary = response.headers.get('Vary')?.trim().toLowerCase();

    return response.status === 200 && !response.headers.has('Set-Cookie')
        && (!vary || vary === 'accept-encoding')
        && !/\b(?:private|no-store|no-cache)\b/i.test(control)
        && ['text/javascript', 'application/javascript', 'text/css', 'font/woff2', 'application/font-woff2'].includes(type);
}

export class FarmwellQueue extends DurableObject {
    currentRun;

    async wake() {
        if (await this.ctx.storage.getAlarm() === null) {
            await this.ctx.storage.setAlarm(Date.now());
        }
    }

    async notifyAt(time) {
        const hint = await this.ctx.storage.get('queueWakeHint');

        if (hint === undefined || time < hint) {
            await this.ctx.storage.put('queueWakeHint', time);
        }
    }

    async tick(scheduledTime) {
        const time = new Date(scheduledTime);
        const housekeeping = time.getUTCMinutes() === 0 &&
            (this.env.QUEUE_HOUSEKEEPING_UTC_HOURS ?? '7').split(',').includes(String(time.getUTCHours()));

        if (housekeeping) {
            await this.ctx.storage.put('pendingHousekeeping', scheduledTime);

            if (this.currentRun) {
                await this.currentRun;
            }

            await this.run();

            return;
        }

        const deadlines = await this.ctx.storage.get(['nextQueueWake', 'queueWakeHint']);
        const deadline = deadlines.get('nextQueueWake');

        if (deadline === undefined || Math.min(deadline, deadlines.get('queueWakeHint') ?? Infinity) <= scheduledTime) {
            await this.run();
        }
    }

    async alarm() {
        while (this.currentRun) {
            await this.currentRun;
        }

        await this.run(true);
    }

    async failedJobWatermark() {
        const container = this.ctx.container;
        const url = databaseUrl(this.env);

        if (!container.running) {
            container.start({
                image: container.images.base,
                instance: 'lite',
                enableInternet: true,
                entrypoint: ['sleep', '60'],
            });
        }

        // The monitor uses a dedicated object and shares no container with job processing.
        try {
            const process = await container.exec(
                ['timeout', '--kill-after=2', '15', '/var/www/html/farmwell', 'ops:failed-job-watermark', '--no-interaction'],
                {
                    cwd: '/var/www/html',
                    env: { APP_ENV: 'production', APP_DEBUG: 'false', DB_URL: url, DATABASE_URL: url },
                    stderr: 'ignore',
                },
            );
            const { exitCode, stdout } = await process.output();
            const latest = new TextDecoder().decode(stdout).trim();

            if (exitCode !== 0 || !/^\d+$/.test(latest)) {
                throw new Error('Failed-job watermark unavailable');
            }

            return latest;
        } finally {
            await container.destroy?.().catch(() => {});
        }
    }

    run(waitForRetries = false) {
        this.currentRun ??= this.runOnce(waitForRetries).finally(() => {
            this.currentRun = undefined;
        });

        return this.currentRun;
    }

    async runOnce(waitForRetries) {
        const container = this.ctx.container;
        const env = Object.fromEntries(Object.entries(containerEnvironment(this.env)).filter(([, value]) => value !== undefined));
        // Hints arriving after this point survive the database scan, even if they commit after its snapshot.
        await this.ctx.storage.delete(['nextQueueWake', 'queueWakeHint']);
        const housekeeping = await this.ctx.storage.get('pendingHousekeeping');
        const housekeepingHour = housekeeping === undefined ? '' : new Date(housekeeping).getUTCHours();

        for (let attempt = 1; ; attempt++) {
            try {
                if (!container.running) {
                    container.start({
                        image: container.images.base,
                        instance: 'lite',
                        enableInternet: true,
                        env,
                        entrypoint: ['sleep', '600'],
                    });
                }

                const command = [
                    'set -e',
                    'exec 2>/proc/1/fd/2',
                    'if [ "$2" = 7 ] && [ "$(date -u +%H:%M)" != 07:00 ]; then /var/www/html/farmwell farmwell:send-daily-reminders --no-interaction >&2; /var/www/html/farmwell farmwell:reconcile-subscriptions --no-interaction >&2; fi',
                    'if [ "$2" = 2 ] && [ "$(date -u +%H:%M)" != 02:00 ]; then /var/www/html/farmwell ai:sync-model-prices --no-interaction >&2; fi',
                    'if [ -n "$2" ] && [ "$2" != 7 ] && [ "$(date -u +%M)" != 00 ]; then /var/www/html/farmwell farmwell:retry-billing-cleanups --no-interaction >&2; fi',
                    '/var/www/html/farmwell schedule:run --no-interaction >&2',
                    '/var/www/html/farmwell queue:work database "$1" --max-time=300 --no-interaction >&2',
                    'exec /var/www/html/farmwell ops:next-queue-wake --no-interaction',
                ].join('\n');
                const process = await container.exec([
                    'sh', '-c', command, 'farmwell-queue',
                    waitForRetries ? '--stop-when-empty-for=35' : '--stop-when-empty',
                    String(housekeepingHour),
                ], { cwd: '/var/www/html', env, stderr: 'ignore' });
                const { exitCode, stdout } = await process.output();
                const next = new TextDecoder().decode(stdout).trim();

                if (exitCode !== 0 || !/^\d+$/.test(next)) {
                    throw Object.assign(new Error('Farmwell queue deadline unavailable'), { exitCode });
                }

                await this.ctx.storage.put('nextQueueWake', Number(next) === 0 ? Number.MAX_SAFE_INTEGER : Number(next) * 1000);

                if (housekeeping !== undefined) {
                    await this.ctx.storage.delete('pendingHousekeeping');
                }

                return;
            } catch (error) {
                if (attempt === 2 || error?.overloaded || !(error?.exitCode === 1 || error?.retryable)) {
                    throw error;
                }

                console.warn('Retrying Farmwell queue container', { exitCode: error.exitCode ?? null });
                await scheduler.wait(500);
            } finally {
                await container.destroy().catch(() => {});
            }
        }
    }
}

export default {
    async fetch(request, env, ctx) {
        if (env.REDIRECT_HOST && new URL(request.url).hostname === env.REDIRECT_HOST) {
            if (!['GET', 'HEAD'].includes(request.method)) {
                return new Response('Farmwell has moved. Reopen the app before saving.', { status: 409, headers: { 'Cache-Control': 'no-store' } });
            }

            const url = new URL(request.url);
            const target = new URL(env.APP_URL);
            target.pathname = url.pathname;
            target.search = url.search;

            return request.headers.has('x-inertia')
                ? new Response(null, { status: 409, headers: { 'X-Inertia-Location': target.toString(), 'Cache-Control': 'no-store' } })
                : new Response(null, { status: 302, headers: { Location: target.toString(), 'Cache-Control': 'no-store' } });
        }

        if (env.FROZEN_TEAM_SLUG && env.FROZEN_TEAM_ID) {
            const url = new URL(request.url);
            let path;

            try {
                path = decodeURIComponent(url.pathname).replace(/\/{2,}/g, '/');
            } catch {
                return new Response('Not found', { status: 404 });
            }

            const teamPaths = [`/${env.FROZEN_TEAM_SLUG}`, `/settings/teams/${env.FROZEN_TEAM_SLUG}`, `/settings/teams/${env.FROZEN_TEAM_ID}`];

            if (teamPaths.some(prefix => path === prefix || path.startsWith(prefix + '/'))) {
                if (env.MOVED_TEAM_ORIGIN && ['GET', 'HEAD'].includes(request.method)) {
                    const target = new URL(env.MOVED_TEAM_ORIGIN);
                    target.pathname = url.pathname;
                    target.search = url.search;

                    if (request.headers.has('x-inertia')) {
                        return new Response(null, { status: 409, headers: { 'X-Inertia-Location': target.toString(), 'Cache-Control': 'no-store' } });
                    }

                    return new Response(null, { status: 302, headers: { Location: target.toString(), 'Cache-Control': 'no-store' } });
                }

                return env.MOVED_TEAM_ORIGIN
                    ? new Response('This farm has moved to production. Reopen Farmwell before saving.', { status: 409, headers: { 'Cache-Control': 'no-store' } })
                    : new Response('This farm is moving to production. Reopen Farmwell before saving.', { status: 503, headers: { 'Retry-After': '300', 'Cache-Control': 'no-store' } });
            }
        }

        if (env.REHEARSAL_MODE === 'true') {
            const verifying = verificationActive(env);

            if (!env.REHEARSAL_TOKEN || request.headers.get('x-farmwell-rehearsal') !== env.REHEARSAL_TOKEN || (!['GET', 'HEAD'].includes(request.method) && !verifying)) {
                return new Response('Production rehearsal is private', { status: 403 });
            }

            let path;

            try {
                path = decodeURIComponent(new URL(request.url).pathname).replace(/\/{2,}/g, '/').replace(/\/$/, '');
            } catch {
                return new Response('Not found', { status: 404 });
            }

            if (path === '/__verification/error') {
                if (!verifying) {
                    return new Response('Not found', { status: 404 });
                }

                throw new Error('Controlled production verification error');
            }

            if (verifying && request.method === 'POST' && path === '/login/phone/code') {
                const json = request.headers.get('content-type')?.includes('application/json');
                const data = await (json ? request.clone().json() : request.clone().formData()).catch(() => null);
                const phone = json ? data?.phone : data?.get('phone');

                if (!env.PHONE_OTP_ALLOWED_NUMBER || phone !== env.PHONE_OTP_ALLOWED_NUMBER) {
                    return new Response('Production verification recipient is restricted', { status: 403 });
                }
            }

            request = new Request(request);
            request.headers.delete('x-farmwell-rehearsal');
        }

        if (env.APP_URL) {
            const url = new URL(request.url);

            if (url.hostname !== new URL(env.APP_URL).hostname) {
                const publicPage = /^\/(?:|login(?:\/phone(?:\/(?:code|verify))?)?|logout|two-factor-challenge|favicon\.(?:ico|svg)|apple-touch-icon\.png|manifest\.webmanifest|sw\.js|offline\.html|farmwell-(?:192|512)\.png)$/;
                const asset = /^\/build\/(?:assets|fonts)\/[a-zA-Z0-9_.-]+$/;
                const farmPage = /^\/[a-zA-Z0-9_-]+\/(?:dashboard|onboarding|assistant|field-diary|farm-activities|farm-tasks|evidence|farms|inventory|health|finance|harvests|investors|investor-portal|investor-evidence|investor-agreements|ai-summaries|whatsapp-intakes|commodities|notifications)(?:\/[a-zA-Z0-9_-]+)*$/;

                if (url.hostname !== env.PHONE_PILOT_HOST || !(publicPage.test(url.pathname) || asset.test(url.pathname) || farmPage.test(url.pathname))) {
                    return new Response('Not found', {status: 404});
                }
            }
        }

        const assetCache = buildAssetCache(request, env);

        if (assetCache) {
            const cached = await assetCache.match(request).catch(() => undefined);

            if (cached) {
                return cached;
            }
        }

        const verificationSuffix = verificationActive(env) ? '-verification' : '';
        const id = env.FARMWELL_WEB.idFromName(`staging-web-${env.CF_VERSION_METADATA.id}${verificationSuffix}`);
        const connect = () => env.FARMWELL_WEB.get(id, { locationHint: 'weur' });
        const safeRead = ['GET', 'HEAD'].includes(request.method);
        let web = connect();
        let forwarded = false;

        for (let attempt = 1; ; attempt++) {
            try {
                const timings = await web.ready();
                forwarded = true;
                const forwardStartedAt = Date.now();
                let response = await web.fetch(request);

                if (assetCache && cacheableBuildAsset(response)) {
                    response = new Response(response.body, response);
                    response.headers.set('Cache-Control', 'public, max-age=31536000, immutable');
                    ctx.waitUntil(assetCache.put(request, response.clone()).catch(() => {}));
                }

                const wake = response.headers?.get(queueWakeHeader);

                const deadline = /^due:(\d{1,11})$/.exec(wake ?? '');

                if (wake === '1' || wake === 'after-stream' || deadline) {
                    const stream = wake === 'after-stream' && response.body ? new TransformStream() : null;
                    const finished = stream ? response.body.pipeTo(stream.writable).catch(() => {}) : Promise.resolve();
                    response = new Response(stream ? stream.readable : response.body, response);
                    response.headers.delete(queueWakeHeader);
                    ctx.waitUntil(finished.then(() => {
                        const queue = queueForVersion(env);

                        if (wake === '1') {
                            return queue.wake();
                        }

                        return queue.notifyAt(deadline ? Number(deadline[1]) * 1000 : Date.now());
                    }).catch(() => {
                        console.error('Farmwell queue wake-up failed');
                    }));
                }

                if (env.REHEARSAL_MODE === 'true' && env.STARTUP_TIMING_ENABLED === 'true' && timings) {
                    const measured = new Response(response.body, response);
                    measured.headers.set('Server-Timing', `http_ready;dur=${timings.http_ready_ms}, laravel_ready;dur=${timings.laravel_ready_ms}, forward;dur=${Date.now() - forwardStartedAt}`);
                    measured.headers.set('X-Farmwell-Cold-Start', timings.cold ? '1' : '0');
                    measured.headers.set('X-Farmwell-Deployment', env.CF_VERSION_METADATA.id);

                    return measured;
                }

                return response;
            } catch (error) {
                const transient = error?.retryable ||
                    /Container port connection closed unexpectedly|Container exited during startup|Farmwell container did not become ready/.test(error?.message ?? '');

                if (attempt === 2 || error?.overloaded || !transient || (forwarded && !safeRead)) {
                    console.error('Farmwell web request failed', {
                        stage: forwarded ? 'forward' : 'startup',
                        method: request.method,
                        attempt,
                    });

                    throw error;
                }

                await scheduler.wait(250);
                web = connect();
                forwarded = false;
            }
        }
    },
    async scheduled(event, env) {
        if (env.REHEARSAL_MODE === 'true' && !verificationActive(env)) {
            return;
        }

        await queueForVersion(env).tick(event.scheduledTime);
    },
};
