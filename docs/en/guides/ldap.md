English | [繁體中文](../../guides/ldap.md)

# LDAP sign-in

The sign-in page uses a local account by default. Choose "LDAP", enter the tenant ID, directory account and password, and select "Sign in with LDAP". Enterprise sign-in still uses OIDC. When LDAP fails, no other method is tried.

## Deployment settings

Each API instance supports one LDAPS directory. This is a synthetic example.

```sh
CHARLOTTE_LDAP_URL=ldaps://directory.example.test:636
CHARLOTTE_LDAP_BASE_DN=ou=people,dc=example,dc=test
CHARLOTTE_LDAP_TENANTS=west,east
CHARLOTTE_LDAP_CA_FILE=/etc/charlotte/example-ca.pem
```

The first three are required. The URL has only the scheme, host and an optional port, which defaults to 636. The tenant allowlist is comma-separated and takes no wildcards. Without a CA file, the system trust store is used. With one, only the certificates in that PEM file are trusted. LDAP is off when none of the four is set. The API does not start when the settings are incomplete.

Serve the sign-in page and API over HTTPS. The backend verifies the directory's certificate and host name with TLS 1.2 or later, then does an LDAP v3 simple bind as `uid=<escaped account>,<BASE_DN>`. Connection, handshake and bind share a 5-second limit and never fall back to plain text.

## Provisioning and withdrawing access

1. Create the `principals` row in advance. Set `issuer` to the full LDAPS URL from the settings and `subject` to the directory account exactly as written. The comparison is case-sensitive, and a URL with an explicit port is a different issuer from one without. Display names are not used for matching.
2. In each approved tenant, bind the identity with `directory(tenant_id, principal_id)`. For an LDAP-only account, leave `username` and `password_hash` NULL. Create a valid `memberships` row and grant roles and teams as needed. There is no need to enable local sign-in or change tables.
3. Removing a tenant from the allowlist or disabling the directory account only prevents later sign-ins. To revoke existing sessions, disable the member in Charlotte.

`POST /api/v1/auth/ldap` uses the same Login JSON, `X-Charlotte-CSRF: 1`, session response and session cookie as local sign-in. An empty password returns 400 and a missing CSRF header 403. Wrong credentials, an unapproved tenant or no valid membership return 401. TLS or connection failures return 503. Sign-out is still `POST /api/v1/auth/logout`.
