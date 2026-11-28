export async function hasCurrentPushSubscription(
    worker: Pick<ServiceWorkerContainer, 'getRegistration'>,
): Promise<boolean> {
    const registration = await worker.getRegistration();
    const subscription = await registration?.pushManager.getSubscription();

    return Boolean(
        subscription && (subscription.expirationTime ?? Infinity) > Date.now(),
    );
}
