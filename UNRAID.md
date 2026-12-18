# Purgatorius Web on Unraid

Purgatorius Web is an unofficial fork of [Purgatorius](https://github.com/louis49/purgatorius),
the mailbox treemap and cleanup tool written by louis49. The original is a desktop
application for Gmail. This fork adds:

- Outlook, Hotmail and Live mailboxes, and other IMAP mailboxes (Orange, Free,
  Infomaniak, or any server you describe);
- a web version: the application runs in your browser, over HTTPS, behind a login page;
- separate spaces for several people on the same server;
- a phone layout;
- junk, unsubscribe, blocked senders, a Newsletters screen, and reporting to
  [Signal Spam](https://www.signal-spam.fr) (a French anti-spam service).

The interface is in English and French. Licence: AGPL-3.0-or-later, like the original. The
technical notes of the fork are in [FORK.md](FORK.md) (French).

## What it does with your mail

- It reads message headers (sender, subject, date, size, folder) and keeps them in a
  cache in the appdata folder. Message text is read only when you ask for a preview or
  a search in the text.
- Nothing is deleted without a confirmation. Messages first go to a holding area in the
  application (the "Purgatory"); only then do you send them to the mailbox Trash.
- The container talks to your mail providers. It contacts Signal Spam, an unsubscribe
  address or a link only when you ask it to. There is no telemetry. Details:
  [PRIVACY.md](PRIVACY.md).

## Install

From the Apps tab of Unraid, search for "Purgatorius Web" and install it.

Until it is listed there, add the template by hand, from the Unraid terminal:

```bash
wget -O /boot/config/plugins/dockerMan/templates-user/my-Purgatorius-Web.xml \
  https://raw.githubusercontent.com/killforby/purgatorius-web/main/templates/purgatorius-web.xml
```

Then Docker tab, "Add Container", and choose "Purgatorius-Web" in the "Template" list.

| Setting | Value | Notes |
|---|---|---|
| Web interface (HTTPS) | `8443` | Any free port of the server. |
| Appdata | `/mnt/user/appdata/purgatorius-web` | Everything the application keeps. |
| Administrator name | `admin` | The name you sign in with. |
| Administrator password | (yours) | At least 8 characters. The container refuses to start without it. |
| Microsoft application ID | (empty) | Advanced. See "Outlook, Hotmail and Live" below. |

The container runs as `99:100` (`nobody:users`), not as root.

## First start

1. Open `https://YOUR-SERVER:8443`. The certificate is self-signed: the browser shows a
   warning the first time, accept it once.
2. Sign in with the administrator name and password.
3. Add a mailbox:
   - **Gmail**: an app password (Google account, Security, 2-Step Verification, App
     passwords), with IMAP enabled in Gmail settings.
   - **Outlook, Hotmail, Live**: the application shows a code to enter on a Microsoft
     page, where you sign in. Your Microsoft password never goes through the
     application.
   - **Other IMAP mailbox**: server, port and password. Actions that change the mailbox
     are offered only when the server itself designates its Trash folder.
4. The first synchronization reads the headers of the whole mailbox. It can take several
   minutes for a large one.

## Outlook, Hotmail and Live

Microsoft wants to know which application is asking to sign in, through an "application
(client) ID". The image comes with the one registered for this project: on the Microsoft
sign-in page the application is named "Purgatorius Web". There is nothing to set up.

- Personal accounts (Outlook.com, Hotmail, Live) approve the access themselves.
- Work or school accounts (Microsoft 365) may need the approval of an administrator of
  their organization, as for any application from a publisher Microsoft has not verified.
- The access is limited to reading and sorting the mailbox over IMAP. You can remove it
  at any time from your Microsoft account ("Apps and services you've given access to").

To use your own ID instead (free; it needs a Microsoft Entra directory, which a free
Azure account gives you), put it in the "Microsoft application ID" setting of the
container:

1. On `https://entra.microsoft.com`: Applications, App registrations, "New registration".
2. Supported account types: any Entra ID tenant and personal Microsoft accounts. Leave
   the redirect URI empty.
3. Copy the "Application (client) ID" of the page that opens.
4. Authentication: add the platform "Mobile and desktop applications" with the redirect
   URI `https://localhost`, and set "Allow public client flows" to Yes.
5. API permissions: Microsoft Graph, Delegated permissions, `IMAP.AccessAsUser.All`
   and `offline_access`.

Do not create a client secret: none is used.

Changing the ID means linking the Outlook mailboxes again. The map and the Purgatory are
kept.

## Several people

The administrator (the account of the container) creates the others: Administration,
"Users" tab, with a name and a temporary password. Each person chooses their own
password at first sign-in and gets a separate space: their mailboxes, cache, history,
settings and Signal Spam account. Up to ten people besides the administrator.

The administrator cannot see the mailboxes of the others in the interface. Whoever
administers the server itself can read everything in the appdata folder.

## On a phone

Open the same address in the phone browser. On a narrow screen the interface switches to
one column: a menu drawer, the map or the same blocks as a list, actions in a bottom
bar, a long press for the message menu, and the Back button closes what is open.

## Security

- Use it on your local network or through a VPN. Do not expose it directly to the
  Internet: the interface can move and delete mail.
- The appdata folder holds mailbox passwords and sign-in tokens, unencrypted (in files
  readable by the container account only), the caches and the certificate key. Do not
  share it, and back it up like any private data. On Unraid the container account is
  `nobody`, the same as other containers and network shares: do not export the
  `appdata` share over the network.
- Keep the container up to date. Each published version is rebuilt with the latest
  security fixes of Go; an installed image does not update itself.
- Sign-in attempts are limited, sessions last 30 days after their last use, and every
  call needs a session. Details in FORK.md, "Ce qui protège l'accès" and "Relecture de
  sécurité" (what a security review found and fixed in 1.0.1, and what remains).
- Behind a reverse proxy: the container speaks HTTPS with its self-signed certificate, so
  the proxy must use an `https` upstream and accept that certificate. The sign-in
  limiter then sees the address of the proxy, not of each visitor.

## If the container does not start

Look at its log (Docker tab, click the icon, "Logs"). The two usual causes:

- No password, or one shorter than 8 characters: set "Administrator password".
- `permission denied` on the data folder: the appdata folder must belong to the account
  of the container, `99:100`. From the Unraid terminal, with your own path:

  ```bash
  chown -R 99:100 /mnt/user/appdata/purgatorius-web
  ```

## Update and backup

Updating the container keeps everything: all data is in the appdata folder. To back up
or move the application, stop the container and copy that folder.

## Support

Questions and problems: [GitHub issues](https://github.com/killforby/purgatorius-web/issues).
Please do not report problems of this fork to the original project.

## Credits

Purgatorius is the work of [louis49](https://github.com/louis49/purgatorius). If you
find the application useful, the donation links are in the original README.
