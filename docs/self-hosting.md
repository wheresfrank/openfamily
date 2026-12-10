# Self-hosting OpenFamily

Production checklist for operators. The README [Quick start](../README.md#quick-start)
is enough for a laptop. Use this before you invite a family onto a VPS or NAS
that is reachable from the internet.

## Before `docker compose up`

1. Copy `.env.example` to `.env`. Do not commit `.env`.
2. Set `APP_ENV=production`.
3. Set `JWT_SECRET` to at least 32 random bytes (`openssl rand -base64 48`).
4. Set `POSTGRES_PASSWORD` (and `DATABASE_URL` with `sslmode=require` if Postgres
   is not on the Compose network).
5. Set `SITE_ADDRESS=openfamily.example.com` (Caddy will request a certificate).
6. Set `PLATFORM_ADMIN_EMAIL` and `PLATFORM_ADMIN_PASSWORD`. This creates the
   first admin and **closes open registration** (invite codes required).
7. Set `TLS_BEHIND_PROXY=true` (Compose default) so the API accepts HTTP from
   Caddy on the private network.

Step 5 in detail — DNS records, certificate behavior, and troubleshooting — is
covered in [custom-domain.md](custom-domain.md). The admin panel's
**Settings → Custom domain** card runs live DNS and HTTPS checks against your
setup.

## Android push (ntfy)

Do **not** publish ntfy on `0.0.0.0:2586`. Current Compose binds loopback only.

For phones on the public internet:

```bash
PUSH_ADDRESS=push.example.com
NTFY_BASE_URL=https://push.example.com
CADDYFILE=Caddyfile.with-push
```

Install the [ntfy Android app](https://ntfy.sh/) on each phone. UnifiedPush
registration is silent; if alerts never arrive, ntfy is usually missing.

## External location reporting (OwnTracks HTTP)

When another app collects GPS fixes, it can send them to OpenFamily through
`POST https://openfamily.example.com/owntracks`. Use HTTPS and an
`Authorization: Basic …` header: the username is a registered OpenFamily
**device UUID**, and the password is that device's **ingest key**. Do not put
credentials in the URL or use an account password or JWT. The device's owner
receives the fix; `tid`, `X-Limit-U`, `X-Limit-D`, and `X-Limit-TID` do not select
an OpenFamily user or device.

Use a dedicated device registration for each reporting phone. As the intended
owner, register it with the authenticated `POST /devices` endpoint (for example,
with `{"platform":"android","name":"Colota"}`). Save the returned `id` and
`ingest_key` securely; the plaintext key is shown only when issued. If you lose
it, authenticated `POST /devices/{id}/ingest-key` issues a replacement and
invalidates the old key. Do not rotate an active native app's key just to set up
a separate reporter.

For [Colota Forwarder](https://colota.app/docs/integrations/forwarder-reference/),
add one target per reporting device, with a matching `FILTER_TID` when routing
multiple phones. Use the next available target number:

```dotenv
TARGET_1_URL=https://openfamily.example.com/owntracks
TARGET_1_TYPE=owntracks
TARGET_1_AUTH="Basic <base64-of-device-uuid-colon-ingest-key>"
TARGET_1_BATCH_MODE=latest
# Optional: match this phone's incoming Colota tracker ID when sharing a forwarder.
# TARGET_1_FILTER_TID=phone1
```

The Base64 value encodes `device-uuid:ingest-key` and is itself a credential.
Keep the Forwarder's `.env` private. `latest` selects the newest point in a
batch; individual reports are still sent individually.

The endpoint accepts one unencrypted `_type: "location"` object per request,
with numeric `lat` and `lon` and a positive integer `tst` (Unix seconds).
Optional `acc`, `alt`, `vel`, `cog`, and `batt` map to the normal location fields;
`vel` is converted from km/h to m/s. Other OwnTracks message types return `400`.
This is live reporting, not a history import, MQTT broker, or OwnTracks friends
and commands service. The normal freshness window (15 minutes old to 5 minutes
in the future), per-user rate limit, and stationary deduplication apply.
Accepted fixes, stationary fixes, and otherwise valid replays no newer than the
user's last stored fix all return `200` with `[]`; replayed fixes do not update
location or presence. Native OpenFamily reporting is unchanged.

## Map tiles

Default street tiles are public OSM; satellite is Esri. Those hosts see the
viewport. To use another raster provider (API key goes in the URL):

```bash
TILE_URL=https://tiles.example.com/{z}/{x}/{y}.png?api_key=xxx
SATELLITE_TILE_URL=
```

The API returns these on `GET /config`. The generic APK does not need a rebuild.
A key in `TILE_URL` is visible to every phone.

## Optional SMS

Set `TWILIO_*` and `PUBLIC_BASE_URL=https://openfamily.example.com` so SOS
messages carry a share link instead of raw coordinates. The same values can
be saved on the admin **Settings** page; a saved row overrides empty env
values without restarting. Emergency contacts appear in the app only when
SMS is configured.

## Backups and disk encryption

- Volume `pgdata` is the family database. Snapshot it. Schedule `pg_dump`.
- Enable host disk encryption (LUKS, Synology volume encryption, cloud disk
  encryption). The app does not encrypt rows itself.
- Keep `app/android/upload-keystore.jks` (or CI signing secrets) backed up.
  Losing the keystore forces every phone to uninstall before they can update.

## Family setup (give this to members)

1. Install the Android APK from the admin **Builds** page (or the GitHub
   Release).
2. Enter `https://openfamily.example.com` and Connect.
3. Create an account (invite code if the server requires one).
4. Allow **Always** location, notifications, and the battery exemption.
5. Install **ntfy** so alerts arrive when the app is closed.
