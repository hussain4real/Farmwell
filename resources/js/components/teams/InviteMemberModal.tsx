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
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';
import type { RoleOption, Team } from '@/types';

export type InviteMemberModalProps = {
    team: Team;
    availableRoles: RoleOption[];
    phoneLoginEnabled: boolean;
    callingCode: string | null;
    phoneCountries: Record<string, string> | null;
    open: boolean;
    onOpenChange: (open: boolean) => void;
};

export function InviteMemberModal({
    team,
    availableRoles,
    phoneLoginEnabled,
    callingCode,
    phoneCountries,
    open,
    onOpenChange,
}: InviteMemberModalProps) {
    const defaultRole = availableRoles[0]?.value ?? 'operator';
    const countryKeys = phoneCountries ? Object.keys(phoneCountries) : [];
    const defaultCountry = countryKeys.includes('NG')
        ? 'NG'
        : (countryKeys[0] ?? 'NG');

    const [channel, setChannel] = useState<'email' | 'phone'>('email');
    const [country, setCountry] = useState<string>(defaultCountry);
    const [phone, setPhone] = useState('');
    const [inviteRole, setInviteRole] = useState<string>(defaultRole);
    const [formKey, setFormKey] = useState(0);

    const activeCallingCode = phoneCountries?.[country] ?? callingCode ?? '';

    const handleOpenChange = (nextOpen: boolean) => {
        onOpenChange(nextOpen);

        if (!nextOpen) {
            setChannel('email');
            setPhone('');
            setInviteRole(defaultRole);
            setFormKey((prev) => prev + 1);
        }
    };

    return (
        <Dialog open={open} onOpenChange={handleOpenChange}>
            <DialogContent>
                <Form
                    key={formKey}
                    action={routes.teams.invitations.store(team.slug)}
                    method="post"
                    transform={(data) => {
                        if (channel === 'phone') {
                            return {
                                phone,
                                role: inviteRole,
                            };
                        }

                        return {
                            email: data.email,
                            role: inviteRole,
                        };
                    }}
                    onSuccess={() => handleOpenChange(false)}
                    className="space-y-6"
                >
                    {({ errors, processing }) => (
                        <>
                            <DialogHeader>
                                <DialogTitle>Invite a team member</DialogTitle>
                                <DialogDescription>
                                    Invite a colleague to join{' '}
                                    <strong>{team.name}</strong> by email
                                    {phoneLoginEnabled ? ' or SMS phone.' : '.'}
                                </DialogDescription>
                            </DialogHeader>

                            <div className="grid gap-4">
                                {phoneLoginEnabled && (
                                    <div className="grid gap-2">
                                        <Label htmlFor="invite-channel">
                                            Invitation method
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
                                            <SelectTrigger
                                                id="invite-channel"
                                                className="w-full"
                                            >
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
                                    <div className="grid gap-3">
                                        {phoneCountries &&
                                            countryKeys.length > 0 && (
                                                <div className="grid gap-2">
                                                    <Label htmlFor="invite-country">
                                                        Recipient’s country
                                                    </Label>
                                                    <select
                                                        id="invite-country"
                                                        value={country}
                                                        onChange={(e) =>
                                                            setCountry(
                                                                e.target.value,
                                                            )
                                                        }
                                                        className="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm shadow-xs"
                                                    >
                                                        {Object.entries(
                                                            phoneCountries,
                                                        ).map(
                                                            ([
                                                                region,
                                                                prefix,
                                                            ]) => (
                                                                <option
                                                                    key={region}
                                                                    value={
                                                                        region
                                                                    }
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
                                                id="invite-phone"
                                                callingCode={activeCallingCode}
                                                onChange={setPhone}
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
                                        <Label htmlFor="invite-email">
                                            Email address
                                        </Label>
                                        <Input
                                            id="invite-email"
                                            name="email"
                                            data-test="invite-email"
                                            type="email"
                                            placeholder="colleague@example.com"
                                            required
                                        />
                                        <InputError message={errors.email} />
                                    </div>
                                )}

                                <div className="grid gap-2">
                                    <Label htmlFor="invite-role">Role</Label>
                                    <Select
                                        value={inviteRole}
                                        onValueChange={setInviteRole}
                                    >
                                        <SelectTrigger
                                            id="invite-role"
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

                                <Button
                                    type="submit"
                                    data-test="invite-submit"
                                    disabled={processing}
                                >
                                    {processing && <Spinner />}
                                    {channel === 'phone'
                                        ? 'Create phone invitation'
                                        : 'Send invitation'}
                                </Button>
                            </DialogFooter>
                        </>
                    )}
                </Form>
            </DialogContent>
        </Dialog>
    );
}

export default InviteMemberModal;
