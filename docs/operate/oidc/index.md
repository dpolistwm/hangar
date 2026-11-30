---
title: OIDC single sign-on for a self-hosted model hub
description: "Sign in to Hangar with any OpenID Connect provider, with PKCE, groups mapped to admins and Organisations, alongside local accounts."
---

# Sign in with OIDC

Hangar signs people in through any OpenID Connect provider, with PKCE, alongside or instead of local accounts. You can configure more than one provider.

## What every provider needs

1. In the provider, create a confidential web application (client) with:
   - the redirect URI `<public_url>/auth/oidc/<id>/callback`, where `<id>` is the provider ID you choose in Hangar, such as `https://hangar.example.com/auth/oidc/keycloak/callback`;
   - the `openid`, `profile` and `email` scopes, and a groups claim if you want to map groups.
2. Add the provider to Hangar's configuration:

```yaml
oidc:
  providers:
    - id: keycloak                    # in the callback URL; keep it stable
      name: Keycloak                  # on the sign-in button
      issuer: https://sso.example.com/realms/example
      client_id: hangar
      client_secret: ""               # better: set it in a secret, see below
      scopes: [openid, profile, email, groups]
      claims: {username: preferred_username, email: email, name: name, groups: groups}
      admin_groups: [hangar-admins]   # members become Instance admins
      org_mappings:
        - {group: ml-team, org: ml, role: write}
      auto_create_users: true         # create a User on first sign-in
```

As an environment variable, `oidc.providers` is a JSON array:

```sh
HANGAR_OIDC_PROVIDERS='[{"id":"keycloak","name":"Keycloak","issuer":"https://sso.example.com/realms/example","client_id":"hangar","client_secret":"...","scopes":["openid","profile","email","groups"],"auto_create_users":true}]'
```

Keep the variable in a secret, because it holds the client secret.

## Groups, admins and Organisations

- `admin_groups`: members of these groups become Instance admins on every sign-in, and stop being admins when they leave the group.
- `org_mappings`: members of a group become Members of an Organisation with a Role. Hangar creates the Organisation if it does not exist.
- `claims.groups`: the claim that lists groups. Some providers need a mapper or extra scope to include it; the provider pages say how.
- `email_domain_orgs`: users whose verified email is on one of `domains` become Members of the Organisation named by the domain's first label, with `role`. Hangar creates the Organisation if it does not exist. See [Organisations from email domains](#organisations-from-email-domains).

Users see on **Settings**, **Profile** which of their Roles a provider gives at sign-in, so they know that the Role changes at their next sign-in and not by hand.

### Organisations from email domains

```yaml
      email_domain_orgs:
        role: read
        domains: [example.com, example.com.br, example.org]
```

With this, `alice@example.com` and `bob@example.com.br` join the Organisation `example`, and `carol@example.org` joins it too: the name is the part of the domain before the first dot. Domains are matched exactly and in lowercase, so `sub.example.com` and `example.com.evil.io` match nothing. Each domain's first label must be a valid Organisation name that is not reserved; Hangar checks this at start-up.

- Only a verified email counts: the provider must say so in `email_verified`, or in the claim that `claims.email_verified` names. An email the user can edit could otherwise put them in any Organisation.
- The rule runs at every sign-in, together with `org_mappings`. When both give a Role in one Organisation, the higher one wins. A user whose email moves to another domain leaves the old Organisation at their next sign-in.
- Memberships an admin granted by hand are never changed or removed.
- A sign-in whose token has no groups claim, from a provider that has never sent one for that user, cannot tell which of the provider's Memberships came from groups. Hangar then adds the domain's Organisation and removes nothing; the next sign-in with a groups claim settles both rules. The page also lists each linked provider with the email it gave and when it was last used.

## Profile details

`profile_fields` shows details such as a job title or department on the user's **Settings**, **Profile** page. Each field has a label and the claim to read; a claim name with dots follows nested objects, such as `address.locality`.

```yaml
      profile_fields:
        - {label: Job title, claim: jobTitle}
        - {label: Department, claim: department}
      profile_url: https://graph.microsoft.com/v1.0/me?$select=jobTitle,department
```

Hangar reads each claim from the ID token and userinfo first. Many providers leave such details out of tokens, so `profile_url`, when set, names a JSON endpoint that Hangar calls once at each sign-in with the user's access token, for the fields still missing. Hangar keeps only those fields from the answer: nothing in it can change the username, email, groups or Roles. Hangar does not follow redirects from it, so the token goes only to the URL you set. A failed call does not stop sign-in; the fields it would have filled stay empty until the next sign-in.

Values are copied at every sign-in, shortened to 200 characters, and shown only to the user themselves, from the provider they signed in with last. A provider can set up to 10 fields. `claims` cannot read `hangar:profile`, where Hangar keeps the values from `profile_url`.

## Profile pictures

Users can upload a picture under **Settings**, **Profile**: a PNG or JPEG image of at most 2 MB and 16 megapixels, with 8-bit colour, which Hangar shrinks to 512 pixels and encodes again, dropping metadata such as a photo's location.

`picture_url` imports the picture from the provider instead, for users who have not uploaded one. Hangar calls it at each sign-in with the user's access token, without following redirects, and expects a PNG or JPEG image. A picture the user uploads always wins, and the import stops; if they remove it, the next sign-in imports again. A failed call keeps the current picture and does not stop sign-in.

## Local accounts alongside OIDC

With OIDC on, you can turn off password sign-in (`security.local_login: false`). The bootstrap admin can still sign in with a password, as a break-glass account if the provider is down.

People who already have a local account can link a provider under **Settings**, **Profile**, **Sign-in providers**.

## Names, emails and passwords

Hangar copies the display name and email from the provider's claims only when it creates a User, on the first sign-in, and treats the email as confirmed only when the claims mark it verified (`email_verified`). After that they belong to the User, who can change them under **Settings**, **Profile**; later sign-ins do not overwrite them. A new email a user types waits for the confirmation link an admin sends to it, like anyone's.

A first sign-in whose verified email belongs to an existing User is refused until that User signs in and links the provider. Only a verified email counts: one a user typed and never confirmed blocks nobody. Admin groups and Organisation mappings are the only things Hangar takes from the provider at every sign-in.

A User that OIDC created has no Hangar password, so **Settings**, **Profile** tells them to change their password with the provider, and `POST /api/hangar/v1/me/password` answers 403. A local User who links a provider keeps their Hangar password and can still change it.

## Providers

[Keycloak](keycloak.md), [Authentik](authentik.md), [Microsoft Entra ID](entra-id.md), [Google](google.md), [Okta](okta.md), [GitLab](gitlab.md) and [UniFi Identity](unifi.md). Any other OpenID Connect provider works the same way.
