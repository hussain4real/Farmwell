import { Form } from '@inertiajs/react';
import { useState } from 'react';
import { InputError } from '@/components/common/InputError';
import { NationalPhoneInput } from '@/components/common/NationalPhoneInput';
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
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import { routes } from '@/routes';
import type { RoleOption, Team } from '@/types/teams';

export type InviteInvestorModalProps = {
    team: Team;
    availableRoles: RoleOption[];
    open: boolean;
    onOpenChange: (open: boolean) => void;
    phoneLoginEnabled: boolean;
    callingCode: string | null;
    phoneCountries: Record<string, string> | null;
    defaultRole?: string;
};

export function InviteInvestorModal({
    team,
    availableRoles,
    open,
    onOpenChange,
    phoneLoginEnabled,
    callingCode,
    phoneCountries,
    defaultRole = 'investor',
}: InviteInvestorModalProps) {
    const firstCountry = phoneCountries
        ? (Object.keys(phoneCountries)[0] ?? 'NG')
        : 'NG';
    const [country, setCountry] = useState(
        phoneCountries && 'NG' in phoneCountries ? 'NG' : firstCountry,
    );
    const [inviteRole, setInviteRole] = useState(defaultRole);
    const [channel, setChannel] = useState<'email' | 'phone'>('email');
    const [formKey, setFormKey] = useState(0);

    const handleOpenChange = (value: boolean) => {
        onOpenChange(value);

        if (!value) {
            setInviteRole(defaultRole);
            setChannel('email');
            setFormKey((current) => current + 1);
        }
    };

    const resolvedCallingCode = phoneCountries?.[country] ?? callingCode ?? '';

    return (
        <Dialog open={open} onOpenChange={handleOpenChange}>
            <DialogContent>
                <Form
                    key={formKey}
                    action={routes.teams.invitations.store(team.slug)}
                    method="post"
                    className="space-y-6"
                    onSuccess={() => handleOpenChange(false)}
                >
                    {({ errors, processing }) => (
                        <>
                            <DialogHeader>
                                <DialogTitle>
                                    {defaultRole === 'investor'
                                        ? 'Invite an investor'
                                        : 'Invite a team member'}
                                </DialogTitle>
                                <DialogDescription>
                                    {defaultRole === 'investor'
                                        ? 'Send an invitation to join this farm workspace as an investor.'
                                        : 'Send an invitation to join this team.'}
                                </DialogDescription>
                            </DialogHeader>

                            <div className="grid gap-4">
                                {phoneLoginEnabled && (
                                    <div className="grid gap-2">
                                        <Label htmlFor="investor-invite-channel">
                                            Invite by
                                        </Label>
                                        <Select
                                            value={channel}
                                            onValueChange={(value) =>
                                                setChannel(
                                                    value === 'phone'
                                                        ? 'phone'
                                                        : 'email',
                                                )
                                            }
                                        >
                                            <SelectTrigger id="investor-invite-channel">
                                                <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                                <SelectItem value="email">
                                                    Email
                                                </SelectItem>
                                                <SelectItem value="phone">
                                                    Phone
                                                </SelectItem>
                                            </SelectContent>
                                        </Select>
                                    </div>
                                )}

                                {channel === 'phone' ? (
                                    <div className="grid gap-2">
                                        {phoneCountries && (
                                            <div className="grid gap-2">
                                                <Label htmlFor="investor-invite-country">
                                                    Recipient’s country
                                                </Label>
                                                <select
                                                    id="investor-invite-country"
                                                    value={country}
                                                    onChange={(event) =>
                                                        setCountry(
                                                            event.target.value,
                                                        )
                                                    }
                                                    className="h-9 rounded-md border border-input bg-background px-3 text-sm"
                                                >
                                                    {Object.entries(
                                                        phoneCountries,
                                                    ).map(
                                                        ([region, prefix]) => (
                                                            <option
                                                                key={region}
                                                                value={region}
                                                            >
                                                                {region} (
                                                                {prefix})
                                                            </option>
                                                        ),
                                                    )}
                                                </select>
                                            </div>
                                        )}
                                        {(phoneCountries || callingCode) && (
                                            <NationalPhoneInput
                                                key={country}
                                                id="investor-invite-phone"
                                                callingCode={
                                                    resolvedCallingCode
                                                }
                                            />
                                        )}
                                        <InputError message={errors.phone} />
                                        <p className="text-sm text-muted-foreground">
                                            Share the invitation link after
                                            saving. The recipient confirms their
                                            number by SMS.
                                        </p>
                                    </div>
                                ) : (
                                    <div className="grid gap-2">
                                        <Label htmlFor="investor-invite-email">
                                            Email address
                                        </Label>
                                        <Input
                                            id="investor-invite-email"
                                            name="email"
                                            data-test="invite-email"
                                            type="email"
                                            placeholder="investor@example.com"
                                            required
                                        />
                                        <InputError message={errors.email} />
                                    </div>
                                )}

                                <div className="grid gap-2">
                                    <Label htmlFor="investor-invite-role">
                                        Role
                                    </Label>
                                    <input
                                        type="hidden"
                                        name="role"
                                        value={inviteRole}
                                    />
                                    <Select
                                        value={inviteRole}
                                        onValueChange={setInviteRole}
                                    >
                                        <SelectTrigger
                                            id="investor-invite-role"
                                            className="w-full"
                                            data-test="invite-role"
                                        >
                                            <SelectValue placeholder="Select a role" />
                                        </SelectTrigger>
                                        <SelectContent>
                                            {availableRoles.map((role) => (
                                                <SelectItem
                                                    key={role.value}
                                                    value={role.value}
                                                >
                                                    {role.label}
                                                </SelectItem>
                                            ))}
                                        </SelectContent>
                                    </Select>
                                    <InputError message={errors.role} />
                                </div>
                            </div>

                            <DialogFooter className="gap-2">
                                <DialogClose asChild>
                                    <Button type="button" variant="secondary">
                                        Cancel
                                    </Button>
                                </DialogClose>
                                <Button type="submit" disabled={processing}>
                                    Send invitation
                                </Button>
                            </DialogFooter>
                        </>
                    )}
                </Form>
            </DialogContent>
        </Dialog>
    );
}

export default InviteInvestorModal;
