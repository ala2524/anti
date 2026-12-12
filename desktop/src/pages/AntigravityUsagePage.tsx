import * as React from "react";
import {
  Activity,
  BarChart3,
  Cpu,
  RefreshCw,
  Users,
} from "lucide-react";
import {
  formatRelativeReset,
  getTierMeta,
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
  AccountSummary,
  AntigravityUsageResponse,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface AntigravityUsagePageProps {
  accounts: AccountSummary[];
  usage: AntigravityUsageResponse | null;
  loading: boolean;
  onRefresh: (hours: number, email?: string, liveAccounts?: boolean) => void;
}

function formatBucketLabel(unix: number, isDaily: boolean): string {
  const d = new Date(unix * 1000);
  if (isDaily) {
    return d.toLocaleDateString("tr-TR", { day: "2-digit", month: "2-digit" });
  }
  return d.toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit" });
}

function avgOf(vals: Array<number | null | undefined>): number | null {
  let sum = 0;
  let cnt = 0;
  for (const v of vals) {
    if (typeof v === "number" && Number.isFinite(v) && v >= 0) {
      sum += v;
      cnt++;
    }
  }
  return cnt > 0 ? Math.round(sum / cnt) : null;
}

function barColor(pct: number | null | undefined): string {
  if (typeof pct !== "number") return "bg-muted-foreground/30";
  if (pct >= 60) return "bg-emerald-500/85";
  if (pct >= 25) return "bg-amber-500/85";
  return "bg-destructive/85";
}

export function AntigravityUsagePage({
  accounts,
  usage,
  loading,
  onRefresh,
}: AntigravityUsagePageProps) {
  const [hours, setHours] = React.useState(24);
  const [emailFilter, setEmailFilter] = React.useState("");
  const [chartMode, setChartMode] = React.useState<"used" | "remaining">("used");

  const filteredAccounts = React.useMemo(() => {
    if (!emailFilter) return accounts;
    return accounts.filter((a) => a.email === emailFilter);
  }, [accounts, emailFilter]);

  const healthyCount = filteredAccounts.filter(
    (a) => a.health_status === "healthy" || (!a.health_status && a.logged_in),
  ).length;
  const issueCount = filteredAccounts.length - healthyCount;

  const avgGemPro = avgOf(filteredAccounts.map((a) => a.gem_pro_pct));
  const avgClaude = avgOf(filteredAccounts.map((a) => a.claude_pct));
  const avgFlash = avgOf(filteredAccounts.map((a) => a.gem_flash_pct));

  const sum = usage?.summary;
  const logs = usage?.logs ?? [];
  const timeSeries = sum?.time_series ?? [];
  const isDailyChart = hours > 48;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-foreground">
            Antigravity Kullanım, Kota Analizi & Loglar
          </h1>
          <p className="text-xs text-muted-foreground">
            Tüm Antigravity hesap havuzunuzun canlı Gemini Pro, Claude ve Flash kota dağılımı, saatlik/günlük tüketim grafiği ve işlem geçmişi.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <select
            value={hours}
            onChange={(e) => {
              const h = Number(e.target.value);
              setHours(h);
              onRefresh(h, emailFilter || undefined, false);
            }}
            className="h-8 rounded-md border border-border bg-surface-sunken px-2 text-xs"
          >
            <option value={24}>Son 24 Saat</option>
            <option value={168}>Son 7 Gün</option>
            <option value={720}>Son 30 Gün</option>
          </select>

          <select
            value={emailFilter}
            onChange={(e) => {
              const em = e.target.value;
              setEmailFilter(em);
              onRefresh(hours, em || undefined, false);
            }}
            className="h-8 max-w-[210px] rounded-md border border-border bg-surface-sunken px-2 text-xs"
          >
            <option value="">Tüm Hesaplar ({accounts.length})</option>
            {accounts.map((a) => (
              <option key={a.email} value={a.email}>
                {a.email}
              </option>
            ))}
          </select>

          <Button
            size="sm"
            variant="outline"
            disabled={loading}
            onClick={() => onRefresh(hours, emailFilter || undefined, true)}
            className="h-8 gap-1 text-xs"
          >
            <RefreshCw className={cn("h-3.5 w-3.5", loading && "animate-spin")} />
            Canlı Yenile
          </Button>
        </div>
      </div>

      {/* 5 Summary KPI Cards */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="flex items-center gap-1 text-[11px]">
              <Users className="h-3 w-3 text-primary" />
              Hesap Havuzu
            </CardDescription>
            <CardTitle className="font-mono text-xl">
              {filteredAccounts.length}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[11px] text-muted-foreground">
            Sağlıklı: <strong className="text-foreground">{healthyCount}</strong> · Sorunlu/Bekleyen: {issueCount}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Gemini Pro (Ort. Kalan)</CardDescription>
            <CardTitle className="font-mono text-xl text-sky-500 dark:text-sky-400">
              {avgGemPro !== null ? `%${avgGemPro}` : "—"}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[10.5px] text-muted-foreground">
            Kullanılan: {avgGemPro !== null ? `%${100 - avgGemPro}` : "—"}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Claude (Ort. Kalan)</CardDescription>
            <CardTitle className="font-mono text-xl text-emerald-500 dark:text-emerald-400">
              {avgClaude !== null ? `%${avgClaude}` : "—"}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[10.5px] text-muted-foreground">
            Kullanılan: {avgClaude !== null ? `%${100 - avgClaude}` : "—"}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Gemini Flash (Ort. Kalan)</CardDescription>
            <CardTitle className="font-mono text-xl text-violet-500 dark:text-violet-400">
              {avgFlash !== null ? `%${avgFlash}` : "—"}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[10.5px] text-muted-foreground">
            Kullanılan: {avgFlash !== null ? `%${100 - avgFlash}` : "—"}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">İşlem Özeti</CardDescription>
            <CardTitle className="font-mono text-xl">
              {sum?.switch_count ?? 0} geçiş
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[10.5px] text-muted-foreground">
            Yenileme: {sum?.refresh_count ?? 0} · Warmup: {sum?.warmup_count ?? 0} · Örnek: {sum?.snapshot_count ?? 0}
          </CardContent>
        </Card>
      </div>

      {/* Hourly / Daily Quota Chart */}
      <Card>
        <CardHeader className="pb-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <CardTitle className="flex items-center gap-1.5 text-sm">
                <BarChart3 className="h-4 w-4 text-primary" />
                Kota Trend Grafiği ({isDailyChart ? "Günlük" : "Saatlik"})
              </CardTitle>
              <CardDescription className="text-[11px]">
                Mavi: Gemini Pro · Yeşil: Claude · Mor: Gemini Flash ({chartMode === "used" ? "Kullanılan %" : "Kalan %"})
              </CardDescription>
            </div>
            <div className="flex items-center gap-1 rounded-md border border-border bg-surface-sunken p-0.5 text-[11px]">
              <button
                type="button"
                onClick={() => setChartMode("used")}
                className={cn(
                  "rounded px-2 py-0.5 font-medium transition-colors",
                  chartMode === "used"
                    ? "bg-primary/15 text-primary"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                Kullanılan %
              </button>
              <button
                type="button"
                onClick={() => setChartMode("remaining")}
                className={cn(
                  "rounded px-2 py-0.5 font-medium transition-colors",
                  chartMode === "remaining"
                    ? "bg-primary/15 text-primary"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                Kalan %
              </button>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {timeSeries.length === 0 ? (
            <p className="py-6 text-center text-xs text-muted-foreground">
              Henüz zaman serisi kaydı yok. Yukarıdan &quot;Canlı Yenile&quot;ye tıkladığınızda otomatik olarak kaydedilmeye başlar.
            </p>
          ) : (
            <div className="space-y-2">
              <div className="flex h-36 items-end gap-2 overflow-x-auto rounded-md border border-border/70 bg-surface-sunken/30 px-3 pb-2 pt-4">
                {timeSeries.map((pt) => {
                  const gp =
                    chartMode === "used"
                      ? pt.gem_pro_used_pct
                      : Math.max(0, pt.gem_pro_rem_pct);
                  const cl =
                    chartMode === "used"
                      ? pt.claude_used_pct
                      : Math.max(0, pt.claude_rem_pct);
                  const gf =
                    chartMode === "used"
                      ? pt.gem_flash_used_pct
                      : Math.max(0, pt.gem_flash_rem_pct);
                  const label = formatBucketLabel(pt.bucket_unix, isDailyChart);
                  const tip = `${label} (${pt.samples} örnek) — Gemini Pro: %${gp} · Claude: %${cl} · Flash: %${gf}`;
                  return (
                    <div
                      key={pt.bucket_unix}
                      title={tip}
                      className="flex h-full min-w-[44px] flex-1 flex-col items-center justify-end gap-1"
                    >
                      <div className="flex h-full w-full max-w-[42px] items-end justify-center gap-0.5">
                        <div
                          className="w-2.5 rounded-t bg-sky-500/85 transition-all"
                          style={{ height: `${Math.max(4, gp)}%` }}
                        />
                        <div
                          className="w-2.5 rounded-t bg-emerald-500/85 transition-all"
                          style={{ height: `${Math.max(4, cl)}%` }}
                        />
                        <div
                          className="w-2.5 rounded-t bg-violet-500/85 transition-all"
                          style={{ height: `${Math.max(4, gf)}%` }}
                        />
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
                  Gemini Pro
                </span>
                <span className="flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-emerald-500/85" />
                  Claude
                </span>
                <span className="flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-violet-500/85" />
                  Gemini Flash
                </span>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Per-Account Quota Breakdown Table */}
      <Card>
        <CardHeader className="pb-2">
          <CardTitle className="flex items-center gap-1.5 text-sm">
            <Cpu className="h-4 w-4 text-primary" />
            Hesap & Model Bazlı Kota Dağılımı ({filteredAccounts.length})
          </CardTitle>
        </CardHeader>
        <CardContent className="overflow-x-auto text-xs">
          {filteredAccounts.length === 0 ? (
            <p className="py-4 text-center text-muted-foreground">
              Kayıtlı Antigravity hesabı bulunamadı.
            </p>
          ) : (
            <table className="w-full border-collapse text-left font-mono text-[11px]">
              <thead>
                <tr className="border-b border-border text-muted-foreground">
                  <th className="py-1.5 pr-3">Hesap</th>
                  <th className="py-1.5 pr-3">Plan</th>
                  <th className="py-1.5 pr-3">Gemini Pro</th>
                  <th className="py-1.5 pr-3">Claude</th>
                  <th className="py-1.5 pr-3">Flash</th>
                  <th className="py-1.5 pr-3">5s Sıfırlama</th>
                  <th className="py-1.5 w-28">Doluluk</th>
                </tr>
              </thead>
              <tbody>
                {filteredAccounts.map((a) => {
                  const tier = getTierMeta(a.tier);
                  const avgRem = a.avg_remaining_pct ?? a.five_hour_remaining_pct ?? null;
                  return (
                    <tr key={a.email} className="border-b border-border/50">
                      <td className="py-2 pr-3">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="font-semibold text-foreground">{a.email}</span>
                          {a.active_cli ? (
                            <Badge variant="default" className="h-4 px-1 text-[9px]">CLI</Badge>
                          ) : null}
                          {a.active_ide ? (
                            <Badge variant="success" className="h-4 px-1 text-[9px]">IDE</Badge>
                          ) : null}
                        </div>
                      </td>
                      <td className="py-2 pr-3">
                        {tier ? (
                          <Badge variant="outline" className={cn("h-4 px-1 text-[9px]", tier.pillClass)}>
                            {tier.shortLabel}
                          </Badge>
                        ) : (
                          "—"
                        )}
                      </td>
                      <td className="py-2 pr-3 text-sky-600 dark:text-sky-400">
                        {typeof a.gem_pro_pct === "number" ? `%${a.gem_pro_pct}` : a.gem_pro || "—"}
                      </td>
                      <td className="py-2 pr-3 text-emerald-600 dark:text-emerald-400">
                        {typeof a.claude_pct === "number" ? `%${a.claude_pct}` : a.claude || "—"}
                      </td>
                      <td className="py-2 pr-3 text-violet-600 dark:text-violet-400">
                        {typeof a.gem_flash_pct === "number" ? `%${a.gem_flash_pct}` : a.gem_flash || "—"}
                      </td>
                      <td className="py-2 pr-3 text-muted-foreground">
                        {a.five_hour_reset_time ? formatRelativeReset(a.five_hour_reset_time) : "—"}
                      </td>
                      <td className="py-2">
                        <div className="h-2 w-full overflow-hidden rounded-full bg-surface-sunken">
                          <div
                            className={cn("h-full rounded-full", barColor(avgRem))}
                            style={{ width: `${typeof avgRem === "number" ? Math.max(4, avgRem) : 0}%` }}
                          />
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

      {/* Activity Logs */}
      <Card>
        <CardHeader className="pb-2">
          <CardTitle className="flex items-center gap-1.5 text-sm">
            <Activity className="h-4 w-4 text-primary" />
            Antigravity İşlem & Geçiş Logları ({logs.length})
          </CardTitle>
        </CardHeader>
        <CardContent className="overflow-x-auto text-xs">
          {logs.length === 0 ? (
            <p className="py-6 text-center text-muted-foreground">
              Henüz kayıtlı Antigravity işlem geçmişi yok. Hesap geçişi (switch), kota yenileme veya warmup yaptığınızda burada listelenir.
            </p>
          ) : (
            <table className="w-full border-collapse text-left font-mono text-[11px]">
              <thead>
                <tr className="border-b border-border text-muted-foreground">
                  <th className="py-1.5 pr-3">Zaman</th>
                  <th className="py-1.5 pr-3">İşlem</th>
                  <th className="py-1.5 pr-3">Hesap</th>
                  <th className="py-1.5 pr-3">Hedef</th>
                  <th className="py-1.5 pr-3">Durum</th>
                  <th className="py-1.5">Detay</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((l) => (
                  <tr key={l.id} className="border-b border-border/50">
                    <td className="py-1.5 pr-3 text-muted-foreground">
                      {new Date(l.timestamp * 1000).toLocaleTimeString("tr-TR")}
                    </td>
                    <td className="py-1.5 pr-3">
                      <Badge variant="outline" className="text-[10px] uppercase">
                        {l.action}
                      </Badge>
                    </td>
                    <td className="py-1.5 pr-3">{l.email || "Tümü"}</td>
                    <td className="py-1.5 pr-3 text-muted-foreground">{l.target || "—"}</td>
                    <td className="py-1.5 pr-3">
                      <Badge
                        variant={l.status === "ok" ? "success" : "destructive"}
                        className="text-[10px]"
                      >
                        {l.status === "ok" ? "Başarılı" : "Hata"}
                      </Badge>
                    </td>
                    <td className="py-1.5 truncate max-w-[260px] text-muted-foreground">
                      {l.detail || "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
