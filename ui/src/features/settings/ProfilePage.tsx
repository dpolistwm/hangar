import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSearch } from "@tanstack/react-router";
import { Fragment, useEffect, useRef, useState } from "react";
import { api, rawFetch } from "@/api/client";
import type { Me } from "@/api/types";
import { PageShell } from "@/components/PageShell";
import { Avatar } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/form";
import { InlineError } from "@/components/ui/states";
import { useToast } from "@/components/ui/toast";
import { formatDate, formatDateTime, relativeTime } from "@/lib/format";
import { ApiError, fieldErrors, unwrap, unwrapEmpty } from "@/lib/problem";
import { meKey, useMe } from "@/lib/session";

/** A time as "3 days ago", with the exact time on hover. */
function When({ iso }: { iso: string }) {
  return (
    <time dateTime={iso} title={formatDateTime(iso)} className="tabular">
      {relativeTime(iso)}
    </time>
  );
}

/** The name of a linked provider, or its ID when it is not linked. */
function providerName(me: Me, id: string): string {
  return me.identities.find((i) => i.provider === id)?.provider_name ?? id;
}

/**
 * The user's account: username, role and last sign-in, their
 * Organisations, their display name and email, their password, and their
 * sign-in providers (W8 8, 05-auth.md). Roles that a provider's groups give
 * say so, because they change at the next sign-in, not by hand.
 */
export function ProfilePage() {
  const me = useMe();
  const search = useSearch({ strict: false }) as { linked?: string };
  const providers = useQuery({
    queryKey: ["auth", "providers"],
    queryFn: async () => unwrap(await api.GET("/auth/providers")),
  });
  const link = useMutation({
    mutationFn: async (provider: string) => {
      const res = await rawFetch(`/auth/oidc/${encodeURIComponent(provider)}/link`, {
        method: "POST",
      });
      const body = (await res.json().catch(() => undefined)) as
        | { authorize_url?: string }
        | undefined;
      if (!res.ok || !body?.authorize_url)
        throw new ApiError(res.status, undefined, "Linking could not start. Try again.");
      window.location.assign(body.authorize_url);
    },
  });
  const u = me.data;
  if (!u) return null;
  const unlinked = (providers.data?.providers ?? []).filter(
    (p) => !u.identities.some((i) => i.provider === p.id),
  );
  return (
    <PageShell title="Profile" subtitle="Your account on this Instance.">
      {search.linked ? (
        <p
          role="status"
          className="rounded-md border border-ok/30 bg-ok-soft px-3 py-2 text-sm text-ok"
        >
          Linked your {search.linked} account. You can sign in with it now.
        </p>
      ) : null}
      <dl className="grid max-w-xl gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
        <dt className="text-muted">Username</dt>
        <dd className="font-mono">{u.username}</dd>
        {u.profile_fields.map((f) => (
          <Fragment key={f.label}>
            <dt className="text-muted">{f.label}</dt>
            <dd>{f.value}</dd>
          </Fragment>
        ))}
        <dt className="text-muted">Role</dt>
        <dd>
          {u.is_admin ? <Badge tone="accent">Instance admin</Badge> : "User"}
          {u.admin_from_provider ? (
            <span className="ml-2 text-muted">
              from your {providerName(u, u.admin_from_provider)} groups
            </span>
          ) : null}
        </dd>
        <dt className="text-muted">Last sign-in</dt>
        <dd>{u.last_login_at ? <When iso={u.last_login_at} /> : "Never"}</dd>
      </dl>
      {u.orgs.length ? (
        <section aria-labelledby="orgs" className="max-w-xl space-y-2">
          <h2 id="orgs" className="font-semibold">
            Organisations
          </h2>
          <ul className="divide-y divide-line rounded-md border border-line text-sm">
            {u.orgs.map((o) => (
              <li key={o.name} className="flex flex-wrap items-baseline gap-x-2 px-3 py-2">
                <span className="font-medium">{o.display_name || o.name}</span>
                <span className="text-muted">{o.role}</span>
                {o.source === "oidc" && o.source_provider ? (
                  <span className="text-xs text-muted">
                    from your {providerName(u, o.source_provider)} groups
                  </span>
                ) : null}
              </li>
            ))}
          </ul>
        </section>
      ) : null}
      <PictureForm me={u} />
      <ProfileForm me={u} />
      <PasswordForm me={u} />
      {u.identities.length || unlinked.length ? (
        <section aria-labelledby="linked" className="max-w-xl space-y-2">
          <h2 id="linked" className="font-semibold">
            Sign-in providers
          </h2>
          {u.identities.length ? (
            <ul className="divide-y divide-line rounded-md border border-line text-sm">
              {u.identities.map((i) => (
                <li key={i.id} className="space-y-0.5 px-3 py-2">
                  <p>
                    <span className="font-medium">{i.provider_name}</span>
                    {i.email ? <span className="ml-2 font-mono text-muted">{i.email}</span> : null}
                  </p>
                  <p className="text-xs text-muted">
                    Linked {formatDate(i.linked_at)}.{" "}
                    {i.last_login_at ? (
                      <>
                        Last used <When iso={i.last_login_at} />.
                      </>
                    ) : (
                      "Not used yet."
                    )}
                  </p>
                </li>
              ))}
            </ul>
          ) : null}
          {unlinked.length ? (
            <>
              <p className="text-sm text-muted">
                Link a provider to sign in with it as this account.
              </p>
              <div className="flex flex-wrap gap-2">
                {unlinked.map((p) => (
                  <Button key={p.id} onClick={() => link.mutate(p.id)} disabled={link.isPending}>
                    Link {p.name}
                  </Button>
                ))}
              </div>
            </>
          ) : null}
          <InlineError error={link.error} />
        </section>
      ) : null}
    </PageShell>
  );
}

/**
 * The profile picture: upload a PNG or JPEG (PUT /me/avatar) or remove it.
 * A picture imported from a sign-in provider says so, because uploading one
 * stops the import.
 */
function PictureForm({ me }: { me: Me }) {
  const qc = useQueryClient();
  const toast = useToast();
  const file = useRef<HTMLInputElement>(null);
  const upload = useMutation({
    mutationFn: async (f: File) => {
      const res = await rawFetch("/api/hangar/v1/me/avatar", {
        method: "PUT",
        headers: { "Content-Type": f.type },
        body: f,
      });
      const body = (await res.json().catch(() => undefined)) as
        | (Me & { detail?: string })
        | undefined;
      if (!res.ok || !body)
        throw new ApiError(
          res.status,
          undefined,
          body?.detail ?? "The picture could not be saved.",
        );
      return body;
    },
    onSuccess: (updated) => {
      qc.setQueryData(meKey, updated);
      toast("Picture saved.");
    },
  });
  const remove = useMutation({
    mutationFn: async () => unwrap(await api.DELETE("/me/avatar")),
    onSuccess: (updated) => {
      qc.setQueryData(meKey, updated);
      toast("Picture removed.");
    },
  });
  const busy = upload.isPending || remove.isPending;
  return (
    <section aria-labelledby="picture" className="max-w-xl space-y-2">
      <h2 id="picture" className="font-semibold">
        Picture
      </h2>
      <div className="flex items-center gap-4">
        <Avatar name={me.username} src={me.avatar_url} size="lg" />
        <div className="space-y-2">
          <p className="text-sm text-muted">
            {me.avatar_source === "oidc"
              ? "From your sign-in provider. Upload your own to use it instead."
              : "A PNG or JPEG image, at most 2 MB and 16 megapixels. Hangar shrinks it to 512 pixels."}
          </p>
          <div className="flex flex-wrap gap-2">
            <input
              ref={file}
              id="picture-file"
              type="file"
              accept="image/png,image/jpeg"
              className="sr-only"
              onChange={(e) => {
                const f = e.currentTarget.files?.[0];
                if (f) upload.mutate(f);
                e.currentTarget.value = "";
              }}
            />
            <Button size="sm" disabled={busy} onClick={() => file.current?.click()}>
              Upload a picture
            </Button>
            {me.avatar_url ? (
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => remove.mutate()}>
                Remove
              </Button>
            ) : null}
          </div>
        </div>
      </div>
      <InlineError error={upload.error ?? remove.error} />
    </section>
  );
}

/**
 * Display name and email, saved with PATCH /me. A new email waits as
 * `pending_email` until the confirmation link an admin sends to it is used.
 */
function ProfileForm({ me }: { me: Me }) {
  const qc = useQueryClient();
  const toast = useToast();
  // The server shows the username when no display name is set.
  const savedName = me.display_name === me.username ? "" : me.display_name;
  const savedEmail = me.email ?? "";
  const [name, setName] = useState(savedName);
  const [email, setEmail] = useState(savedEmail);
  useEffect(() => {
    setName(savedName);
    setEmail(savedEmail);
  }, [savedName, savedEmail]);
  const save = useMutation({
    mutationFn: async (body: { display_name?: string; email?: string }) =>
      unwrap(await api.PATCH("/me", { body })),
    onSuccess: (updated, body) => {
      qc.setQueryData(meKey, updated);
      // The field shows the email in use; a new one shows as pending.
      setEmail(updated.email ?? "");
      toast(
        body.email !== undefined && updated.pending_email
          ? "Profile saved. Your new email waits for confirmation."
          : "Profile saved.",
      );
    },
  });
  const errs = fieldErrors(save.error);
  const changed = name.trim() !== savedName || email.trim() !== savedEmail;
  return (
    <form
      aria-labelledby="profile-details"
      className="max-w-xl space-y-3"
      onSubmit={(e) => {
        e.preventDefault();
        // Send only what changed: sending the current email would cancel
        // a pending change.
        save.mutate({
          ...(name.trim() !== savedName ? { display_name: name.trim() } : {}),
          ...(email.trim() !== savedEmail ? { email: email.trim() } : {}),
        });
      }}
    >
      <h2 id="profile-details" className="font-semibold">
        Name and email
      </h2>
      {me.pending_email ? (
        <div
          role="status"
          className="space-y-2 rounded-md border border-line bg-raised px-3 py-2 text-sm"
        >
          <p>
            Your new email, <span className="font-mono">{me.pending_email}</span>, waits for
            confirmation. Ask an admin to send a confirmation link to it, then open the link. Until
            then your email stays{" "}
            {me.email ? <span className="font-mono">{me.email}</span> : "unset"}.
          </p>
          <Button
            size="sm"
            variant="ghost"
            disabled={save.isPending}
            onClick={() => save.mutate({ email: savedEmail })}
          >
            Cancel the change
          </Button>
        </div>
      ) : null}
      <Field
        label="Display name"
        hint="Shown instead of your username. Leave it empty to show your username."
        error={errs.display_name}
      >
        {(p) => (
          <Input
            {...p}
            autoComplete="name"
            maxLength={100}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        )}
      </Field>
      <Field
        label="Email"
        hint="Optional. A new address takes effect when you open the confirmation link an admin sends to it."
        error={errs.email}
      >
        {(p) => (
          <Input
            {...p}
            type="email"
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        )}
      </Field>
      {save.error && !errs.display_name && !errs.email ? <InlineError error={save.error} /> : null}
      <Button type="submit" variant="primary" disabled={!changed || save.isPending}>
        Save profile
      </Button>
    </form>
  );
}

/** Changes the password with POST /me/password, which needs this session. */
function PasswordForm({ me }: { me: Me }) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [mismatch, setMismatch] = useState(false);
  const change = useMutation({
    mutationFn: async () =>
      unwrapEmpty(
        await api.POST("/me/password", {
          body: { current_password: current, new_password: next },
        }),
      ),
    onSuccess: () => {
      setCurrent("");
      setNext("");
      setConfirm("");
    },
  });
  if (!me.has_password) {
    return (
      <section aria-labelledby="password" className="max-w-xl space-y-2">
        <h2 id="password" className="font-semibold">
          Password
        </h2>
        <p className="text-sm text-muted">
          You sign in with a sign-in provider, so your account has no Hangar password. Change your
          password with your provider.
        </p>
      </section>
    );
  }
  const errs = fieldErrors(change.error);
  return (
    <form
      aria-labelledby="password"
      className="max-w-xl space-y-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (next !== confirm) {
          setMismatch(true);
          return;
        }
        setMismatch(false);
        change.mutate();
      }}
    >
      <h2 id="password" className="font-semibold">
        Password
      </h2>
      {change.isSuccess ? (
        <p
          role="status"
          className="hg-enter rounded-md border border-ok/30 bg-ok-soft px-3 py-2 text-sm text-ok"
        >
          Password changed. Your other sessions are signed out; this one stays signed in. Tokens
          keep working.
        </p>
      ) : null}
      <Field label="Current password" error={errs.current_password}>
        {(p) => (
          <Input
            {...p}
            type="password"
            required
            autoComplete="current-password"
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
          />
        )}
      </Field>
      <Field
        label="New password"
        hint="At least 10 characters, and not a common password."
        error={errs.new_password}
      >
        {(p) => (
          <Input
            {...p}
            type="password"
            required
            autoComplete="new-password"
            value={next}
            onChange={(e) => setNext(e.target.value)}
          />
        )}
      </Field>
      <Field
        label="Confirm new password"
        error={mismatch ? "The new passwords do not match." : undefined}
      >
        {(p) => (
          <Input
            {...p}
            type="password"
            required
            autoComplete="new-password"
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
          />
        )}
      </Field>
      {change.error && !errs.current_password && !errs.new_password ? (
        <InlineError error={change.error} />
      ) : null}
      <Button type="submit" variant="primary" disabled={change.isPending}>
        Change password
      </Button>
    </form>
  );
}
