package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&Inspire{},
	&DispatchWorkspaceNotifications{},
	&GrantPlatformAdmin{},
	&SendDailyFarmReminders{},
	&SendFarmTaskReminders{},
	&ReconcileWorkspaceSubscriptions{},
	&RetryBillingCleanups{},
	&SyncAiModelPrices{},
	&BackfillAiUsage{},
	&OpsFailedJobWatermark{},
	&OpsNextQueueWake{},
	&OpsCheckNativeSchema{},
	&OpsUpgradePHPSchema{},
}
