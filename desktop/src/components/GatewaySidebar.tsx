import { useMemo, useState } from "react";
import { motion } from "framer-motion";
import {
  Activity,
  ChevronDown,
  ChevronRight,
  Cpu,
  Download,
  KeyRound,
  Plus,
  RefreshCw,
  Server,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Separator } from "@/components/ui/separator";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { GATEWAY_NAV_ITEMS, formatRelativeReset } from "@/components/shared";
import type {
  GatewayConnection,
  GatewayProxyStatus,
  GatewayTabId,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface GatewaySidebarProps {
  activeTab: GatewayTabId;
  onSelectTab: (tab: GatewayTabId) => void;
  connections: GatewayConnection[];
  selectedConnId: string | null;
  onSelectConn: (id: string) => void;
  proxyStatus: GatewayProxyStatus | null;
  keyCount: number;
  busy: boolean;
  onOpenCodexLogin: () => void;
  onConnectAntigravity: () => void;
  onImportCodexCLI: () => void;
  onOpenNewCompat: () => void;
  onRefreshAll: () => void;
  onToggleProxy: () => void;
}

const GW_TAB_ICONS: Record<GatewayTabId, typeof Cpu> = {
  connections: Cpu,
  keys: KeyRound,
  usage: Activity,
};

function getCodexWindows(c: GatewayConnection) {
  let h5: number | null = null;
  let wk: number | null = null;
  let h5Reset = "";
  let wkReset = "";
  for (const g of c.quota?.usage_groups ?? []) {
    for (const b of g.buckets ?? []) {
      if (b.window === "5h") {
        if (h5 === null || b.remaining_pct < h5) {
          h5 = b.remaining_pct;
          h5Reset = b.reset_time ?? "";
        }
      } else if (b.window === "weekly") {
        if (wk === null || b.remaining_pct < wk) {
          wk = b.remaining_pct;
          wkReset = b.reset_time ?? "";
        }
      }
    }
  }
  return { h5, wk, h5Reset, wkReset };
}

function pillTone(pct: number | null): string {
  if (pct === null) {
    return "border-border bg-surface-sunken text-muted-foreground";
  }
  if (pct >= 60) {
    return "border-success/35 bg-success/10 text-success";
  }
  if (pct >= 25) {
    return "border-warning/35 bg-warning/10 text-warning";
  }
  return "border-destructive/35 bg-destructive/10 text-destructive";
}

export function GatewaySidebar({
  activeTab,
  onSelectTab,
  connections,
  selectedConnId,
  onSelectConn,
  proxyStatus,
  keyCount,
  busy,
  onOpenCodexLogin,
  onConnectAntigravity,
  onImportCodexCLI,
  onOpenNewCompat,
  onRefreshAll,
  onToggleProxy,
}: GatewaySidebarProps) {
  const [actionsOpen, setActionsOpen] = useState(true);
  const [providerFilter, setProviderFilter] = useState<string>("all");

  const providers = useMemo(() => {
    const set = new Set<string>();
    for (const c of connections) {
      set.add(c.provider_id);
    }
    return Array.from(set);
  }, [connections]);

  const filtered = useMemo(() => {
    if (providerFilter === "all") return connections;
    return connections.filter((c) => c.provider_id === providerFilter);
  }, [connections, providerFilter]);

  const nowUnix = Math.floor(Date.now() / 1000);
  const proxyRunning = Boolean(proxyStatus?.running);

  return (
    <aside className="flex w-60 shrink-0 flex-col overflow-hidden border-r border-border bg-surface/75 p-2.5 lg:w-64">
      {/* Top: Gateway Quick Actions */}
      <div className="shrink-0 rounded-lg border border-border bg-surface-elevated/50 p-2">
        <button
          type="button"
          onClick={() => setActionsOpen((prev) => !prev)}
          aria-expanded={actionsOpen}
          className="flex w-full items-center justify-between gap-1.5 rounded px-0.5 py-0.5 text-left focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
        >
          <span className="truncate text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
            Gateway İşlemleri
          </span>
          {actionsOpen ? (
            <ChevronDown className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          ) : (
            <ChevronRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          )}
        </button>

        {actionsOpen ? (
          <div className="mt-1.5 grid grid-cols-2 gap-1">
            <button
              type="button"
              disabled={busy}
              onClick={onOpenCodexLogin}
              className="col-span-2 flex h-8 items-center justify-between gap-1.5 rounded border border-primary/40 bg-primary/10 px-2 text-left text-[10.5px] font-medium text-foreground transition-colors hover:border-primary/70 hover:bg-primary/15 disabled:opacity-50"
            >
              <span className="flex items-center gap-1.5 truncate">
                <Plus className="h-3.5 w-3.5 shrink-0 text-primary" />
                <span className="truncate">Codex OAuth Ekle (Mail)</span>
              </span>
              <span className="rounded bg-primary/20 px-1 font-mono text-[9px] text-primary">
                PKCE
              </span>
            </button>

            <button
              type="button"
              disabled={busy}
              onClick={onConnectAntigravity}
              title="Yerel agy CLI ACP arayüzünü tek tıkla bağla"
              className="col-span-2 flex h-7 items-center justify-between gap-1.5 rounded border border-sky-500/40 bg-sky-500/10 px-2 text-left text-[10px] font-medium text-foreground transition-colors hover:border-sky-500/70 hover:bg-sky-500/15 disabled:opacity-50"
            >
              <span className="flex items-center gap-1.5 truncate">
                <Cpu className="h-3 w-3 shrink-0 text-sky-500" />
                <span className="truncate">Antigravity (agy acp) Bağla</span>
              </span>
              <span className="rounded bg-sky-500/20 px-1 font-mono text-[9px] text-sky-600 dark:text-sky-300">
                ACP
              </span>
            </button>

            <button
              type="button"
              disabled={busy}
              onClick={onOpenNewCompat}
              className="flex h-7 items-center gap-1.5 rounded border border-border/80 bg-surface-sunken/70 px-2 text-left text-[10px] font-medium text-foreground transition-colors hover:border-primary/50 hover:bg-surface-elevated disabled:opacity-50"
            >
              <Plus className="h-3 w-3 shrink-0 text-muted-foreground" />
              <span className="truncate">OpenAI Uyumlu</span>
            </button>

            <button
              type="button"
              disabled={busy}
              onClick={onImportCodexCLI}
              title="~/.codex/auth.json içindeki aktif Codex CLI oturumunu al"
              className="flex h-7 items-center gap-1.5 rounded border border-border/80 bg-surface-sunken/70 px-2 text-left text-[10px] font-medium text-foreground transition-colors hover:border-primary/50 hover:bg-surface-elevated disabled:opacity-50"
            >
              <Download className="h-3 w-3 shrink-0 text-muted-foreground" />
              <span className="truncate">Codex CLI Al</span>
            </button>

            <button
              type="button"
              disabled={busy}
              onClick={onRefreshAll}
              className="flex h-7 items-center gap-1.5 rounded border border-border/80 bg-surface-sunken/70 px-2 text-left text-[10px] font-medium text-foreground transition-colors hover:border-primary/50 hover:bg-surface-elevated disabled:opacity-50"
            >
              <RefreshCw className="h-3 w-3 shrink-0 text-muted-foreground" />
              <span className="truncate">Kota Yenile</span>
            </button>

            <button
              type="button"
              disabled={busy}
              onClick={onToggleProxy}
              className={cn(
                "flex h-7 items-center gap-1.5 rounded border px-2 text-left text-[10px] font-medium transition-colors disabled:opacity-50",
                proxyRunning
                  ? "border-emerald-500/45 bg-emerald-500/10 text-emerald-600 dark:text-emerald-300 hover:bg-destructive/10 hover:text-destructive"
                  : "border-border/80 bg-surface-sunken/70 text-foreground hover:border-primary/50 hover:bg-surface-elevated",
              )}
            >
              <Server className="h-3 w-3 shrink-0" />
              <span className="truncate">
                {proxyRunning ? "Proxy Durdur" : "Proxy Başlat"}
              </span>
            </button>
          </div>
        ) : null}
      </div>

      <Separator className="my-2 shrink-0 bg-border/70" />

      {/* Middle: Scrollable Connections List */}
      <div className="min-h-0 flex-1 space-y-2 overflow-y-auto pr-0.5">
        <div className="flex items-center justify-between gap-1 px-0.5">
          <span className="truncate text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
            Bağlantılar ({filtered.length})
          </span>
          {providers.length > 1 ? (
            <select
              aria-label="Sağlayıcı filtresi"
              value={providerFilter}
              onChange={(e) => setProviderFilter(e.target.value)}
              className="h-6 max-w-[104px] truncate rounded border border-border bg-surface-sunken px-1 text-[10px] text-foreground"
            >
              <option value="all">Tümü</option>
              {providers.map((p) => (
                <option key={p} value={p}>
                  {p}
                </option>
              ))}
            </select>
          ) : null}
        </div>

        {filtered.length === 0 ? (
          <div className="rounded-md border border-dashed border-border bg-surface-sunken/40 p-2.5 text-center text-[11px] text-muted-foreground">
            Henüz sağlayıcı bağlantısı yok. Yukarıdan Codex OAuth veya OpenAI-uyumlu sağlayıcı ekleyin.
          </div>
        ) : (
          <div className="space-y-1.5">
            {filtered.map((c) => {
              const selected = selectedConnId === c.id;
              const inCooldown = c.cooldown_until > nowUnix;
              const { h5, wk, h5Reset } = getCodexWindows(c);
              const visibleWS = (c.workspaces ?? []).filter((w) => !w.hidden);
              const enabledWS = visibleWS.filter((w) => w.enabled).length;
              return (
                <div
                  key={c.id}
                  role="button"
                  tabIndex={0}
                  onClick={() => {
                    onSelectConn(c.id);
                    onSelectTab("connections");
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      onSelectConn(c.id);
                      onSelectTab("connections");
                    }
                  }}
                  className={cn(
                    "cursor-pointer rounded-lg border p-2 transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                    selected
                      ? "border-primary/80 bg-surface-elevated shadow-sm ring-1 ring-primary/30"
                      : "border-border/80 bg-surface-sunken/40 hover:border-border-strong hover:bg-surface-elevated/60",
                    !c.enabled && "opacity-60",
                  )}
                >
                  <div className="flex items-start justify-between gap-1.5">
                    <div className="min-w-0">
                      <p
                        title={c.email && c.email !== c.label ? `${c.label} (${c.email})` : c.label}
                        className="truncate font-mono text-[11px] font-semibold text-foreground"
                      >
                        {c.label}
                      </p>
                      {c.email && c.email !== c.label ? (
                        <p className="truncate text-[9.5px] text-muted-foreground">
                          {c.email}
                        </p>
                      ) : null}
                    </div>
                    <span className="shrink-0 font-mono text-[9.5px] text-muted-foreground">
                      P{c.priority}
                    </span>
                  </div>

                  <div className="mt-1 flex flex-wrap items-center gap-1">
                    <Badge
                      variant={c.provider_id === "codex" ? "default" : "secondary"}
                      className="h-4 px-1 text-[9px] uppercase"
                    >
                      {c.provider_id}
                    </Badge>
                    {c.plan_type ? (
                      <Badge variant="outline" className="h-4 px-1 text-[9px] uppercase">
                        {c.plan_type}
                      </Badge>
                    ) : null}
                    {visibleWS.length > 1 ? (
                      <Badge variant="outline" className="h-4 px-1 font-mono text-[9px]">
                        {enabledWS}/{visibleWS.length} WS
                      </Badge>
                    ) : visibleWS.length === 1 ? (
                      <Badge variant="outline" className="h-4 max-w-[110px] truncate px-1 text-[9px]">
                        {visibleWS[0].name || c.workspace_name || visibleWS[0].id}
                      </Badge>
                    ) : c.workspace_name ? (
                      <Badge variant="outline" className="h-4 max-w-[110px] truncate px-1 text-[9px]">
                        {c.workspace_name}
                      </Badge>
                    ) : null}
                    {!c.enabled ? (
                      <Badge variant="warning" className="h-4 px-1 text-[9px]">
                        Pasif
                      </Badge>
                    ) : !c.has_auth && c.auth_type !== "none" ? (
                      <Badge variant="destructive" className="h-4 px-1 text-[9px]">
                        OAuth Yenile
                      </Badge>
                    ) : inCooldown ? (
                      <Badge variant="destructive" className="h-4 px-1 text-[9px]">
                        Cooldown
                      </Badge>
                    ) : c.status === "reauth_required" ? (
                      <Badge variant="destructive" className="h-4 px-1 text-[9px]">
                        Tekrar Giriş
                      </Badge>
                    ) : null}
                    {typeof h5 === "number" ? (
                      <span className={cn("rounded border px-1 font-mono text-[9.5px]", pillTone(h5))}>
                        5s %{h5}
                      </span>
                    ) : null}
                    {typeof wk === "number" ? (
                      <span className={cn("rounded border px-1 font-mono text-[9.5px]", pillTone(wk))}>
                        Hf %{wk}
                      </span>
                    ) : null}
                  </div>

                  {h5Reset ? (
                    <p className="mt-1 truncate text-[9.5px] text-muted-foreground">
                      5s reset: <span className="font-mono text-foreground/85">{formatRelativeReset(h5Reset)}</span>
                    </p>
                  ) : null}
                </div>
              );
            })}
          </div>
        )}
      </div>

      <Separator className="my-2 shrink-0 bg-border/70" />

      {/* Bottom: Gateway Navigation Pages */}
      <nav aria-label="Gateway menü" className="shrink-0 space-y-0.5">
        {GATEWAY_NAV_ITEMS.map((item) => {
          const Icon = GW_TAB_ICONS[item.id];
          const isActive = activeTab === item.id;
          return (
            <Tooltip key={item.id}>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  onClick={() => onSelectTab(item.id)}
                  className={cn(
                    "relative flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-1 text-left text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                    isActive
                      ? "text-foreground"
                      : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
                  )}
                >
                  {isActive ? (
                    <motion.div
                      layoutId="gateway-sidebar-active-pill"
                      transition={{ type: "spring", stiffness: 440, damping: 36 }}
                      className="absolute inset-0 rounded-md border border-border bg-surface-elevated shadow-sm"
                    />
                  ) : null}
                  <span className="relative z-10 flex min-w-0 items-center gap-2">
                    <Icon
                      className={cn(
                        "h-3.5 w-3.5 shrink-0",
                        isActive ? "text-primary" : "text-muted-foreground",
                      )}
                    />
                    <span className="truncate">{item.label}</span>
                  </span>
                  <span className="relative z-10 flex shrink-0 items-center gap-1">
                    {item.id === "connections" && connections.length > 0 ? (
                      <span className="rounded bg-surface-sunken px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                        {connections.length}
                      </span>
                    ) : null}
                    {item.id === "keys" && keyCount > 0 ? (
                      <span className="rounded bg-surface-sunken px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                        {keyCount}
                      </span>
                    ) : null}
                  </span>
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">{item.description}</TooltipContent>
            </Tooltip>
          );
        })}
      </nav>
    </aside>
  );
}
