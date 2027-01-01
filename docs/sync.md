# Sync with your own server

`windgate-sync` is a small server that keeps your vault in sync between devices. It stores one encrypted file per person. Your hosts, passwords and private keys are encrypted on the device with a key that never reaches the server.

You sign in with an account of the server, with your own identity provider (Keycloak, Authentik, Zitadel…), or offer both.

## Install

You need Docker and a domain with HTTPS. Windgate refuses plain `http` addresses, except on `localhost`.

```sh
git clone https://github.com/windgatesh/windgate
cd windgate/packaging/sync
echo "WINDGATE_SYNC_URL=https://sync.example.com" > .env
docker compose up -d --build
```

The server listens on `127.0.0.1:8080`. Put your reverse proxy in front of it. With Caddy this is enough:

```
sync.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

## Accounts of the server

```sh
docker compose exec sync /windgate-sync user add ana
docker compose exec sync /windgate-sync user list
docker compose exec sync /windgate-sync user password ana
docker compose exec sync /windgate-sync user remove ana
```

Changing a password signs out the devices of that account. Removing an account deletes its vault.

## Keycloak

1. In your realm, open **Clients › Create client**. Type **OpenID Connect**, client ID `windgate`.
2. Leave **Client authentication** off, and only **Standard flow** on.
3. In **Valid redirect URIs** add these two, for computers and for phones:
   - `http://127.0.0.1/*`
   - `com.windgatesh.windgate:/signin`
4. In the client, open **Advanced** and set **Proof Key for Code Exchange Code Challenge Method** to `S256`.
5. Add the address of the realm and the client ID to `.env`, then run `docker compose up -d`:

```sh
WINDGATE_SYNC_OIDC_NAME=Keycloak
WINDGATE_SYNC_OIDC_ISSUER=https://id.example.com/realms/home
WINDGATE_SYNC_OIDC_CLIENT_ID=windgate
```

Everyone who can sign in to that client can keep a vault on the server. People need the `offline_access` role, which Keycloak gives by default, so that Windgate stays signed in.

Any other OpenID Connect provider works the same way: a public client with PKCE, those redirect addresses and the `offline_access` scope.

## In Windgate

Open **Settings › Profile**, write the address of your server and choose how to sign in. On the first device you choose the encryption key. On the others you enter the same one. Nobody can recover it, so keep it somewhere safe.

## Settings

| Variable | |
| --- | --- |
| `WINDGATE_SYNC_URL` | Public address of the server. Required. |
| `WINDGATE_SYNC_ACCOUNTS` | `false` turns off the accounts of the server. |
| `WINDGATE_SYNC_OIDC_NAME` | Name shown for your provider. `SSO` by default. |
| `WINDGATE_SYNC_OIDC_ISSUER` | Address of your provider, exactly as it announces itself. |
| `WINDGATE_SYNC_OIDC_CLIENT_ID` | Client ID in your provider. |
| `WINDGATE_SYNC_LISTEN` | `:8080` by default. |
| `WINDGATE_SYNC_DATA` | `/data` in the image. |
| `WINDGATE_SYNC_TOKEN_LIFETIME` | `10m` by default. |

## Backups

Everything is in the `data` volume. Stop the container before you copy it.
