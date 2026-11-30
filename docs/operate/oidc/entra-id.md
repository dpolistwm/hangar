---
title: Single sign-on with Microsoft Entra ID (OIDC)
description: "Set up sign-in to Hangar with Microsoft Entra ID as the OpenID Connect provider: register an app, create a client secret and configure Hangar."
---

# OIDC with Microsoft Entra ID

1. In the Entra admin centre, open **App registrations**, **New registration**:
   - Redirect URI, platform **Web**: `https://hangar.example.com/auth/oidc/entra/callback`.
2. Under **Certificates & secrets**, create a client secret.
3. Under **Token configuration**, **Add groups claim**, choose **Security groups** and, for the ID token, **Group ID** (or **sAMAccountName** for groups synced from Active Directory).
4. Configure Hangar:

```yaml
oidc:
  providers:
    - id: entra
      name: Microsoft
      issuer: https://login.microsoftonline.com/<tenant ID>/v2.0
      client_id: <application (client) ID>
      scopes: [openid, profile, email]
      claims: {username: preferred_username, email: email, name: name, groups: groups}
      admin_groups: [<object ID of the admins group>]
      org_mappings:
        - {group: <object ID of a group>, org: ml, role: write}
      auto_create_users: true
```

Entra sends group object IDs, not names, so use the IDs in `admin_groups` and `org_mappings`. `preferred_username` is the user principal name, such as `alice@example.com`. Hangar usernames cannot contain `@`, so if sign-in reports an invalid username, map `claims.username` to a claim without one, such as an optional `login_hint` or a custom claim with the user's alias.

People in more than 200 groups get no `groups` claim in the token; give Hangar's application an assignment to the groups that matter, or use app roles.

## Job title, department and office

Entra does not put job title, department or office in tokens. Hangar can read them from Microsoft Graph at each sign-in:

1. In the app registration, under **API permissions**, check that **Microsoft Graph**, **Delegated permissions**, **User.Read** is listed. New registrations have it.
2. Make sure users can consent to it. Where the tenant's policy lets users consent to apps themselves, each user approves it at their first sign-in. Otherwise, an administrator selects **Grant admin consent** on the same page.
3. Add `User.Read` to `scopes` and point `profile_url` at the user's Graph profile.

```yaml
      scopes: [openid, profile, email, User.Read]
      profile_fields:
        - {label: Job title, claim: jobTitle}
        - {label: Department, claim: department}
        - {label: Office, claim: officeLocation}
      profile_url: https://graph.microsoft.com/v1.0/me?$select=jobTitle,department,officeLocation
```

See [Profile details](index.md#profile-details).

## Profile pictures

With the same `User.Read` permission, Hangar can import each user's Microsoft 365 photo at sign-in, for users who have not uploaded their own:

```yaml
      picture_url: https://graph.microsoft.com/v1.0/me/photos/240x240/$value
```

Users without a photo get a 404 from Graph, and keep their initial. See [Profile pictures](index.md#profile-pictures).
