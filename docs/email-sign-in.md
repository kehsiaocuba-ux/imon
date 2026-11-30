# Email sign-in: "Sign in with Google / Microsoft"

imon can send its reports from the user's own email account without asking
for a password: the user clicks **Sign in with Google** (or Microsoft), the
provider's own page asks *"Allow imon to send email on your behalf?"*, and
imon receives a permission that can **only send email** (it cannot read,
change or delete mail). This is OAuth 2.0 for installed applications
(authorization code + PKCE, answer on `http://localhost`).

For that, Google and Microsoft must know imon: whoever publishes imon
registers it **once** with each provider and gets an *application ID*
("client ID"). The IDs are then built into the downloads. Without them, imon
still works: the email settings offer the app-password way for every
service (step-by-step instructions, a button that opens the right page).

| Service | How imon sends | Needs |
|---|---|---|
| Gmail, Google Workspace | Gmail API, permission `gmail.send` | a Google Cloud project (free) |
| Outlook.com, Hotmail, Live, MSN, Microsoft 365 | Microsoft Graph, permission `Mail.Send` | a Microsoft Entra app registration (free) |
| Yahoo Mail | SMTP with XOAUTH2, permission `mail-w` | Yahoo's approval of the app (see below); otherwise app passwords |
| iCloud, AOL, Zoho, Proton (Bridge), GMX, mail.com, WEB.DE, Yandex, Fastmail, Xfinity, AT&T | SMTP with an (app) password | nothing: guided in the app |

## 1. Google (Gmail)

1. Open <https://console.cloud.google.com/>, create a project named `imon`.
2. **APIs & Services > Library**: search **Gmail API** and click **Enable**.
3. **Google Auth Platform** (formerly *OAuth consent screen*):
   * **Branding**: app name `imon`, support email, logo (optional), links to
     the home page and a privacy policy (required for publishing; the
     repository's README and a short policy page are fine: imon keeps all
     data on the user's computer).
   * **Audience**: *External*. While the app is in **Testing**, add the
     Google accounts of your testers under *Test users* (up to 100).
   * **Data access**: add the scopes `openid`, `.../auth/userinfo.email`
     and `https://www.googleapis.com/auth/gmail.send`.
4. **Clients > Create client**: application type **Desktop app**, name
   `imon`. Copy the **Client ID** and the **Client secret** (for desktop
   apps Google does not treat the secret as confidential: it is built into
   the app, as Google's documentation describes).
5. No redirect address needs to be registered: desktop clients accept
   `http://127.0.0.1:<any port>/oauth/callback` (Windows app) and
   `http://localhost:<port>/oauth/callback` (Chromebook / Linux window).

Things to know:

* In **Testing** status only the listed test users can sign in, and Google
  ends their sign-in after **7 days** (imon then asks to sign in again).
* To let everybody sign in, click **Publish app**. `gmail.send` is a
  *sensitive* scope: Google reviews the app (privacy policy, a short video of
  the sign-in; no paid security assessment, which only *restricted* scopes
  need). Until the review is done users see *"Google hasn't verified this
  app"* (Advanced > Go to imon) and at most 100 users can sign in.

## 2. Microsoft (Outlook.com, Hotmail, Microsoft 365)

1. Open <https://entra.microsoft.com/> (or the Azure portal) > **App
   registrations > New registration**:
   * Name: `imon`.
   * Supported account types: **Accounts in any organizational directory and
     personal Microsoft accounts**.
   * Redirect URI: platform **Public client/native (mobile & desktop)**,
     address `http://localhost/oauth/callback` (Microsoft accepts any port
     for `localhost`).
2. **API permissions > Add a permission > Microsoft Graph > Delegated**:
   `Mail.Send`, `offline_access`, `openid`, `email`.
3. Copy the **Application (client) ID** from *Overview*. There is no secret.

Things to know:

* Personal accounts can sign in right away. Organisations may require an
  administrator to approve apps ("admin consent"); **Publisher verification**
  (free, needs a Microsoft partner account) removes the *unverified* label.
* Microsoft renews the sign-in at each use; imon saves the renewed one. A
  sign-in unused for 90 days expires (a daily or weekly report keeps it alive).

## 3. Yahoo (optional)

Yahoo grants mail access (`mail-w`) only to applications it approves
(<https://developer.yahoo.com/> > *My Apps* > create an app, then request
access to the Mail API). Register the exact redirect addresses
`http://localhost:8976/oauth/callback` (Windows) and
`http://localhost:8008/oauth/callback` (Chromebook / Linux). Until Yahoo
approves the app, users use an app password, which imon explains step by step.

## 4. Putting the IDs into imon

**For testing without rebuilding**, put the IDs in `oauth-clients.json` in
imon's data folder (Windows: `%AppData%\imon`, Chromebook / Linux:
`~/.config/imon`), then restart imon:

```json
{
  "google":    {"client_id": "1234-abc.apps.googleusercontent.com", "client_secret": "GOCSPX-..."},
  "microsoft": {"client_id": "00000000-0000-0000-0000-000000000000"},
  "yahoo":     {"client_id": "...", "client_secret": "..."}
}
```

or set the environment variables `IMON_GOOGLE_CLIENT_ID`,
`IMON_GOOGLE_CLIENT_SECRET`, `IMON_MICROSOFT_CLIENT_ID`, `IMON_YAHOO_CLIENT_ID`,
`IMON_YAHOO_CLIENT_SECRET`.

**For the downloads**, add the same names as *repository secrets* (GitHub >
Settings > Secrets and variables > Actions). The release workflow passes them
to `go run ./tools/release`, which builds them into every download; a local
build does the same when the variables are set:

```bash
IMON_GOOGLE_CLIENT_ID=... IMON_GOOGLE_CLIENT_SECRET=... IMON_MICROSOFT_CLIENT_ID=... go run ./tools/release
```

The release tool prints which IDs it built in.

## 5. What to test

For each service: **Email settings > Use … > Sign in with …** → the browser
shows the provider's page → allow → back in imon the account appears →
**Send test email** → **Save** → **Email report** on the Reports tab → set an
automatic report and check it arrives. Also try: refusing the permission
(imon says so), removing imon's access in the account settings
(<https://myaccount.google.com/permissions>,
<https://account.live.com/consent/Manage>) and sending again (imon asks to
sign in again), and "Use an app password instead".

For automated tests without real accounts, `go build -tags imontest` builds
a copy of imon that takes fake providers from the environment
(`IMON_TEST_GOOGLE_AUTH_URL`, `IMON_TEST_GOOGLE_TOKEN_URL`,
`IMON_TEST_GMAIL_URL`, `IMON_TEST_BROWSER=1`; see
`internal/oauth/hooks_imontest.go`). Release builds never contain this.

## How it works (for reviewers)

* `internal/oauth`: PKCE (S256), a random `state` checked on the answer, a
  temporary listener on `127.0.0.1` only (Windows) or imon's own local window
  server (Chromebook / Linux), the token exchange and renewal.
* `internal/mailer`: sending through the Gmail API (`users.messages.send`),
  Microsoft Graph (`/me/sendMail` with the MIME message) or SMTP with
  XOAUTH2; an expired access token is renewed once; a withdrawn sign-in is
  reported as "sign in again".
* The refresh token is kept in `settings.json`: encrypted with Windows DPAPI
  on Windows; on Linux / Chromebooks the file is readable by the user only
  (`0600`). Access tokens stay in memory.
