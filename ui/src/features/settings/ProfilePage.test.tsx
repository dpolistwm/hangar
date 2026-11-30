import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/react-router";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Me } from "@/api/types";
import { Avatar } from "@/components/ui/avatar";
import { meKey } from "@/lib/session";
import { ProfilePage } from "./ProfilePage";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const hour = 3600_000;
const ago = (ms: number) => new Date(Date.now() - ms).toISOString();

type Call = { method: string; path: string; type: string | null; size: number };

function renderProfile(
  me: Me,
  providers: { id: string; name: string }[],
  answer: (call: Call) => Response | undefined = () => undefined,
) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", async (input: Request | string, init?: RequestInit) => {
    const req =
      typeof input === "string" ? new Request(new URL(input, "http://hangar.test"), init) : input;
    const path = new URL(req.url).pathname;
    const body = await req.arrayBuffer();
    const call = {
      method: req.method,
      path,
      type: req.headers.get("Content-Type"),
      size: body.byteLength,
    };
    calls.push(call);
    if (path.endsWith("/auth/providers")) {
      return Response.json({ local: true, registration: "closed", providers });
    }
    return answer(call) ?? new Response(null, { status: 204 });
  });
  const qc = new QueryClient();
  qc.setQueryData(meKey, me);
  const root = createRootRoute();
  const profile = createRoute({
    getParentRoute: () => root,
    path: "/settings/profile",
    component: ProfilePage,
  });
  const router = createRouter({
    routeTree: root.addChildren([profile]),
    history: createMemoryHistory({ initialEntries: ["/settings/profile"] }),
  });
  render(
    <QueryClientProvider client={qc}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return calls;
}

const ada: Me = {
  id: "00000000-0000-0000-0000-00000000000a",
  username: "ada",
  display_name: "Ada Lovelace",
  is_admin: true,
  has_password: false,
  admin_from_provider: "sso",
  last_login_at: ago(2 * hour),
  profile_fields: [
    { label: "Job title", value: "Head of AI" },
    { label: "Department", value: "Engineering" },
  ],
  orgs: [
    { name: "by-hand", role: "admin", source: "manual" },
    { name: "ml", display_name: "ML team", role: "write", source: "oidc", source_provider: "sso" },
  ],
  identities: [
    {
      id: "00000000-0000-0000-0000-0000000000b1",
      provider: "sso",
      provider_name: "Company SSO",
      email: "ada@example.com",
      linked_at: "2026-10-13T09:00:00Z",
      last_login_at: ago(2 * hour),
    },
  ],
};

describe("ProfilePage", () => {
  it("says which Roles a provider gives at sign-in, and when the user last signed in", async () => {
    renderProfile(ada, [{ id: "sso", name: "Company SSO" }]);
    expect(await screen.findByText("Instance admin")).toBeInTheDocument();
    expect(
      screen.getByText("from your Company SSO groups", { selector: "dd span" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Last sign-in").nextElementSibling).toHaveTextContent("2 hours ago");
    expect(screen.getByText("Job title").nextElementSibling).toHaveTextContent("Head of AI");
    expect(screen.getByText("Department").nextElementSibling).toHaveTextContent("Engineering");

    const orgs = within(screen.getByRole("region", { name: "Organisations" }));
    const items = orgs.getAllByRole("listitem");
    expect(items[0]).toHaveTextContent("by-hand");
    expect(items[0]).not.toHaveTextContent("at sign-in");
    expect(items[1]).toHaveTextContent("ML team");
    expect(items[1]).toHaveTextContent("write");
    expect(items[1]).toHaveTextContent("given by Company SSO at sign-in");
    expect(items[1]).not.toHaveTextContent("groups");
  });

  it("lists linked providers with their last use, and offers only the others to link", async () => {
    renderProfile(ada, [
      { id: "sso", name: "Company SSO" },
      { id: "gh", name: "GitHub" },
    ]);
    const section = within(await screen.findByRole("region", { name: "Sign-in providers" }));
    const linked = section.getByRole("listitem");
    expect(linked).toHaveTextContent("Company SSO");
    expect(linked).toHaveTextContent("ada@example.com");
    expect(linked).toHaveTextContent("Linked 13 October 2026.");
    expect(linked).toHaveTextContent("Last used 2 hours ago.");
    expect(await section.findByRole("button", { name: "Link GitHub" })).toBeInTheDocument();
    expect(section.queryByRole("button", { name: "Link Company SSO" })).not.toBeInTheDocument();
  });

  it("lists two identities at the same provider separately", async () => {
    const errors = vi.spyOn(console, "error").mockImplementation(() => {});
    renderProfile(
      {
        ...ada,
        identities: [
          ...ada.identities,
          {
            id: "00000000-0000-0000-0000-0000000000b2",
            provider: "sso",
            provider_name: "Company SSO",
            email: "ada.admin@example.com",
            linked_at: "2026-11-01T09:00:00Z",
          },
        ],
      },
      [{ id: "sso", name: "Company SSO" }],
    );
    const section = within(await screen.findByRole("region", { name: "Sign-in providers" }));
    const items = section.getAllByRole("listitem");
    expect(items).toHaveLength(2);
    expect(items[0]).toHaveTextContent("ada@example.com");
    expect(items[1]).toHaveTextContent("ada.admin@example.com");
    expect(items[1]).toHaveTextContent("Not used yet.");
    expect(
      errors.mock.calls.filter((c) => String(c[0]).includes("same key")),
      "each row has its own React key",
    ).toEqual([]);
    errors.mockRestore();
  });

  it("shows a plain account without provider details", async () => {
    renderProfile(
      {
        ...ada,
        is_admin: false,
        admin_from_provider: undefined,
        last_login_at: undefined,
        orgs: [],
        identities: [],
        profile_fields: [],
      },
      [],
    );
    expect(await screen.findByText("User")).toBeInTheDocument();
    expect(screen.queryByText(/groups/)).not.toBeInTheDocument();
    expect(screen.queryByText("Job title")).not.toBeInTheDocument();
    expect(screen.getByText("Last sign-in").nextElementSibling).toHaveTextContent("Never");
    expect(screen.queryByRole("region", { name: "Organisations" })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Sign-in providers" })).not.toBeInTheDocument();
  });
});

describe("Avatar", () => {
  it("shows the picture when there is one, and the initial otherwise", () => {
    const { container, rerender } = render(<Avatar name="ada" />);
    expect(container.querySelector("img")).toBeNull();
    expect(container).toHaveTextContent("a");
    rerender(<Avatar name="ada" src="/api/hangar/v1/avatars/ada/1.png" />);
    const img = container.querySelector("img");
    expect(img).toHaveAttribute("src", "/api/hangar/v1/avatars/ada/1.png");
    expect(img).toHaveAttribute("alt", "");
  });
});

describe("ProfilePage picture", () => {
  it("uploads a picture as its own content type and shows the result", async () => {
    const withPicture: Me = {
      ...ada,
      avatar_url: "/api/hangar/v1/avatars/ada/abc.png",
      avatar_source: "upload",
    };
    const calls = renderProfile({ ...ada, avatar_url: undefined }, [], (c) =>
      c.method === "PUT" ? Response.json(withPicture) : undefined,
    );
    const section = within(await screen.findByRole("region", { name: "Picture" }));
    expect(section.queryByRole("button", { name: "Remove" })).not.toBeInTheDocument();
    const file = new File([new Uint8Array(10)], "me.png", { type: "image/png" });
    await userEvent.upload(document.getElementById("picture-file") as HTMLInputElement, file);
    expect(await section.findByRole("button", { name: "Remove" })).toBeInTheDocument();
    const put = calls.find((c) => c.method === "PUT");
    expect(put).toEqual({
      method: "PUT",
      path: "/api/hangar/v1/me/avatar",
      type: "image/png",
      size: 10,
    });
    expect(section.getByRole("presentation")).toHaveAttribute("src", withPicture.avatar_url);
    expect(section.getByRole("button", { name: "Remove" })).toBeInTheDocument();
  });

  it("says where an imported picture came from, and removes it", async () => {
    const calls = renderProfile(
      { ...ada, avatar_url: "/api/hangar/v1/avatars/ada/x.jpg", avatar_source: "oidc" },
      [],
      (c) => (c.method === "DELETE" ? Response.json({ ...ada, avatar_url: undefined }) : undefined),
    );
    const section = within(await screen.findByRole("region", { name: "Picture" }));
    expect(section.getByText(/From your sign-in provider/)).toBeInTheDocument();
    await userEvent.click(section.getByRole("button", { name: "Remove" }));
    await waitFor(() =>
      expect(section.queryByRole("button", { name: "Remove" })).not.toBeInTheDocument(),
    );
    expect(section.queryByText(/From your sign-in provider/)).not.toBeInTheDocument();
    expect(calls.some((c) => c.method === "DELETE" && c.path.endsWith("/me/avatar"))).toBe(true);
  });

  it("shows the server's reason when a picture is refused", async () => {
    renderProfile(ada, [], (c) =>
      c.method === "PUT"
        ? Response.json({ detail: "The picture must be a PNG or JPEG image." }, { status: 422 })
        : undefined,
    );
    await screen.findByRole("region", { name: "Picture" });
    const file = new File(["<svg/>"], "me.png", { type: "image/png" });
    await userEvent.upload(document.getElementById("picture-file") as HTMLInputElement, file);
    expect(await screen.findByText("The picture must be a PNG or JPEG image.")).toBeInTheDocument();
  });
});
