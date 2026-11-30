-- Where a Namespace's avatar came from: "upload" when the user chose it,
-- "oidc" when Hangar imported it from an OIDC provider's picture_url at
-- sign-in. An import never replaces an upload. NULL with no avatar.
ALTER TABLE namespaces ADD COLUMN avatar_source text;
