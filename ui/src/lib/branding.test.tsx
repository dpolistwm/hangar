import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/react-router";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppShell, AppShellFooterText } from "@/components/AppShell";
import { Logo } from "@/components/Logo";
import { LoginPage } from "@/features/auth/LoginPage";
import { logoUrl, logoUrlDark, productName } from "./branding";
import { documentTitle } from "./page";

function setMeta(name: string, content: string) {
  const meta = document.createElement("meta");
  meta.name = name;
  meta.content = content;
  document.head.append(meta);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  for (const name of ["logo-url", "logo-url-dark", "product-name"]) {
    document.head.querySelector(`meta[name="${name}"]`)?.remove();
  }
});

describe("branding", () => {
  it("keeps the Hangar name and mark when the Instance sets neither", () => {
    expect(productName()).toBe("Hangar");
    expect(logoUrl()).toBeUndefined();
    const { container } = render(<Logo className="size-6" />);
    expect(container.querySelector("svg")).not.toBeNull();
    expect(container.querySelector("img")).toBeNull();
    render(<AppShellFooterText />);
    expect(
      screen.getByText("Hangar is source-available under the Elastic License 2.0."),
    ).toBeInTheDocument();
  });

  it("uses ui.product_name and ui.logo_url from the server's meta elements", () => {
    setMeta("product-name", "  Acme Models ");
    setMeta("logo-url", "https://cdn.example.com/logo.svg");
    expect(productName()).toBe("Acme Models");
    expect(documentTitle("Tokens")).toBe("Tokens · Acme Models");
    expect(documentTitle()).toBe("Acme Models");

    const { container } = render(<Logo className="size-6" />);
    const img = container.querySelector("img");
    expect(img).toHaveAttribute("src", "https://cdn.example.com/logo.svg");
    expect(img).toHaveAttribute("alt", "");
    expect(img).toHaveClass("size-6");
    expect(container.querySelector("svg")).toBeNull();
  });

  it("still credits Hangar and its licence under another name", () => {
    setMeta("product-name", "Acme Models");
    render(<AppShellFooterText />);
    expect(
      screen.getByText(
        "Acme Models runs Hangar, which is source-available under the Elastic License 2.0.",
      ),
    ).toBeInTheDocument();
  });

  it("treats an empty element as not set", () => {
    setMeta("product-name", " ");
    setMeta("logo-url", "");
    expect(productName()).toBe("Hangar");
    expect(logoUrl()).toBeUndefined();
    setMeta("logo-url-dark", "  ");
    expect(logoUrlDark()).toBeUndefined();
  });

  it("shows ui.logo_url in both themes when the Instance sets no dark logo", () => {
    setMeta("logo-url", "https://cdn.example.com/logo.svg");
    expect(logoUrlDark()).toBeUndefined();
    const { container } = render(<Logo className="size-6" />);
    const imgs = container.querySelectorAll("img");
    expect(imgs).toHaveLength(1);
    expect(imgs[0]).not.toHaveClass("dark:hidden");
    expect(imgs[0]).not.toHaveClass("hidden");
  });

  it("shows ui.logo_url_dark instead of ui.logo_url in Hangar's dark theme", () => {
    setMeta("logo-url", "https://cdn.example.com/logo.svg");
    setMeta("logo-url-dark", " https://cdn.example.com/logo-white.svg ");
    expect(logoUrlDark()).toBe("https://cdn.example.com/logo-white.svg");
    const { container } = render(<Logo className="size-6" />);
    const [light, dark, ...rest] = Array.from(container.querySelectorAll("img"));
    expect(rest).toHaveLength(0);
    expect(light).toHaveAttribute("src", "https://cdn.example.com/logo.svg");
    expect(light).toHaveClass("size-6", "dark:hidden");
    expect(light).not.toHaveClass("hidden");
    expect(dark).toHaveAttribute("src", "https://cdn.example.com/logo-white.svg");
    expect(dark).toHaveClass("size-6", "hidden", "dark:block");
    for (const img of [light, dark]) {
      expect(img).toHaveAttribute("alt", "");
    }
    expect(container.querySelector("svg")).toBeNull();
  });

  it("keeps one logo per theme when the caller passes a display class", () => {
    setMeta("logo-url", "https://cdn.example.com/logo.svg");
    setMeta("logo-url-dark", "https://cdn.example.com/logo-white.svg");
    const { container } = render(<Logo className="block size-6" />);
    const [light, dark] = Array.from(container.querySelectorAll("img"));
    expect(light).toHaveClass("dark:hidden");
    expect(dark).toHaveClass("hidden", "dark:block");
    expect(dark).not.toHaveClass("block");
  });

  it("keeps the Hangar mark when only a dark logo is set", () => {
    setMeta("logo-url-dark", "https://cdn.example.com/logo-white.svg");
    const { container } = render(<Logo className="size-6" />);
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("svg")).not.toBeNull();
  });
});

/** Renders the app shell around the sign-in page, signed out. */
function renderSignIn() {
  vi.stubGlobal("fetch", async (input: Request) => {
    if (new URL(input.url).pathname.endsWith("/auth/providers")) {
      return Response.json({ local: true, registration: "closed", providers: [] });
    }
    return new Response(null, { status: 204 });
  });
  const root = createRootRoute();
  const login = createRoute({
    getParentRoute: () => root,
    path: "/auth/login",
    component: () => (
      <AppShell>
        <LoginPage />
      </AppShell>
    ),
  });
  const router = createRouter({
    routeTree: root.addChildren([login]),
    history: createMemoryHistory({ initialEntries: ["/auth/login"] }),
  });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
}

describe("branding in the app shell", () => {
  it("names the Instance in the top bar, search and sign-in", async () => {
    setMeta("product-name", "Acme Models");
    renderSignIn();
    expect(
      await screen.findByRole("heading", { name: "Sign in to Acme Models" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Acme Models home" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Search Acme Models/ })).toBeInTheDocument();
    expect(screen.queryByText(/Search Hangar/)).not.toBeInTheDocument();
  });

  it("truncates a long name instead of widening the top bar", async () => {
    const long = "W".repeat(40);
    setMeta("product-name", long);
    renderSignIn();
    const name = await screen.findByText(long, { selector: "header span" });
    expect(name).toHaveClass("truncate");
    expect(name.className).toMatch(/max-w-/);
  });

  it("keeps Hangar in the same places by default", async () => {
    renderSignIn();
    expect(await screen.findByRole("heading", { name: "Sign in to Hangar" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Search Hangar/ })).toBeInTheDocument();
  });
});
