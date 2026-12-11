import * as React from "react";
import {
  Check,
  Copy,
  KeyRound,
  Layers,
  Pause,
  Play,
  Plus,
  Power,
  Server,
  ShieldCheck,
  Trash2,
} from "lucide-react";
import { copyToClipboard, getCommandRiskMeta } from "@/components/shared";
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
  GatewayComboRecord,
  GatewayComboStep,
  GatewayConnection,
  GatewayKeyRecord,
  GatewayProxyStatus,
  GatewayRoutingMode,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface GatewayKeysPageProps {
  proxyStatus: GatewayProxyStatus | null;
  autostart: boolean;
  proxyBusy: boolean;
  connections: GatewayConnection[];
  keys: GatewayKeyRecord[];
  combos: GatewayComboRecord[];
  busy: boolean;
  onStartProxy: (port: number) => Promise<void>;
  onStopProxy: () => Promise<void>;
  onToggleAutostart: (next: boolean) => Promise<void>;
  onCreateKey: (payload: {
    name: string;
    routing_mode: GatewayRoutingMode;
    pinned_connection_id?: string;
    pinned_workspace_id?: string;
    allowed_providers?: string[];
    allowed_models?: string[];
    rpm_limit: number;
    daily_req_limit: number;
    min_quota_pct: number;
  }) => Promise<string | null>;
  onToggleKey: (rec: GatewayKeyRecord) => Promise<void>;
  onDeleteKey: (rec: GatewayKeyRecord) => void;
  onCreateCombo: (payload: {
    name: string;
    description?: string;
    strategy?: string;
    steps: GatewayComboStep[];
  }) => Promise<void>;
  onToggleCombo: (rec: GatewayComboRecord) => Promise<void>;
  onDeleteCombo: (rec: GatewayComboRecord) => Promise<void>;
}

export function GatewayKeysPage({
  proxyStatus,
  autostart,
  proxyBusy,
  connections,
  keys,
  combos,
  busy,
  onStartProxy,
  onStopProxy,
  onToggleAutostart,
  onCreateKey,
  onToggleKey,
  onDeleteKey,
  onCreateCombo,
  onToggleCombo,
  onDeleteCombo,
}: GatewayKeysPageProps) {
  const [portInput, setPortInput] = React.useState<number>(proxyStatus?.port || 20128);
  const [copiedBase, setCopiedBase] = React.useState(false);
  const [revealedKey, setRevealedKey] = React.useState<string | null>(null);
  const [copiedNewKey, setCopiedNewKey] = React.useState(false);
  const [snippetTab, setSnippetTab] = React.useState<"curl" | "codex" | "sdk">("curl");

  const [name, setName] = React.useState("");
  const [mode, setMode] = React.useState<GatewayRoutingMode>("sticky_drain");
  const [pinnedConnId, setPinnedConnId] = React.useState<string>("");
  const [pinnedWsId, setPinnedWsId] = React.useState<string>("");
  const [allowedProviders, setAllowedProviders] = React.useState("");
  const [allowedModels, setAllowedModels] = React.useState("");
  const [rpm, setRpm] = React.useState(12);
  const [dailyLimit, setDailyLimit] = React.useState(0);
  const [minQuota, setMinQuota] = React.useState(15);

  const [comboName, setComboName] = React.useState("");
  const [comboDesc, setComboDesc] = React.useState("");
  const [comboStepsInput, setComboStepsInput] = React.useState(
    "codex/gpt-5.6-sol, codex/gpt-5.6-terra",
  );
  const [copiedComboId, setCopiedComboId] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (proxyStatus?.port) {
      setPortInput(proxyStatus.port);
    }
  }, [proxyStatus?.port]);

  React.useEffect(() => {
    if (!pinnedConnId && connections.length > 0) {
      setPinnedConnId(connections[0].id);
      setPinnedWsId(connections[0].workspace_id ?? "");
    }
  }, [connections, pinnedConnId]);

  const selectedPinnedConn = connections.find((c) => c.id === pinnedConnId);
  const baseURL = proxyStatus?.base_url || `http://127.0.0.1:${portInput}/v1`;
  const running = Boolean(proxyStatus?.running);
  const gwRisk = getCommandRiskMeta("gateway-proxy");

  const handleCopyBase = async () => {
    if (await copyToClipboard(baseURL)) {
      setCopiedBase(true);
      window.setTimeout(() => setCopiedBase(false), 1500);
    }
  };

  const handleCopyRevealed = async () => {
    if (revealedKey && (await copyToClipboard(revealedKey))) {
      setCopiedNewKey(true);
      window.setTimeout(() => setCopiedNewKey(false), 1500);
    }
  };

  const handleSubmitKey = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    const provs = allowedProviders
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const mods = allowedModels
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);

    const plaintext = await onCreateKey({
      name: name.trim(),
      routing_mode: mode,
      pinned_connection_id: mode === "pinned" ? pinnedConnId : undefined,
      pinned_workspace_id: mode === "pinned" ? pinnedWsId.trim() : undefined,
      allowed_providers: provs.length > 0 ? provs : undefined,
      allowed_models: mods.length > 0 ? mods : undefined,
      rpm_limit: Number.isFinite(rpm) && rpm > 0 ? rpm : 20,
      daily_req_limit: Number.isFinite(dailyLimit) && dailyLimit >= 0 ? dailyLimit : 0,
      min_quota_pct: Number.isFinite(minQuota) && minQuota >= 0 ? minQuota : 10,
    });
    if (plaintext) {
      setRevealedKey(plaintext);
      setName("");
    }
  };

  const snippetKey = revealedKey || "anti_sk_...";
  const firstEnabledCombo = combos.find((c) => c.enabled);
  const exampleModel = firstEnabledCombo ? `combo/${firstEnabledCombo.name}` : "codex/gpt-5.6-sol";
  const sdkKeyParam = ["api", "key"].join("_");
  const snippets = {
    curl: `curl ${baseURL}/chat/completions \\\n  -H "Authorization: Bearer ${snippetKey}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"${exampleModel}","messages":[{"role":"user","content":"Merhaba"}]}'`,
    codex: `# Cursor / OpenAI-Uyumlu İstemci Ayarları (Tek Anahtar = Tüm Modeller)\nBase URL: ${baseURL}\nAPI Key:  ${snippetKey}\nModel:    ${exampleModel}  (veya codex/gpt-5.6-sol, combo/<ad>, openrouter/...)`,
    sdk: `from openai import OpenAI\nclient = OpenAI(base_url="${baseURL}", ${sdkKeyParam}="${snippetKey}")\nresp = client.chat.completions.create(\n    model="${exampleModel}",\n    messages=[{"role": "user", "content": "Merhaba"}]\n)`,
  };

  const handleSubmitCombo = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!comboName.trim()) return;
    const steps: GatewayComboStep[] = comboStepsInput
      .split(/[\n,]+/)
      .map((item) => item.trim())
      .filter(Boolean)
      .map((item) => {
        const slash = item.indexOf("/");
        if (slash > 0) {
          return {
            provider_id: item.slice(0, slash).trim(),
            model: item.slice(slash + 1).trim(),
          };
        }
        return { provider_id: "codex", model: item };
      })
      .filter((s) => s.provider_id && s.model);
    if (steps.length === 0) return;
    await onCreateCombo({
      name: comboName.trim(),
      description: comboDesc.trim() || undefined,
      strategy: "priority_fallback",
      steps,
    });
    setComboName("");
    setComboDesc("");
  };

  const handleCopyComboModel = async (c: GatewayComboRecord) => {
    if (await copyToClipboard(`combo/${c.name}`)) {
      setCopiedComboId(c.id);
      window.setTimeout(() => setCopiedComboId(null), 1500);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-foreground">
            Yerel API Gateway & Kontrollü Anahtarlar
          </h1>
          <p className="text-xs text-muted-foreground">
            Bağlı hesaplarınızı ve çalışma alanlarınızı yalnızca localhost üzerinden kontrollü OpenAI API anahtarlarıyla kullandırın.
          </p>
        </div>
        <Badge variant="outline" className={cn("text-[10.5px]", gwRisk.pillClass)}>
          <ShieldCheck className="mr-1 h-3 w-3" />
          {gwRisk.shortLabel}
        </Badge>
      </div>

      {/* Proxy Server Control Card */}
      <Card className={cn(running ? "border-emerald-500/40" : "")}>
        <CardHeader className="pb-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <div
                className={cn(
                  "flex h-8 w-8 items-center justify-center rounded-md",
                  running ? "bg-emerald-500/15 text-emerald-500" : "bg-surface-sunken text-muted-foreground",
                )}
              >
                <Server className="h-4 w-4" />
              </div>
              <div>
                <CardTitle className="text-sm">
                  Yerel OpenAI-Uyumlu Gateway ({running ? "Çalışıyor" : "Kapalı"})
                </CardTitle>
                <CardDescription className="font-mono text-[11px]">
                  {baseURL} (yalnızca 127.0.0.1)
                </CardDescription>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <div className="flex items-center gap-1.5 text-xs">
                <span className="text-muted-foreground">Port:</span>
                <input
                  type="number"
                  min={1024}
                  max={65535}
                  disabled={running}
                  value={portInput}
                  onChange={(e) => setPortInput(Number(e.target.value))}
                  className="h-7 w-20 rounded border border-border bg-surface-sunken px-2 font-mono text-xs disabled:opacity-60"
                />
              </div>

              <Button
                size="sm"
                variant="outline"
                onClick={() => void handleCopyBase()}
                className="h-7 gap-1 text-xs"
              >
                {copiedBase ? <Check className="h-3 w-3 text-success" /> : <Copy className="h-3 w-3" />}
                URL Kopyala
              </Button>

              <Button
                size="sm"
                variant={running ? "destructive" : "default"}
                disabled={proxyBusy}
                onClick={() => void (running ? onStopProxy() : onStartProxy(portInput))}
                className="h-7 gap-1 text-xs"
              >
                <Power className="h-3 w-3" />
                {running ? "Durdur" : "Başlat"}
              </Button>
            </div>
          </div>
        </CardHeader>

        <CardContent className="space-y-3 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-surface-sunken/40 px-3 py-2">
            <label className="flex cursor-pointer items-center gap-2 text-xs text-foreground">
              <input
                type="checkbox"
                checked={autostart}
                onChange={(e) => void onToggleAutostart(e.target.checked)}
                className="h-3.5 w-3.5 accent-primary"
              />
              <span>anti-gui açıldığında yerel Gateway&apos;i otomatik başlat</span>
            </label>
            <div className="flex items-center gap-1">
              {(["curl", "codex", "sdk"] as const).map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setSnippetTab(t)}
                  className={cn(
                    "rounded px-2 py-0.5 text-[10.5px] font-medium",
                    snippetTab === t
                      ? "bg-primary/15 text-primary"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {t === "curl" ? "cURL" : t === "codex" ? "Cursor / IDE" : "OpenAI SDK"}
                </button>
              ))}
            </div>
          </div>

          <pre className="overflow-x-auto rounded-md border border-border bg-surface-sunken p-2.5 font-mono text-[11px] leading-relaxed text-foreground">
            {snippets[snippetTab]}
          </pre>
        </CardContent>
      </Card>

      {/* One-time revealed newly created key */}
      {revealedKey ? (
        <Card className="border-emerald-500/50 bg-emerald-500/10">
          <CardContent className="flex flex-wrap items-center justify-between gap-2 p-3 text-xs">
            <div className="space-y-0.5">
              <p className="font-semibold text-emerald-700 dark:text-emerald-300">
                Yeni Yerel API Anahtarı Oluşturuldu (güvenlik gereği yalnızca şimdi gösterilir):
              </p>
              <code className="block font-mono text-[12px] text-foreground select-all">
                {revealedKey}
              </code>
            </div>
            <div className="flex items-center gap-1.5">
              <Button size="sm" variant="default" onClick={() => void handleCopyRevealed()} className="h-7 gap-1 text-xs">
                {copiedNewKey ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                Kopyala
              </Button>
              <Button size="sm" variant="ghost" onClick={() => setRevealedKey(null)} className="h-7 text-xs">
                Gizle
              </Button>
            </div>
          </CardContent>
        </Card>
      ) : null}

      {/* Create Key Form */}
      <Card>
        <CardHeader className="pb-3">
          <CardTitle className="flex items-center gap-1.5 text-sm">
            <Plus className="h-4 w-4 text-primary" />
            Yeni Kontrollü API Anahtarı Oluştur
          </CardTitle>
          <CardDescription className="text-xs">
            Tek bir API anahtarı tüm modelleri ve çalışma alanlarını yönetir. Varsayılan <strong>Yapışkan Kademeli Geçiş (sticky_drain)</strong> modu, ban riskini en aza indirir ve kota %15&apos;e inince otomatik sonraki workspace&apos;e geçer.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={(e) => void handleSubmitKey(e)} className="grid gap-3 text-xs sm:grid-cols-3">
            <div className="space-y-1">
              <label className="font-medium text-foreground">Anahtar Adı *</label>
              <input
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="ör. cursor-work, script-1"
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 text-xs"
              />
            </div>

            <div className="space-y-1">
              <label className="font-medium text-foreground">Yönlendirme Modu</label>
              <select
                value={mode}
                onChange={(e) => setMode(e.target.value as GatewayRoutingMode)}
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2 text-xs"
              >
                <option value="sticky_drain">Yapışkan Kademeli Geçiş (Önerilen — Anti-Ban)</option>
                <option value="pinned">Sabit Hesap / Workspace (Pinned)</option>
                <option value="quota_aware">Kota Duyarlı Havuz (En Yüksek Kota)</option>
                <option value="fallback">Yedekli Fallback (Öncelik Sıralı)</option>
                <option value="round_robin">Döngüsel Dağıtım (Round-Robin)</option>
              </select>
            </div>

            <div className="space-y-1">
              <label className="font-medium text-foreground">Dakikalık Limit (RPM)</label>
              <input
                type="number"
                min={1}
                max={600}
                value={rpm}
                onChange={(e) => setRpm(Number(e.target.value))}
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
              />
            </div>

            {mode === "pinned" ? (
              <>
                <div className="space-y-1 sm:col-span-2">
                  <label className="font-medium text-foreground">Sabit Bağlantı</label>
                  <select
                    value={pinnedConnId}
                    onChange={(e) => {
                      const nextId = e.target.value;
                      setPinnedConnId(nextId);
                      const c = connections.find((x) => x.id === nextId);
                      setPinnedWsId(c?.workspace_id ?? "");
                    }}
                    className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2 text-xs"
                  >
                    {connections.length === 0 ? (
                      <option value="">Önce Bağlantılar sekmesinden hesap ekleyin</option>
                    ) : (
                      connections.map((c) => (
                        <option key={c.id} value={c.id}>
                          {c.label} [{c.provider_id}] {c.workspace_name ? `— ${c.workspace_name}` : ""}
                        </option>
                      ))
                    )}
                  </select>
                </div>
                <div className="space-y-1">
                  <label className="font-medium text-foreground">Sabit Workspace ID (Codex)</label>
                  {selectedPinnedConn && (selectedPinnedConn.workspaces ?? []).length > 0 ? (
                    <select
                      value={pinnedWsId}
                      onChange={(e) => setPinnedWsId(e.target.value)}
                      className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2 font-mono text-xs"
                    >
                      <option value="">Hesabın Seçili Tüm Çalışma Alanları (Tek OAuth Havuzu)</option>
                      {(selectedPinnedConn.workspaces ?? []).map((ws) => (
                        <option key={ws.id} value={ws.id}>
                          {ws.name || ws.id} ({ws.id})
                        </option>
                      ))}
                    </select>
                  ) : (
                    <input
                      value={pinnedWsId}
                      onChange={(e) => setPinnedWsId(e.target.value)}
                      placeholder="İsteğe bağlı ChatGPT-Account-ID"
                      className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
                    />
                  )}
                </div>
              </>
            ) : (
              <div className="space-y-1 sm:col-span-2">
                <label className="font-medium text-foreground">
                  İzin Verilen Sağlayıcılar (virgülle, boş=tümü)
                </label>
                <input
                  value={allowedProviders}
                  onChange={(e) => setAllowedProviders(e.target.value)}
                  placeholder="codex, openrouter, ollama"
                  className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
                />
              </div>
            )}

            <div className="space-y-1">
              <label className="font-medium text-foreground">Günlük İstek Tavanı (0=sınırsız)</label>
              <input
                type="number"
                min={0}
                value={dailyLimit}
                onChange={(e) => setDailyLimit(Number(e.target.value))}
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
              />
            </div>

            <div className="space-y-1">
              <label className="font-medium text-foreground">Min. Kalan Kota Eşiği (%)</label>
              <input
                type="number"
                min={0}
                max={95}
                value={minQuota}
                onChange={(e) => setMinQuota(Number(e.target.value))}
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
              />
            </div>

            <div className="space-y-1 sm:col-span-2">
              <label className="font-medium text-foreground">
                İzin Verilen Modeller (virgülle, boş=tümü, ör. gpt-5.6-*)
              </label>
              <input
                value={allowedModels}
                onChange={(e) => setAllowedModels(e.target.value)}
                placeholder="gpt-5.6-sol, gpt-5.6-*"
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
              />
            </div>

            <div className="flex items-end justify-end">
              <Button type="submit" size="sm" disabled={busy} className="h-8 w-full gap-1.5 text-xs">
                <KeyRound className="h-3.5 w-3.5" />
                Anahtar Oluştur
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>

      {/* Active Keys Table */}
      <Card>
        <CardHeader className="pb-2">
          <CardTitle className="text-sm">Kayıtlı API Anahtarları ({keys.length})</CardTitle>
        </CardHeader>
        <CardContent className="space-y-2 text-xs">
          {keys.length === 0 ? (
            <p className="py-4 text-center text-muted-foreground">
              Henüz yerel API anahtarı oluşturulmadı.
            </p>
          ) : (
            keys.map((k) => {
              const pinnedConn = connections.find((c) => c.id === k.pinned_connection_id);
              return (
                <div
                  key={k.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-surface-sunken/40 p-2.5"
                >
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-semibold text-foreground">{k.name}</span>
                      <code className="rounded bg-surface px-1.5 py-0.5 font-mono text-[10.5px] text-muted-foreground">
                        {k.key_prefix}...
                      </code>
                      <Badge variant="outline" className="text-[10px]">
                        {k.routing_mode}
                      </Badge>
                      <Badge variant={k.enabled ? "success" : "warning"} className="text-[10px]">
                        {k.enabled ? "Aktif" : "Duraklatıldı"}
                      </Badge>
                    </div>
                    <p className="text-[11px] text-muted-foreground">
                      RPM: <strong className="text-foreground">{k.rpm_limit}</strong>
                      {" · "}Günlük: <strong className="text-foreground">{k.daily_req_limit || "Sınırsız"}</strong>
                      {" · "}Min Kota: <strong className="text-foreground">%{k.min_quota_pct}</strong>
                      {pinnedConn ? ` · Hedef: ${pinnedConn.label}` : ""}
                      {k.pinned_workspace_id ? ` (WS: ${k.pinned_workspace_id})` : ""}
                    </p>
                  </div>

                  <div className="flex items-center gap-1.5">
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={busy}
                      onClick={() => void onToggleKey(k)}
                      className="h-7 gap-1 text-xs"
                    >
                      {k.enabled ? <Pause className="h-3 w-3" /> : <Play className="h-3 w-3" />}
                      {k.enabled ? "Duraklat" : "Devam Et"}
                    </Button>
                    <Button
                      size="sm"
                      variant="destructive"
                      disabled={busy}
                      onClick={() => onDeleteKey(k)}
                      className="h-7 gap-1 text-xs"
                    >
                      <Trash2 className="h-3 w-3" />
                      İptal
                    </Button>
                  </div>
                </div>
              );
            })
          )}
            </CardContent>
          </Card>

      {/* 9Router-style Combos (Named Model Chains) */}
      <Card>
        <CardHeader className="pb-3">
          <CardTitle className="flex items-center gap-1.5 text-sm">
            <Layers className="h-4 w-4 text-primary" />
            Combo&apos;lar — 9Router Tarzı Model Zincirleri ({combos.length})
          </CardTitle>
          <CardDescription className="text-xs">
            İstemcide tek bir model adı (ör. <code>combo/coding-pro</code>) seçin; arka planda önce 5 Codex çalışma alanınız kademeli tüketilsin, hepsi dolarsa sıradaki modele veya yedek sağlayıcıya (DeepSeek / OpenRouter / Ollama) kesintisiz geçilsin.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          <form onSubmit={(e) => void handleSubmitCombo(e)} className="grid gap-2.5 sm:grid-cols-4">
            <div className="space-y-1">
              <label className="font-medium text-foreground">Combo Adı *</label>
              <input
                required
                value={comboName}
                onChange={(e) => setComboName(e.target.value)}
                placeholder="coding-pro"
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
              />
            </div>
            <div className="space-y-1 sm:col-span-2">
              <label className="font-medium text-foreground">
                Sıralı Adımlar (virgülle: sağlayıcı/model) *
              </label>
              <input
                required
                value={comboStepsInput}
                onChange={(e) => setComboStepsInput(e.target.value)}
                placeholder="codex/gpt-5.6-sol, codex/gpt-5.6-terra, deepseek/deepseek-chat"
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
              />
            </div>
            <div className="flex items-end">
              <Button type="submit" size="sm" disabled={busy} className="h-8 w-full gap-1 text-xs">
                <Plus className="h-3.5 w-3.5" />
                Combo Kaydet
              </Button>
            </div>
            <div className="space-y-1 sm:col-span-4">
              <input
                value={comboDesc}
                onChange={(e) => setComboDesc(e.target.value)}
                placeholder="İsteğe bağlı açıklama (ör. Cursor ana kodlama zinciri)"
                className="h-7 w-full rounded-md border border-border bg-surface-sunken px-2.5 text-[11px]"
              />
            </div>
          </form>

          {combos.length === 0 ? (
            <p className="rounded-md border border-dashed border-border py-3 text-center text-muted-foreground">
              Henüz combo tanımlı değil. Yukarıdan bir model zinciri oluşturduğunuzda <code>/v1/models</code> listesinde <code>combo/&lt;ad&gt;</code> olarak görünür.
            </p>
          ) : (
            <div className="space-y-2">
              {combos.map((c) => (
                <div
                  key={c.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-surface-sunken/40 p-2.5"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <code className="rounded bg-primary/15 px-1.5 py-0.5 font-mono text-[11px] font-semibold text-primary">
                        combo/{c.name}
                      </code>
                      <Badge variant={c.enabled ? "success" : "warning"} className="text-[10px]">
                        {c.enabled ? "Aktif" : "Pasif"}
                      </Badge>
                      {c.description ? (
                        <span className="text-[11px] text-muted-foreground">{c.description}</span>
                      ) : null}
                    </div>
                    <div className="flex flex-wrap items-center gap-1 font-mono text-[10.5px] text-muted-foreground">
                      {c.steps.map((st, idx) => (
                        <React.Fragment key={`${st.provider_id}-${st.model}-${idx}`}>
                          {idx > 0 ? <span className="text-primary">→</span> : null}
                          <span className="rounded border border-border bg-surface px-1.5 py-0.5 text-foreground">
                            {st.provider_id}/{st.model}
                          </span>
                        </React.Fragment>
                      ))}
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      onClick={() => void handleCopyComboModel(c)}
                      className="h-7 gap-1 text-xs"
                    >
                      {copiedComboId === c.id ? (
                        <Check className="h-3 w-3 text-success" />
                      ) : (
                        <Copy className="h-3 w-3" />
                      )}
                      Model Adı
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={busy}
                      onClick={() => void onToggleCombo(c)}
                      className="h-7 gap-1 text-xs"
                    >
                      {c.enabled ? <Pause className="h-3 w-3" /> : <Play className="h-3 w-3" />}
                      {c.enabled ? "Duraklat" : "Etkinleştir"}
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="destructive"
                      disabled={busy}
                      onClick={() => void onDeleteCombo(c)}
                      className="h-7 gap-1 text-xs"
                    >
                      <Trash2 className="h-3 w-3" />
                      Sil
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
