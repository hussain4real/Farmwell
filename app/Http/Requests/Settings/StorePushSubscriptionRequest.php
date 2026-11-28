<?php

namespace App\Http\Requests\Settings;

use App\Support\PlatformImpersonation;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Validator;

class StorePushSubscriptionRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user() !== null && PlatformImpersonation::context($this) === null;
    }

    /** @return array<string, list<string>> */
    public function rules(): array
    {
        return [
            'endpoint' => ['required', 'string', 'url:https', 'max:4096'],
            'keys' => ['required', 'array:p256dh,auth'],
            'keys.p256dh' => ['required', 'string', 'regex:/^[A-Za-z0-9_-]{87}=?$/D'],
            'keys.auth' => ['required', 'string', 'regex:/^[A-Za-z0-9_-]{22}(?:==)?$/D'],
        ];
    }

    /** @return list<callable> */
    public function after(): array
    {
        return [function (Validator $validator): void {
            $endpoint = $this->input('endpoint');
            if (! is_string($endpoint) || ! self::supportsEndpoint($endpoint)) {
                $validator->errors()->add('endpoint', 'This browser push service is unsupported.');
            }
        }];
    }

    public static function supportsEndpoint(string $endpoint): bool
    {
        $parts = parse_url($endpoint);
        if (! is_array($parts) || ($parts['scheme'] ?? '') !== 'https' || ($parts['port'] ?? 443) !== 443
            || isset($parts['user']) || isset($parts['pass']) || isset($parts['fragment'])
            || str_contains($endpoint, '\\') || preg_match('/[[:cntrl:][:space:]]/', $endpoint)) {
            return false;
        }

        $host = strtolower($parts['host'] ?? '');

        return $host === 'fcm.googleapis.com'
            || $host === 'updates.push.services.mozilla.com'
            || $host === 'web.push.apple.com'
            || str_ends_with($host, '.push.apple.com')
            || str_ends_with($host, '.notify.windows.com');
    }
}
