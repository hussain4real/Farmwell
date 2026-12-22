import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { access, constants, readFile, stat } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';

// Run only inside the disposable application image, with --network none.
// Mount the test runner separately; build tools must not ship in the image.
for (const path of [
    '/app/node_modules',
    '/var/www/html/node_modules',
    '/usr/local/bin/node',
    '/usr/local/bin/composer',
    '/usr/bin/php',
    '/usr/sbin/apache2',
]) {
    await assert.rejects(access(path), { code: 'ENOENT' });
}

await access('/var/www/html/farmwell', constants.X_OK);
assert.ok((await stat('/etc/ssl/certs/farmwell-supabase.crt')).isFile());
assert.ok((await stat('/var/www/html/storage')).isDirectory());

const manifest = JSON.parse(
    await readFile('/var/www/html/public/build/manifest.json', 'utf8'),
);
assert.ok(Object.values(manifest).some((entry) => entry.isEntry));

const fonts = JSON.parse(
    await readFile('/var/www/html/public/build/fonts-manifest.json', 'utf8'),
);

for (const weight of [400, 500, 600]) {
    for (const file of fonts.families['instrument-sans'].variants[
        `${weight}:normal`
    ].files) {
        assert.equal(
            (await readFile(`/var/www/html/public/build/${file.file}`))
                .subarray(0, 4)
                .toString(),
            'wOF2',
        );
    }
}

let serverStderr = '';
const server = spawn(
    '/var/www/html/farmwell',
    ['serve', '--host', '0.0.0.0', '--port', '80'],
    {
        cwd: '/var/www/html',
        stdio: ['ignore', 'ignore', 'pipe'],
        env: {
            ...process.env,
            APP_KEY: `base64:${Buffer.alloc(32).toString('base64')}`,
            APP_ENV: 'testing',
            APP_DEBUG: 'false',
            DATABASE_URL: 'sqlite::memory:',
            SESSION_DRIVER: 'memory',
            CACHE_STORE: 'memory',
            MAIL_MAILER: 'log',
            QUEUE_CONNECTION: 'sync',
            BROADCAST_CONNECTION: 'discard',
            PHONE_LOGIN_ENABLED: 'false',
        },
    },
);
server.stderr?.on('data', (chunk) => {
    serverStderr += chunk.toString();
});
const stopped = once(server, 'exit');

try {
    for (let attempt = 0; ; attempt++) {
        try {
            const up = await fetch('http://127.0.0.1/up', {
                redirect: 'manual',
            });
            await up.body?.cancel();

            if (up.status === 200) {
                break;
            }
        } catch (error) {
            if (attempt >= 49 || server.exitCode !== null) {
                const detail = serverStderr.trim();

                throw new Error(
                    `Farmwell Go server failed readiness check (exitCode=${server.exitCode}): ${error.message}${detail ? `\nstderr:\n${detail}` : ''}`,
                    { cause: error },
                );
            }
        }

        if (attempt >= 49 || server.exitCode !== null) {
            const detail = serverStderr.trim();

            throw new Error(
                `Farmwell Go server did not become ready (exitCode=${server.exitCode})${detail ? `\nstderr:\n${detail}` : ''}`,
            );
        }

        await delay(100);
    }

    for (const path of ['/up', '/login']) {
        const response = await fetch(`http://127.0.0.1${path}`, {
            redirect: 'manual',
        });
        assert.equal(
            response.status,
            200,
            `${path} must work in the trimmed runtime`,
        );
        const body = await response.text();
        assert.ok(
            path === '/up' ? body.length >= 0 : body.includes('Farmwell'),
            `${path} returned an unexpected body`,
        );
    }

    console.log(
        'Trimmed Go runtime image passed: no PHP/Apache/Node, valid assets/certs, /up and /login returned HTTP 200.',
    );
} finally {
    server.kill('SIGTERM');
    await stopped;
}
