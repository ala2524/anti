import * as React from "react";
import {
  AlertTriangle,
  Building2,
  CheckCircle2,
  Cpu,
  Download,
  FlaskConical,
  KeyRound,
  Plus,
  RefreshCw,
  Trash2,
} from "lucide-react";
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
  GatewayConnection,
  ProviderPreset,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface GatewayConnectionsPageProps {
  presets: ProviderPreset[];
  connections: GatewayConnection[];
  selectedConn: GatewayConnection | null;
  loading: boolean;
  busy: boolean;
  addCompatOpen: boolean;
  onSetAddCompatOpen: (open: boolean) => void;
  onOpenCodexOAuth: (email?: string) => void;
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
  onToggleConnection: (conn: GatewayConnection) => Promise<void>;
  onClearCooldown: (connId: string) => Promise<void>;
  onUpdatePriority: (connId: string, priority: number) => Promise<void>;
  onDeleteConnection: (conn: GatewayConnection) => void;
  onGoToKeys: () => void;
}

export function GatewayConnectionsPage({
  presets,
  connections,
  selectedConn,
  loading,
  busy,
  addCompatOpen,
  onSetAddCompatOpen,
  onOpenCodexOAuth,
  onImportCodexCLI,
  onCreateCompatConnection,
  onSelectWorkspace,
  onDiscoverWorkspaces,
  onSelectWorkspaces,
  onRefreshConnection,
  onTestConnection,
  onToggleConnection,
  onClearCooldown,
  onUpdatePriority,
  onDeleteConnection,
  onGoToKeys,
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
  const [priorityDraft, setPriorityDraft] = React.useState<number>(100);

  React.useEffect(() => {
    if (selectedConn) {
      setPriorityDraft(selectedConn.priority);
    }
  }, [selectedConn?.id, selectedConn?.priority]);

  const handlePresetPick = (nextId: string) => {
    setPresetId(nextId);
    const p = compatPresets.find((x) => x.id === nextId);
    if (p) {
      setBaseUrl(p.default_base_url);
      setModelsInput((p.default_models ?? []).join(", "));
      if (!label.trim()) {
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
                <div className="space-y-1 sm:col-span-2">
                  <label className="font-medium text-foreground">Base URL (/v1)</label>
                  <input
                    required
                    value={baseUrl}
                    onChange={(e) => setBaseUrl(e.target.value)}
                    placeholder="https://api.openai.com/v1"
                    className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs text-foreground"
                  />
                </div>
                <div className="space-y-1 sm:col-span-2">
                  <label className="font-medium text-foreground">
                    API Anahtarı {selectedPreset?.auth_kind === "none" ? "(Yerel sunucu için boş bırakılabilir)" : ""}
                  </label>
                  <input
                    type="password"
                    value={credInput}
                    onChange={(e) => setCredInput(e.target.value)}
                    placeholder={selectedPreset?.auth_kind === "none" ? "İsteğe bağlı" : "sk-..."}
                    className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs text-foreground"
                  />
                </div>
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
                  <CardTitle className="font-mono text-base">
                    {selectedConn.label}
                  </CardTitle>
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
                {selectedConn.cooldown_until > nowUnix ? (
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
                  <div className="flex items-center gap-1.5 font-semibold text-foreground">
                    <Building2 className="h-3.5 w-3.5 text-primary" />
                    <span>Çalışma Alanları Havuzu (Tek OAuth Oturumu)</span>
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
                    {(selectedConn.workspaces ?? []).length > 0 ? (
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
                  </div>
                </div>

                <p className="text-[11px] text-muted-foreground">
                  Ek çalışma alanları için tekrar giriş kodu istemeyin; tüm seçili çalışma alanları tek OAuth oturumunu paylaşır ve kotası dolan alan otomatik olarak izole cooldown&apos;a alınır.
                </p>

                {(selectedConn.workspaces ?? []).length > 0 ? (
                  <div className="space-y-1.5">
                    {(selectedConn.workspaces ?? []).map((ws) => {
                      const isChecked = Boolean(ws.enabled);
                      const isDefault = ws.id === selectedConn.workspace_id;
                      const inCooldown = Boolean(ws.cooldown_until && ws.cooldown_until > nowUnix);
                      const buckets = (ws.quota?.usage_groups ?? []).flatMap((g) => g.buckets ?? []);
                      return (
                        <div
                          key={ws.id}
                          className={cn(
                            "flex flex-wrap items-center justify-between gap-2 rounded-md border px-2.5 py-2 transition-colors",
                            isChecked
                              ? "border-primary/45 bg-surface"
                              : "border-border/70 bg-surface-sunken/40 opacity-75",
                          )}
                        >
                          <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-2">
                            <input
                              type="checkbox"
                              disabled={busy}
                              checked={isChecked}
                              onChange={(e) => {
                                const current = (selectedConn.workspaces ?? [])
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
                            <div className="min-w-0 space-y-0.5">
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
                                {inCooldown ? (
                                  <Badge variant="destructive" className="h-4 px-1 text-[9px]">
                                    Cooldown
                                  </Badge>
                                ) : null}
                              </div>
                              <p className="truncate font-mono text-[10px] text-muted-foreground">
                                {ws.id}
                              </p>
                            </div>
                          </label>

                          <div className="flex flex-wrap items-center gap-1.5">
                            {buckets.map((b) => (
                              <Badge
                                key={b.id}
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
                              </Badge>
                            ))}
                            {!isDefault ? (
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
                              <CheckCircle2 className="h-3.5 w-3.5 text-primary" />
                            )}
                          </div>
                        </div>
                      );
                    })}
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

            {/* Live Quota Windows (Codex) */}
            {(selectedConn.quota?.usage_groups ?? []).length > 0 ? (
              <div className="space-y-2">
                <h3 className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                  Canlı Kota Pencereleri
                </h3>
                <div className="grid gap-2 sm:grid-cols-2">
                  {(selectedConn.quota?.usage_groups ?? []).flatMap((g) =>
                    (g.buckets ?? []).map((b) => (
                      <div
                        key={b.id}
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
                    )),
                  )}
                </div>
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
