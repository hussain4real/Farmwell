import assert from 'node:assert/strict';
import test from 'node:test';
import { createAppUpdateManager } from '../resources/js/lib/appUpdates.ts';

test('prompts once on new deployment version and respects Later dismissal until a newer version arrives', async () => {
    let remoteVersion = 'build-1';
    let currentNow = 0;
    const prompts = [];
    let swChecks = 0;
    let reloads = 0;

    const manager = createAppUpdateManager({
        initialVersion: 'build-1',
        fetchVersion: async () => remoteVersion,
        checkServiceWorkerUpdate: async () => {
            swChecks++;
        },
        reload: () => {
            reloads++;
        },
        promptUpdate: (actions) => {
            prompts.push(actions);
        },
        now: () => currentNow,
        throttleMs: 60_000,
    });

    assert.equal(await manager.checkForAppUpdate(), false);
    assert.equal(prompts.length, 0);
    assert.equal(swChecks, 1);

    // Same version within throttle window skips duplicate remote check.
    currentNow = 10_000;
    assert.equal(await manager.checkForAppUpdate(), false);
    assert.equal(swChecks, 1);

    // Deployment changes version once throttle elapses.
    currentNow = 70_000;
    remoteVersion = 'build-2';
    assert.equal(await manager.checkForAppUpdate(), true);
    assert.equal(prompts.length, 1);

    // Re-checking automatically while toast is still open does not duplicate toast.
    currentNow = 140_000;
    assert.equal(await manager.checkForAppUpdate(), true);
    assert.equal(prompts.length, 1);

    // Dismissing with Later suppresses build-2 automatic prompts, until force or build-3.
    prompts[0].onDismiss();
    currentNow = 210_000;
    assert.equal(await manager.checkForAppUpdate(), true);
    assert.equal(prompts.length, 1);

    assert.equal(await manager.checkForAppUpdate({ force: true }), true);
    assert.equal(prompts.length, 2);

    remoteVersion = 'build-3';
    currentNow = 280_000;
    assert.equal(await manager.checkForAppUpdate(), true);
    assert.equal(prompts.length, 3);

    prompts[2].onUpdate();
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(reloads, 1);
});

test('applyAppUpdate asks waiting service worker to skip waiting and reloads on controllerchange', async () => {
    const messages = [];
    let controllerListener = null;
    let reloads = 0;

    const manager = createAppUpdateManager({
        initialVersion: 'build-1',
        fetchVersion: async () => 'build-1',
        getWaitingWorker: async () => ({
            postMessage: (payload) => {
                messages.push(payload);
            },
        }),
        hasController: () => true,
        onControllerChange: (callback) => {
            controllerListener = callback;

            return () => {
                controllerListener = null;
            };
        },
        reload: () => {
            reloads++;
        },
        promptUpdate: () => {},
        reloadFallbackMs: 500,
    });

    await manager.applyAppUpdate();
    assert.deepEqual(messages, [{ type: 'SKIP_WAITING' }]);
    assert.equal(reloads, 0);

    controllerListener?.();
    assert.equal(reloads, 1);
});

test('force silent check reports available update without showing toast', async () => {
    const prompts = [];

    const manager = createAppUpdateManager({
        initialVersion: 'build-1',
        fetchVersion: async () => 'build-2',
        reload: () => {},
        promptUpdate: (actions) => prompts.push(actions),
    });

    assert.equal(
        await manager.checkForAppUpdate({ force: true, prompt: false }),
        true,
    );
    assert.equal(prompts.length, 0);
});
