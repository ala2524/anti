import * as React from "react";
import {
  Activity,
  AlertTriangle,
  Building2,
  Check,
  CheckCircle2,
  Cpu,
  Download,
  Eye,
  EyeOff,
  FlaskConical,
  KeyRound,
  Pencil,
  Plus,
  RefreshCw,
  Shield,
  Trash2,
  Users,
  X,
} from "lucide-react";
import { bridge } from "@/lib/bridge";
import {
  formatRelativeReset,
  formatShortDate,
  getCommandRiskMeta,
} from "@/components/shared";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import type {
  GatewayACPSession,
  GatewayConnection,
  ProviderPreset,
  WorkspaceInfo,
} from "@/lib/types";
import { cn } from "@/lib/utils";

function formatQuotaGroupTitle(name: string): string {
  const low = name.trim().toLowerCase();
  if (low === "gemini models") return "Gemini Modelleri";
  if (low === "claude & gpt models" || low === "claude and gpt models") {
    return "Claude & GPT Modelleri";
  }
  return name || "Kota Grubu";
}

interface GatewayConnectionsPageProps {
  presets: ProviderPreset[];
  connections: GatewayConnection[];
  selectedConn: GatewayConnection | null;
  stickyWorkspaceId?: string;
  loading: boolean;
  busy: boolean;
  addCompatOpen: boolean;
  onSetAddCompatOpen: (open: boolean) => void;
  onOpenCodexOAuth: (email?: string) => void;
  onConnectAntigravity: () => Promise<void>;
  onImportCodexCLI: () => void;
  onCreateCompatConnection: (payload: {
    provider_id: string;
    label: string;
    base_url?: string;
    credential?: string;
    models?: string[];
    priority?: number;
  }) => Promise<void>;
  onSelectWorkspace: (connId: string, workspaceId: string) => Promise<void>;
  onDiscoverWorkspaces: (connId: string) => Promise<void>;
  onSelectWorkspaces: (
    connId: string,
    payload: { enabled_ids?: string[]; select_all?: boolean; default_workspace_id?: string },
  ) => Promise<void>;
  onRefreshConnection: (connId: string) => Promise<void>;
  onTestConnection: (connId: string) => Promise<void>;
  onTestWorkspace: (
    connId: string,
    wsId: string,
  ) => Promise<{
    ok: boolean;
    model?: string;
    latency_ms?: number;
    error?: string;
  }>;
  onToggleConnection: (conn: GatewayConnection) => Promise<void>;
  onClearCooldown: (connId: string) => Promise<void>;
  onUpdatePriority: (connId: string, priority: number) => Promise<void>;
  onRenameConnection: (connId: string, label: string) => Promise<void>;
  onUpdateWorkspace: (
    connId: string,
    wsId: string,
    payload: { name?: string; hidden?: boolean },
  ) => Promise<void>;
  onDeleteWorkspace: (connId: string, wsId: string) => Promise<void>;
  onDeleteConnection: (conn: GatewayConnection) => void;
  onGoToKeys: () => void;
  antigravityAutoSwitch?: boolean;
  onToggleAntigravityAutoSwitch?: (enabled: boolean) => Promise<void>;
  onGoToAntigravityAccounts?: () => void;
}

export function GatewayConnectionsPage({
  presets,
  connections,
  selectedConn,
  stickyWorkspaceId,
  loading,
  busy,
  addCompatOpen,
  onSetAddCompatOpen,
  onOpenCodexOAuth,
  onConnectAntigravity,
  onImportCodexCLI,
  onCreateCompatConnection,
  onSelectWorkspace,
  onDiscoverWorkspaces,
  onSelectWorkspaces,
  onRefreshConnection,
  onTestConnection,
  onTestWorkspace,
  onToggleConnection,
  onClearCooldown,
  onUpdatePriority,
  onRenameConnection,
  onUpdateWorkspace,
  onDeleteWorkspace,
  onDeleteConnection,
  onGoToKeys,
  antigravityAutoSwitch = false,
  onToggleAntigravityAutoSwitch,
  onGoToAntigravityAccounts,
}: GatewayConnectionsPageProps) {
  const compatPresets = React.useMemo(
    () => presets.filter((p) => p.id !== "codex"),
    [presets],
  );

  const [presetId, setPresetId] = React.useState("openrouter");
  const [label, setLabel] = React.useState("");
  const [baseUrl, setBaseUrl] = React.useState("https://openrouter.ai/api/v1");
  const [credInput, setCredInput] = React.useState("");
  const [modelsInput, setModelsInput] = React.useState("");
  const [priority, setPriority] = React.useState(100);
  const [customWorkspace, setCustomWorkspace] = React.useState("");
  const [testingWsId, setTestingWsId] = React.useState<string | null>(null);
  const [wsTestResults, setWsTestResults] = React.useState<
    Record<string, { ok: boolean; label: string; detail?: string }>
  >({});
  const [priorityDraft, setPriorityDraft] = React.useState<number>(100);
  const [editingConnLabel, setEditingConnLabel] = React.useState(false);
  const [connLabelDraft, setConnLabelDraft] = React.useState("");
  const [editingWsId, setEditingWsId] = React.useState<string | null>(null);
  const [wsNameDraft, setWsNameDraft] = React.useState("");
  const [showHiddenWorkspaces, setShowHiddenWorkspaces] = React.useState(false);
  const [acpSessions, setAcpSessions] = React.useState<GatewayACPSession[]>([]);
  const [acpFastHits, setAcpFastHits] = React.useState(0);
  const [acpBusy, setAcpBusy] = React.useState(false);

  const loadAcpSessions = React.useCallback(async () => {
    try {
      const res = await bridge.gateway.getSessions();
      setAcpSessions(res.sessions ?? []);
      setAcpFastHits(res.fast_lane_hits ?? 0);
    } catch {
      // Ignore transient poll errors while proxy is idle or restarting
    }
  }, []);

  React.useEffect(() => {
    if (selectedConn?.provider_id !== "antigravity") {
      setAcpSessions([]);
      return;
    }
    void loadAcpSessions();
    const timer = window.setInterval(() => {
      void loadAcpSessions();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [selectedConn?.id, selectedConn?.provider_id, loadAcpSessions]);

  React.useEffect(() => {
    if (selectedConn) {
      setPriorityDraft(selectedConn.priority);
      setConnLabelDraft(selectedConn.label);
    }
    setEditingConnLabel(false);
    setEditingWsId(null);
    setShowHiddenWorkspaces(false);
  }, [selectedConn?.id, selectedConn?.priority]);

  const handlePresetPick = (nextId: string) => {
    setPresetId(nextId);
    const p = compatPresets.find((x) => x.id === nextId);
    if (p) {
      setBaseUrl(p.default_base_url);
      setModelsInput((p.default_models ?? []).join(", "));
      const isAutoLabel =
        !label.trim() ||
        compatPresets.some((x) => x.display_name === label.trim() || x.id === label.trim());
      if (isAutoLabel) {
        setLabel(p.display_name);
      }
    }
  };

  const handleCreateCompat = async (e: React.FormEvent) => {
    e.preventDefault();
    const models = modelsInput
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    await onCreateCompatConnection({
      provider_id: presetId,
      label: label.trim() || presetId,
      base_url: baseUrl.trim(),
      credential: credInput.trim(),
      models,
      priority: Number.isFinite(priority) ? priority : 100,
    });
    setCredInput("");
    setLabel("");
    onSetAddCompatOpen(false);
  };

  const codexRisk = getCommandRiskMeta("provider-codex");
  const compatRisk = getCommandRiskMeta("provider-compat");
  const selectedPreset = compatPresets.find((p) => p.id === presetId);
  const nowUnix = Math.floor(Date.now() / 1000);
  const allWorkspaces = selectedConn?.workspaces ?? [];
  const visibleWorkspaces = React.useMemo(
    () => allWorkspaces.filter((w) => !w.hidden),
    [allWorkspaces],
  );
  const hiddenWorkspaces = React.useMemo(
    () => allWorkspaces.filter((w) => Boolean(w.hidden)),
    [allWorkspaces],
  );
  const enabledVisibleCount = React.useMemo(
    () => visibleWorkspaces.filter((w) => w.enabled).length,
    [visibleWorkspaces],
  );

  const commitConnLabel = async () => {
    if (!selectedConn) return;
    const next = connLabelDraft.trim();
    if (!next || next === selectedConn.label) {
      setEditingConnLabel(false);
      setConnLabelDraft(selectedConn.label);
      return;
    }
    await onRenameConnection(selectedConn.id, next);
    setEditingConnLabel(false);
  };

  const commitWsName = async (ws: WorkspaceInfo) => {
    if (!selectedConn) return;
    const next = wsNameDraft.trim();
    if (!next || next === (ws.name || ws.id)) {
      setEditingWsId(null);
      return;
    }
    await onUpdateWorkspace(selectedConn.id, ws.id, { name: next });
    setEditingWsId(null);
  };

  const renderWorkspaceRow = (ws: WorkspaceInfo, isHiddenSection: boolean) => {
    if (!selectedConn) return null;
    const isChecked = !isHiddenSection && Boolean(ws.enabled);
    const isDefault = ws.id === selectedConn.workspace_id;
    const isStickyActive = Boolean(stickyWorkspaceId && ws.id === stickyWorkspaceId);
    const inCooldown = Boolean(ws.cooldown_until && ws.cooldown_until > nowUnix);
    const buckets = (ws.quota?.usage_groups ?? []).flatMap((g) => g.buckets ?? []);
    const fiveHourBucket = buckets.find((b) => b.window !== "weekly");
    const weeklyBucket = buckets.find((b) => b.window === "weekly");
    const fiveHourRel = formatRelativeReset(fiveHourBucket?.reset_time);
    const weeklyRel = formatRelativeReset(weeklyBucket?.reset_time);
    const cdIso = inCooldown ? new Date((ws.cooldown_until ?? 0) * 1000).toISOString() : "";
    const cdRel = inCooldown ? formatRelativeReset(cdIso) : "";
    const cdClock = inCooldown
      ? new Date((ws.cooldown_until ?? 0) * 1000).toLocaleTimeString("tr-TR", {
          hour: "2-digit",
          minute: "2-digit",
        })
      : "";
    const isEditingThis = editingWsId === ws.id;

    return (
      <div
        key={ws.id}
        className={cn(
          "flex flex-wrap items-center justify-between gap-2 rounded-md border px-2.5 py-2 transition-colors",
          isHiddenSection
            ? "border-border/50 bg-surface-sunken/25 opacity-70"
            : isChecked
              ? "border-primary/45 bg-surface"
              : "border-border/70 bg-surface-sunken/40 opacity-75",
        )}
      >
        <div className="flex min-w-0 flex-1 items-center gap-2">
          {!isHiddenSection ? (
            <input
              type="checkbox"
              aria-label={`${ws.name || ws.id} seç`}
              disabled={busy}
              checked={isChecked}
              onChange={(e) => {
                const current = visibleWorkspaces
                  .filter((item) => item.enabled)
                  .map((item) => item.id);
                const next = e.target.checked
                  ? Array.from(new Set([...current, ws.id]))
                  : current.filter((id) => id !== ws.id);
                void onSelectWorkspaces(selectedConn.id, {
                  enabled_ids: next,
                });
              }}
              className="h-3.5 w-3.5 shrink-0 accent-primary"
            />
          ) : null}

          <div className="min-w-0 flex-1 space-y-0.5">
            {isEditingThis ? (
              <div className="flex items-center gap-1">
                <input
                  autoFocus
                  value={wsNameDraft}
                  onChange={(e) => setWsNameDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      void commitWsName(ws);
                    } else if (e.key === "Escape") {
                      setEditingWsId(null);
                    }
                  }}
                  placeholder="Çalışma alanı adı"
                  className="h-6 min-w-0 flex-1 rounded border border-primary/50 bg-surface px-1.5 text-xs text-foreground"
                />
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => void commitWsName(ws)}
                  className="h-6 w-6 p-0 text-success"
                  title="Kaydet"
                >
                  <Check className="h-3.5 w-3.5" />
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => setEditingWsId(null)}
                  className="h-6 w-6 p-0 text-muted-foreground"
                  title="İptal"
                >
                  <X className="h-3.5 w-3.5" />
                </Button>
              </div>
            ) : (
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="truncate font-medium text-foreground">
                  {ws.name || ws.id}
                </span>
                {ws.structure ? (
                  <Badge variant="outline" className="h-4 px-1 text-[9px] uppercase">
                    {ws.structure === "personal" ? "Kişisel" : "Ekip"}
                  </Badge>
                ) : null}
                {ws.plan_type ? (
                  <Badge variant="secondary" className="h-4 px-1 text-[9px] uppercase">
                    {ws.plan_type}
                  </Badge>
                ) : null}
                {isDefault ? (
                  <Badge variant="default" className="h-4 px-1 text-[9px]">
                    Varsayılan
                  </Badge>
                ) : null}
                {isStickyActive ? (
                  <Badge
                    variant="outline"
                    className="h-4 border-emerald-500/45 bg-emerald-500/15 px-1 text-[9px] text-emerald-600 dark:text-emerald-300"
                  >
                    Aktif Kilit (Sticky)
                  </Badge>
                ) : null}
                {inCooldown ? (
                  <Badge
                    variant="destructive"
                    title={`${ws.cooldown_reason || "Çalışma alanı geçici cooldown içinde"} (Açılış: ${formatShortDate(cdIso)})`}
                    className="h-4 px-1 text-[9px]"
                  >
                    Cooldown · {cdRel || `${Math.max(1, Math.ceil(((ws.cooldown_until ?? 0) - nowUnix) / 60))}dk`} ({cdClock})
                  </Badge>
                ) : null}
                {wsTestResults[ws.id] ? (
                  <Badge
                    variant={wsTestResults[ws.id].ok ? "success" : "destructive"}
                    title={wsTestResults[ws.id].detail}
                    className="h-4 px-1 text-[9px]"
                  >
                    {wsTestResults[ws.id].label}
                  </Badge>
                ) : null}
              </div>
            )}
            <p className="truncate font-mono text-[10px] text-muted-foreground">
              {ws.id}
              {fiveHourBucket?.reset_time || weeklyBucket?.reset_time ? (
                <span className="ml-2 font-sans text-[10px] text-muted-foreground/90">
                  {fiveHourBucket?.reset_time
                    ? `· 5s dolum: ${formatShortDate(fiveHourBucket.reset_time)}${fiveHourRel ? ` (${fiveHourRel})` : ""}`
                    : ""}
                  {weeklyBucket?.reset_time
                    ? ` · Hf: ${formatShortDate(weeklyBucket.reset_time)}${weeklyRel ? ` (${weeklyRel})` : ""}`
                    : ""}
                </span>
              ) : null}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1">
          {buckets.map((b) => {
            const rel = formatRelativeReset(b.reset_time);
            return (
              <Badge
                key={b.id}
                title={
                  b.reset_time
                    ? `${b.window === "weekly" ? "Haftalık" : "5 Saatlik"} sıfırlama: ${formatShortDate(b.reset_time)}${rel ? ` (${rel})` : ""}`
                    : undefined
                }
                variant={
                  b.remaining_pct >= 60
                    ? "success"
                    : b.remaining_pct >= 25
                      ? "warning"
                      : "destructive"
                }
                className="h-5 font-mono text-[10px]"
              >
                {b.window === "weekly" ? "Hf" : "5s"} %{b.remaining_pct}
                {rel ? ` · ${rel}` : ""}
              </Badge>
            );
          })}
          {!isHiddenSection ? (
            !isDefault ? (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                disabled={busy}
                onClick={() => void onSelectWorkspace(selectedConn.id, ws.id)}
                className="h-6 px-2 text-[10.5px]"
              >
                Varsayılan Yap
              </Button>
            ) : (
              <CheckCircle2 className="mx-1 h-3.5 w-3.5 text-primary" />
            )
          ) : null}
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={busy || testingWsId === ws.id}
            title="Bu çalışma alanına gerçek bir mini istek atarak çalışıp çalışmadığını test et"
            onClick={() => {
              setTestingWsId(ws.id);
              void onTestWorkspace(selectedConn.id, ws.id)
                .then((res) => {
                  setWsTestResults((prev) => ({
                    ...prev,
                    [ws.id]: res.ok
                      ? {
                          ok: true,
                          label: `Çalışıyor (${res.latency_ms ?? 0}ms)`,
                          detail: res.model,
                        }
                      : {
                          ok: false,
                          label: "Hata",
                          detail: res.error,
                        },
                  }));
                })
                .catch((err) => {
                  setWsTestResults((prev) => ({
                    ...prev,
                    [ws.id]: {
                      ok: false,
                      label: "Hata",
                      detail: err instanceof Error ? err.message : String(err),
                    },
                  }));
                })
                .finally(() => setTestingWsId(null));
            }}
            className="h-6 gap-1 px-2 text-[10.5px]"
          >
            <FlaskConical className="h-3 w-3" />
            <span>{testingWsId === ws.id ? "Test…" : "Test Et"}</span>
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={busy}
            title="Çalışma alanına özel isim ver"
            onClick={() => {
              setEditingWsId(ws.id);
              setWsNameDraft(ws.name || ws.id);
            }}
            className="h-6 w-6 p-0 text-muted-foreground hover:text-foreground"
          >
            <Pencil className="h-3 w-3" />
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={busy}
            title={isHiddenSection ? "Tekrar göster" : "Listeden gizle (devre dışı kalır)"}
            onClick={() =>
              void onUpdateWorkspace(selectedConn.id, ws.id, {
                hidden: !isHiddenSection,
              })
            }
            className="h-6 w-6 p-0 text-muted-foreground hover:text-foreground"
          >
            {isHiddenSection ? (
              <Eye className="h-3.5 w-3.5" />
            ) : (
              <EyeOff className="h-3.5 w-3.5" />
            )}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={busy}
            title="Çalışma alanını kalıcı olarak sil"
            onClick={() => void onDeleteWorkspace(selectedConn.id, ws.id)}
            className="h-6 w-6 p-0 text-muted-foreground hover:text-destructive"
          >
            <Trash2 className="h-3 w-3" />
          </Button>
        </div>
      </div>
    );
  };

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-foreground">
            Sağlayıcı Bağlantıları & Çalışma Alanları
          </h1>
          <p className="text-xs text-muted-foreground">
            Codex OAuth hesaplarınızı çalışma alanlarıyla (ChatGPT-Account-ID) bağlayın veya herhangi bir OpenAI-uyumlu sağlayıcıyı havuza ekleyin.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            onClick={() => onOpenCodexOAuth()}
            disabled={busy}
            className="h-8 gap-1.5 text-xs"
          >
            <Plus className="h-3.5 w-3.5" />
            Codex OAuth Ekle
          </Button>
          <Button
            size="sm"
            variant="outline"
            onClick={() => void onConnectAntigravity()}
            disabled={busy}
            title="Yerel agy acp CLI bağlantısını tek tıkla ekle"
            className="h-8 gap-1.5 border-sky-500/40 bg-sky-500/10 text-xs hover:bg-sky-500/20"
          >
            <Cpu className="h-3.5 w-3.5 text-sky-500" />
            Antigravity (agy acp) Bağla
          </Button>
          <Button
            size="sm"
            variant="outline"
            onClick={onImportCodexCLI}
            disabled={busy}
            className="h-8 gap-1.5 text-xs"
          >
            <Download className="h-3.5 w-3.5" />
            Codex CLI&apos;dan Al
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => onSetAddCompatOpen(!addCompatOpen)}
            className="h-8 gap-1.5 text-xs"
          >
            <Cpu className="h-3.5 w-3.5" />
            OpenAI-Uyumlu Ekle
          </Button>
          <Button
            size="sm"
            variant="outline"
            onClick={onGoToKeys}
            className="h-8 gap-1.5 text-xs"
          >
            <KeyRound className="h-3.5 w-3.5" />
            API Anahtarları
          </Button>
        </div>
      </div>

      {/* Add OpenAI-Compatible Provider Drawer */}
      {addCompatOpen ? (
        <Card className="border-primary/40 bg-surface-elevated/70">
          <CardHeader className="pb-3">
            <div className="flex items-center justify-between gap-2">
              <div>
                <CardTitle className="text-sm">
                  OpenAI-Uyumlu Sağlayıcı Ekle
                </CardTitle>
                <CardDescription className="text-xs">
                  OpenAI Platform, OpenRouter, DeepSeek, Groq, Ollama, LM Studio veya kendi özel uç noktanızı bağlayın.
                </CardDescription>
              </div>
              <Badge variant="outline" className={cn("text-[10px]", compatRisk.pillClass)}>
                {compatRisk.shortLabel}
              </Badge>
            </div>
          </CardHeader>
          <CardContent>
            <form onSubmit={(e) => void handleCreateCompat(e)} className="space-y-3 text-xs">
              <div className="flex flex-wrap gap-1.5">
                {compatPresets.map((p) => (
                  <button
                    key={p.id}
                    type="button"
                    onClick={() => handlePresetPick(p.id)}
                    className={cn(
                      "rounded-md border px-2 py-1 text-[11px] font-medium transition-colors",
                      presetId === p.id
                        ? "border-primary bg-primary/15 text-primary"
                        : "border-border bg-surface-sunken text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {p.display_name}
                  </button>
                ))}
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div className="space-y-1">
                  <label className="font-medium text-foreground">Etiket (Ad)</label>
                  <input
                    value={label}
                    onChange={(e) => setLabel(e.target.value)}
                    placeholder={selectedPreset?.display_name ?? "Sağlayıcı adı"}
                    className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 text-xs text-foreground"
                  />
                </div>
                <div className="space-y-1">
                  <label className="font-medium text-foreground">Öncelik (Fallback sırası)</label>
                  <input
                    type="number"
                    min={1}
                    max={999}
                    value={priority}
                    onChange={(e) => setPriority(Number(e.target.value))}
                    className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs text-foreground"
                  />
                </div>
                {selectedPreset?.adapter !== "antigravity_acp" ? (
                  <div className="space-y-1 sm:col-span-2">
                    <label className="font-medium text-foreground">Base URL (/v1)</label>
                    <input
                      required={selectedPreset?.adapter !== "antigravity_acp"}
                      value={baseUrl}
                      onChange={(e) => setBaseUrl(e.target.value)}
                      placeholder="https://api.openai.com/v1"
                      className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs text-foreground"
                    />
                  </div>
                ) : null}
                {selectedPreset?.adapter !== "antigravity_acp" && selectedPreset?.auth_kind !== "none" ? (
                  <div className="space-y-1 sm:col-span-2">
                    <label className="font-medium text-foreground">API Anahtarı</label>
                    <input
                      type="password"
                      value={credInput}
                      onChange={(e) => setCredInput(e.target.value)}
                      placeholder="sk-..."
                      className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs text-foreground"
                    />
                  </div>
                ) : null}
                <div className="space-y-1 sm:col-span-2">
                  <label className="font-medium text-foreground">
                    Varsayılan Modeller (virgülle ayırın, isteğe bağlı)
                  </label>
                  <input
                    value={modelsInput}
                    onChange={(e) => setModelsInput(e.target.value)}
                    placeholder="gpt-4.1, deepseek-chat"
                    className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs text-foreground"
                  />
                </div>
              </div>

              <div className="flex justify-end gap-2">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => onSetAddCompatOpen(false)}
                >
                  İptal
                </Button>
                <Button type="submit" size="sm" disabled={busy}>
                  Şifreli Kasaya Kaydet
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>
      ) : null}

      {/* Selected Connection Detail OR Empty State */}
      {loading && connections.length === 0 ? (
        <Card>
          <CardContent className="py-8 text-center text-xs text-muted-foreground">
            Sağlayıcı bağlantıları yükleniyor...
          </CardContent>
        </Card>
      ) : !selectedConn ? (
        <Card className="border-dashed">
          <CardHeader>
            <CardTitle className="text-sm">Başlamaya Hazır</CardTitle>
            <CardDescription className="text-xs">
              Sol listeden bir bağlantı seçin veya yeni bir Codex OAuth / OpenAI-uyumlu sağlayıcı ekleyin.
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-3 sm:grid-cols-2">
            <div className="rounded-lg border border-border bg-surface-sunken/50 p-3 text-xs space-y-2">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-foreground">1. OpenAI Codex (OAuth + Workspace)</span>
                <Badge variant="outline" className={cn("text-[9.5px]", codexRisk.pillClass)}>
                  {codexRisk.shortLabel}
                </Badge>
              </div>
              <p className="text-muted-foreground leading-relaxed">
                Mail adresinizle tarayıcı profili veya gizli sekme seçerek giriş yapın. Kişisel ve Team/Business çalışma alanlarınız otomatik çekilir.
              </p>
              <Button size="sm" onClick={() => onOpenCodexOAuth()} className="h-7 text-xs">
                Codex OAuth Başlat
              </Button>
            </div>
            <div className="rounded-lg border border-border bg-surface-sunken/50 p-3 text-xs space-y-2">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-foreground">2. Evrensel OpenAI-Uyumlu Havuz</span>
                <Badge variant="outline" className={cn("text-[9.5px]", compatRisk.pillClass)}>
                  {compatRisk.shortLabel}
                </Badge>
              </div>
              <p className="text-muted-foreground leading-relaxed">
                OpenRouter, DeepSeek, Groq, Ollama, LM Studio veya kendi özel URL&apos;nizi yedek (fallback) ya da birincil sağlayıcı olarak ekleyin.
              </p>
              <Button size="sm" variant="secondary" onClick={() => onSetAddCompatOpen(true)} className="h-7 text-xs">
                Sağlayıcı Ekle
              </Button>
            </div>
          </CardContent>
        </Card>
      ) : (
        <Card>
          <CardHeader className="pb-3">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div className="space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  {editingConnLabel ? (
                    <div className="flex items-center gap-1">
                      <input
                        autoFocus
                        value={connLabelDraft}
                        onChange={(e) => setConnLabelDraft(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") {
                            e.preventDefault();
                            void commitConnLabel();
                          } else if (e.key === "Escape") {
                            setEditingConnLabel(false);
                            setConnLabelDraft(selectedConn.label);
                          }
                        }}
                        placeholder="Bağlantı adı"
                        className="h-7 rounded border border-primary/50 bg-surface-sunken px-2 font-mono text-sm text-foreground"
                      />
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        disabled={busy}
                        onClick={() => void commitConnLabel()}
                        className="h-7 w-7 p-0 text-success"
                        title="Adı kaydet"
                      >
                        <Check className="h-3.5 w-3.5" />
                      </Button>
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        disabled={busy}
                        onClick={() => {
                          setEditingConnLabel(false);
                          setConnLabelDraft(selectedConn.label);
                        }}
                        className="h-7 w-7 p-0 text-muted-foreground"
                        title="İptal"
                      >
                        <X className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  ) : (
                    <>
                      <CardTitle className="font-mono text-base">
                        {selectedConn.label}
                      </CardTitle>
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        disabled={busy}
                        title="Bağlantı adını düzenle (panelde mail yerine görünür)"
                        onClick={() => {
                          setConnLabelDraft(selectedConn.label);
                          setEditingConnLabel(true);
                        }}
                        className="h-6 w-6 p-0 text-muted-foreground hover:text-foreground"
                      >
                        <Pencil className="h-3 w-3" />
                      </Button>
                    </>
                  )}
                  <Badge variant={selectedConn.provider_id === "codex" ? "default" : "secondary"} className="uppercase">
                    {selectedConn.provider_id}
                  </Badge>
                  {selectedConn.plan_type ? (
                    <Badge variant="outline" className="uppercase">
                      {selectedConn.plan_type}
                    </Badge>
                  ) : null}
                  <Badge variant={selectedConn.enabled ? "success" : "warning"}>
                    {selectedConn.enabled ? "Etkin" : "Pasif"}
                  </Badge>
                  {selectedConn.cooldown_until > nowUnix ? (
                    <Badge variant="destructive">
                      Cooldown ({selectedConn.cooldown_until - nowUnix}s)
                    </Badge>
                  ) : null}
                </div>
                <CardDescription className="font-mono text-[11px]">
                  {selectedConn.email && selectedConn.email !== selectedConn.label
                    ? `${selectedConn.email} · `
                    : ""}
                  ID: {selectedConn.id} · Adapter: {selectedConn.adapter}
                  {selectedConn.base_url ? ` · ${selectedConn.base_url}` : ""}
                </CardDescription>
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                {selectedConn.provider_id === "codex" ? (
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={() => onOpenCodexOAuth(selectedConn.email)}
                    className="h-7 gap-1 text-xs"
                  >
                    <RefreshCw className="h-3 w-3" />
                    OAuth Yenile
                  </Button>
                ) : null}
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => void onRefreshConnection(selectedConn.id)}
                  className="h-7 gap-1 text-xs"
                >
                  <RefreshCw className="h-3 w-3" />
                  Kota & Model Çek
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => void onTestConnection(selectedConn.id)}
                  className="h-7 gap-1 text-xs"
                >
                  <FlaskConical className="h-3 w-3" />
                  Test Et
                </Button>
                <Button
                  size="sm"
                  variant={selectedConn.enabled ? "secondary" : "default"}
                  disabled={busy}
                  onClick={() => void onToggleConnection(selectedConn)}
                  className="h-7 text-xs"
                >
                  {selectedConn.enabled ? "Duraklat" : "Etkinleştir"}
                </Button>
                {selectedConn.cooldown_until > nowUnix ||
                (selectedConn.workspaces ?? []).some(
                  (ws) => (ws.cooldown_until ?? 0) > nowUnix,
                ) ? (
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={() => void onClearCooldown(selectedConn.id)}
                    className="h-7 text-xs"
                  >
                    Cooldown Temizle
                  </Button>
                ) : null}
                <Button
                  size="sm"
                  variant="destructive"
                  disabled={busy}
                  onClick={() => onDeleteConnection(selectedConn)}
                  className="h-7 gap-1 text-xs"
                >
                  <Trash2 className="h-3 w-3" />
                  Sil
                </Button>
              </div>
            </div>
          </CardHeader>

          <CardContent className="space-y-4 text-xs">
            {!selectedConn.has_auth && selectedConn.auth_type !== "none" ? (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/50 bg-destructive/10 p-2.5 text-destructive">
                <div className="flex items-center gap-2">
                  <AlertTriangle className="h-4 w-4 shrink-0" />
                  <span>
                    Kimlik bilgisi çözülemedi (şifreleme anahtarı <code>.mk</code> değişmiş veya oturum eksik olabilir). Proxy isteklerinin çalışması için yeniden bağlanın.
                  </span>
                </div>
                {selectedConn.provider_id === "codex" ? (
                  <Button
                    size="sm"
                    variant="destructive"
                    disabled={busy}
                    onClick={() => onOpenCodexOAuth(selectedConn.email)}
                    className="h-7 text-xs"
                  >
                    OAuth Yenile
                  </Button>
                ) : null}
              </div>
            ) : null}

            {selectedConn.status_reason ? (
              <div className="flex items-center gap-2 rounded-md border border-warning/40 bg-warning/10 p-2 text-warning">
                <AlertTriangle className="h-4 w-4 shrink-0" />
                <span>{selectedConn.status_reason}</span>
              </div>
            ) : null}

            {/* Codex Multi-Workspace Selector (Single OAuth Session Pool) */}
            {selectedConn.provider_id === "codex" ? (
              <div className="rounded-lg border border-border bg-surface-sunken/50 p-3 space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2 font-semibold text-foreground">
                    <span className="flex items-center gap-1.5">
                      <Building2 className="h-3.5 w-3.5 text-primary" />
                      <span>Çalışma Alanları Havuzu (Tek OAuth Oturumu)</span>
                    </span>
                    {allWorkspaces.length > 0 ? (
                      <Badge
                        variant="outline"
                        className="h-5 border-emerald-500/35 bg-emerald-500/10 font-normal text-[10px] text-emerald-600 dark:text-emerald-300"
                      >
                        {enabledVisibleCount}/{visibleWorkspaces.length} seçili · Otomatik kaydedilir
                      </Badge>
                    ) : null}
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={busy}
                      onClick={() => void onDiscoverWorkspaces(selectedConn.id)}
                      className="h-7 gap-1 px-2 text-[11px]"
                    >
                      <RefreshCw className="h-3 w-3" />
                      Çalışma Alanlarını Keşfet
                    </Button>
                    {visibleWorkspaces.length > 0 ? (
                      <>
                        <Button
                          type="button"
                          size="sm"
                          variant="secondary"
                          disabled={busy}
                          onClick={() =>
                            void onSelectWorkspaces(selectedConn.id, { select_all: true })
                          }
                          className="h-7 px-2 text-[11px]"
                        >
                          Tümünü Seç
                        </Button>
                        <Button
                          type="button"
                          size="sm"
                          variant="ghost"
                          disabled={busy || !selectedConn.workspace_id}
                          onClick={() =>
                            void onSelectWorkspaces(selectedConn.id, {
                              enabled_ids: selectedConn.workspace_id
                                ? [selectedConn.workspace_id]
                                : [],
                            })
                          }
                          className="h-7 px-2 text-[11px]"
                        >
                          Sadece Varsayılan
                        </Button>
                      </>
                    ) : null}
                    {hiddenWorkspaces.length > 0 ? (
                      <Button
                        type="button"
                        size="sm"
                        variant={showHiddenWorkspaces ? "secondary" : "ghost"}
                        onClick={() => setShowHiddenWorkspaces((prev) => !prev)}
                        className="h-7 gap-1 px-2 text-[11px] text-muted-foreground"
                      >
                        {showHiddenWorkspaces ? (
                          <Eye className="h-3 w-3" />
                        ) : (
                          <EyeOff className="h-3 w-3" />
                        )}
                        Gizlenenler ({hiddenWorkspaces.length})
                      </Button>
                    ) : null}
                  </div>
                </div>

                <p className="text-[11px] text-muted-foreground">
                  Ek çalışma alanları için tekrar giriş kodu istemeyin; işaretlediğiniz alanlar anında kaydedilir, tek OAuth oturumunu paylaşır ve kotası dolan alan otomatik olarak izole cooldown&apos;a alınır.
                </p>

                {visibleWorkspaces.length > 0 ? (
                  <div className="space-y-1.5">
                    {visibleWorkspaces.map((ws) => renderWorkspaceRow(ws, false))}
                  </div>
                ) : allWorkspaces.length > 0 ? (
                  <div className="rounded-md border border-dashed border-border px-3 py-2 text-[11px] text-muted-foreground">
                    Tüm çalışma alanları gizlenmiş. Geri yüklemek için &quot;Gizlenenler&quot; butonunu kullanın.
                  </div>
                ) : null}

                {showHiddenWorkspaces && hiddenWorkspaces.length > 0 ? (
                  <div className="space-y-1.5 rounded-md border border-dashed border-border/80 bg-surface-sunken/30 p-2">
                    <p className="text-[10.5px] font-medium text-muted-foreground">
                      Gizlenen Çalışma Alanları ({hiddenWorkspaces.length})
                    </p>
                    {hiddenWorkspaces.map((ws) => renderWorkspaceRow(ws, true))}
                  </div>
                ) : null}

                <div className="flex items-center gap-2 pt-1">
                  <input
                    value={customWorkspace}
                    onChange={(e) => setCustomWorkspace(e.target.value)}
                    placeholder="Özel ChatGPT-Account-ID gir (opsiyonel)..."
                    className="h-7 flex-1 rounded border border-border bg-surface px-2 font-mono text-[11px] text-foreground"
                  />
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy || !customWorkspace.trim()}
                    onClick={() => {
                      void onSelectWorkspace(selectedConn.id, customWorkspace.trim());
                      setCustomWorkspace("");
                    }}
                    className="h-7 text-[11px]"
                  >
                    Uygula
                  </Button>
                </div>
              </div>
            ) : null}

            {/* Antigravity Live Status, Active Account, ACP Model & Opt-in Auto-Switch */}
            {selectedConn.provider_id === "antigravity" ? (
              <div className="space-y-3 rounded-lg border border-primary/25 bg-primary/5 p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5 font-semibold text-foreground">
                    <Users className="h-3.5 w-3.5 text-primary" />
                    Antigravity Canlı Durum &amp; Otomatik Geçiş
                  </div>
                  {onGoToAntigravityAccounts ? (
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={onGoToAntigravityAccounts}
                      className="h-7 gap-1 text-[11px]"
                    >
                      Hesapları Yönet / Değiştir
                    </Button>
                  ) : null}
                </div>

                <div className="grid gap-2 sm:grid-cols-2">
                  <div className="rounded-md border border-border bg-surface/80 p-2.5 space-y-1">
                    <div className="text-[10.5px] font-medium uppercase tracking-wider text-muted-foreground">
                      Aktif CLI Google Hesabı
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-mono text-xs font-semibold text-foreground">
                        {selectedConn.email || "Aktif CLI hesabı atanmamış"}
                      </span>
                      {selectedConn.plan_type ? (
                        <Badge variant="outline" className="text-[10px]">
                          {selectedConn.plan_type}
                        </Badge>
                      ) : null}
                    </div>
                    <p className="text-[10.5px] text-muted-foreground">
                      Gateway istekleri aktif CLI (<span className="font-mono">agy acp</span>) oturumunu kullanır; model grubuna göre (Gemini / Claude) ayrı kota değerlendirilir.
                    </p>
                  </div>

                  <div className="rounded-md border border-border bg-surface/80 p-2.5 space-y-1.5">
                    <div className="flex items-center justify-between gap-2">
                      <span className="flex items-center gap-1 text-[10.5px] font-medium uppercase tracking-wider text-muted-foreground">
                        <Shield className="h-3 w-3 text-primary" />
                        Otomatik Hesap Geçişi (Opt-in)
                      </span>
                      <Badge variant={antigravityAutoSwitch ? "success" : "outline"} className="text-[10px]">
                        {antigravityAutoSwitch ? "Açık" : "Kapalı"}
                      </Badge>
                    </div>
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="text-[11px] text-muted-foreground">
                        429 / düşük kotada en dolu yedek hesaba geç (saatte en fazla 3, bloke/doğrulama atlanır).
                      </span>
                      {onToggleAntigravityAutoSwitch ? (
                        <Button
                          size="sm"
                          variant={antigravityAutoSwitch ? "secondary" : "default"}
                          disabled={busy}
                          onClick={() => void onToggleAntigravityAutoSwitch(!antigravityAutoSwitch)}
                          className="h-7 shrink-0 text-[11px]"
                        >
                          {antigravityAutoSwitch ? "Kapat" : "Güvenli Aç"}
                        </Button>
                      ) : null}
                    </div>
                  </div>
                </div>

                <div className="rounded-md border border-border bg-surface/80 p-2.5 space-y-1.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="flex items-center gap-1.5 text-[10.5px] font-medium uppercase tracking-wider text-muted-foreground">
                      <Activity className="h-3 w-3 text-primary" />
                      Canlı ACP Oturumları &amp; Aktif Model ({acpSessions.length})
                    </span>
                    <div className="flex items-center gap-1.5">
                      {acpFastHits > 0 ? (
                        <Badge variant="outline" className="text-[10px]">
                          Fast-Lane: {acpFastHits}
                        </Badge>
                      ) : null}
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={acpBusy}
                        onClick={() => {
                          setAcpBusy(true);
                          void loadAcpSessions().finally(() => setAcpBusy(false));
                        }}
                        className="h-6 px-2 text-[10.5px]"
                      >
                        <RefreshCw className={cn("h-3 w-3", acpBusy && "animate-spin")} />
                      </Button>
                    </div>
                  </div>
                  {acpSessions.length === 0 ? (
                    <p className="text-[11px] text-muted-foreground">
                      Aktif ACP oturumu yok (istek geldiğinde seçili modelle otomatik açılır).
                    </p>
                  ) : (
                    <div className="flex flex-wrap gap-1.5">
                      {acpSessions.map((s) => (
                        <div
                          key={s.id}
                          className="flex items-center gap-1.5 rounded border border-border bg-surface px-2 py-1 text-[11px]"
                        >
                          <span
                            className={cn(
                              "h-2 w-2 rounded-full",
                              s.in_flight ? "bg-success animate-pulse" : "bg-muted-foreground/50",
                            )}
                          />
                          <span className="font-mono font-semibold text-foreground">{s.model}</span>
                          <Badge variant={s.in_flight ? "success" : "outline"} className="px-1 py-0 text-[9.5px]">
                            {s.in_flight ? "Çalışıyor" : "Hazır"}
                          </Badge>
                          <span className="text-[10px] text-muted-foreground">{s.turn_count} tur</span>
                          <button
                            type="button"
                            title="ACP oturumunu kapat"
                            onClick={() => {
                              void bridge.gateway.closeSession(s.id).then(() => loadAcpSessions());
                            }}
                            className="ml-0.5 rounded p-0.5 text-muted-foreground hover:bg-destructive/15 hover:text-destructive"
                          >
                            <X className="h-3 w-3" />
                          </button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </div>
            ) : null}

            {/* Live Quota Windows */}
            {(selectedConn.quota?.usage_groups ?? []).length > 0 ? (
              <div className="space-y-2.5">
                <h3 className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                  Canlı Kota Pencereleri
                </h3>
                {(selectedConn.quota?.usage_groups ?? []).map((g, gIdx) => {
                  const groupCount = (selectedConn.quota?.usage_groups ?? []).length;
                  return (
                    <div key={`${g.name || "group"}-${gIdx}`} className="space-y-1.5">
                      {groupCount > 1 || g.description ? (
                        <div className="flex flex-wrap items-baseline justify-between gap-2 px-0.5">
                          <span className="text-[11px] font-semibold text-foreground">
                            {formatQuotaGroupTitle(g.name)}
                          </span>
                          {g.description ? (
                            <span className="truncate text-[10.5px] text-muted-foreground max-w-[440px]" title={g.description}>
                              {g.description}
                            </span>
                          ) : null}
                        </div>
                      ) : null}
                      <div className="grid gap-2 sm:grid-cols-2">
                        {(g.buckets ?? []).map((b) => (
                          <div
                            key={`${gIdx}-${b.id}`}
                            className="rounded-lg border border-border bg-surface-sunken/40 p-2.5 space-y-1.5"
                          >
                            <div className="flex items-center justify-between">
                              <span className="font-medium text-foreground">{b.name}</span>
                              <span className="font-mono font-semibold text-foreground">
                                %{b.remaining_pct} kalan
                              </span>
                            </div>
                            <div className="h-1.5 w-full overflow-hidden rounded-full bg-surface-sunken">
                              <div
                                className={cn(
                                  "h-full rounded-full transition-all",
                                  b.remaining_pct >= 60
                                    ? "bg-success"
                                    : b.remaining_pct >= 25
                                      ? "bg-warning"
                                      : "bg-destructive",
                                )}
                                style={{ width: `${b.remaining_pct}%` }}
                              />
                            </div>
                            {b.reset_time ? (
                              <p className="text-[10.5px] text-muted-foreground">
                                Sıfırlama: {formatShortDate(b.reset_time)} ({formatRelativeReset(b.reset_time)})
                              </p>
                            ) : null}
                          </div>
                        ))}
                      </div>
                    </div>
                  );
                })}
              </div>
            ) : null}

            {/* Priority & Discovered Models */}
            <div className="grid gap-3 sm:grid-cols-3">
              <div className="rounded-lg border border-border bg-surface-sunken/40 p-2.5 space-y-1.5">
                <label className="font-medium text-foreground">
                  Fallback Önceliği (küçük = önce)
                </label>
                <div className="flex items-center gap-1.5">
                  <input
                    type="number"
                    min={1}
                    max={999}
                    value={priorityDraft}
                    onChange={(e) => setPriorityDraft(Number(e.target.value))}
                    className="h-7 w-20 rounded border border-border bg-surface px-2 font-mono text-xs"
                  />
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={() => void onUpdatePriority(selectedConn.id, priorityDraft)}
                    className="h-7 text-[11px]"
                  >
                    Kaydet
                  </Button>
                </div>
              </div>

              <div className="rounded-lg border border-border bg-surface-sunken/40 p-2.5 sm:col-span-2 space-y-1.5">
                <div className="flex items-center justify-between">
                  <span className="font-medium text-foreground">
                    Kullanılabilir Modeller ({(selectedConn.models ?? []).length})
                  </span>
                  <span className="font-mono text-[10px] text-muted-foreground">
                    Önek: {selectedConn.provider_id}/&lt;model&gt;
                  </span>
                </div>
                <div className="flex max-h-24 flex-wrap gap-1 overflow-y-auto">
                  {(selectedConn.models ?? []).length === 0 ? (
                    <span className="text-muted-foreground">Model listesi yok — &apos;Test Et&apos; ile keşfedin.</span>
                  ) : (
                    (selectedConn.models ?? []).map((m) => (
                      <Badge key={m} variant="outline" className="font-mono text-[10px]">
                        {m}
                      </Badge>
                    ))
                  )}
                </div>
              </div>
            </div>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
