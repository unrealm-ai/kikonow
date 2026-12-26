# Privacy Policy

**{{company_name}}** ("we", "us", or the "Operator") respects your privacy and is committed to protecting personal information and enterprise data. This Privacy Policy explains how we collect, use, store, protect, and share information when you access or use **KIKONOW (KIKO Enterprise AI Employee Cloud Platform)** (the "Platform" or "Service"), as well as the choices and rights available to you.

**Please read this Privacy Policy carefully before using the Service. By checking the acceptance box, completing registration, or continuing to use the Service, you acknowledge and agree to the data practices described below.**

---

## 1. Information We Collect

We collect only the information reasonably necessary to deliver and secure the Platform:

1. **Account & Identity Data**: When you register, sign in, or accept a workspace invitation, we collect your email address, display name, one-way hashed password credential, email verification status, and account roles (such as platform administrator or workspace role).
2. **Workspace & Configuration Data**: Workspaces, AI employee definitions, capability packages, model profiles, Skills, MCP server settings, trigger rules, and encrypted third-party API keys or OAuth tokens configured by you or your workspace administrators.
3. **Conversations, Tasks & Files**: Prompts, chat history, background task logs, human-in-the-loop approval responses, uploaded project files, and delivered artifacts created within your workspaces.
4. **Enterprise IM Channel Integration Data**: When an administrator connects Feishu/Lark, DingTalk, or WeCom bots, we process authorized app identifiers, synced organization directory snapshots, group identifiers, and messages/attachments within the configured permission scope.
5. **Security & Operational Logs**: Request trace IDs, rate-limiting counters, hashed session tokens, HTTP status codes, latencies, and error codes used to protect platform availability. Logs are sanitized and **never record raw passwords, API keys, access tokens, or session cookies**.

## 2. How We Use Information

We use collected information strictly to:

1. **Deliver the Service**: Authenticate sessions, enforce workspace isolation, execute AI employee tasks in cloud sandboxes, store artifacts, and exchange messages over authorized IM channels.
2. **Maintain Security & Integrity**: Enforce CSRF protections, login/verification rate limits, per-surface permission checks, auditability, and incident troubleshooting.
3. **Metering & Billing**: Calculate workspace quotas, concurrency limits, and credit billing records where official models or media generation are enabled.
4. **Communications & Support**: Deliver verification codes, targeted workspace invitations, and respond to your support or compliance inquiries.
5. **Model Training Commitment**: **We do not use your private workspace conversations, uploaded files, or business outputs to train general-purpose foundation models** without your or your organization's explicit written authorization.

## 3. Cookies & Local Storage

1. **Essential Session Cookie**: We use an `HttpOnly`, `SameSite=Strict` (and `Secure` over HTTPS) cookie named `kiko_session` solely to maintain authenticated sessions. We do not use third-party advertising trackers.
2. **Local Interface Preferences**: We store interface locale (`zh-CN` / `en-US`), light/dark theme preferences, and temporary pre-login navigation intent in browser storage (`localStorage` / `sessionStorage`) to preserve continuity across pages.

## 4. Sharing & Third-Party Services

We never sell your personal information. Data is shared only in the following circumstances:

1. **User-Configured Models & Integrations**: When you or your administrator configure third-party LLM endpoints, official model proxies, remote MCP servers, or IM channels, only the input required to perform the requested task is transmitted to those providers under their respective privacy policies.
2. **Within Your Workspace**: Members of the same workspace access shared resources, employees, and collaborative tasks according to administrator-configured roles, private chat isolation, and allow/deny scopes.
3. **Legal Compliance & Safety**: Where required by applicable law, lawful government or judicial requests, or necessary to prevent serious security threats or fraud.

## 5. Data Storage, Retention & Security

1. **Security Safeguards**:
   - Encryption in transit via HTTPS/TLS;
   - Passwords protected with `bcrypt`; third-party model keys and integration secrets encrypted at rest on the server and never echoed back to the browser;
   - Strict workspace, role, and per-surface permission verification paired with isolated cloud sandboxes.
2. **Data Retention**: We retain information only as long as necessary to provide the Service or meet legal obligations. Expired sessions are invalidated; revoked plugin or channel credentials stop being used for new tasks immediately; upon account deletion or workspace removal, associated data is deleted or anonymized according to platform lifecycle rules.
3. **Self-Hosted Deployments**: If your organization self-hosts KIKONOW, all database records, files, and logs remain within your own infrastructure and storage backends under your organization's direct control.

## 6. Your Rights

Subject to applicable law, you have the right to:

1. **Access & Rectification**: View your account details, workspace memberships, and credit billing statements, and update workspace or profile settings;
2. **Withdraw Authorization**: Disable or remove model profiles, revoke API keys, disconnect Feishu/DingTalk/WeCom integrations, or rotate/revoke workspace MCP links at any time;
3. **Deletion & Closure**: Delete workspace resources or contact your platform administrator to request account closure and deletion of associated data;
4. **Inquiries**: Contact us using the details below to exercise your rights; we will verify your request and respond within a reasonable timeframe (typically within 15 business days).

## 7. Protection of Minors

The Platform is designed for enterprise and adult users and does not knowingly collect personal information from minors under 18 years of age. If you believe a minor's data has been submitted inadvertently, please contact us so we can promptly verify and delete it.

## 8. Changes to This Policy

We may update this Privacy Policy periodically to reflect legal or product changes. Any updates will be published on this page with an updated timestamp. For material changes, we will provide prominent notice within the Platform.

## 9. Contact Us

If you have any questions, requests, or privacy concerns regarding this Privacy Policy, please contact us:

- **Operator**: {{company_name}}
- **Contact Email**: {{contact_email}}
- **Official Website**: {{company_website}}
