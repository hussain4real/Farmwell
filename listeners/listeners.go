package listeners

import laravel "go.laravel.com"

// All registers application event listeners.
var All = []laravel.Listener{
	laravel.ListenAtDispatch(RecordPromptedUsage),
	laravel.ListenAtDispatch(RecordPromptFailedUsage),
	laravel.ListenAtDispatch(RecordClassifiedUsage),
	laravel.ListenAtDispatch(RecordClassificationFailedUsage),
	laravel.ListenAtDispatch(LogFailedAiTool),
}
