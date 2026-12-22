import { router } from '@inertiajs/react';
import { useState } from 'react';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogClose,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';
import type { Team, TeamInvitation } from '@/types';

export type CancelInvitationModalProps = {
    team: Team;
    invitation: TeamInvitation | null;
    open: boolean;
    onOpenChange: (open: boolean) => void;
};

export function CancelInvitationModal({
    team,
    invitation,
    open,
    onOpenChange,
}: CancelInvitationModalProps) {
    const [processing, setProcessing] = useState(false);

    const cancelInvitation = () => {
        if (!invitation) {
            return;
        }

        router.delete(
            routes.teams.invitations.destroy(team.slug, invitation.code),
            {
                preserveScroll: true,
                onStart: () => setProcessing(true),
                onFinish: () => setProcessing(false),
                onSuccess: () => onOpenChange(false),
            },
        );
    };

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent>
                <DialogHeader>
                    <DialogTitle>Cancel invitation</DialogTitle>
                    <DialogDescription>
                        Are you sure you want to cancel the invitation for{' '}
                        <strong>
                            {invitation?.email ?? invitation?.phone}
                        </strong>
                        ?
                    </DialogDescription>
                </DialogHeader>

                <DialogFooter className="gap-2">
                    <DialogClose asChild>
                        <Button type="button" variant="secondary">
                            Keep invitation
                        </Button>
                    </DialogClose>

                    <Button
                        type="button"
                        data-test="cancel-invitation-confirm"
                        variant="destructive"
                        disabled={processing}
                        onClick={cancelInvitation}
                    >
                        {processing && <Spinner />}
                        Cancel invitation
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}

export default CancelInvitationModal;
