import * as React from "react";
import {
  Activity,
  BarChart3,
  Coins,
  Cpu,
  RefreshCw,
  Terminal,
  X,
  Zap,
} from "lucide-react";
import { bridge } from "@/lib/bridge";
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
  GatewayKeyRecord,
  GatewayUsageResponse,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface GatewayUsagePageProps {
  usage: GatewayUsageResponse | null;
  keys: GatewayKeyRecord[];
  loading: boolean;
  onRefresh: (hours: number, keyId?: string) => void;
}

function formatCompactTokens(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return "0";
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
  return String(n);
}

function formatUSD(v?: number): string {
  const n = v ?? 0;
  if (!Number.isFinite(n) || n <= 0) return "$0.00";
  if (n < 0.01) return `$${n.toFixed(4)}`;
  return `$${n.toFixed(2)}`;
}

function formatBucketLabel(unix: number, isDaily: boolean): string {
  const d = new Date(unix * 1000);
  if (isDaily) {
    return d.toLocaleDateString("tr-TR", { day: "2-digit", month: "2-digit" });
  }
  return d.toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit" });
}

function formatLogTimestamp(unix: number): string {
  const d = new Date(unix * 1000);
  const now = new Date();
  const sameDay =
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate();
  if (sameDay) {
    return d.toLocaleTimeString("tr-TR");
  }
  return d.toLocaleString("tr-TR", {
    day: "2-digit",
    month: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

function formatDurationSince(iso?: string): string {
  if (!iso) return "—";
  const ms = Date.now() - Date.parse(iso);
  if (!Number.isFinite(ms) || ms < 0) return "az önce";
  const sec = Math.floor(ms / 1000);
  if (sec < 60) return `${sec}sn`;
  const min = Math.floor(sec / 60);
  if (min < 60) return `${min}dk`;
  const hr = Math.floor(min / 60);
  return `${hr}sa ${min % 60}dk`;
}

export function GatewayUsagePage({
  usage,
  keys,
  loading,
  onRefresh,
}: GatewayUsagePageProps) {
  const [hours, setHours] = React.useState(24);
  const [keyFilter, setKeyFilter] = React.useState("");
  const [chartMetric, setChartMetric] = React.useState<"tokens" | "requests">("tokens");
  const [acpSessions, setAcpSessions] = React.useState<GatewayACPSession[]>([]);
  const [fastLaneHits, setFastLaneHits] = React.useState(0);
  const [sessionsLoading, setSessionsLoading] = React.useState(false);

  const loadSessions = React.useCallback(async () => {
    setSessionsLoading(true);
    try {
      const res = await bridge.gateway.getSessions();
      setAcpSessions(res.sessions ?? []);
      setFastLaneHits(res.fast_lane_hits ?? 0);
    } catch {
      // Gateway may not be running yet; ignore silently.
    } finally {
      setSessionsLoading(false);
    }
  }, []);

  React.useEffect(() => {
    void loadSessions();
    const timer = window.setInterval(() => {
      void loadSessions();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [loadSessions]);

  const handleCloseSession = React.useCallback(
    async (id: string) => {
      try {
        await bridge.gateway.closeSession(id);
        await loadSessions();
      } catch {
        // ignore
      }
    },
    [loadSessions],
  );

  const sum = usage?.summary;
  const logs = usage?.logs ?? [];
  const byModel = sum?.by_model ?? [];
  const timeSeries = sum?.time_series ?? [];
  const isDailyChart = hours > 48;

  const keyNameById = React.useMemo(() => {
    const m = new Map<string, string>();
    for (const k of keys) m.set(k.id, k.name);
    return m;
  }, [keys]);

  const promptTokens = sum?.prompt_tokens ?? 0;
  const completionTokens = sum?.completion_tokens ?? 0;
  const totalTokens = promptTokens + completionTokens;
  const totalCost = sum?.estimated_cost_usd ?? 0;

  const maxSeriesVal = React.useMemo(() => {
    let max = 1;
    for (const pt of timeSeries) {
      const val =
        chartMetric === "tokens"
          ? pt.prompt_tokens + pt.completion_tokens
          : pt.requests;
      if (val > max) max = val;
    }
    return max;
  }, [timeSeries, chartMetric]);

  const maxModelTokens = React.useMemo(() => {
    let max = 1;
    for (const m of byModel) {
      const t = m.prompt_tokens + m.completion_tokens;
      if (t > max) max = t;
    }
    return max;
  }, [byModel]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-foreground">
            Gateway Kullanımı, Token & Maliyet Analizi
          </h1>
          <p className="text-xs text-muted-foreground">
            Model bazlı Girdi (Input) / Çıktı (Output) token tüketimi, tahmini API eşdeğer değeri ($) ve zaman grafikleri. Prompt içerikleri asla saklanmaz.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <select
            value={hours}
            onChange={(e) => {
              const h = Number(e.target.value);
              setHours(h);
              onRefresh(h, keyFilter || undefined);
            }}
            className="h-8 rounded-md border border-border bg-surface-sunken px-2 text-xs"
          >
            <option value={24}>Son 24 Saat</option>
            <option value={168}>Son 7 Gün</option>
            <option value={720}>Son 30 Gün</option>
          </select>

          <select
            value={keyFilter}
            onChange={(e) => {
              const k = e.target.value;
              setKeyFilter(k);
              onRefresh(hours, k || undefined);
            }}
            className="h-8 rounded-md border border-border bg-surface-sunken px-2 text-xs"
          >
            <option value="">Tüm API Anahtarları</option>
            {keys.map((k) => (
              <option key={k.id} value={k.id}>
                {k.name}
              </option>
            ))}
          </select>

          <Button
            size="sm"
            variant="outline"
            disabled={loading}
            onClick={() => onRefresh(hours, keyFilter || undefined)}
            className="h-8 gap-1 text-xs"
          >
            <RefreshCw className={cn("h-3.5 w-3.5", loading && "animate-spin")} />
            Yenile
          </Button>
        </div>
      </div>

      {/* Summary KPI Cards */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Toplam İstek</CardDescription>
            <CardTitle className="font-mono text-xl">
              {sum?.total_requests ?? 0}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[11px] text-muted-foreground">
            Başarılı: <strong className="text-foreground">{sum?.success_requests ?? 0}</strong> · Hata: {sum?.error_requests ?? 0}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Girdi Token (Input)</CardDescription>
            <CardTitle className="font-mono text-xl text-sky-500 dark:text-sky-400">
              {formatCompactTokens(promptTokens)}
            </CardTitle>
          </CardHeader>
          <CardContent className="font-mono text-[10.5px] text-muted-foreground">
            {promptTokens.toLocaleString("tr-TR")} token
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Çıktı Token (Output)</CardDescription>
            <CardTitle className="font-mono text-xl text-emerald-500 dark:text-emerald-400">
              {formatCompactTokens(completionTokens)}
            </CardTitle>
          </CardHeader>
          <CardContent className="font-mono text-[10.5px] text-muted-foreground">
            {completionTokens.toLocaleString("tr-TR")} token
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="flex items-center gap-1 text-[11px]">
              <Coins className="h-3 w-3 text-amber-500" />
              Tahmini API Değeri
            </CardDescription>
            <CardTitle className="font-mono text-xl text-amber-500 dark:text-amber-400">
              {formatUSD(totalCost)}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[10.5px] text-muted-foreground">
            Toplam {formatCompactTokens(totalTokens)} token eşdeğeri
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Gecikme & 429</CardDescription>
            <CardTitle className="font-mono text-xl">
              {sum?.avg_latency_ms ?? 0} ms
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[11px] text-muted-foreground">
            429 / Limit engeli: <strong className="text-foreground">{sum?.rate_limited_count ?? 0}</strong>
          </CardContent>
        </Card>
      </div>

      {/* Time-Series Bar Chart */}
      <Card>
        <CardHeader className="pb-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <CardTitle className="flex items-center gap-1.5 text-sm">
                <BarChart3 className="h-4 w-4 text-primary" />
                Kullanım Grafiği ({isDailyChart ? "Günlük" : "Saatlik"})
              </CardTitle>
              <CardDescription className="text-[11px]">
                {chartMetric === "tokens"
                  ? "Mavi: Girdi (Input) Token · Yeşil: Çıktı (Output) Token"
                  : "Zaman dilimine göre toplam istek sayısı"}
              </CardDescription>
            </div>
            <div className="flex items-center gap-1 rounded-md border border-border bg-surface-sunken p-0.5 text-[11px]">
              <button
                type="button"
                onClick={() => setChartMetric("tokens")}
                className={cn(
                  "rounded px-2 py-0.5 font-medium transition-colors",
                  chartMetric === "tokens"
                    ? "bg-primary/15 text-primary"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                Token (Girdi / Çıktı)
              </button>
              <button
                type="button"
                onClick={() => setChartMetric("requests")}
                className={cn(
                  "rounded px-2 py-0.5 font-medium transition-colors",
                  chartMetric === "requests"
                    ? "bg-primary/15 text-primary"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                İstek Sayısı
              </button>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {timeSeries.length === 0 ? (
            <p className="py-6 text-center text-xs text-muted-foreground">
              Grafik için henüz kayıtlı veri yok. Gateway üzerinden istek gönderdiğinizde otomatik oluşur.
            </p>
          ) : (
            <div className="space-y-2">
              <div className="flex h-36 items-end gap-1.5 overflow-x-auto rounded-md border border-border/70 bg-surface-sunken/30 px-3 pb-2 pt-4">
                {timeSeries.map((pt) => {
                  const totalPtTokens = pt.prompt_tokens + pt.completion_tokens;
                  const val = chartMetric === "tokens" ? totalPtTokens : pt.requests;
                  const pct = Math.max(4, Math.round((val / maxSeriesVal) * 100));
                  const inRatio =
                    totalPtTokens > 0
                      ? Math.round((pt.prompt_tokens / totalPtTokens) * 100)
                      : 50;
                  const outRatio = 100 - inRatio;
                  const label = formatBucketLabel(pt.bucket_unix, isDailyChart);
                  const tooltipText = `${label} — ${pt.requests} istek · Girdi: ${pt.prompt_tokens.toLocaleString("tr-TR")} · Çıktı: ${pt.completion_tokens.toLocaleString("tr-TR")}${pt.error_requests > 0 ? ` · Hata: ${pt.error_requests}` : ""}`;

                  return (
                    <div
                      key={pt.bucket_unix}
                      title={tooltipText}
                      className="group flex h-full min-w-[26px] flex-1 flex-col items-center justify-end gap-1"
                    >
                      <span className="font-mono text-[9px] text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100">
                        {chartMetric === "tokens" ? formatCompactTokens(val) : val}
                      </span>
                      <div
                        className="flex w-full max-w-[34px] flex-col overflow-hidden rounded-t bg-surface-elevated transition-all"
                        style={{ height: `${pct}%` }}
                      >
                        {chartMetric === "tokens" ? (
                          <>
                            <div
                              className="w-full bg-emerald-500/85"
                              style={{ height: `${outRatio}%` }}
                            />
                            <div
                              className="w-full bg-sky-500/85"
                              style={{ height: `${inRatio}%` }}
                            />
                          </>
                        ) : (
                          <div className="h-full w-full bg-primary/80" />
                        )}
                      </div>
                      <span className="truncate font-mono text-[9px] text-muted-foreground">
                        {label}
                      </span>
                    </div>
                  );
                })}
              </div>
              <div className="flex flex-wrap items-center gap-4 text-[10.5px] text-muted-foreground">
                <span className="flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-sky-500/85" />
                  Girdi (Input): {formatCompactTokens(promptTokens)}
                </span>
                <span className="flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-emerald-500/85" />
                  Çıktı (Output): {formatCompactTokens(completionTokens)}
                </span>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Per-Model Usage, Token & Pricing Breakdown */}
      <Card>
        <CardHeader className="pb-2">
          <CardTitle className="flex items-center gap-1.5 text-sm">
            <Cpu className="h-4 w-4 text-primary" />
            Model Bazlı Token & Fiyat Dağılımı ({byModel.length})
          </CardTitle>
          <CardDescription className="text-[11px]">
            Her model için 1M token referans birim fiyatı ($Girdi / $Çıktı), yakılan token ve tahmini API karşılığı. Codex OAuth abonelik içi kullanımda tasarruf değerini gösterir.
          </CardDescription>
        </CardHeader>
        <CardContent className="overflow-x-auto text-xs">
          {byModel.length === 0 ? (
            <p className="py-4 text-center text-muted-foreground">
              Henüz model bazlı kullanım kaydı yok.
            </p>
          ) : (
            <table className="w-full border-collapse text-left font-mono text-[11px]">
              <thead>
                <tr className="border-b border-border text-muted-foreground">
                  <th className="py-1.5 pr-3">Model</th>
                  <th className="py-1.5 pr-3">İstek</th>
                  <th className="py-1.5 pr-3">Girdi (Input)</th>
                  <th className="py-1.5 pr-3">Çıktı (Output)</th>
                  <th className="py-1.5 pr-3">Birim Fiyat (1M)</th>
                  <th className="py-1.5 pr-3">Tahmini $</th>
                  <th className="py-1.5 w-32">Dağılım</th>
                </tr>
              </thead>
              <tbody>
                {byModel.map((m) => {
                  const mTotal = m.prompt_tokens + m.completion_tokens;
                  const barPct = Math.max(4, Math.round((mTotal / maxModelTokens) * 100));
                  const inPct = mTotal > 0 ? Math.round((m.prompt_tokens / mTotal) * 100) : 50;
                  return (
                    <tr key={m.id} className="border-b border-border/50">
                      <td className="py-2 pr-3">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="font-semibold text-foreground">{m.id}</span>
                          {m.is_subscription ? (
                            <Badge variant="outline" className="h-4 px-1 text-[9px] text-emerald-600 dark:text-emerald-300 border-emerald-500/35">
                              Abonelik
                            </Badge>
                          ) : null}
                        </div>
                      </td>
                      <td className="py-2 pr-3">{m.total_requests}</td>
                      <td className="py-2 pr-3 text-sky-600 dark:text-sky-400">
                        {formatCompactTokens(m.prompt_tokens)}
                      </td>
                      <td className="py-2 pr-3 text-emerald-600 dark:text-emerald-400">
                        {formatCompactTokens(m.completion_tokens)}
                      </td>
                      <td className="py-2 pr-3 text-muted-foreground">
                        ${(m.input_price_per_m ?? 0).toFixed(2)} / ${(m.output_price_per_m ?? 0).toFixed(2)}
                      </td>
                      <td className="py-2 pr-3 font-semibold text-amber-600 dark:text-amber-400">
                        {formatUSD(m.estimated_cost_usd)}
                      </td>
                      <td className="py-2">
                        <div className="h-2 w-full overflow-hidden rounded-full bg-surface-sunken">
                          <div className="flex h-full" style={{ width: `${barPct}%` }}>
                            <div className="h-full bg-sky-500/85" style={{ width: `${inPct}%` }} />
                            <div className="h-full bg-emerald-500/85" style={{ width: `${100 - inPct}%` }} />
                          </div>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>

      {/* Recent Logs */}
      <Card>
        <CardHeader className="pb-2">
          <CardTitle className="flex items-center gap-1.5 text-sm">
            <Activity className="h-4 w-4 text-primary" />
            Son İstek Kayıtları ({logs.length})
          </CardTitle>
        </CardHeader>
        <CardContent className="overflow-x-auto text-xs">
          {logs.length === 0 ? (
            <p className="py-6 text-center text-muted-foreground">
              Henüz kayıtlı Gateway isteği yok.
            </p>
          ) : (
            <table className="w-full border-collapse text-left font-mono text-[11px]">
              <thead>
                <tr className="border-b border-border text-muted-foreground">
                  <th className="py-1.5 pr-3">Zaman</th>
                  <th className="py-1.5 pr-3">Anahtar</th>
                  <th className="py-1.5 pr-3">Sağlayıcı</th>
                  <th className="py-1.5 pr-3">Model</th>
                  <th className="py-1.5 pr-3">Durum</th>
                  <th className="py-1.5 pr-3">Girdi / Çıktı</th>
                  <th className="py-1.5 pr-3">Tahmini $</th>
                  <th className="py-1.5">Süre</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((l) => (
                  <tr key={l.id} className="border-b border-border/50">
                    <td className="py-1.5 pr-3 text-muted-foreground">
                      {formatLogTimestamp(l.timestamp)}
                    </td>
                    <td className="py-1.5 pr-3">
                      {keyNameById.get(l.api_key_id) || l.api_key_id.slice(0, 8)}
                    </td>
                    <td className="py-1.5 pr-3">
                      <Badge variant="outline" className="text-[10px]">
                        {l.provider_id || "—"}
                      </Badge>
                    </td>
                    <td className="py-1.5 pr-3">{l.model || "—"}</td>
                    <td className="py-1.5 pr-3">
                      <div className="flex flex-wrap items-center gap-1">
                        <Badge
                          variant={
                            l.status_code >= 200 && l.status_code < 300
                              ? "success"
                              : l.status_code === 429
                                ? "warning"
                                : "destructive"
                          }
                          className="text-[10px]"
                        >
                          {l.status_code}
                        </Badge>
                        {l.error_code ? (
                          <span
                            title={l.error_code}
                            className="max-w-[140px] truncate rounded bg-destructive/10 px-1 py-0.5 text-[9.5px] text-destructive"
                          >
                            {l.error_code}
                          </span>
                        ) : null}
                      </div>
                    </td>
                    <td className="py-1.5 pr-3">
                      <span className="text-sky-600 dark:text-sky-400">
                        {formatCompactTokens(l.prompt_tokens)}
                      </span>
                      {" / "}
                      <span className="text-emerald-600 dark:text-emerald-400">
                        {formatCompactTokens(l.completion_tokens)}
                      </span>
                    </td>
                    <td className="py-1.5 pr-3 text-amber-600 dark:text-amber-400">
                      {formatUSD(l.estimated_cost_usd)}
                    </td>
                    <td className="py-1.5 text-muted-foreground">{l.latency_ms} ms</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>

      {/* Live ACP Sessions & Flash Fast-Lane Monitor */}
      <Card>
        <CardHeader className="pb-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <CardTitle className="flex items-center gap-2 text-sm">
                <Terminal className="h-4 w-4 text-primary" />
                Canlı Antigravity (agy acp) Oturumları &amp; Flash Fast-Lane
              </CardTitle>
              <CardDescription className="text-xs">
                İzole boş dizinde çalışan aktif ACP süreçleri ve yardımcı görev (başlık/özet) yönlendirme sayısı.
              </CardDescription>
            </div>
            <div className="flex items-center gap-2">
              <Badge variant="outline" className="gap-1 text-[11px]">
                <Zap className="h-3 w-3 text-amber-500" />
                Flash Fast-Lane: {fastLaneHits}
              </Badge>
              <Button
                variant="outline"
                size="sm"
                className="h-7 gap-1 px-2 text-xs"
                disabled={sessionsLoading}
                onClick={() => void loadSessions()}
              >
                <RefreshCw className={cn("h-3 w-3", sessionsLoading && "animate-spin")} />
                Oturumları Yenile
              </Button>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {acpSessions.length === 0 ? (
            <p className="text-xs text-muted-foreground">
              Şu an aktif ACP oturumu yok. Antigravity sağlayıcısı üzerinden istek geldiğinde izole oturumlar burada canlı görünür.
            </p>
          ) : (
            <div className="space-y-2">
              {acpSessions.map((s) => (
                <div
                  key={s.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border/80 bg-surface-sunken/50 px-3 py-2 text-xs"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-[11px] font-medium">{s.id}</span>
                    <Badge variant="secondary" className="text-[10px]">
                      {s.model || "default"}
                    </Badge>
                    <Badge variant={s.in_flight ? "warning" : "success"} className="text-[10px]">
                      {s.in_flight ? "Çalışıyor" : "Hazır"}
                    </Badge>
                    <span className="text-[11px] text-muted-foreground">
                      {s.turn_count} tur · süre {formatDurationSince(s.created_at)} · boşta{" "}
                      {formatDurationSince(s.last_used_at)}
                    </span>
                  </div>
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-6 gap-1 px-2 text-[11px] text-destructive hover:text-destructive"
                    onClick={() => void handleCloseSession(s.id)}
                  >
                    <X className="h-3 w-3" />
                    Sonlandır
                  </Button>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
