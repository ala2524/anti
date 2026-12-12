import * as React from "react";
import {
  ArrowDown,
  ArrowUp,
  Check,
  Copy,
  FlaskConical,
  KeyRound,
  Layers,
  Loader2,
  Pause,
  Pencil,
  Play,
  Plus,
  Power,
  RefreshCw,
  Search,
  Server,
  ShieldCheck,
  Sparkles,
  Trash2,
  X,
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
  GatewayModelPricing,
  GatewayProxyStatus,
  GatewayRoutingMode,
  ProviderPreset,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface GatewayKeysPageProps {
  proxyStatus: GatewayProxyStatus | null;
  autostart: boolean;
  quotaShieldPct: number;
  proxyBusy: boolean;
  presets: ProviderPreset[];
  connections: GatewayConnection[];
  modelPricing?: Record<string, GatewayModelPricing>;
  keys: GatewayKeyRecord[];
  combos: GatewayComboRecord[];
  busy: boolean;
  onStartProxy: (port: number) => Promise<void>;
  onStopProxy: () => Promise<void>;
  onToggleAutostart: (next: boolean) => Promise<void>;
  onSaveQuotaShield: (pct: number) => Promise<void>;
  onRefreshModels: () => Promise<void>;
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
  onUpdateKey: (id: string, payload: Partial<GatewayKeyRecord>) => Promise<void>;
  onDeleteKey: (rec: GatewayKeyRecord) => void;
  onCreateCombo: (payload: {
    name: string;
    description?: string;
    strategy?: string;
    steps: GatewayComboStep[];
  }) => Promise<void>;
  onUpdateCombo: (id: string, payload: Partial<GatewayComboRecord>) => Promise<void>;
  onTestCombo: (rec: GatewayComboRecord) => Promise<void>;
  onToggleCombo: (rec: GatewayComboRecord) => Promise<void>;
  onDeleteCombo: (rec: GatewayComboRecord) => Promise<void>;
}

export function GatewayKeysPage({
  proxyStatus,
  autostart,
  quotaShieldPct,
  proxyBusy,
  presets,
  connections,
  modelPricing,
  keys,
  combos,
  busy,
  onStartProxy,
  onStopProxy,
  onToggleAutostart,
  onSaveQuotaShield,
  onRefreshModels,
  onCreateKey,
  onToggleKey,
  onUpdateKey,
  onDeleteKey,
  onCreateCombo,
  onUpdateCombo,
  onTestCombo,
  onToggleCombo,
  onDeleteCombo,
}: GatewayKeysPageProps) {
  const [portInput, setPortInput] = React.useState<number>(proxyStatus?.port || 20128);
  const [shieldInput, setShieldInput] = React.useState<number>(quotaShieldPct);
  const [copiedBase, setCopiedBase] = React.useState(false);
  const [copiedSnippet, setCopiedSnippet] = React.useState(false);
  const [revealedKey, setRevealedKey] = React.useState<string | null>(null);
  const [copiedNewKey, setCopiedNewKey] = React.useState(false);
  const [snippetTab, setSnippetTab] = React.useState<"curl" | "claude" | "codex" | "sdk">("curl");

  const [editingKeyId, setEditingKeyId] = React.useState<string | null>(null);
  const [name, setName] = React.useState("");
  const [mode, setMode] = React.useState<GatewayRoutingMode>("sticky_drain");
  const [pinnedConnId, setPinnedConnId] = React.useState<string>("");
  const [pinnedWsId, setPinnedWsId] = React.useState<string>("");
  const [allowedProviders, setAllowedProviders] = React.useState("");
  const [allowedConnections, setAllowedConnections] = React.useState("");
  const [allowedModels, setAllowedModels] = React.useState("");
  const [rpm, setRpm] = React.useState(12);
  const [dailyLimit, setDailyLimit] = React.useState(0);
  const [minQuota, setMinQuota] = React.useState(15);

  const [editingComboId, setEditingComboId] = React.useState<string | null>(null);
  const [testingComboId, setTestingComboId] = React.useState<string | null>(null);
  const [comboName, setComboName] = React.useState("");
  const [comboDesc, setComboDesc] = React.useState("");
  const [comboStrategy, setComboStrategy] = React.useState<"smart_orchestrate" | "priority_fallback">("smart_orchestrate");
  const [comboSteps, setComboSteps] = React.useState<GatewayComboStep[]>([]);
  const [comboProviderFilter, setComboProviderFilter] = React.useState<string>("all");
  const [comboModelQuery, setComboModelQuery] = React.useState("");
  const [customStepProvider, setCustomStepProvider] = React.useState("codex");
  const [customStepModel, setCustomStepModel] = React.useState("");
  const [copiedComboId, setCopiedComboId] = React.useState<string | null>(null);

  const availableCatalog = React.useMemo(() => {
    const map = new Map<string, { providerId: string; connected: boolean; models: string[] }>();
    const addModels = (providerId: string, connected: boolean, list: string[]) => {
      const pid = providerId.trim().toLowerCase();
      if (!pid) return;
      let entry = map.get(pid);
      if (!entry) {
        entry = { providerId: pid, connected, models: [] };
        map.set(pid, entry);
      } else if (connected) {
        entry.connected = true;
      }
      const seen = new Set(entry.models.map((m) => m.toLowerCase()));
      for (const raw of list) {
        const m = raw.trim();
        if (!m || seen.has(m.toLowerCase())) continue;
        seen.add(m.toLowerCase());
        entry.models.push(m);
      }
    };

    for (const c of connections) {
      if (!c.enabled) continue;
      if (c.models && c.models.length > 0) {
        addModels(c.provider_id, true, c.models);
      } else {
        const preset = presets.find((p) => p.id === c.provider_id);
        if (preset?.default_models) {
          addModels(c.provider_id, true, preset.default_models);
        }
      }
    }
    if (map.size === 0) {
      for (const p of presets) {
        if (p.default_models && p.default_models.length > 0) {
          addModels(p.id, false, p.default_models);
        }
      }
    }
    return Array.from(map.values());
  }, [connections, presets]);

  const filteredCatalog = React.useMemo(() => {
    const q = comboModelQuery.trim().toLowerCase();
    return availableCatalog
      .filter((entry) => comboProviderFilter === "all" || entry.providerId === comboProviderFilter)
      .map((entry) => ({
        ...entry,
        models: q
          ? entry.models.filter(
              (m) =>
                m.toLowerCase().includes(q) ||
                `${entry.providerId}/${m}`.toLowerCase().includes(q),
            )
          : entry.models,
      }))
      .filter((entry) => entry.models.length > 0);
  }, [availableCatalog, comboProviderFilter, comboModelQuery]);

  const toggleComboStep = (providerId: string, model: string) => {
    setComboSteps((prev) => {
      const idx = prev.findIndex(
        (s) => s.provider_id === providerId && s.model === model,
      );
      if (idx >= 0) {
        return prev.filter((_, i) => i !== idx);
      }
      return [...prev, { provider_id: providerId, model }];
    });
  };

  const moveComboStep = (idx: number, dir: -1 | 1) => {
    setComboSteps((prev) => {
      const nextIdx = idx + dir;
      if (nextIdx < 0 || nextIdx >= prev.length) return prev;
      const copy = [...prev];
      const [item] = copy.splice(idx, 1);
      copy.splice(nextIdx, 0, item);
      return copy;
    });
  };

  const addCustomComboStep = () => {
    const raw = customStepModel.trim();
    if (!raw) return;
    let pid = customStepProvider.trim().toLowerCase() || "codex";
    let mod = raw;
    if (raw.includes("/")) {
      const slash = raw.indexOf("/");
      pid = raw.slice(0, slash).trim().toLowerCase();
      mod = raw.slice(slash + 1).trim();
    }
    if (!pid || !mod) return;
    setComboSteps((prev) => {
      if (prev.some((s) => s.provider_id === pid && s.model === mod)) return prev;
      return [...prev, { provider_id: pid, model: mod }];
    });
    setCustomStepModel("");
  };

  const setComboStepRole = (idx: number, role: string) => {
    setComboSteps((prev) =>
      prev.map((s, i) => (i === idx ? { ...s, role: role || undefined } : s)),
    );
  };

  const applyRecommendedSmartChain = () => {
    const preferredOrder: Array<{ model: string; role: string }> = [
      { model: "gpt-6.2-astra", role: "plan" },
      { model: "gpt-6.3-astra", role: "plan" },
      { model: "gpt-6.2-sol", role: "code" },
      { model: "gpt-6.1-terra", role: "debug" },
      { model: "gpt-6-luna", role: "fast" },
    ];
    const next: GatewayComboStep[] = [];
    const codexEntry = availableCatalog.find((e) => e.providerId === "codex");
    if (codexEntry) {
      for (const item of preferredOrder) {
        if (
          codexEntry.models.some((cm) => cm.toLowerCase() === item.model) &&
          !next.some((s) => s.model === item.model)
        ) {
          if (
            (item.model === "gpt-6.3-astra" || item.model === "gpt-6.2-astra") &&
            next.some((s) => s.role === "plan")
          ) {
            continue;
          }
          next.push({ provider_id: "codex", model: item.model, role: item.role });
        }
      }
      if (next.length === 0) {
        const roles = ["plan", "code", "debug", "fast"];
        for (let i = 0; i < Math.min(4, codexEntry.models.length); i++) {
          next.push({ provider_id: "codex", model: codexEntry.models[i], role: roles[i] });
        }
      }
    }
    for (const entry of availableCatalog) {
      if (entry.providerId === "codex" || !entry.connected || entry.models.length === 0) {
        continue;
      }
      if (entry.providerId === "antigravity") {
        const agyPreferred: Array<{ candidates: string[]; role: string }> = [
          { candidates: ["claude-opus-4-6-thinking", "claude-opus-4-5-high", "claude-opus-4-5-medium"], role: "plan" },
          { candidates: ["claude-sonnet-4-6", "claude-sonnet-4-5-medium", "gemini-4-neon"], role: "code" },
          { candidates: ["gemini-4-neon", "gemini-4-hydrogen", "gemini-4-carbon-low"], role: "debug" },
          { candidates: ["gemini-3-flash", "gemini-2.5-flash", "gemini-3.1-flash-lite"], role: "fast" },
        ];
        let added = 0;
        for (const slot of agyPreferred) {
          const match = slot.candidates.find((c) =>
            entry.models.some((m) => m.toLowerCase() === c.toLowerCase()),
          );
          if (match && !next.some((s) => s.provider_id === "antigravity" && s.model === match)) {
            next.push({ provider_id: "antigravity", model: match, role: slot.role });
            added++;
          }
        }
        if (added === 0) {
          const roles = ["plan", "code", "debug", "fast"];
          for (let i = 0; i < Math.min(4, entry.models.length); i++) {
            next.push({ provider_id: "antigravity", model: entry.models[i], role: roles[i] });
          }
        }
      } else {
        next.push({ provider_id: entry.providerId, model: entry.models[0] });
      }
    }
    if (!comboName.trim()) {
      setComboName("coding-pro");
    }
    setComboStrategy("smart_orchestrate");
    setComboSteps(next);
  };

  React.useEffect(() => {
    if (proxyStatus?.port) {
      setPortInput(proxyStatus.port);
    }
  }, [proxyStatus?.port]);

  React.useEffect(() => {
    setShieldInput(quotaShieldPct);
  }, [quotaShieldPct]);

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

  const resetKeyForm = () => {
    setEditingKeyId(null);
    setName("");
    setMode("sticky_drain");
    setPinnedConnId(connections[0]?.id ?? "");
    setPinnedWsId(connections[0]?.workspace_id ?? "");
    setAllowedProviders("");
    setAllowedConnections("");
    setAllowedModels("");
    setRpm(12);
    setDailyLimit(0);
    setMinQuota(15);
  };

  const handleStartEditKey = (k: GatewayKeyRecord) => {
    setEditingKeyId(k.id);
    setName(k.name);
    setMode(k.routing_mode);
    setPinnedConnId(k.pinned_connection_id ?? "");
    setPinnedWsId(k.pinned_workspace_id ?? "");
    setAllowedProviders((k.allowed_providers ?? []).join(", "));
    setAllowedConnections((k.allowed_connections ?? []).join(", "));
    setAllowedModels((k.allowed_models ?? []).join(", "));
    setRpm(k.rpm_limit || 12);
    setDailyLimit(k.daily_req_limit || 0);
    setMinQuota(k.min_quota_pct ?? 15);
  };

  const handleSubmitKey = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    const provs = allowedProviders
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const connIds = allowedConnections
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const mods = allowedModels
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);

    if (editingKeyId) {
      await onUpdateKey(editingKeyId, {
        name: name.trim(),
        routing_mode: mode,
        pinned_connection_id: mode === "pinned" ? pinnedConnId : "",
        pinned_workspace_id: mode === "pinned" ? pinnedWsId.trim() : "",
        allowed_providers: provs,
        allowed_connections: connIds,
        allowed_models: mods,
        rpm_limit: Number.isFinite(rpm) && rpm > 0 ? rpm : 20,
        daily_req_limit: Number.isFinite(dailyLimit) && dailyLimit >= 0 ? dailyLimit : 0,
        min_quota_pct: Number.isFinite(minQuota) && minQuota >= 0 ? minQuota : 10,
      });
      resetKeyForm();
      return;
    }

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
      resetKeyForm();
    }
  };

  const snippetKey = revealedKey || "anti_sk_...";
  const firstEnabledCombo = combos.find((c) => c.enabled);
  const firstCodexModel =
    connections.find((c) => c.enabled && c.provider_id === "codex")?.models?.[0] ||
    "gpt-5.4";
  const exampleModel = firstEnabledCombo
    ? `combo/${firstEnabledCombo.name}`
    : `codex/${firstCodexModel}`;
  const sdkKeyParam = ["api", "key"].join("_");
  const anthTokenVar = ["ANTHROPIC", "AUTH", "TOKEN"].join("_");
  const baseRoot = baseURL.replace(/\/v1\/?$/, "");
  const snippets = {
    curl: `curl ${baseURL}/chat/completions \\\n  -H "Authorization: Bearer ${snippetKey}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"${exampleModel}","messages":[{"role":"user","content":"Merhaba"}]}'`,
    claude: `# Claude Code (Anthropic /v1/messages — sıfır konfigürasyon kirliliği)\nanti launch claude --key ${snippetKey} --model ${exampleModel}\n\n# Veya doğrudan ortam değişkeni (PowerShell):\n$env:ANTHROPIC_BASE_URL = "${baseRoot}"\n$env:${anthTokenVar} = "${snippetKey}"\n$env:ANTHROPIC_MODEL = "${exampleModel}"`,
    codex: `# Codex CLI (sıfır konfigürasyon kirliliği) veya Cursor / IDE\nanti launch codex --key ${snippetKey} --model ${exampleModel}\n\nBase URL: ${baseURL}\nAPI Key:  ${snippetKey}\nModel:    ${exampleModel}  (antigravity/gemini-4-neon, codex/..., combo/<ad>)`,
    sdk: `from openai import OpenAI\nclient = OpenAI(base_url="${baseURL}", ${sdkKeyParam}="${snippetKey}")\nresp = client.chat.completions.create(\n    model="${exampleModel}",\n    messages=[{"role": "user", "content": "Merhaba"}]\n)`,
  };

  const handleCopySnippet = async () => {
    if (await copyToClipboard(snippets[snippetTab])) {
      setCopiedSnippet(true);
      window.setTimeout(() => setCopiedSnippet(false), 1500);
    }
  };

  const handleSubmitCombo = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!comboName.trim() || comboSteps.length === 0) return;
    if (editingComboId) {
      await onUpdateCombo(editingComboId, {
        name: comboName.trim(),
        description: comboDesc.trim(),
        strategy: comboStrategy,
        steps: comboSteps,
      });
    } else {
      await onCreateCombo({
        name: comboName.trim(),
        description: comboDesc.trim() || undefined,
        strategy: comboStrategy,
        steps: comboSteps,
      });
    }
    setEditingComboId(null);
    setComboName("");
    setComboDesc("");
    setComboSteps([]);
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
            <div
              className="flex items-center gap-1.5 text-[11px]"
              title="Resmi Codex / Antigravity hesabının kalan kotası bu yüzdelik eşiğin altına indiğinde hesap kilitlenmeden otomatik yedek workspace veya sağlayıcıya geçirilir (0 = kapalı)."
            >
              <ShieldCheck className="h-3.5 w-3.5 text-emerald-500" />
              <span className="text-muted-foreground">Kota Kalkanı (%):</span>
              <input
                type="number"
                min={0}
                max={50}
                value={shieldInput}
                onChange={(e) => setShieldInput(Number(e.target.value))}
                className="h-6 w-12 rounded border border-border bg-surface-sunken px-1.5 font-mono text-[11px]"
              />
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={busy}
                onClick={() =>
                  void onSaveQuotaShield(
                    Math.max(0, Math.min(50, Number.isFinite(shieldInput) ? shieldInput : 5)),
                  )
                }
                className="h-6 px-2 text-[10.5px]"
              >
                Kaydet
              </Button>
            </div>
            <div className="flex flex-wrap items-center gap-1">
              {(["curl", "claude", "codex", "sdk"] as const).map((t) => (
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
                  {t === "curl"
                    ? "cURL"
                    : t === "claude"
                      ? "Claude Code"
                      : t === "codex"
                        ? "Codex / Cursor"
                        : "OpenAI SDK"}
                </button>
              ))}
            </div>
          </div>

          <div className="relative">
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => void handleCopySnippet()}
              className="absolute right-2 top-2 h-6 gap-1 px-2 text-[10.5px]"
            >
              {copiedSnippet ? <Check className="h-3 w-3 text-success" /> : <Copy className="h-3 w-3" />}
              {copiedSnippet ? "Kopyalandı" : "Kopyala"}
            </Button>
            <pre className="overflow-x-auto rounded-md border border-border bg-surface-sunken p-2.5 pr-24 font-mono text-[11px] leading-relaxed text-foreground">
              {snippets[snippetTab]}
            </pre>
          </div>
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
                İzin Verilen Modeller (virgülle, boş=tümü, ör. gpt-5.4, gemini-4-neon*)
              </label>
              <input
                value={allowedModels}
                onChange={(e) => setAllowedModels(e.target.value)}
                placeholder="gpt-5.4, gemini-4-neon*"
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
              />
            </div>

            {editingKeyId ? (
              <div className="space-y-1 sm:col-span-2">
                <label className="font-medium text-foreground">
                  İzin Verilen Bağlantı ID&apos;leri (virgülle, boş=tümü)
                </label>
                <input
                  value={allowedConnections}
                  onChange={(e) => setAllowedConnections(e.target.value)}
                  placeholder="conn-id-1, conn-id-2"
                  className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs"
                />
              </div>
            ) : null}

            <div className="flex items-end justify-end gap-1.5">
              {editingKeyId ? (
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={resetKeyForm}
                  className="h-8 text-xs"
                >
                  İptal
                </Button>
              ) : null}
              <Button type="submit" size="sm" disabled={busy} className="h-8 flex-1 gap-1.5 text-xs">
                <KeyRound className="h-3.5 w-3.5" />
                {editingKeyId ? "Anahtarı Güncelle" : "Anahtar Oluştur"}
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
                      onClick={() => handleStartEditKey(k)}
                      className="h-7 gap-1 text-xs"
                    >
                      <Pencil className="h-3 w-3" />
                      Düzenle
                    </Button>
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
            <strong>Tek bir combo</strong> (ör. <code>combo/coding-pro</code>) oluşturmanız yeterli; <strong>Akıllı Orkestrasyon</strong> modu isteğin zorluğuna ve kalan kotaya göre hafif (<code>luna</code>), orta (<code>sol</code>/<code>terra</code>) veya ağır (<code>astra</code>) modeli otomatik seçer ve kota dolarsa sonraki workspace/yedek sağlayıcıya geçer.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          <form onSubmit={(e) => void handleSubmitCombo(e)} className="space-y-3">
            <div className="grid gap-2.5 sm:grid-cols-4">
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
              <div className="space-y-1">
                <label className="font-medium text-foreground">Orkestrasyon Stratejisi</label>
                <select
                  value={comboStrategy}
                  onChange={(e) =>
                    setComboStrategy(
                      e.target.value as "smart_orchestrate" | "priority_fallback",
                    )
                  }
                  className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2 text-xs"
                >
                  <option value="smart_orchestrate">Akıllı Orkestrasyon (Önerilen)</option>
                  <option value="priority_fallback">Sıralı Fallback (1 → 2 → 3)</option>
                </select>
              </div>
              <div className="space-y-1">
                <label className="font-medium text-foreground">Açıklama (opsiyonel)</label>
                <input
                  value={comboDesc}
                  onChange={(e) => setComboDesc(e.target.value)}
                  placeholder="Cursor ana kodlama zinciri"
                  className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 text-xs"
                />
              </div>
              <div className="flex items-end gap-1.5">
                {editingComboId ? (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      setEditingComboId(null);
                      setComboName("");
                      setComboDesc("");
                      setComboSteps([]);
                    }}
                    className="h-8 text-xs"
                  >
                    İptal
                  </Button>
                ) : null}
                <Button
                  type="submit"
                  size="sm"
                  disabled={busy || !comboName.trim() || comboSteps.length === 0}
                  className="h-8 flex-1 gap-1 text-xs"
                >
                  <Plus className="h-3.5 w-3.5" />
                  {editingComboId ? `Combo Güncelle (${comboSteps.length})` : `Combo Kaydet (${comboSteps.length} adım)`}
                </Button>
              </div>
            </div>

            {/* Selected Ordered Steps */}
            <div className="rounded-lg border border-border bg-surface-sunken/40 p-2.5 space-y-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="font-medium text-foreground">
                  {comboStrategy === "smart_orchestrate"
                    ? `Akıllı Havuz Modelleri (${comboSteps.length}) — Zorluk & kotaya göre otomatik seçilir`
                    : `Seçili Sıralı Zincir (${comboSteps.length})`}
                </span>
                <div className="flex items-center gap-2">
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={applyRecommendedSmartChain}
                    className="h-6 gap-1 px-2 text-[10.5px]"
                  >
                    <Sparkles className="h-3 w-3 text-primary" />
                    Önerilen Akıllı Zincir
                  </Button>
                  {comboSteps.length > 0 ? (
                    <button
                      type="button"
                      onClick={() => setComboSteps([])}
                      className="text-[10.5px] text-muted-foreground hover:text-destructive"
                    >
                      Temizle
                    </button>
                  ) : null}
                </div>
              </div>
              {comboSteps.length === 0 ? (
                <p className="text-[11px] text-muted-foreground">
                  Aşağıdaki listeden modellere tıklayarak 1. sıradan itibaren zincirinize ekleyin.
                </p>
              ) : (
                <div className="flex flex-wrap items-center gap-1.5">
                  {comboSteps.map((st, idx) => (
                    <div
                      key={`${st.provider_id}/${st.model}-${idx}`}
                      className="flex items-center gap-1 rounded-md border border-primary/40 bg-primary/10 px-2 py-1 font-mono text-[11px] text-foreground"
                    >
                      <span className="font-semibold text-primary">{idx + 1}.</span>
                      <span>
                        {st.provider_id}/{st.model}
                      </span>
                      {comboStrategy === "smart_orchestrate" ? (
                        <select
                          aria-label={`${st.model} görevi`}
                          value={st.role ?? ""}
                          onChange={(e) => setComboStepRole(idx, e.target.value)}
                          className="h-5 rounded border border-border/80 bg-surface px-1 font-sans text-[10px] text-foreground"
                        >
                          <option value="">Oto</option>
                          <option value="plan">Plan / Düşünme</option>
                          <option value="code">Kod Yazma</option>
                          <option value="debug">Debug / İnceleme</option>
                          <option value="fast">Hızlı / Basit</option>
                        </select>
                      ) : null}
                      <button
                        type="button"
                        disabled={idx === 0}
                        title="Yukarı taşı"
                        onClick={() => moveComboStep(idx, -1)}
                        className="ml-0.5 text-muted-foreground hover:text-foreground disabled:opacity-30"
                      >
                        <ArrowUp className="h-3 w-3" />
                      </button>
                      <button
                        type="button"
                        disabled={idx === comboSteps.length - 1}
                        title="Aşağı taşı"
                        onClick={() => moveComboStep(idx, 1)}
                        className="text-muted-foreground hover:text-foreground disabled:opacity-30"
                      >
                        <ArrowDown className="h-3 w-3" />
                      </button>
                      <button
                        type="button"
                        title="Kaldır"
                        onClick={() => toggleComboStep(st.provider_id, st.model)}
                        className="text-muted-foreground hover:text-destructive"
                      >
                        <X className="h-3 w-3" />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* Visual Click-to-Add Model Catalog */}
            <div className="rounded-lg border border-border bg-surface-sunken/25 p-2.5 space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-1">
                  <button
                    type="button"
                    onClick={() => setComboProviderFilter("all")}
                    className={cn(
                      "rounded-md border px-2 py-0.5 text-[10.5px] font-medium transition-colors",
                      comboProviderFilter === "all"
                        ? "border-primary bg-primary/15 text-primary"
                        : "border-border bg-surface text-muted-foreground hover:text-foreground",
                    )}
                  >
                    Tümü
                  </button>
                  {availableCatalog.map((entry) => (
                    <button
                      key={entry.providerId}
                      type="button"
                      onClick={() => setComboProviderFilter(entry.providerId)}
                      className={cn(
                        "rounded-md border px-2 py-0.5 text-[10.5px] font-medium uppercase transition-colors",
                        comboProviderFilter === entry.providerId
                          ? "border-primary bg-primary/15 text-primary"
                          : "border-border bg-surface text-muted-foreground hover:text-foreground",
                      )}
                    >
                      {entry.providerId} ({entry.models.length})
                    </button>
                  ))}
                </div>
                <div className="flex items-center gap-1.5">
                  <div className="relative">
                    <Search className="pointer-events-none absolute left-2 top-1.5 h-3.5 w-3.5 text-muted-foreground" />
                    <input
                      value={comboModelQuery}
                      onChange={(e) => setComboModelQuery(e.target.value)}
                      placeholder="Model ara..."
                      className="h-7 w-40 rounded-md border border-border bg-surface pl-7 pr-2 text-[11px]"
                    />
                  </div>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={() => void onRefreshModels()}
                    title="Bağlı sağlayıcılardan en güncel canlı model listesini çek"
                    className="h-7 gap-1 px-2 text-[11px]"
                  >
                    <RefreshCw className="h-3 w-3" />
                    Canlı Modelleri Çek
                  </Button>
                </div>
              </div>

              <div className="max-h-48 space-y-2 overflow-y-auto pr-1">
                {filteredCatalog.length === 0 ? (
                  <p className="py-2 text-center text-[11px] text-muted-foreground">
                    Eşleşen model bulunamadı. &quot;Canlı Modelleri Çek&quot; ile güncelleyebilir veya aşağıdan özel model ekleyebilirsiniz.
                  </p>
                ) : (
                  filteredCatalog.map((entry) => (
                    <div key={entry.providerId} className="space-y-1">
                      <p className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                        {entry.providerId}
                      </p>
                      <div className="flex flex-wrap gap-1.5">
                        {entry.models.map((mod) => {
                          const stepIdx = comboSteps.findIndex(
                            (s) => s.provider_id === entry.providerId && s.model === mod,
                          );
                          const selected = stepIdx >= 0;
                          const price = modelPricing?.[`${entry.providerId}/${mod}`];
                          const priceShort =
                            price && (price.input_per_million > 0 || price.output_per_million > 0)
                              ? `$${price.input_per_million}/$${price.output_per_million}`
                              : price
                                ? "Ücretsiz"
                                : "";
                          const priceTitle = price
                            ? `1M Girdi: $${price.input_per_million.toFixed(2)}${price.cached_input_per_million ? ` · Önbellek: $${price.cached_input_per_million.toFixed(2)}` : ""} · 1M Çıktı: $${price.output_per_million.toFixed(2)}${price.is_subscription ? " (Codex Aboneliğine Dahil)" : ""}`
                            : `${entry.providerId}/${mod}`;
                          return (
                            <button
                              key={`${entry.providerId}/${mod}`}
                              type="button"
                              title={priceTitle}
                              onClick={() => toggleComboStep(entry.providerId, mod)}
                              className={cn(
                                "flex items-center gap-1.5 rounded-md border px-2 py-1 font-mono text-[11px] transition-colors",
                                selected
                                  ? "border-emerald-500/50 bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                                  : "border-border bg-surface text-foreground hover:border-primary/60 hover:bg-primary/5",
                              )}
                            >
                              {selected ? (
                                <span className="rounded bg-emerald-500/20 px-1 text-[9.5px] font-bold">
                                  #{stepIdx + 1}
                                </span>
                              ) : (
                                <Plus className="h-3 w-3 text-muted-foreground" />
                              )}
                              <span>{mod}</span>
                              {priceShort ? (
                                <span className="text-[9.5px] text-muted-foreground">
                                  {priceShort}
                                </span>
                              ) : null}
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  ))
                )}
              </div>

              {/* Optional manual custom slug fallback */}
              <div className="flex flex-wrap items-center gap-1.5 border-t border-border/60 pt-2">
                <select
                  aria-label="Özel model sağlayıcısı"
                  value={customStepProvider}
                  onChange={(e) => setCustomStepProvider(e.target.value)}
                  className="h-7 rounded border border-border bg-surface px-1.5 text-[11px]"
                >
                  {availableCatalog.map((entry) => (
                    <option key={entry.providerId} value={entry.providerId}>
                      {entry.providerId}
                    </option>
                  ))}
                  {!availableCatalog.some((e) => e.providerId === "codex") ? (
                    <option value="codex">codex</option>
                  ) : null}
                </select>
                <input
                  value={customStepModel}
                  onChange={(e) => setCustomStepModel(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      addCustomComboStep();
                    }
                  }}
                  placeholder="Listede olmayan yeni model adı ekle (opsiyonel)..."
                  className="h-7 flex-1 rounded border border-border bg-surface px-2 font-mono text-[11px]"
                />
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={!customStepModel.trim()}
                  onClick={addCustomComboStep}
                  className="h-7 px-2 text-[11px]"
                >
                  Ekle
                </Button>
              </div>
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
                      <Badge variant="outline" className="text-[10px]">
                        {c.strategy === "smart_orchestrate"
                          ? "Akıllı Orkestrasyon"
                          : "Sıralı Fallback"}
                      </Badge>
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
                            {st.role ? (
                              <span className="mr-1 font-sans text-[9.5px] font-semibold text-primary">
                                [
                                {st.role === "plan"
                                  ? "Plan"
                                  : st.role === "code"
                                    ? "Kod"
                                    : st.role === "debug"
                                      ? "Debug"
                                      : st.role === "fast"
                                        ? "Hızlı"
                                        : st.role}
                                ]
                              </span>
                            ) : null}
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
                      disabled={busy || testingComboId === c.id}
                      onClick={() => {
                        setTestingComboId(c.id);
                        void onTestCombo(c).finally(() => setTestingComboId(null));
                      }}
                      className="h-7 gap-1 text-xs"
                    >
                      {testingComboId === c.id ? (
                        <Loader2 className="h-3 w-3 animate-spin" />
                      ) : (
                        <FlaskConical className="h-3 w-3" />
                      )}
                      Test Et
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        setEditingComboId(c.id);
                        setComboName(c.name);
                        setComboDesc(c.description ?? "");
                        setComboStrategy(
                          c.strategy === "priority_fallback"
                            ? "priority_fallback"
                            : "smart_orchestrate",
                        );
                        setComboSteps(c.steps ?? []);
                      }}
                      className="h-7 gap-1 text-xs"
                    >
                      <Pencil className="h-3 w-3" />
                      Düzenle
                    </Button>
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
