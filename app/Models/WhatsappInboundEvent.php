<?php

namespace App\Models;

use Carbon\CarbonInterface;
use Illuminate\Database\Eloquent\Attributes\Fillable;
use Illuminate\Database\Eloquent\Model;

/**
 * @property int $id
 * @property string $wamid
 * @property string $wa_id
 * @property string $message_type
 * @property string $status
 * @property string|null $error_message
 * @property CarbonInterface|null $processed_at
 */
#[Fillable([
    'wamid',
    'wa_id',
    'message_type',
    'status',
    'error_message',
    'processed_at',
])]
class WhatsappInboundEvent extends Model
{
    /**
     * @return array<string, string>
     */
    protected function casts(): array
    {
        return [
            'processed_at' => 'datetime',
        ];
    }
}
