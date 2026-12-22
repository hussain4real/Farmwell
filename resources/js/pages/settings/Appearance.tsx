import { Head, setLayoutProps } from '@inertiajs/react';
import { useEffect } from 'react';
import { AppearanceTabs } from '@/components/common/AppearanceTabs';
import { Heading } from '@/components/common/Heading';
import { routes } from '@/routes';

export default function Appearance() {
    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Appearance settings',
                    href: routes.appearance.edit(),
                },
            ],
        });
    }, []);

    return (
        <div className="space-y-6">
            <Head title="Appearance settings" />
            <h1 className="sr-only">Appearance settings</h1>
            <Heading
                variant="small"
                title="Appearance settings"
                description="Update the appearance settings for your account"
            />
            <AppearanceTabs />
        </div>
    );
}
