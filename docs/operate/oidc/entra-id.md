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

## Organisations from email domains

Entra sends no `email_verified` claim, and Microsoft says the `email` claim "isn't guaranteed to be correct, and is mutable over time - never use it for authorization" ([ID token claims](https://learn.microsoft.com/entra/identity-platform/id-token-claims-reference), [optional claims](https://learn.microsoft.com/entra/identity-platform/optional-claims-reference)). For `email_domain_orgs`, use the optional claim `xms_edov` instead. Microsoft's [optional claims reference](https://learn.microsoft.com/entra/identity-platform/optional-claims-reference) describes it as follows: "An email is considered to be domain verified if it belongs to the tenant where the user account resides and the tenant admin has done verification of the domain. Also, the email must be from a Microsoft account (MSA), a Google account, or used for authentication using the one-time passcode (OTP) flow. Facebook and SAML/WS-Fed accounts **do not** have verified domains."

1. Under **Token configuration**, **Add optional claim**, token type **ID**, add `email` and `xms_edov`. Microsoft returns `xms_edov` only together with `email`.
2. Tell Hangar to read the verification from it:

```yaml
      claims: {username: preferred_username, email: email, name: name, groups: groups, email_verified: xms_edov}
      email_domain_orgs:
        role: read
        domains: [example.com, example.com.br]
```

`claims.email_verified` also decides which emails Hangar trusts when it links a first sign-in to an existing User, so with `xms_edov` that check works for Entra too.

Microsoft's description of `xms_edov` does not say plainly which kinds of account get `xms_edov: true`: members of your own tenant, or guests, who are users from other organisations invited to your tenant (the optional claim `acct` is `1` for them). So do not rely on it until you have read real ID tokens: sign in once as a member and once as a guest from each organisation, and check `email` and `xms_edov` in the token, for example by pasting the token into a JWT decoder such as [jwt.ms](https://jwt.ms). A user without `xms_edov: true` joins no Organisation by domain; give such users an Organisation with `org_mappings` and a group instead.
