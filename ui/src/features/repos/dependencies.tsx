import { useMutation } from "@tanstack/react-query";
import { api } from "@/api/client";
import type { Dependency } from "@/api/types";
import { AppLink } from "@/components/AppLink";
import { Button } from "@/components/ui/button";
import { useToast } from "@/components/ui/toast";
import { errorMessage, unwrap } from "@/lib/problem";
import { parseRepoId, repoPath } from "@/lib/repo";
import { ArsenalBadge, DependencyKindBadge, DependencyPullBadge } from "./badges";
import { useUpstreams } from "./useInstance";

const kindLabels: Record<Dependency["kind"], string> = {
  code: "Code",
  base_model: "Base model",
  adapter_base: "Adapter base",
  card_base_model: "Base model",
  dataset: "Dataset",
};

/** A Repo's links, grouped by whether it can load without them. Datasets have their own sections. */
export interface DependencyGroups {
  needs: Dependency[];
  basedOn: Dependency[];
  neededBy: Dependency[];
  basedOnThis: Dependency[];
}

const isNeeded = (d: Dependency) => d.required || d.kind === "adapter_base" || d.kind === "code";
const isBase = (d: Dependency) => d.kind === "base_model" || d.kind === "card_base_model";

/**
 * Splits a Repo's Dependencies into what it needs to load (remote code and a
 * PEFT adapter's base) and the base models it was made from, which it does not
 * need. The reverse links split the same way.
 */
export function groupDependencies(needs: Dependency[], neededBy: Dependency[]): DependencyGroups {
  return {
    needs: needs.filter(isNeeded),
    basedOn: needs.filter((d) => !isNeeded(d) && isBase(d)),
    neededBy: neededBy.filter(isNeeded),
    basedOnThis: neededBy.filter((d) => !isNeeded(d) && isBase(d)),
  };
}

/** One linked Repo with its kind, Arsenal state and a one-click Pull. */
export function DependencyItem({
  dep,
  mirrorUpstream,
}: {
  dep: Dependency;
  mirrorUpstream?: string;
}) {
  const toast = useToast();
  const upstreams = useUpstreams(dep.arsenal !== "full");
  const pull = useMutation({
    mutationFn: async () => {
      const upstream = mirrorUpstream ?? upstreams.data?.items[0]?.name;
      if (!upstream) throw new Error("No Upstream is enabled. Ask an admin to enable one.");
      return unwrap(
        await api.POST("/pulls", {
          body: { upstream, repo: dep.repo, type: dep.type, revision: dep.revision },
        }),
      );
    },
    onSuccess: () => toast(`Pull of ${dep.repo} started. Follow it in Jobs.`),
    onError: (e) => toast(errorMessage(e), "danger"),
  });
  const id = parseRepoId(dep.repo, dep.type);
  return (
    <li className="space-y-1 py-1.5">
      <div className="flex flex-wrap items-center gap-1.5">
        {id && dep.arsenal !== "none" ? (
          <AppLink
            href={repoPath(id.kind, id.ns, id.name)}
            className="break-all font-mono text-sm hover:underline"
          >
            {dep.repo}
          </AppLink>
        ) : (
          <span className="break-all font-mono text-sm">{dep.repo}</span>
        )}
        <DependencyKindBadge kind={dep.kind} label={kindLabels[dep.kind]} />
        {dep.required ? <DependencyPullBadge required label="Required" /> : null}
        <ArsenalBadge state={dep.arsenal} />
      </div>
      {dep.arsenal !== "full" && dep.kind !== "dataset" ? (
        <Button size="sm" onClick={() => pull.mutate()} disabled={pull.isPending || pull.isSuccess}>
          {pull.isSuccess ? "Pull started" : "Pull into arsenal"}
        </Button>
      ) : null}
    </li>
  );
}

/** Whether a Repo has any link for the Dependencies section. */
export function hasDependencies(g: DependencyGroups, isDataset: boolean): boolean {
  return (
    g.needs.length + g.basedOn.length + (isDataset ? 0 : g.neededBy.length + g.basedOnThis.length) >
    0
  );
}

function Group({
  title,
  deps,
  first,
  mirrorUpstream,
  prefix,
}: {
  title: string;
  deps: Dependency[];
  first: boolean;
  mirrorUpstream?: string;
  prefix: string;
}) {
  if (!deps.length) return null;
  return (
    <>
      <h3 className={first ? "text-xs text-muted" : "mt-2 text-xs text-muted"}>{title}</h3>
      <ul>
        {deps.map((d) => (
          <DependencyItem
            key={`${prefix}:${d.kind}:${d.repo}`}
            dep={d}
            mirrorUpstream={mirrorUpstream}
          />
        ))}
      </ul>
    </>
  );
}

/**
 * The lists of the Dependencies section: Needs, Based on, and on a model
 * Needed by and Models based on this. Empty lists are left out.
 */
export function DependenciesSection({
  needs,
  neededBy,
  isDataset,
  mirrorUpstream,
}: {
  needs: Dependency[];
  neededBy: Dependency[];
  isDataset: boolean;
  mirrorUpstream?: string;
}) {
  const g = groupDependencies(needs, neededBy);
  if (!hasDependencies(g, isDataset)) return null;
  const groups = [
    { title: "Needs", deps: g.needs, prefix: "needs", mirrorUpstream },
    { title: "Based on", deps: g.basedOn, prefix: "base", mirrorUpstream },
    ...(isDataset
      ? []
      : [
          { title: "Needed by", deps: g.neededBy, prefix: "by" },
          { title: "Models based on this", deps: g.basedOnThis, prefix: "base-of" },
        ]),
  ].filter((x) => x.deps.length);
  return (
    <>
      {groups.map((x, i) => (
        <Group
          key={x.title}
          title={x.title}
          deps={x.deps}
          first={i === 0}
          mirrorUpstream={x.mirrorUpstream}
          prefix={x.prefix}
        />
      ))}
    </>
  );
}
