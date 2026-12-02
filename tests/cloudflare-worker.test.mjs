import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { readFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import vm from 'node:vm';

const source = (
    await readFile(new URL('../cloudflare-worker.js', import.meta.url), 'utf8')
)
    .replace("import { DurableObject } from 'cloudflare:workers';", '')
    .replaceAll('export class ', 'class ')
    .replace('export default {', 'const worker = {');

const FarmwellWeb = vm.runInNewContext(`${source}\nFarmwellWeb;`, {
    AbortSignal,
    URL,
    DurableObject: class {
        constructor(ctx, env) {
            this.ctx = ctx;
            this.env = env;
        }
    },
    scheduler: { wait: async () => {} },
});

const homepageWorker = vm.runInNewContext(
    (await readFile(new URL('../cloudflare-homepage.js', import.meta.url), 'utf8'))
        .replace("import homepage from './.wrangler/homepage/index.html';", '')
        .replace('export default {', 'const worker = {') + '\nworker;',
    {
        homepage: await readFile(
            new URL('../.wrangler/homepage/index.html', import.meta.url),
            'utf8',
        ),
        Response,
        URL,
    },
);

test('the public homepage serves farm information and account links without redirecting', async () => {
    const response = homepageWorker.fetch(
        new Request('https://farmwell.app/?utm_source=whatsapp'),
    );

    assert.equal(response.status, 200);
    assert.equal(response.headers.get('content-type'), 'text/html; charset=utf-8');
    const html = await response.text();
    assert.match(html, /Run your entire farm from stocking or planting/);
    assert.match(html, /href="https:\/\/app\.farmwell\.app\/login\/phone"/);
    assert.match(html, /href="https:\/\/app\.farmwell\.app\/register"/);
});

test('the public homepage accepts HEAD and rejects writes', () => {
    const head = homepageWorker.fetch(
        new Request('https://farmwell.app/', { method: 'HEAD' }),
    );
    const post = homepageWorker.fetch(
        new Request('https://farmwell.app/login/phone', { method: 'POST' }),
    );

    assert.equal(head.status, 200);
    assert.equal(head.body, null);
    assert.equal(post.status, 405);
    assert.equal(post.headers.get('allow'), 'GET, HEAD');
});

test('the recovery link serves the homepage and clears only its browser cache', async () => {
    const recovery = homepageWorker.fetch(
        new Request('https://farmwell.app/?refresh-homepage=1'),
    );
    const regular = homepageWorker.fetch(new Request('https://farmwell.app/'));

    assert.equal(recovery.status, 200);
    assert.equal(recovery.headers.get('clear-site-data'), '"cache"');
    assert.equal(recovery.headers.get('cache-control'), 'no-store');
    assert.match(await recovery.text(), /Run your entire farm from stocking or planting/);
    assert.equal(regular.headers.has('clear-site-data'), false);
});

test('www and HTTP homepage visits redirect to the HTTPS apex with their query', () => {
    for (const address of ['https://www.farmwell.app', 'http://farmwell.app']) {
        const response = homepageWorker.fetch(new Request(`${address}/?utm_source=share`));

        assert.equal(response.status, 302);
        assert.equal(response.headers.get('location'), 'https://farmwell.app/?utm_source=share');
    }
});

test('app links on either public hostname preserve the path and query', () => {
    for (const hostname of ['farmwell.app', 'www.farmwell.app']) {
        const response = homepageWorker.fetch(
            new Request(`https://${hostname}/login?method=email`),
        );

        assert.equal(response.status, 302);
        assert.equal(response.headers.get('location'), 'https://app.farmwell.app/login?method=email');
    }
});

function queueStorage() {
    const values = new Map();

    return {
        get: async (key) => Array.isArray(key) ? new Map(key.map((name) => [name, values.get(name)])) : values.get(key),
        put: async (key, value) => values.set(key, value),
        delete: async (key) => {
            for (const name of [key].flat()) {
                values.delete(name);
            }
        },
    };
}

function queueOutput(next = '0\n') {
    return { output: async () => ({ exitCode: 0, stdout: new TextEncoder().encode(next) }) };
}

async function startWeb(image, running = true, envOverrides = {}) {
    const events = [];
    const container = {
        images: { base: 'current-image' },
        running,
        inspect: async () => ({ image }),
        destroy: async () => {
            events.push('destroy');
            container.running = false;
        },
        start: ({ image: nextImage, instance, env }) => {
            events.push(`start:${nextImage}`);
            events.push(`instance:${instance}`);
            events.push(`database:${env.DB_URL}`);
            events.push(`mail:${env.MAIL_MAILER}:${env.CLOUDFLARE_ACCOUNT_ID}`);
            container.running = true;
        },
        setInactivityTimeout: async (ms) => {
            events.push(`inactivity:${ms}`);
        },
        monitor: () => new Promise(() => {}),
        getTcpPort: () => ({
            fetch: async () => ({ ok: true, status: 200 }),
        }),
    };
    const instance = new FarmwellWeb(
        { container, waitUntil() {} },
        {
            DB_URL: 'postgres://db-pooler.example/test',
            CLOUDFLARE_ACCOUNT_ID: 'test-account',
            ...envOverrides,
        },
    );

    await instance.startAndWait();

    return events;
}

test('a running web container is not destroyed while requests may be in flight', async () => {
    assert.deepEqual(await startWeb('previous-image'), ['inactivity:90000']);
});

test('web requests keep the current container image running', async () => {
    assert.deepEqual(await startWeb('current-image'), ['inactivity:90000']);
});

test('a stopped web container starts with the current image and staging configuration', async () => {
    assert.deepEqual(await startWeb('', false), [
        'start:current-image',
        'instance:basic',
        'database:postgres://db.example/test',
        'mail:cloudflare:test-account',
        'inactivity:90000',
    ]);
    assert.deepEqual(
        await startWeb('', false, {
            WEB_CONTAINER_INSTANCE: 'lite',
            WEB_INACTIVITY_TIMEOUT_MS: '60000',
        }),
        [
            'start:current-image',
            'instance:lite',
            'database:postgres://db.example/test',
            'mail:cloudflare:test-account',
            'inactivity:60000',
        ],
    );
});

test('deployments route web requests to separate containers', async () => {
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        AbortSignal,
        URL,
        DurableObject: class {},
    });
    const names = [];
    const env = {
        CF_VERSION_METADATA: { id: 'version-one' },
        FARMWELL_WEB: {
            idFromName(name) {
                names.push(name);

                return name;
            },
            get(_id, options) {
                assert.equal(options.locationHint, 'weur');

                return { ready: async () => {}, fetch: async () => 'ok' };
            },
        },
    };

    await worker.fetch({}, env);
    env.CF_VERSION_METADATA.id = 'version-two';
    await worker.fetch({}, env);

    assert.deepEqual(names, [
        'staging-web-version-one',
        'staging-web-version-two',
    ]);
});

test('public hashed build assets can be served from the edge without starting the application', async () => {
    const cached = new Map();
    const forwarded = [];
    const background = [];
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        URL,
        Response,
        DurableObject: class {},
        caches: { default: {
            match: async (request) => cached.get(request.url)?.clone(),
            put: async (request, response) => cached.set(request.url, response),
        } },
    });
    const env = {
        APP_URL: 'https://app.example.test',
        CF_VERSION_METADATA: { id: 'version' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async (request) => {
                    const path = new URL(request.url).pathname;
                    forwarded.push(path);

                    return path.endsWith('public-Abcd1234.js')
                        ? new Response('public script', { headers: { 'Content-Type': 'text/javascript' } })
                        : new Response('private page', {
                            headers: { 'Content-Type': 'text/html', 'Cache-Control': 'private, no-cache' },
                        });
                },
            }),
        },
    };
    const ctx = { waitUntil: (promise) => background.push(promise) };
    const files = ['public-Abcd1234.js', 'private-Abcd1234.js'];

    for (const file of files) {
        const request = new Request(`https://app.example.test/build/assets/${file}`);
        const first = await worker.fetch(request, env, ctx);
        await Promise.all(background);
        const second = await worker.fetch(request, env, ctx);
        assert.equal(second.headers.get('Cache-Control'), first.headers.get('Cache-Control'));
        assert.equal(await second.text(), file.startsWith('public') ? 'public script' : 'private page');
        await first.body.cancel();
    }

    assert.equal(cached.size, 1);
    assert.equal([...cached.values()][0].headers.get('Cache-Control'), 'public, max-age=31536000, immutable');
    assert.deepEqual(forwarded, ['/build/assets/public-Abcd1234.js', '/build/assets/private-Abcd1234.js', '/build/assets/private-Abcd1234.js']);
});

test('a warmed preview switches to enabled verification settings only within its window', async () => {
    let time = 1000;
    const instances = new Map();
    const settings = [];
    const { worker, Web } = vm.runInNewContext(
        `${source}\n({ worker, Web: FarmwellWeb });`,
        {
            AbortSignal,
            URL,
            Request,
            Response,
            Date: { now: () => time },
            DurableObject: class {
                constructor(ctx, env) {
                    this.ctx = ctx;
                    this.env = env;
                }
            },
        },
    );
    const env = {
        REHEARSAL_MODE: 'true',
        REHEARSAL_TOKEN: 'test-token',
        APP_URL: 'https://production-preview.farmwell.app',
        DB_URL: 'postgres://db.example/test',
        PRODUCTION_VERIFICATION_STARTED_AT: '2000',
        PRODUCTION_VERIFICATION_UNTIL: '3000',
        PHONE_LOGIN_ENABLED: 'true',
        KUDISMS_API_KEY: 'test-sms-key',
        CF_VERSION_METADATA: { id: 'same-deployment' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get(name) {
                if (!instances.has(name)) {
                    let configuration;
                    const container = {
                        running: false,
                        images: { base: 'image' },
                        start({ env: values }) {
                            this.running = true;
                            configuration = values;
                            settings.push(values);
                        },
                        setInactivityTimeout: async () => {},
                        monitor: () => new Promise(() => {}),
                        getTcpPort: () => ({
                            fetch: async () =>
                                Response.json({
                                    phone: configuration.PHONE_LOGIN_ENABLED,
                                    mail: configuration.MAIL_MAILER,
                                    sms: configuration.KUDISMS_API_KEY,
                                }),
                        }),
                    };
                    instances.set(
                        name,
                        new Web({ container, waitUntil() {} }, env),
                    );
                }

                return instances.get(name);
            },
        },
    };
    const read = async () =>
        (
            await worker.fetch(
                new Request(env.APP_URL + '/login/phone', {
                    headers: { 'x-farmwell-rehearsal': 'test-token' },
                }),
                env,
            )
        ).json();
    const disabled = { phone: 'false', mail: 'array', sms: '' };
    assert.deepEqual(await read(), disabled);
    time = 2000;
    const enabled = { phone: 'true', mail: 'cloudflare', sms: 'test-sms-key' };
    assert.deepEqual(await read(), enabled);
    assert.deepEqual(await read(), enabled);
    time = 3000;
    assert.deepEqual(await read(), disabled);
    assert.equal(settings.length, 2);
});

test('retries a safe request once when the container connection closes', async () => {
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        AbortSignal,
        Error,
        URL,
        DurableObject: class {},
        scheduler: { wait: async () => {} },
    });
    let attempts = 0;
    const env = {
        CF_VERSION_METADATA: { id: 'version-one' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async () => {
                    attempts++;

                    if (attempts === 1) {
                        throw new Error(
                            'Container port connection closed unexpectedly.',
                        );
                    }

                    return 'ok';
                },
            }),
        },
    };

    assert.equal(await worker.fetch({ method: 'GET' }, env), 'ok');
    assert.equal(attempts, 2);
});

test('does not retry mutations when the container connection closes', async () => {
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        AbortSignal,
        Error,
        URL,
        DurableObject: class {},
        scheduler: { wait: async () => {} },
    });
    let attempts = 0;
    const env = {
        CF_VERSION_METADATA: { id: 'version-one' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async () => {
                    attempts++;

                    throw new Error(
                        'Container port connection closed unexpectedly.',
                    );
                },
            }),
        },
    };

    await assert.rejects(
        worker.fetch({ method: 'POST' }, env),
        /connection closed/,
    );
    assert.equal(attempts, 1);
});

test('a cold POST retries readiness on a fresh stub before forwarding its body once', async () => {
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        DurableObject: class {},
        scheduler: { wait: async () => {} },
    });
    let connections = 0;
    let submissions = 0;
    const env = {
        CF_VERSION_METADATA: { id: 'cold' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get() {
                connections++;
                const cold = connections === 1;

                return {
                    async ready() {
                        if (cold) {
                            throw Object.assign(
                                new Error('placement temporarily unavailable'),
                                { retryable: true },
                            );
                        }
                    },
                    async fetch(request) {
                        submissions++;

                        return request.text();
                    },
                };
            },
        },
    };
    const request = new Request('https://staging.example/', {
        method: 'POST',
        body: 'synthetic draft',
    });

    assert.equal(await worker.fetch(request, env), 'synthetic draft');
    assert.equal(connections, 2);
    assert.equal(submissions, 1);
});

test('each deployed version processes reports with its own queue container', async () => {
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        DurableObject: class {},
    });
    const runs = [];
    const env = {
        CF_VERSION_METADATA: { id: 'first' },
        FARMWELL_QUEUE: {
            getByName(name, options) {
                assert.equal(options.locationHint, 'weur');

                return { tick: async () => runs.push(name) };
            },
        },
    };

    await worker.scheduled({}, env);
    env.CF_VERSION_METADATA.id = 'second';
    await worker.scheduled({}, env);

    assert.deepEqual(runs, ['staging-queue-first', 'staging-queue-second']);
});

test('only an internal queue signal schedules work and is removed before serving the response', async () => {
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        DurableObject: class {},
        URL,
        Response,
    });
    const wakeups = [];
    const work = [];
    let readingQueue = false;
    const env = {
        CF_VERSION_METADATA: { id: 'release' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async () =>
                    new Response(null, {
                        status: 303,
                        headers: readingQueue
                            ? { 'X-Farmwell-Wake-Queue': '1' }
                            : {},
                    }),
            }),
        },
        FARMWELL_QUEUE: {
            getByName: (name) => ({ wake: async () => wakeups.push(name) }),
        },
    };
    const ctx = { waitUntil: (promise) => work.push(promise) };
    const request = new Request('https://staging.example/', {
        headers: { 'X-Farmwell-Wake-Queue': '1' },
    });

    await worker.fetch(request, env, ctx);
    assert.deepEqual(wakeups, []);

    readingQueue = true;
    const response = await worker.fetch(request, env, ctx);
    await Promise.all(work);
    assert.equal(response.status, 303);
    assert.equal(response.headers.has('X-Farmwell-Wake-Queue'), false);
    assert.deepEqual(wakeups, ['staging-queue-release']);
});

test('a response deadline updates the queue hint without launching a worker for a future task', async () => {
    const worker = vm.runInNewContext(source + '\nworker;', { DurableObject: class {}, URL, Response });
    const Queue = vm.runInNewContext(source + '\nFarmwellQueue;', { DurableObject: class {}, URL, TextDecoder });
    const queue = new Queue();
    const time = Date.UTC(2026, 10, 30, 9);
    let starts = 0;
    queue.env = { DB_URL: 'postgres://db.example/test', QUEUE_HOUSEKEEPING_UTC_HOURS: '' };
    queue.ctx = {
        storage: queueStorage(),
        container: {
            images: { base: 'image' },
            start: () => {
                starts++;
            },
            exec: async () => queueOutput(),
            destroy: async () => {},
        },
    };
    await queue.tick(time);
    const deadline = time + 180000;
    const env = {
        CF_VERSION_METADATA: { id: 'release' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async () => new Response(null, { headers: { 'X-Farmwell-Wake-Queue': 'due:' + deadline / 1000 } }),
            }),
        },
        FARMWELL_QUEUE: { getByName: () => queue },
    };
    const work = [];
    const response = await worker.fetch(new Request('https://staging.example/tasks'), env, { waitUntil: (promise) => work.push(promise) });
    await Promise.all(work);
    assert.equal(response.headers.has('X-Farmwell-Wake-Queue'), false);
    await queue.notifyAt(deadline + 60000);
    await queue.tick(deadline - 60000);
    assert.equal(starts, 1);
    await queue.tick(deadline);
    await queue.tick(deadline + 60000);
    assert.equal(starts, 2);
});

test('a failed scheduled daily drain is retried with its due hour on the next cron tick', async () => {
    const Queue = vm.runInNewContext(source + '\nFarmwellQueue;', { URL, TextDecoder, DurableObject: class {} });
    const queue = new Queue();
    queue.env = { DB_URL: 'postgres://db.example/test', QUEUE_HOUSEKEEPING_UTC_HOURS: '2,7,19' };
    const argumentsSeen = [];
    const digest = Date.UTC(2026, 10, 30, 7);
    queue.ctx = {
        storage: queueStorage(),
        container: {
            images: { base: 'image' },
            start: () => {},
            exec: async (command) => {
                argumentsSeen.push(command.at(-1));

                if (argumentsSeen.length === 1) {
                    throw new Error('Startup failed');
                }

                return queueOutput();
            },
            destroy: async () => {},
        },
    };
    await assert.rejects(queue.tick(digest), /Startup failed/);
    await queue.tick(digest + 60000);
    await queue.tick(digest + 120000);
    assert.deepEqual(argumentsSeen, ['7', '7']);
});

test('queue wake-ups share an alarm and keep the worker alive for short Laravel retries', async () => {
    const Queue = vm.runInNewContext(`${source}\nFarmwellQueue;`, {
        URL,
        TextDecoder,
        DurableObject: class {
            constructor(ctx, env) {
                this.ctx = ctx;
                this.env = env;
            }
        },
    });
    const alarms = [];
    const runs = [];
    const queue = new Queue(
        {
            storage: {
                ...queueStorage(),
                getAlarm: async () => alarms[0] ?? null,
                setAlarm: async (time) => alarms.push(time),
            },
            container: {
                images: { base: 'test-image' },
                start: () => {},
                exec: async (command) => {
                    runs.push(command);

                    return queueOutput();
                },
                destroy: async () => {},
            },
        },
        { DB_URL: 'postgres://db.example/test' },
    );

    await queue.wake();
    await queue.wake();
    assert.equal(alarms.length, 1);
    await queue.alarm();
    await queue.run();
    assert.equal(runs.length, 2);
    assert.ok(runs[0].includes('--stop-when-empty-for=35'));
    assert.ok(runs[1].includes('--stop-when-empty'));
});

test('idle ticks skip the container, while a deadline, a release bootstrap and housekeeping wake it', async () => {
    const Queue = vm.runInNewContext(source + '\nFarmwellQueue;', { URL, TextDecoder, DurableObject: class {} });
    const midnight = Date.UTC(2026, 10, 30);

    for (const [hours, expected] of [
        ['', [0, 13 * 60]],
        ['2,7,19', [0, 2 * 60, 7 * 60, 13 * 60, 19 * 60]],
    ]) {
        const queue = new Queue();
        queue.env = { DB_URL: 'postgres://db.example/test', QUEUE_HOUSEKEEPING_UTC_HOURS: hours };
        const starts = [];
        let minute = 0;
        let deadline = (midnight + 13 * 3600000) / 1000;
        queue.ctx = {
            storage: queueStorage(),
            container: {
                images: { base: 'image' },
                start: () => starts.push(minute),
                exec: async () => queueOutput(String(deadline)),
                destroy: async () => {},
            },
        };

        for (; minute < 1440; minute++) {
            if (minute === 13 * 60) {
                deadline = 0;
            }

            await queue.tick(midnight + minute * 60000);
        }

        assert.deepEqual(starts, expected);
    }
});

test('a write committed during the drain schedules a fresh deadline lookup after that drain', async () => {
    const Queue = vm.runInNewContext(source + '\nFarmwellQueue;', { URL, TextDecoder, DurableObject: class {} });
    const queue = new Queue();
    queue.env = { DB_URL: 'postgres://db.example/test' };
    let finishFirst, startedFirst;
    const started = new Promise((resolve) => {
        startedFirst = resolve;
    });
    let scans = 0, alarm = null;
    queue.ctx = {
        storage: {
            ...queueStorage(),
            getAlarm: async () => alarm,
            setAlarm: async (at) => {
                alarm = at;
            },
        },
        container: {
            images: { base: 'image' },
            start: () => {},
            exec: async () => {
                if (++scans === 1) {
                    startedFirst();
                    await new Promise((resolve) => {
                        finishFirst = resolve;
                    });

                    return queueOutput();
                }

                return queueOutput('1234567890');
            },
            destroy: async () => {},
        },
    };
    const first = queue.run();
    await started;
    await queue.wake();
    assert.ok(alarm > 0);
    const followup = queue.alarm();
    finishFirst();
    await Promise.all([first, followup]);
    assert.equal(scans, 2);
    assert.equal(await queue.ctx.storage.get('nextQueueWake'), 1234567890000);
});

test('assistant approval streams wake the queue after their final response bytes', async () => {
    const worker = vm.runInNewContext(source + '\nworker;', { DurableObject: class {}, URL, Response, TransformStream });
    const upstream = new TransformStream();
    const writer = upstream.writable.getWriter();
    let wakes = 0;
    const env = {
        CF_VERSION_METADATA: { id: 'stream' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async () => new Response(upstream.readable, { headers: { 'X-Farmwell-Wake-Queue': 'after-stream' } }),
            }),
        },
        FARMWELL_QUEUE: { getByName: () => ({ notifyAt: async () => {
            wakes++;
        } }) },
    };
    const work = [];
    const response = await worker.fetch(new Request('https://staging.example/test'), env, { waitUntil: (promise) => work.push(promise) });
    assert.equal(response.headers.has('X-Farmwell-Wake-Queue'), false);
    const body = response.text();
    await writer.write(new TextEncoder().encode('data: saved\n\n'));
    assert.equal(wakes, 0);
    await writer.close();
    assert.equal(await body, 'data: saved\n\n');
    await Promise.all(work);
    assert.equal(wakes, 1);
});

test('queue container retries exit code one once and surfaces a second failure', async () => {
    const delays = [];
    const Queue = vm.runInNewContext(source + '\nFarmwellQueue;', {
        URL,
        TextDecoder,
        DurableObject: class {},
        scheduler: { wait: async (milliseconds) => delays.push(milliseconds) },
    });
    const exit = Object.assign(new Error('Container exited'), { exitCode: 1 });
    const starts = [];
    let errors = [exit];
    const queue = new Queue();
    queue.env = { DB_URL: 'postgres://staging.example/test' };
    queue.ctx = {
        storage: queueStorage(),
        container: {
            images: { base: 'test-image' },
            running: false,
            start: () => {},
            destroy: async () => {},
            exec: async (command) => {
                starts.push(command);
                const error = errors.shift();

                if (error) {
                    throw error;
                }

                return queueOutput();
            },
        },
    };

    await queue.run(true);
    assert.equal(starts.length, 2);
    assert.deepEqual(delays, [500]);
    assert.ok(
        starts.every((entrypoint) =>
            entrypoint.includes('--stop-when-empty-for=35'),
        ),
    );

    errors = [exit, exit, exit];
    await assert.rejects(queue.run(), (error) => error === exit);
    assert.equal(starts.length, 4);
    assert.equal(errors.length, 1);

    errors = [
        Object.assign(new Error('Overloaded'), {
            overloaded: true,
            retryable: true,
        }),
    ];
    await assert.rejects(queue.run(), /Overloaded/);
    assert.equal(starts.length, 5);
});

test('failed-job probe uses the private PostgreSQL connection and returns only a successful ID', async () => {
    const Queue = vm.runInNewContext(source + '\nFarmwellQueue;', {
        URL,
        TextDecoder,
        DurableObject: class {},
    });
    const connection =
        'postgresql://readonly@region.pooler.supabase.com/postgres?sslmode=verify-full';
    const queue = new Queue();
    let exitCode = 0;
    let stdout = '9223372036854775807\n';
    let started = false;
    let destroyed = 0;
    queue.env = { DB_URL: connection };
    queue.ctx = {
        container: {
            images: { base: 'test-image' },
            get running() {
                return started;
            },
            start: (options) => {
                assert.equal(options.image, 'test-image');
                assert.equal(options.enableInternet, true);
                started = true;
            },
            destroy: async () => {
                destroyed++;
                started = false;
            },
            exec: async (command, options) => {
                assert.equal(started, true);
                assert.ok(command.includes('ops:failed-job-watermark'));
                assert.equal(options.env.DB_URL, connection);
                assert.equal(options.stderr, 'ignore');

                return {
                    output: async () => ({
                        exitCode,
                        stdout: new TextEncoder().encode(stdout),
                    }),
                };
            },
        },
    };

    assert.equal(await queue.failedJobWatermark(), '9223372036854775807');
    assert.equal(started, false);
    assert.equal(destroyed, 1);
    exitCode = 1;
    await assert.rejects(
        queue.failedJobWatermark(),
        /^Error: Failed-job watermark unavailable$/,
    );
    assert.equal(started, false);
    assert.equal(destroyed, 2);
    exitCode = 0;
    stdout = 'unexpected output';
    await assert.rejects(
        queue.failedJobWatermark(),
        /^Error: Failed-job watermark unavailable$/,
    );
    assert.equal(destroyed, 3);
});

test('only the web container receives phone verification settings and credentials', async () => {
    const webStarts = [];
    const phoneBindings = {
        PHONE_LOGIN_ENABLED: 'true',
        PHONE_PILOT_SMS_DAILY_LIMIT: '10',
        INFOBIP_API_KEY: 'example-key',
        PHONE_PILOT_NIGERIA_OTP_PROVIDER: 'kudisms',
        KUDISMS_API_KEY: 'test-token',
        KUDISMS_SENDER_ID: 'Farmwell',
        KUDISMS_OTP_APP_CODE: 'test-app',
        KUDISMS_OTP_TEMPLATE_CODE: 'test-template',
    };
    const env = { DB_URL: 'postgres://staging.example/test', ...phoneBindings };
    const container = {
        images: { base: 'test' },
        running: false,
        start: ({ env }) => webStarts.push(env),
        setInactivityTimeout: async () => {},
        monitor: () => new Promise(() => {}),
        getTcpPort: () => ({ fetch: async () => ({ ok: true }) }),
    };
    await new FarmwellWeb({ container, waitUntil() {} }, env).startAndWait();
    const sharedEnvironment = vm.runInNewContext(
        source + '\ncontainerEnvironment;',
        { DurableObject: class {}, URL },
    );

    for (const [key, value] of Object.entries(phoneBindings)) {
        assert.equal(webStarts[0][key], value);
        assert.equal(sharedEnvironment(env)[key], undefined);
    }

    await new FarmwellWeb(
        { container, waitUntil() {} },
        { ...env, REHEARSAL_MODE: 'true' },
    ).startAndWait();
    assert.equal(webStarts[1].PHONE_LOGIN_ENABLED, 'false');
    assert.equal(webStarts[1].INFOBIP_API_KEY, '');
    assert.equal(webStarts[1].KUDISMS_API_KEY, '');

    await new FarmwellWeb(
        { container, waitUntil() {} },
        {
            ...env,
            REHEARSAL_MODE: 'true',
            APP_URL: 'https://production-preview.farmwell.app',
            PRODUCTION_VERIFICATION_STARTED_AT: String(Date.now() - 1000),
            PRODUCTION_VERIFICATION_UNTIL: String(Date.now() + 60000),
        },
    ).startAndWait();
    assert.equal(
        webStarts[2].PHONE_LOGIN_ENABLED,
        phoneBindings.PHONE_LOGIN_ENABLED,
    );
    assert.equal(webStarts[2].KUDISMS_API_KEY, phoneBindings.KUDISMS_API_KEY);
    assert.equal(webStarts[2].INFOBIP_API_KEY, '');
});

test('the pilot hostname only forwards SMS, assets and farm paths', async () => {
    const worker = vm.runInNewContext(source + '\nworker;', {
        DurableObject: class {},
        URL,
        Response,
    });
    const env = {
        APP_URL: 'https://staging.example',
        PHONE_PILOT_HOST: 'pilot.example',
        CF_VERSION_METADATA: { id: 'test' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async () => new Response('forwarded'),
            }),
        },
    };

    for (const path of [
        '/login/phone',
        '/login/phone/code',
        '/login/phone/verify',
        '/manifest.webmanifest',
        '/sw.js',
        '/offline.html',
        '/farmwell-192.png',
        '/farmwell-512.png',
        '/build/assets/login-A123.js',
        '/my-team/onboarding',
        '/my-team/field-diary',
        '/my-team/inventory',
        '/my-team/health',
    ]) {
        assert.equal(
            await (
                await worker.fetch(
                    new Request('https://pilot.example' + path),
                    env,
                )
            ).text(),
            'forwarded',
        );
    }

    for (const path of [
        '/register',
        '/forgot-password',
        '/server-status',
        '/up',
        '/index.php/register',
        '/farmwell-128.png',
        '/build/assets/other/file.php',
    ]) {
        assert.equal(
            (
                await worker.fetch(
                    new Request('https://pilot.example' + path),
                    env,
                )
            ).status,
            404,
        );
    }

    assert.equal(
        (
            await worker.fetch(
                new Request('https://other.example/login/phone'),
                env,
            )
        ).status,
        404,
    );
    assert.equal(
        await (
            await worker.fetch(
                new Request('https://staging.example/register'),
                env,
            )
        ).text(),
        'forwarded',
    );
});

test('the queue container runs scheduled tasks before draining queued jobs', async () => {
    const Queue = vm.runInNewContext(`${source}\nFarmwellQueue;`, {
        URL,
        TextDecoder,
        DurableObject: class {},
    });
    const started = [];
    const queue = new Queue();
    queue.ctx = {
        storage: queueStorage(),
        container: {
            images: { base: 'farmwell:test' },
            running: false,
            start: () => {},
            destroy: async () => {},
            exec: async (command) => {
                started.push(command);

                return queueOutput();
            },
        },
    };
    queue.env = {
        DB_URL: 'postgresql://ep-staging.us-east-1.aws.neon.tech/staging',
    };

    await queue.run();

    assert.equal(started.length, 1);
    assert.equal(started[0][0], 'sh');
    assert.equal(started[0][1], '-c');
    assert.match(started[0][2], /schedule:run.*\n.*queue:work.*\n.*ops:next-queue-wake/);
});

test('production rehearsal denies public access and mutations and strips its private credential', async () => {
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        URL,
        Request,
        Response,
        DurableObject: class {},
    });
    let forwarded = 0;
    const env = {
        REHEARSAL_MODE: 'true',
        REHEARSAL_TOKEN: 'private-test-token',
        CF_VERSION_METADATA: { id: 'rehearsal' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async (request) => {
                    assert.equal(
                        request.headers.has('x-farmwell-rehearsal'),
                        false,
                    );
                    forwarded++;

                    return new Response('private app');
                },
            }),
        },
    };

    for (const request of [
        new Request('https://preview.test/login'),
        new Request('https://preview.test/login', {
            headers: { 'x-farmwell-rehearsal': 'wrong' },
        }),
        new Request('https://preview.test/login', {
            method: 'POST',
            headers: { 'x-farmwell-rehearsal': 'private-test-token' },
        }),
    ]) {
        assert.equal((await worker.fetch(request, env)).status, 403);
    }

    assert.equal(forwarded, 0);
    assert.equal(
        (
            await worker.fetch(
                new Request('https://preview.test/login', {
                    headers: { 'x-farmwell-rehearsal': 'private-test-token' },
                }),
                env,
            )
        ).status,
        200,
    );
    assert.equal(forwarded, 1);
    assert.equal(
        (
            await worker.fetch(new Request('https://preview.test/login'), {
                REHEARSAL_MODE: 'true',
            })
        ).status,
        403,
    );
    await worker.scheduled({}, { REHEARSAL_MODE: 'true' });
});

test('rehearsal containers suppress mail and AI credentials without changing staging cookies', () => {
    const environment = vm.runInNewContext(`${source}\ncontainerEnvironment;`, {
        URL,
        DurableObject: class {},
    });
    const settings = {
        DB_URL: 'postgres://db.example/test',
        OPENAI_API_KEY: 'do-not-use',
        CLOUDFLARE_KEY: 'do-not-use',
    };
    assert.equal('SESSION_COOKIE' in environment(settings), false);
    const result = environment({
        ...settings,
        REHEARSAL_MODE: 'true',
        SESSION_COOKIE: 'production-cookie',
        MAIL_FROM_ADDRESS: 'noreply@mail.example.test',
    });
    assert.equal(result.MAIL_MAILER, 'array');
    assert.equal(result.OPENAI_API_KEY, '');
    assert.equal(result.CLOUDFLARE_KEY, '');
    assert.equal(result.SESSION_COOKIE, 'production-cookie');
    assert.equal(result.MAIL_FROM_ADDRESS, 'noreply@mail.example.test');
});

test('cold readiness measures static Apache readiness before Laravel and coalesces callers', async () => {
    let clock = 0;
    const calls = [];
    const logs = [];
    const Web = vm.runInNewContext(`${source}\nFarmwellWeb;`, {
        AbortSignal,
        URL,
        Date: { now: () => clock },
        console: { info: (_label, value) => logs.push(value) },
        DurableObject: class {
            constructor(ctx, env) {
                this.ctx = ctx;
                this.env = env;
            }
        },
        scheduler: {
            wait: async () => {
                clock += 200;
            },
        },
    });
    const container = {
        running: false,
        images: { base: 'image' },
        start() {
            this.running = true;
        },
        setInactivityTimeout: async () => {},
        monitor: () => new Promise(() => {}),
        getTcpPort: () => ({
            fetch: async (url) => {
                calls.push(url);
                clock += url.endsWith('favicon.svg') ? 800 : 120;

                return new Response('ready');
            },
        }),
    };
    const web = new Web(
        { container, waitUntil() {} },
        {
            DB_URL: 'postgres://db.example/test',
            STARTUP_TIMING_ENABLED: 'true',
        },
    );
    const [first, second] = await Promise.all([web.ready(), web.ready()]);
    assert.deepEqual(JSON.parse(JSON.stringify(first)), {
        cold: true,
        http_ready_ms: 800,
        laravel_ready_ms: 120,
    });
    assert.equal(first, second);
    assert.deepEqual(calls, [
        'http://container/favicon.svg',
        'http://container/up',
    ]);
    assert.equal(logs.length, 1);
    const warm = await web.ready();
    assert.equal(warm.cold, false);
    assert.equal(warm.http_ready_ms, 0);
    assert.equal(warm.laravel_ready_ms, 0);
    assert.equal(calls.length, 2);

    container.running = false;
    await web.ready();
    assert.deepEqual(calls.slice(2), ['http://container/favicon.svg', 'http://container/up']);
});

test('Apache readiness alone cannot pass a failed Laravel health check', async () => {
    let attempts = 0;
    const container = {
        running: false,
        images: { base: 'image' },
        start() {},
        setInactivityTimeout: async () => {},
        monitor: () => new Promise(() => {}),
        getTcpPort: () => ({
            fetch: async (url) => {
                attempts++;

                return new Response('', {
                    status: url.endsWith('favicon.svg') ? 200 : 503,
                });
            },
        }),
    };
    const web = new FarmwellWeb(
        { container, waitUntil() {} },
        { DB_URL: 'postgres://db.example/test' },
    );
    await assert.rejects(web.ready(), /last status: 503/);
    assert.equal(attempts, 100);
});

test('startup timings and deployment identity are only exposed to authenticated rehearsal reads', async () => {
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        URL,
        Request,
        Response,
        DurableObject: class {},
    });
    const env = {
        REHEARSAL_MODE: 'true',
        REHEARSAL_TOKEN: 'test-token',
        STARTUP_TIMING_ENABLED: 'true',
        CF_VERSION_METADATA: { id: 'measured-deployment' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => ({
                    cold: true,
                    http_ready_ms: 800,
                    laravel_ready_ms: 120,
                }),
                fetch: async () => new Response('Farmwell'),
            }),
        },
    };
    const blocked = await worker.fetch(
        new Request('https://preview.test/up'),
        env,
    );
    assert.equal(blocked.status, 403);
    assert.equal(blocked.headers.has('Server-Timing'), false);
    const response = await worker.fetch(
        new Request('https://preview.test/up', {
            headers: { 'x-farmwell-rehearsal': 'test-token' },
        }),
        env,
    );
    assert.match(
        response.headers.get('Server-Timing'),
        /http_ready;dur=800, laravel_ready;dur=120/,
    );
    assert.equal(response.headers.get('X-Farmwell-Cold-Start'), '1');
    assert.equal(
        response.headers.get('X-Farmwell-Deployment'),
        'measured-deployment',
    );
    const ordinary = await worker.fetch(
        new Request('https://preview.test/up'),
        { ...env, REHEARSAL_MODE: 'false' },
    );
    assert.equal(ordinary.headers.has('Server-Timing'), false);
});

test('production verification stays private, restricts SMS recipients and expires automatically', async () => {
    const now = Date.now();
    let time = now;
    let forwarded = 0;
    let runs = 0;
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        URL,
        Request,
        Response,
        Date: { now: () => time },
        DurableObject: class {},
    });
    const env = {
        REHEARSAL_MODE: 'true',
        REHEARSAL_TOKEN: 'private-token',
        APP_URL: 'https://production-preview.farmwell.app',
        PRODUCTION_VERIFICATION_STARTED_AT: String(now),
        PRODUCTION_VERIFICATION_UNTIL: String(now + 60000),
        PHONE_OTP_ALLOWED_NUMBER: '+2348000000000',
        CF_VERSION_METADATA: { id: 'verification' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async (request) => {
                    assert.equal(
                        request.headers.has('x-farmwell-rehearsal'),
                        false,
                    );
                    forwarded++;

                    return new Response('Farmwell');
                },
            }),
        },
        FARMWELL_QUEUE: { getByName: () => ({ tick: async () => runs++ }) },
    };
    const request = (
        path = '/login/phone/code',
        phone = env.PHONE_OTP_ALLOWED_NUMBER,
        token = 'private-token',
    ) =>
        new Request(env.APP_URL + path, {
            method: 'POST',
            headers: {
                'x-farmwell-rehearsal': token,
                'content-type': 'application/json',
            },
            body: JSON.stringify({ phone }),
        });
    assert.equal(
        (await worker.fetch(request(undefined, undefined, 'wrong'), env))
            .status,
        403,
    );
    assert.equal(
        (await worker.fetch(request(undefined, '+2348111111111'), env)).status,
        403,
    );
    assert.equal(
        (
            await worker.fetch(
                request('/login/phone/%63ode/', '+2348111111111'),
                env,
            )
        ).status,
        403,
    );
    assert.equal(
        (
            await worker.fetch(request(), {
                ...env,
                PHONE_OTP_ALLOWED_NUMBER: '',
            })
        ).status,
        403,
    );
    assert.equal(forwarded, 0);
    assert.equal((await worker.fetch(request(), env)).status, 200);
    assert.equal(
        (
            await worker.fetch(
                new Request(env.APP_URL + '/login/phone/code', {
                    method: 'POST',
                    headers: { 'x-farmwell-rehearsal': 'private-token' },
                    body: new URLSearchParams({
                        phone: env.PHONE_OTP_ALLOWED_NUMBER,
                    }),
                }),
                env,
            )
        ).status,
        200,
    );
    await assert.rejects(
        worker.fetch(request('/__verification/error'), env),
        /Controlled production verification/,
    );
    await worker.scheduled({}, env);
    assert.equal(runs, 1);

    for (const settings of [
        { ...env, PRODUCTION_VERIFICATION_UNTIL: String(now + 7200001) },
        { ...env, PRODUCTION_VERIFICATION_STARTED_AT: String(now + 1) },
        { ...env, PRODUCTION_VERIFICATION_UNTIL: 'invalid' },
        { ...env, APP_URL: 'https://staging.farmwell.app' },
    ]) {
        assert.equal((await worker.fetch(request(), settings)).status, 403);
        await worker.scheduled({}, settings);
    }

    time = now + 60000;
    assert.equal((await worker.fetch(request(), env)).status, 403);
    assert.equal(
        (
            await worker.fetch(
                new Request(env.APP_URL + '/__verification/error', {
                    headers: { 'x-farmwell-rehearsal': 'private-token' },
                }),
                env,
            )
        ).status,
        404,
    );
    await worker.scheduled({}, env);
    assert.equal(runs, 1);
    assert.equal(forwarded, 2);
});

test('verification enables mail only during its bounded window and keeps AI disabled', () => {
    const now = Date.now();
    let time = now;
    const environment = vm.runInNewContext(`${source}\ncontainerEnvironment;`, {
        URL,
        Date: { now: () => time },
        DurableObject: class {},
    });
    const env = {
        DB_URL: 'postgres://db.example/test',
        APP_URL: 'https://production-preview.farmwell.app',
        REHEARSAL_MODE: 'true',
        PRODUCTION_VERIFICATION_STARTED_AT: String(now),
        PRODUCTION_VERIFICATION_UNTIL: String(now + 60000),
        CLOUDFLARE_KEY: 'test-key',
        OPENAI_API_KEY: 'never-use',
    };
    assert.equal(environment(env).MAIL_MAILER, 'cloudflare');
    assert.equal(environment(env).CLOUDFLARE_KEY, 'test-key');
    assert.equal(environment(env).OPENAI_API_KEY, '');
    time += 60000;
    assert.equal(environment(env).MAIL_MAILER, 'array');
    assert.equal(environment(env).CLOUDFLARE_KEY, '');
});

test('cutover freezes only the selected farm and never replays writes on the destination', async () => {
    let forwarded = 0;
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        URL,
        Request,
        Response,
        DurableObject: class {},
    });
    const env = {
        FROZEN_TEAM_SLUG: 'moved-farm',
        FROZEN_TEAM_ID: '4',
        CF_VERSION_METADATA: { id: 'cutover' },
        FARMWELL_WEB: {
            idFromName: (name) => name,
            get: () => ({
                ready: async () => {},
                fetch: async () => {
                    forwarded++;

                    return new Response('Unchanged farm');
                },
            }),
        },
    };

    for (const path of [
        '/moved-farm/field-diary',
        '/moved-farm/farm-activities',
        '/%6doved-farm//finance',
        '/settings/teams/4',
        '/settings/teams/moved-farm/members/13',
    ]) {
        for (const method of ['GET', 'POST', 'PATCH', 'DELETE']) {
            assert.equal(
                (
                    await worker.fetch(
                        new Request('https://staging.test' + path, { method }),
                        env,
                    )
                ).status,
                503,
            );
        }
    }

    assert.equal(forwarded, 0);
    assert.equal(
        (
            await worker.fetch(
                new Request('https://staging.test/other-farm/dashboard'),
                env,
            )
        ).status,
        200,
    );
    assert.equal(
        (
            await worker.fetch(
                new Request('https://staging.test/moved-farm-2/dashboard'),
                env,
            )
        ).status,
        200,
    );
    env.MOVED_TEAM_ORIGIN = 'https://production.test';
    const moved = await worker.fetch(
        new Request('https://staging.test/moved-farm/field-diary?page=2'),
        env,
    );
    assert.equal(moved.status, 302);
    assert.equal(
        moved.headers.get('location'),
        'https://production.test/moved-farm/field-diary?page=2',
    );
    assert.equal(moved.headers.get('cache-control'), 'no-store');
    const inertia = await worker.fetch(
        new Request('https://staging.test/moved-farm/field-diary', {
            headers: { 'x-inertia': 'true' },
        }),
        env,
    );
    assert.equal(inertia.status, 409);
    assert.equal(
        inertia.headers.get('x-inertia-location'),
        'https://production.test/moved-farm/field-diary',
    );
    assert.equal(
        (
            await worker.fetch(
                new Request('https://staging.test/moved-farm/farm-activities', {
                    method: 'POST',
                }),
                env,
            )
        ).status,
        409,
    );
    assert.equal(forwarded, 2);
});

test('the old pilot address forwards reads to production without replaying submissions', async () => {
    const worker = vm.runInNewContext(`${source}\nworker;`, {
        URL,
        Request,
        Response,
        DurableObject: class {},
    });
    const env = { REDIRECT_HOST: 'pilot.test', APP_URL: 'https://app.test' };
    const result = await worker.fetch(
        new Request('https://pilot.test/farm/field-diary?page=2'),
        env,
    );
    assert.equal(result.status, 302);
    assert.equal(
        result.headers.get('location'),
        'https://app.test/farm/field-diary?page=2',
    );
    const inertia = await worker.fetch(
        new Request('https://pilot.test/farm/dashboard', {
            headers: { 'x-inertia': 'true' },
        }),
        env,
    );
    assert.equal(inertia.status, 409);
    assert.equal(
        inertia.headers.get('x-inertia-location'),
        'https://app.test/farm/dashboard',
    );
    const post = await worker.fetch(
        new Request('https://pilot.test/login/phone/code', { method: 'POST' }),
        env,
    );
    assert.equal(post.status, 409);
    assert.equal(post.headers.has('location'), false);
});

test('FarmwellWeb requests internal diagnostics, logs 500 details, and strips X-Farmwell-Error', async () => {
    const logged = [];
    const Web = vm.runInNewContext(`${source}\nFarmwellWeb;`, {
        AbortSignal,
        Headers,
        Request,
        Response,
        URL,
        console: {
            error: (...args) => logged.push(args),
        },
        DurableObject: class {
            constructor(ctx, env) {
                this.ctx = ctx;
                this.env = env;
            }
        },
        scheduler: { wait: async () => {} },
    });

    let seenHeader;
    const container = {
        getTcpPort: () => ({
            fetch: async (request) => {
                seenHeader = request.headers.get(
                    'X-Farmwell-Internal-Diagnostics',
                );

                return new Response('Server Error', {
                    status: 500,
                    headers: {
                        'X-Farmwell-Error':
                            'RuntimeException at Test.php:10: Boom',
                    },
                });
            },
        }),
    };
    const instance = new Web({ container, waitUntil() {} }, {});
    const response = await instance.fetch(
        new Request('https://app.farmwell.app/mdsxclusive-farms/dashboard'),
    );

    assert.equal(seenHeader, '1');
    assert.equal(response.status, 500);
    assert.equal(response.headers.has('x-farmwell-error'), false);
    assert.equal(logged.length, 1);
    assert.equal(logged[0][0], 'Farmwell container 500');
    assert.deepEqual(
        { ...logged[0][1] },
        {
            status: 500,
            path: '/mdsxclusive-farms/dashboard',
            error: 'RuntimeException at Test.php:10: Boom',
        },
    );
});

test('web and queue containers run isolated migrations at startup unless rehearsal mode is active', async () => {
    const { FarmwellWeb: WebClass, FarmwellQueue: QueueClass } =
        vm.runInNewContext(
            `${source}\n({ FarmwellWeb, FarmwellQueue });`,
            {
                AbortSignal,
                TextDecoder,
                URL,
                Date: { now: () => 1000 },
                DurableObject: class {
                    constructor(ctx, env) {
                        this.ctx = ctx;
                        this.env = env;
                    }
                },
                scheduler: { wait: async () => {} },
            },
        );

    const startWeb = async (rehearsalMode) => {
        const started = [];
        const container = {
            running: false,
            images: { base: 'image' },
            start(opts) {
                this.running = true;
                started.push(opts);
            },
            setInactivityTimeout: async () => {},
            monitor: () => new Promise(() => {}),
            getTcpPort: () => ({
                fetch: async () => new Response('ok', { status: 200 }),
            }),
        };
        const web = new WebClass(
            { container, waitUntil() {} },
            {
                DB_URL: 'postgres://db.example/test',
                REHEARSAL_MODE: rehearsalMode,
            },
        );

        await web.ready();

        return started;
    };

    const runQueue = async (rehearsalMode) => {
        const execCalls = [];
        const queue = new QueueClass(
            {
                storage: queueStorage(),
                container: {
                    images: { base: 'image' },
                    running: false,
                    start() {},
                    destroy: async () => {},
                    exec: async (command) => {
                        execCalls.push(command);

                        return queueOutput();
                    },
                },
            },
            {
                DB_URL: 'postgres://db.example/test',
                REHEARSAL_MODE: rehearsalMode,
            },
        );

        await queue.run();

        return execCalls;
    };

    const liveWeb = await startWeb('false');
    assert.equal(liveWeb.length, 1);
    assert.equal(liveWeb[0].entrypoint[0], 'sh');
    assert.equal(liveWeb[0].entrypoint[1], '-c');
    assert.match(
        liveWeb[0].entrypoint[2],
        /php artisan migrate --force --isolated=75 --no-interaction[\s\S]*&& exec apache2-foreground/,
    );

    const rehearsalWeb = await startWeb('true');
    assert.equal(rehearsalWeb.length, 1);
    assert.doesNotMatch(rehearsalWeb[0].entrypoint[2], /artisan migrate/);
    assert.match(rehearsalWeb[0].entrypoint[2], /^exec apache2-foreground/);

    const liveQueue = await runQueue('false');
    assert.equal(liveQueue.length, 1);
    assert.equal(liveQueue[0][0], 'sh');
    assert.equal(liveQueue[0][1], '-c');
    assert.match(
        liveQueue[0][2],
        /php artisan migrate --force --isolated=75 --no-interaction >&2[\s\S]*php artisan schedule:run --no-interaction >&2\nphp artisan queue:work/,
    );

    const rehearsalQueue = await runQueue('true');
    assert.equal(rehearsalQueue.length, 1);
    assert.doesNotMatch(rehearsalQueue[0][2], /artisan migrate/);
    assert.match(
        rehearsalQueue[0][2],
        /php artisan schedule:run --no-interaction >&2\nphp artisan queue:work/,
    );

    const migrateWaitLoop = vm.runInNewContext(
        `${source}\nmigrationStartupCommand;`,
        {
            URL,
            DurableObject: class {},
        },
    )(false);
    const binDir = mkdtempSync(join(tmpdir(), 'farmwell-migrate-wait-'));

    try {
        writeFileSync(join(binDir, 'sleep'), '#!/bin/sh\nexit 0\n', {
            mode: 0o755,
        });
        const counterFile = join(binDir, 'attempts');
        writeFileSync(
            join(binDir, 'php'),
            `#!/bin/sh
if [ "$1" = "artisan" ] && [ "$2" = "migrate" ]; then
    n=0
    if [ -f "${counterFile}" ]; then n=$(cat "${counterFile}"); fi
    n=$((n + 1))
    printf '%s' "$n" > "${counterFile}"
    if [ "$n" -lt 3 ]; then exit 75; fi
    exit 0
fi
exit 0
`,
            { mode: 0o755 },
        );

        const ran = execFileSync(
            'sh',
            ['-c', `set -e\n${migrateWaitLoop}\necho started`],
            {
                env: { ...process.env, PATH: `${binDir}:${process.env.PATH}` },
                encoding: 'utf8',
            },
        );
        assert.equal(ran.trim(), 'started');

        writeFileSync(
            join(binDir, 'php'),
            '#!/bin/sh\necho "db error" >&2\nexit 1\n',
            { mode: 0o755 },
        );
        assert.throws(
            () =>
                execFileSync(
                    'sh',
                    ['-c', `set -e\n${migrateWaitLoop}\necho started`],
                    {
                        env: {
                            ...process.env,
                            PATH: `${binDir}:${process.env.PATH}`,
                        },
                        encoding: 'utf8',
                        stdio: 'pipe',
                    },
                ),
            (error) =>
                error.status === 1 &&
                String(error.stdout ?? '').trim() === '',
        );
    } finally {
        rmSync(binDir, { recursive: true, force: true });
    }
});
