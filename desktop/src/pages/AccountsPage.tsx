import * as React from "react";
import {
  Activity,
  AlertCircle,
  ChevronDown,
  ChevronUp,
  Download,
  Info,
  Layers,
  Loader2,
  LogIn,
  Monitor,
  RefreshCw,
  Sparkles,
  Square,
  Terminal,
  Trash2,
  Users,
  Zap,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  findActiveTargetAccounts,
  formatShortDate,
  parseAccountStatusTags,
  parseQuotaPercent,
  type ConfirmOptions,
  type RunCommandOptions,
  type TerminalJobState,
} from "@/components/shared";
import type { AccountSummary } from "@/lib/types";
import { cn } from "@/lib/utils";

interface AccountsPageProps {
  accounts: AccountSummary[];
  loading: boolean;
  error: string | null;
  terminal: TerminalJobState;
  onReloadAccounts: () => void;
  onRunCommand: (opts: RunCommandOptions) => Promise<void>;
  onStopJob: () => void;
  onConfirm: (opts: ConfirmOptions) => void;
}

function StatusBadge({ tag }: { tag: string }) {
  switch (tag) {
    case "cli":
      return (
        <Badge variant="default" className="h-5 px-1.5 text-[10px] uppercase">
          cli
        </Badge>
      );
    case "ide":
      return (
        <Badge variant="secondary" className="h-5 px-1.5 text-[10px] uppercase">
          ide
        </Badge>
      );
    case "active":
      return (
        <Badge variant="success" className="h-5 px-1.5 text-[10px]">
          aktif
        </Badge>
      );
    case "token-exp":
      return (
        <Badge variant="destructive" className="h-5 px-1.5 text-[10px]">
          token süresi doldu
        </Badge>
      );
    default:
      return (
        <Badge variant="outline" className="h-5 px-1.5 text-[10px]">
          {tag}
        </Badge>
      );
  }
}

function QuotaBar({
  label,
  rawValue,
  numericPct,
}: {
  label: string;
  rawValue?: string;
  numericPct?: number | null;
}) {
  const pct =
    typeof numericPct === "number" ? numericPct : parseQuotaPercent(rawValue);
  const used = pct !== null ? Math.max(0, Math.min(100, 100 - pct)) : null;

  const barColor =
    pct === null
      ? "bg-muted-foreground/25"
      : pct >= 60
        ? "bg-success"
        : pct >= 25
          ? "bg-warning"
          : "bg-destructive";

  const remColor =
    pct === null
      ? "text-muted-foreground"
      : pct >= 60
        ? "text-success"
        : pct >= 25
          ? "text-warning"
          : "text-destructive";

  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between gap-2 text-[11px]">
        <span className="font-medium text-muted-foreground">{label}</span>
        {pct !== null && used !== null ? (
          <span className="flex items-center gap-2 font-mono text-[10.5px]">
            <span className={cn("font-semibold", remColor)}>
              Kalan: %{pct}
            </span>
            <span className="text-muted-foreground">
              Kullanım: %{used}
            </span>
          </span>
        ) : (
          <span className="font-mono text-[10.5px] text-muted-foreground">—</span>
        )}
      </div>
      <div className="flex h-2 w-full overflow-hidden rounded-full bg-surface-sunken">
        <div
          className={cn(
            "h-full transition-all duration-300",
            barColor,
          )}
          style={{ width: `${pct ?? 0}%` }}
        />
        {used !== null && used > 0 ? (
          <div
            className="h-full bg-destructive/20 transition-all duration-300"
            style={{ width: `${used}%` }}
          />
        ) : null}
      </div>
    </div>
  );
}

function AccountCardSkeleton() {
  return (
    <Card className="border-border bg-surface">
      <CardHeader className="space-y-2 pb-3">
        <div className="flex items-center justify-between gap-2">
          <Skeleton className="h-4 w-44" />
          <Skeleton className="h-5 w-12" />
        </div>
        <div className="flex gap-1.5">
          <Skeleton className="h-4 w-10" />
          <Skeleton className="h-4 w-10" />
        </div>
      </CardHeader>
      <CardContent className="space-y-2.5 pb-3">
        <Skeleton className="h-6 w-full" />
        <Skeleton className="h-6 w-full" />
        <Skeleton className="h-6 w-full" />
      </CardContent>
      <CardFooter className="flex gap-1.5 border-t border-border/60 pt-3">
        <Skeleton className="h-7 flex-1" />
        <Skeleton className="h-7 flex-1" />
        <Skeleton className="h-7 w-7" />
      </CardFooter>
    </Card>
  );
}

export function AccountsPage({
  accounts,
  loading,
  error,
  terminal,
  onReloadAccounts,
  onRunCommand,
  onStopJob,
  onConfirm,
}: AccountsPageProps) {
  const [expandedModels, setExpandedModels] = React.useState<Record<string, boolean>>({});
  const runningCommand = terminal.status === "running";

  const { cli, ide } = findActiveTargetAccounts(accounts);

  // Average remaining & used quota across accounts that have numeric quota data.
  const quotaTotals = React.useMemo(() => {
    const remValues: number[] = [];
    for (const acc of accounts) {
      if (typeof acc.avg_remaining_pct === "number") {
        remValues.push(acc.avg_remaining_pct);
        continue;
      }
      const fallback = [
        parseQuotaPercent(acc.gem_pro),
        parseQuotaPercent(acc.gem_flash),
        parseQuotaPercent(acc.claude),
      ].filter((v): v is number => v !== null);
      if (fallback.length > 0) {
        remValues.push(
          Math.round(fallback.reduce((a, b) => a + b, 0) / fallback.length),
        );
      }
    }
    if (remValues.length === 0) {
      return { avgRemaining: null as number | null, avgUsed: null as number | null };
    }
    const avgRem = Math.round(
      remValues.reduce((a, b) => a + b, 0) / remValues.length,
    );
    return { avgRemaining: avgRem, avgUsed: 100 - avgRem };
  }, [accounts]);

  const runAndRefresh = React.useCallback(
    (opts: RunCommandOptions) => {
      void onRunCommand({
        ...opts,
        showOutputDrawer: opts.showOutputDrawer ?? false,
        onDone: (code, out) => {
          opts.onDone?.(code, out);
          if (code === 0) {
            onReloadAccounts();
          }
        },
      });
    },
    [onReloadAccounts, onRunCommand],
  );

  const handleSwitch = (email: string, target: "agy" | "ide" | "all") => {
    runAndRefresh({
      command: "switch",
      args: [email],
      flags: { target },
    });
  };

  const handleRemove = (email: string) => {
    onConfirm({
      title: "Hesabı Sil",
      description: `${email} hesabı yerel veritabanından kalıcı olarak silinecek. Bu işlem geri alınamaz.`,
      commandPreview: `anti remove ${email} --yes`,
      confirmLabel: "Hesabı Sil",
      variant: "destructive",
      onConfirm: () =>
        runAndRefresh({
          command: "remove",
          args: [email],
          confirm: true,
        }),
    });
  };

  const handleAutoSwitch = () => {
    onConfirm({
      title: "Otomatik Kota Geçişi",
      description:
        "Mevcut kotası en yüksek uygun hesaba otomatik geçiş yapılacak. Devam edilsin mi?",
      commandPreview: "anti auto-switch --yes",
      confirmLabel: "Geçiş Yap",
      variant: "default",
      onConfirm: () =>
        runAndRefresh({
          command: "auto-switch",
          confirm: true,
        }),
    });
  };

  const lastTerminalLine = React.useMemo(() => {
    if (!terminal.output.trim()) {
      return "";
    }
    const lines = terminal.output.trim().split("\n");
    return lines[lines.length - 1] ?? "";
  }, [terminal.output]);

  return (
    <div className="space-y-4">
      {/* Priority 2 Hero Action Bar: 1-Click Login / Import / Refresh / Auto-Switch */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            2. Hesaplar &amp; Kota
          </h1>
          <p className="text-xs text-muted-foreground">
            Tek tuşla oturum ekleyin, CLI / IDE hesapları arasında geçiş yapın, kalan ve kullanılan kotaları takip edin.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                size="sm"
                disabled={runningCommand}
                onClick={() => runAndRefresh({ command: "login" })}
                className="gap-1.5"
              >
                <LogIn className="h-3.5 w-3.5" />
                <span>Login (Yeni Hesap)</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Tarayıcı üzerinden Google OAuth girişi başlatır (anti login)</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={runningCommand}
                onClick={() => runAndRefresh({ command: "import-ide" })}
                className="gap-1.5"
              >
                <Download className="h-3.5 w-3.5" />
                <span>IDE&apos;den Al</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Açık Antigravity IDE oturumunu içe aktarır (anti import-ide)</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={runningCommand}
                onClick={() => runAndRefresh({ command: "import-cli" })}
                className="gap-1.5"
              >
                <Terminal className="h-3.5 w-3.5" />
                <span>CLI&apos;dan Al</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Antigravity CLI kimlik deposundan içe aktarır (anti import-cli)</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={runningCommand}
                onClick={() => runAndRefresh({ command: "refresh-all" })}
                className="gap-1.5"
              >
                <RefreshCw
                  className={cn("h-3.5 w-3.5", runningCommand && "animate-spin")}
                />
                <span>Tüm Kotaları Yenile</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Tüm hesapların canlı kota verilerini günceller (anti refresh-all)</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={runningCommand || accounts.length === 0}
                onClick={handleAutoSwitch}
                className="gap-1.5"
              >
                <Zap className="h-3.5 w-3.5 text-warning" />
                <span>Otomatik Geçiş</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>En yüksek kotaya sahip hesaba geçer (anti auto-switch)</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                disabled={loading}
                onClick={onReloadAccounts}
                aria-label="Listeyi yenile"
                className="h-8 w-8"
              >
                <RefreshCw
                  className={cn("h-3.5 w-3.5", loading && "animate-spin")}
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Hesap listesini yenile</TooltipContent>
          </Tooltip>
        </div>
      </div>

      {/* Inline Live Status Notification Strip */}
      {terminal.status !== "idle" ? (
        <div
          className={cn(
            "flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 text-xs",
            terminal.status === "running"
              ? "border-primary/40 bg-primary/10 text-foreground"
              : terminal.status === "success"
                ? "border-success/40 bg-success/10 text-foreground"
                : terminal.status === "stopped"
                  ? "border-warning/40 bg-warning/10 text-foreground"
                  : "border-destructive/40 bg-destructive/10 text-destructive",
          )}
        >
          <div className="flex min-w-0 flex-1 items-center gap-2">
            {terminal.status === "running" ? (
              <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-primary" />
            ) : (
              <Activity className="h-3.5 w-3.5 shrink-0" />
            )}
            <code className="shrink-0 rounded bg-surface-sunken px-1.5 py-0.5 font-mono text-[11px]">
              {terminal.commandLine}
            </code>
            <span className="truncate text-[11px] text-muted-foreground">
              {terminal.status === "running"
                ? lastTerminalLine || "İşlem çalışıyor…"
                : terminal.status === "success"
                  ? lastTerminalLine || "İşlem başarıyla tamamlandı."
                  : terminal.status === "stopped"
                    ? "İşlem durduruldu."
                    : terminal.error || lastTerminalLine || "Komut hata ile sonlandı."}
            </span>
          </div>

          {terminal.status === "running" ? (
            <Button
              size="sm"
              variant="destructive"
              onClick={onStopJob}
              className="h-6 gap-1 px-2 text-[11px]"
            >
              <Square className="h-3 w-3" />
              <span>Durdur</span>
            </Button>
          ) : null}
        </div>
      ) : null}

      {/* 4 Summary KPI Cards: Active CLI, Active IDE, Avg Remaining %, Avg Used % */}
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-4">
        <div className="rounded-lg border border-border bg-surface p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-[11px] font-medium text-muted-foreground">
              Aktif CLI (agy)
            </span>
            <Badge variant={cli ? "default" : "outline"} className="h-5 px-1.5 text-[10px]">
              {cli ? "AKTİF" : "YOK"}
            </Badge>
          </div>
          <p
            title={cli?.email || "Seçili CLI hesabı yok"}
            className="selectable mt-1.5 truncate font-mono text-xs font-semibold text-foreground"
          >
            {cli?.email || "Seçili değil"}
          </p>
        </div>

        <div className="rounded-lg border border-border bg-surface p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-[11px] font-medium text-muted-foreground">
              Aktif IDE
            </span>
            <Badge variant={ide ? "secondary" : "outline"} className="h-5 px-1.5 text-[10px]">
              {ide ? "AKTİF" : "YOK"}
            </Badge>
          </div>
          <p
            title={ide?.email || "Seçili IDE hesabı yok"}
            className="selectable mt-1.5 truncate font-mono text-xs font-semibold text-foreground"
          >
            {ide?.email || "Seçili değil"}
          </p>
        </div>

        <div className="rounded-lg border border-border bg-surface p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-[11px] font-medium text-muted-foreground">
              Kalan Kota Ortalaması
            </span>
            <span className="font-mono text-xs font-semibold text-success">
              {quotaTotals.avgRemaining !== null ? `%${quotaTotals.avgRemaining}` : "—"}
            </span>
          </div>
          <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-surface-sunken">
            <div
              className="h-full rounded-full bg-success transition-all duration-300"
              style={{ width: `${quotaTotals.avgRemaining ?? 0}%` }}
            />
          </div>
        </div>

        <div className="rounded-lg border border-border bg-surface p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-[11px] font-medium text-muted-foreground">
              Kullanılan Kota Ortalaması
            </span>
            <span className="font-mono text-xs font-semibold text-warning">
              {quotaTotals.avgUsed !== null ? `%${quotaTotals.avgUsed}` : "—"}
            </span>
          </div>
          <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-surface-sunken">
            <div
              className="h-full rounded-full bg-warning transition-all duration-300"
              style={{ width: `${quotaTotals.avgUsed ?? 0}%` }}
            />
          </div>
        </div>
      </div>

      {/* Error banner */}
      {error ? (
        <div className="flex items-start gap-2.5 rounded-lg border border-destructive/40 bg-destructive/10 px-3.5 py-2.5 text-xs text-destructive">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
          <div className="min-w-0 flex-1 space-y-0.5">
            <p className="font-medium">Hesap listesi alınırken bir sorun oluştu</p>
            <p className="selectable break-all font-mono text-[11px] opacity-90">
              {error}
            </p>
          </div>
        </div>
      ) : null}

      {/* Loading Skeletons */}
      {loading && accounts.length === 0 ? (
        <div className="grid grid-cols-1 items-start gap-3 md:grid-cols-2 xl:grid-cols-3">
          <AccountCardSkeleton />
          <AccountCardSkeleton />
          <AccountCardSkeleton />
        </div>
      ) : null}

      {/* Empty State */}
      {!loading && accounts.length === 0 ? (
        <Card className="border-dashed border-border bg-surface/60">
          <CardContent className="flex flex-col items-center justify-center gap-4 py-12 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-xl border border-border bg-surface-elevated text-primary">
              <Users className="h-6 w-6" />
            </div>
            <div className="max-w-md space-y-1">
              <h2 className="text-sm font-semibold text-foreground">
                Henüz kayıtlı Google hesabınız yok
              </h2>
              <p className="text-xs leading-relaxed text-muted-foreground">
                Tek tuşla Google OAuth ile yeni hesap ekleyin veya halihazırda açık olan Antigravity IDE / CLI oturumunu içe aktarın.
              </p>
            </div>
            <div className="flex flex-wrap items-center justify-center gap-2">
              <Button
                size="sm"
                disabled={runningCommand}
                onClick={() => runAndRefresh({ command: "login" })}
                className="gap-1.5"
              >
                <LogIn className="h-3.5 w-3.5" />
                <span>Tarayıcı ile Giriş (login)</span>
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={runningCommand}
                onClick={() => runAndRefresh({ command: "import-ide" })}
                className="gap-1.5"
              >
                <Download className="h-3.5 w-3.5" />
                <span>IDE&apos;den İçe Aktar</span>
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={runningCommand}
                onClick={() => runAndRefresh({ command: "import-cli" })}
                className="gap-1.5"
              >
                <Terminal className="h-3.5 w-3.5" />
                <span>CLI&apos;dan İçe Aktar</span>
              </Button>
            </div>
          </CardContent>
        </Card>
      ) : null}

      {/* Accounts Grid */}
      {accounts.length > 0 ? (
        <div className="grid grid-cols-1 items-start gap-3 md:grid-cols-2 xl:grid-cols-3">
          {accounts.map((acc) => {
            const tags = parseAccountStatusTags(acc.status);
            const isCliActive = Boolean(acc.active_cli || tags.includes("cli"));
            const isIdeActive = Boolean(acc.active_ide || tags.includes("ide"));
            const isAnyActive =
              isCliActive || isIdeActive || tags.includes("active");
            const isExpanded = Boolean(expandedModels[acc.email]);
            const models = acc.models ?? [];

            return (
              <Card
                key={acc.email}
                className={cn(
                  "flex flex-col justify-between border-border bg-surface transition-colors hover:border-border-strong",
                  isAnyActive && "border-primary/45 shadow-sm",
                )}
              >
                <CardHeader className="space-y-2 pb-3">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0 flex-1">
                      <p
                        title={acc.email}
                        className="selectable truncate font-mono text-xs font-semibold text-foreground"
                      >
                        {acc.email}
                      </p>
                      {acc.avg_remaining_pct !== null &&
                      acc.avg_remaining_pct !== undefined ? (
                        <p className="mt-0.5 text-[11px] text-muted-foreground">
                          Ortalama:{" "}
                          <span className="font-mono font-medium text-success">
                            Kalan %{acc.avg_remaining_pct}
                          </span>{" "}
                          ·{" "}
                          <span className="font-mono font-medium text-warning">
                            Kullanım %{acc.avg_used_pct ?? 100 - acc.avg_remaining_pct}
                          </span>
                        </p>
                      ) : null}
                    </div>
                    {isAnyActive ? (
                      <Sparkles className="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary" />
                    ) : null}
                  </div>

                  <div className="flex flex-wrap items-center gap-1">
                    {tags.length > 0 ? (
                      tags.map((tag) => <StatusBadge key={tag} tag={tag} />)
                    ) : (
                      <Badge
                        variant="outline"
                        className="h-5 px-1.5 text-[10px] text-muted-foreground"
                      >
                        pasif
                      </Badge>
                    )}
                  </div>
                </CardHeader>

                <CardContent className="space-y-2.5 pb-3">
                  <QuotaBar
                    label="Gemini Pro"
                    rawValue={acc.gem_pro}
                    numericPct={acc.gem_pro_pct}
                  />
                  <QuotaBar
                    label="Gemini Flash"
                    rawValue={acc.gem_flash}
                    numericPct={acc.gem_flash_pct}
                  />
                  <QuotaBar
                    label="Claude"
                    rawValue={acc.claude}
                    numericPct={acc.claude_pct}
                  />

                  {models.length > 0 ? (
                    <div className="pt-1">
                      <button
                        type="button"
                        onClick={() =>
                          setExpandedModels((prev) => ({
                            ...prev,
                            [acc.email]: !prev[acc.email],
                          }))
                        }
                        className="flex w-full items-center justify-between rounded-md border border-border/70 bg-surface-sunken/60 px-2 py-1 text-[11px] font-medium text-muted-foreground transition-colors hover:text-foreground"
                      >
                        <span>Model Bazlı Detay ({models.length})</span>
                        {isExpanded ? (
                          <ChevronUp className="h-3.5 w-3.5" />
                        ) : (
                          <ChevronDown className="h-3.5 w-3.5" />
                        )}
                      </button>

                      {isExpanded ? (
                        <div className="mt-2 max-h-48 space-y-2 overflow-y-auto rounded-md border border-border/70 bg-surface-sunken/50 p-2">
                          {models.map((m) => (
                            <div key={m.name} className="space-y-1 text-[10.5px]">
                              <div className="flex items-center justify-between gap-2">
                                <span className="truncate font-mono text-foreground" title={m.name}>
                                  {m.name}
                                </span>
                                <span className="shrink-0 font-mono">
                                  <span className="text-success">%{m.remaining_pct}</span>
                                  {" / "}
                                  <span className="text-warning">%{m.used_pct}</span>
                                </span>
                              </div>
                              <div className="flex h-1 w-full overflow-hidden rounded-full bg-surface">
                                <div
                                  className="h-full bg-success"
                                  style={{ width: `${m.remaining_pct}%` }}
                                />
                                <div
                                  className="h-full bg-destructive/25"
                                  style={{ width: `${m.used_pct}%` }}
                                />
                              </div>
                              {m.reset_time ? (
                                <p className="text-[10px] text-muted-foreground">
                                  Sıfırlama: {formatShortDate(m.reset_time)}
                                </p>
                              ) : null}
                            </div>
                          ))}
                        </div>
                      ) : null}
                    </div>
                  ) : null}
                </CardContent>

                <CardFooter className="flex flex-wrap items-center justify-between gap-1.5 border-t border-border/60 pt-3">
                  <div className="flex items-center gap-1">
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant={isCliActive ? "default" : "outline"}
                          size="sm"
                          disabled={runningCommand}
                          onClick={() => handleSwitch(acc.email, "agy")}
                          className="h-7 gap-1 px-2 text-[11px]"
                        >
                          <Terminal className="h-3 w-3" />
                          <span>CLI Geç</span>
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>
                        anti switch {acc.email} --target agy
                      </TooltipContent>
                    </Tooltip>

                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant={isIdeActive ? "secondary" : "outline"}
                          size="sm"
                          disabled={runningCommand}
                          onClick={() => handleSwitch(acc.email, "ide")}
                          className="h-7 gap-1 px-2 text-[11px]"
                        >
                          <Monitor className="h-3 w-3" />
                          <span>IDE Geç</span>
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>
                        anti switch {acc.email} --target ide
                      </TooltipContent>
                    </Tooltip>

                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant="outline"
                          size="sm"
                          disabled={runningCommand}
                          onClick={() => handleSwitch(acc.email, "all")}
                          className="h-7 gap-1 px-2 text-[11px]"
                        >
                          <Layers className="h-3 w-3" />
                          <span>Hepsi</span>
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>
                        anti switch {acc.email} --target all
                      </TooltipContent>
                    </Tooltip>
                  </div>

                  <div className="flex items-center gap-1">
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          disabled={runningCommand}
                          onClick={() =>
                            runAndRefresh({
                              command: "refresh",
                              args: [acc.email],
                            })
                          }
                          aria-label={`${acc.email} kotasını yenile`}
                          className="h-7 w-7"
                        >
                          <RefreshCw className="h-3.5 w-3.5" />
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>Kotayı yenile (anti refresh)</TooltipContent>
                    </Tooltip>

                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          disabled={runningCommand}
                          onClick={() =>
                            void onRunCommand({
                              command: "info",
                              args: [acc.email],
                              showOutputDrawer: true,
                            })
                          }
                          aria-label={`${acc.email} detayları`}
                          className="h-7 w-7"
                        >
                          <Info className="h-3.5 w-3.5" />
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>Detaylı model kotası (anti info)</TooltipContent>
                    </Tooltip>

                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          disabled={runningCommand}
                          onClick={() => handleRemove(acc.email)}
                          aria-label={`${acc.email} hesabını sil`}
                          className="h-7 w-7 text-destructive hover:bg-destructive/10 hover:text-destructive"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>Hesabı sil (anti remove --yes)</TooltipContent>
                    </Tooltip>
                  </div>
                </CardFooter>
              </Card>
            );
          })}
        </div>
      ) : null}
    </div>
  );
}
