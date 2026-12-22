import { Form } from '@inertiajs/react';
import { useState } from 'react';
import { InputError } from '@/components/common/InputError';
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
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';
import type { Team } from '@/types';

export type DeleteTeamModalProps = {
    team: Team;
    open: boolean;
    onOpenChange: (open: boolean) => void;
};

export function DeleteTeamModal({
    team,
    open,
    onOpenChange,
}: DeleteTeamModalProps) {
    const [confirmationName, setConfirmationName] = useState('');
    const [formKey, setFormKey] = useState(0);

    const handleOpenChange = (nextOpen: boolean) => {
        onOpenChange(nextOpen);

        if (!nextOpen) {
            setConfirmationName('');
            setFormKey((prev) => prev + 1);
        }
    };

    const canDeleteTeam = confirmationName === team.name;

    return (
        <Dialog open={open} onOpenChange={handleOpenChange}>
            <DialogContent>
                <Form
                    key={formKey}
                    action={routes.teams.destroy(team.slug)}
                    method="delete"
                    onSuccess={() => handleOpenChange(false)}
                    className="space-y-6"
                >
                    {({ errors, processing }) => (
                        <>
                            <DialogHeader>
                                <DialogTitle>Are you sure?</DialogTitle>
                                <DialogDescription>
                                    This action cannot be undone. This will
                                    permanently delete the team{' '}
                                    <strong>&ldquo;{team.name}&rdquo;</strong>.
                                </DialogDescription>
                            </DialogHeader>

                            <div className="space-y-4 py-4">
                                <div className="grid gap-2">
                                    <Label htmlFor="confirmation-name">
                                        Type{' '}
                                        <strong>
                                            &ldquo;{team.name}&rdquo;
                                        </strong>{' '}
                                        to confirm
                                    </Label>
                                    <Input
                                        id="confirmation-name"
                                        name="name"
                                        data-test="delete-team-name"
                                        value={confirmationName}
                                        onChange={(e) =>
                                            setConfirmationName(e.target.value)
                                        }
                                        placeholder="Enter team name"
                                        autoComplete="off"
                                    />
                                    <InputError message={errors.name} />
                                </div>
                            </div>

                            <DialogFooter className="gap-2">
                                <DialogClose asChild>
                                    <Button type="button" variant="secondary">
                                        Cancel
                                    </Button>
                                </DialogClose>

                                <Button
                                    data-test="delete-team-confirm"
                                    variant="destructive"
                                    type="submit"
                                    disabled={!canDeleteTeam || processing}
                                >
                                    {processing && <Spinner />}
                                    Delete team
                                </Button>
                            </DialogFooter>
                        </>
                    )}
                </Form>
            </DialogContent>
        </Dialog>
    );
}

export default DeleteTeamModal;
