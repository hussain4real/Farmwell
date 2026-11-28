<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Attributes\Fillable;
use Illuminate\Database\Eloquent\Model;

#[Fillable(['workspace_notification_id', 'channel', 'target_id', 'status', 'attempts', 'available_at'])]
class NotificationDelivery extends Model {}
