<?php

namespace App\Notifications;

use Illuminate\Notifications\Messages\MailMessage;
use Illuminate\Notifications\Notification;

class WorkspaceAlert extends Notification
{
    public function __construct(private readonly string $title, private readonly string $url) {}

    public function toMail(object $notifiable): MailMessage
    {
        return (new MailMessage)->subject($this->title)
            ->line($this->title)->action('Open Farmwell', $this->url);
    }
}
