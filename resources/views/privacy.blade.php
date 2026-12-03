<!DOCTYPE html>
<html lang="{{ str_replace('_', '-', app()->getLocale()) }}">
    <head>
        <meta charset="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <title>Privacy Policy — {{ config('app.name', 'Farmwell') }}</title>
        <style>
            :root {
                color-scheme: light;
                --bg: #f6f7f5;
                --surface: #ffffff;
                --text: #18221c;
                --muted: #526158;
                --border: #dfe5df;
                --brand: #154c33;
                --brand-soft: #e8f1ec;
            }

            * {
                box-sizing: border-box;
            }

            body {
                margin: 0;
                font-family:
                    'Instrument Sans',
                    ui-sans-serif,
                    system-ui,
                    -apple-system,
                    sans-serif;
                background: var(--bg);
                color: var(--text);
                line-height: 1.65;
            }

            header {
                background: var(--brand);
                color: #ffffff;
                padding: 2rem 1.25rem;
            }

            .container {
                max-width: 50rem;
                margin: 0 auto;
            }

            .back-link {
                display: inline-block;
                color: #d1fae5;
                text-decoration: none;
                font-size: 0.875rem;
                font-weight: 500;
                margin-bottom: 0.75rem;
            }

            .back-link:hover {
                text-decoration: underline;
            }

            h1 {
                margin: 0;
                font-size: 1.875rem;
                line-height: 1.2;
                font-weight: 600;
            }

            .subtitle {
                margin: 0.5rem 0 0;
                color: #d1fae5;
                font-size: 0.95rem;
            }

            main {
                padding: 2rem 1.25rem 3.5rem;
            }

            article {
                background: var(--surface);
                border: 1px solid var(--border);
                border-radius: 1rem;
                padding: 2rem;
            }

            h2 {
                margin: 1.75rem 0 0.5rem;
                font-size: 1.125rem;
                font-weight: 600;
                color: var(--brand);
            }

            h2:first-child {
                margin-top: 0;
            }

            p,
            li {
                color: var(--muted);
                font-size: 0.95rem;
            }

            ul {
                margin: 0.5rem 0 0;
                padding-left: 1.25rem;
            }

            li + li {
                margin-top: 0.35rem;
            }

            .badge {
                display: inline-block;
                background: var(--brand-soft);
                color: var(--brand);
                font-size: 0.75rem;
                font-weight: 600;
                padding: 0.2rem 0.6rem;
                border-radius: 9999px;
                margin-bottom: 1rem;
            }

            footer {
                margin-top: 2rem;
                padding-top: 1.25rem;
                border-top: 1px solid var(--border);
                font-size: 0.85rem;
                color: var(--muted);
            }

            @media (max-width: 640px) {
                article {
                    padding: 1.35rem;
                }
            }
        </style>
    </head>
    <body>
        <header>
            <div class="container">
                <a href="{{ route('home') }}" class="back-link">&larr; Back to Farmwell</a>
                <h1>Privacy Policy</h1>
                <p class="subtitle">
                    Farmwell &middot; Operated by Contribution Tracker Technologies
                </p>
            </div>
        </header>

        <main>
            <div class="container">
                <article>
                    <span class="badge">Effective Date: December 3, 2026</span>

                    <h2>1. Overview</h2>
                    <p>
                        Farmwell (accessible at <strong>farmwell.app</strong> and
                        <strong>app.farmwell.app</strong>) is operated by
                        <strong>Contribution Tracker Technologies</strong>. This
                        Privacy Policy explains what information we collect, how we
                        use it, and how you control your data when using our web
                        application and the optional Farmwell Assistant on WhatsApp.
                    </p>

                    <h2>2. Information We Collect</h2>
                    <ul>
                        <li>
                            <strong>Account &amp; Profile Information:</strong>
                            Name, email address, phone number (when phone login or
                            verification is enabled), workspace memberships, and
                            authentication security credentials.
                        </li>
                        <li>
                            <strong>Farm Workspace &amp; Operational Records:</strong>
                            Farm logs, production cycles, inventory movements,
                            budgets, expenses, harvest and sales records, investor
                            agreements, and evidence files uploaded to your
                            workspaces.
                        </li>
                        <li>
                            <strong>WhatsApp Business Cloud API Data:</strong>
                            When you link or message Farmwell Assistant via WhatsApp,
                            we receive your WhatsApp identifier (<code>wa_id</code>),
                            message identifiers, inbound text messages, interactive
                            button or list selections, and media attachments (images,
                            documents, or voice notes) that you choose to send to the
                            assistant.
                        </li>
                    </ul>

                    <h2>3. How We Use Information</h2>
                    <ul>
                        <li>
                            Operate and secure your farm workspaces, financial
                            tracking, approvals, and team collaboration.
                        </li>
                        <li>
                            Process your Farmwell Assistant requests and return
                            workspace-scoped replies and confirmation prompts over the
                            web drawer or WhatsApp.
                        </li>
                        <li>
                            Verify accounts, authenticate logins, verify webhook
                            signatures, and prevent duplicate or abusive requests.
                        </li>
                    </ul>

                    <h2>4. Service Providers &amp; No Sale of Data</h2>
                    <p>
                        <strong>We do not sell personal or farm data.</strong> We
                        share data only with infrastructure providers required to run
                        Farmwell under confidentiality and security obligations:
                    </p>
                    <ul>
                        <li>
                            <strong>Meta Platforms (WhatsApp Business Cloud API):</strong>
                            Delivers inbound and outbound WhatsApp messages for users
                            who connect WhatsApp Assistant.
                        </li>
                        <li>
                            <strong>Cloudflare:</strong> Application edge hosting and
                            encrypted private object storage (R2).
                        </li>
                        <li>
                            <strong>PostgreSQL / Supabase:</strong> Managed relational
                            database storage with row-level security.
                        </li>
                        <li>
                            <strong>AI Model Providers:</strong> Process prompts and
                            attachments you explicitly submit to Farmwell Assistant or
                            AI Summaries on eligible workspaces.
                        </li>
                        <li>
                            <strong>SMS &amp; Email Providers:</strong> Deliver one-time
                            verification codes, invitations, and account alerts.
                        </li>
                    </ul>

                    <h2>5. Retention, Disconnecting WhatsApp &amp; Data Deletion</h2>
                    <p>
                        We retain workspace and conversation records while your
                        account or workspace remains active, or as needed for legal
                        and audit integrity. You remain in control of your data:
                    </p>
                    <ul>
                        <li>
                            <strong>Disconnect WhatsApp anytime:</strong> Open
                            <strong>Settings &rarr; Profile</strong> in Farmwell and
                            disconnect WhatsApp Assistant to immediately deactivate your
                            linked session and stop outbound assistant replies.
                        </li>
                        <li>
                            <strong>Delete your account:</strong> You may permanently
                            delete your user account from
                            <strong>Settings &rarr; Profile</strong>.
                        </li>
                        <li>
                            <strong>Privacy &amp; deletion requests:</strong> Email
                            <a href="mailto:support@farmwell.app">support@farmwell.app</a>
                            for workspace export, correction, or deletion assistance.
                        </li>
                    </ul>

                    <footer>
                        Contribution Tracker Technologies &middot;
                        <a href="{{ route('home') }}">farmwell.app</a>
                    </footer>
                </article>
            </div>
        </main>
    </body>
</html>
