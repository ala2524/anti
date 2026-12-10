import * as React from "react";
import {
  Activity,
  AlertCircle,
  CalendarClock,
  ChevronDown,
  ChevronUp,
  Clock,
  Download,
  Info,
  Layers,
  Loader2,
  LogIn,
  Monitor,
  Power,
  RefreshCw,
  RotateCw,
  ShieldCheck,
  Sparkles,
  Square,
  Terminal,
  Trash2,
  UserPlus,
  Users,
  Zap,
} from "lucide-react";
import { AccountAlertsBanner } from "@/components/AccountAlertsBanner";
import { RegisterAccountsDialog } from "@/components/RegisterAccountsDialog";
import { RiskBadge } from "@/components/RiskBadge";
import { SmartRecommendationCard } from "@/components/SmartRecommendationCard";
import { WeeklyCycleCard } from "@/components/WeeklyCycleCard";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  ACCOUNT_TIERS,
  computeAccountEfficiency,
  findActiveTargetAccounts,
  formatRelativeReset,
  formatShortDate,
  getAccountAuthState,
  getAccountResetBreakdown,
  getTierMeta,
  parseAccountStatusTags,
  parseQuotaPercent,
  type ConfirmOptions,
  type RunCommandOptions,
  type TerminalJobState,
} from "@/components/shared";
import type {
  AccountSortMode,
  AccountSummary,
  AccountTier,
  AppControlAction,
  AppStatusResponse,
  DeviceVerificationStatus,
  QuotaBucket,
  RegisterAccountEntry,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface AccountsPageProps {
  accounts: AccountSummary[];
  selectedEmail: string | null;
  onSelectEmail: (email: string) => void;
  sortMode: AccountSortMode;
  onSortModeChange: (mode: AccountSortMode) => void;
  appStatus: AppStatusResponse | null;
  deviceVerification?: DeviceVerificationStatus;
  appBusy: boolean;
  onControlApp: (action: AppControlAction) => void;
  loading: boolean;
  error: string | null;
  terminal: TerminalJobState;
  onReloadAccounts: (live?: boolean) => void;
  onRefreshInfo?: () => void;
  onSetTier: (email: string, tier: AccountTier) => Promise<void>;
  onRegisterAccounts: (entries: RegisterAccountEntry[]) => Promise<void>;
  onQuickLoginEmail: (email: string) => void;
  sequentialLogin: {
    active: boolean;
    currentEmail: string | null;
    doneCount: number;
    totalCount: number;
  };
  onStartSequentialLogin: (emails: string[]) => void;
  onCancelSequentialLogin: () => void;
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
    case "pending":
      return (
        <Badge variant="warning" className="h-5 px-1.5 text-[10px]">
          giriş bekliyor
        </Badge>
      );
    case "blocked":
      return (
        <Badge variant="destructive" className="h-5 px-1.5 text-[10px] uppercase">
          bloke
        </Badge>
      );
    case "paid-off":
      return (
        <Badge variant="warning" className="h-5 px-1.5 text-[10px]">
          paid kapandı
        </Badge>
      );
    case "reauth":
      return (
        <Badge variant="destructive" className="h-5 px-1.5 text-[10px]">
          tekrar giriş
        </Badge>
      );
    case "token-exp":
      return (
        <Badge variant="destructive" className="h-5 px-1.5 text-[10px]">
          token süresi doldu
        </Badge>
      );
    case "cooldown":
      return (
        <Badge variant="warning" className="h-5 px-1.5 text-[10px]">
          soğuma (429)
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

function barColors(pct: number | null) {
  if (pct === null) {
    return {
      bar: "bg-muted-foreground/25",
      text: "text-muted-foreground",
    };
  }
  if (pct >= 60) {
    return { bar: "bg-success", text: "text-success" };
  }
  if (pct >= 25) {
    return { bar: "bg-warning", text: "text-warning" };
  }
  return { bar: "bg-destructive", text: "text-destructive" };
}

function QuotaBar({
  label,
  rawValue,
  numericPct,
  resetTime,
  description,
  icon,
}: {
  label: string;
  rawValue?: string;
  numericPct?: number | null;
  resetTime?: string;
  description?: string;
  icon?: React.ReactNode;
}) {
  const pct =
    typeof numericPct === "number" ? numericPct : parseQuotaPercent(rawValue);
  const used = pct !== null ? Math.max(0, Math.min(100, 100 - pct)) : null;
  const { bar, text } = barColors(pct);
  const rel = formatRelativeReset(resetTime);

  return (
    <div className="space-y-1.5">
      <div className="flex items-center justify-between gap-2 text-xs">
        <span className="flex items-center gap-1.5 font-medium text-foreground">
          {icon}
          <span>{label}</span>
        </span>
        {pct !== null && used !== null ? (
          <span className="flex items-center gap-2 font-mono text-[11px]">
            <span className={cn("font-semibold", text)}>Kalan: %{pct}</span>
            <span className="text-muted-foreground">Kullanım: %{used}</span>
          </span>
        ) : (
          <span className="font-mono text-[11px] text-muted-foreground">
            —
          </span>
        )}
      </div>
      <div className="flex h-2.5 w-full overflow-hidden rounded-full bg-surface-sunken">
        <div
          className={cn("h-full transition-all duration-300", bar)}
          style={{ width: `${pct ?? 0}%` }}
        />
        {used !== null && used > 0 ? (
          <div
            className="h-full bg-destructive/20 transition-all duration-300"
            style={{ width: `${used}%` }}
          />
        ) : null}
      </div>
      {resetTime || description ? (
        <div className="flex flex-wrap items-center justify-between gap-2 text-[10.5px] text-muted-foreground">
          <span>
            {resetTime
              ? `Sıfırlama: ${formatShortDate(resetTime)}${rel ? ` (${rel})` : ""}`
              : pct === 100
                ? "Tam dolu (kullanım yok)"
                : ""}
          </span>
        </div>
      ) : null}
    </div>
  );
}

function formatGroupTitle(name: string): string {
  const low = name.toLowerCase();
  if (low.includes("gemini")) {
    return "Gemini Modelleri";
  }
  if (low.includes("claude")) {
    return "Claude & GPT Modelleri";
  }
  return name;
}

function formatBucketLabel(bucket: QuotaBucket): string {
  if (bucket.window === "weekly") {
    return "Haftalık Limit";
  }
  if (bucket.window === "5h") {
    return "5 Saatlik Limit";
  }
  return bucket.name;
}

export function AccountsPage({
  accounts,
  selectedEmail,
  onSelectEmail,
  sortMode,
  onSortModeChange,
  appStatus,
  deviceVerification,
  appBusy,
  onControlApp,
  loading,
  error,
  terminal,
  onReloadAccounts,
  onRefreshInfo,
  onSetTier,
  onRegisterAccounts,
  onQuickLoginEmail,
  sequentialLogin,
  onStartSequentialLogin,
  onCancelSequentialLogin,
  onRunCommand,
  onStopJob,
  onConfirm,
}: AccountsPageProps) {
  const [modelsExpanded, setModelsExpanded] = React.useState(false);
  const [registerOpen, setRegisterOpen] = React.useState(false);
  const runningCommand = terminal.status === "running";

  const missingAuthAccounts = React.useMemo(
    () =>
      accounts.filter((acc) => {
        const st = getAccountAuthState(acc);
        return st === "pending_login" || st === "reauth_required";
      }),
    [accounts],
  );

  const { cli, ide } = findActiveTargetAccounts(accounts);

  const selectedAcc = React.useMemo(() => {
    if (accounts.length === 0) {
      return null;
    }
    if (selectedEmail) {
      const found = accounts.find((a) => a.email === selectedEmail);
      if (found) {
        return found;
      }
    }
    return cli ?? accounts[0];
  }, [accounts, cli, selectedEmail]);

  const activeQuotaSource = React.useMemo(() => {
    if (
      selectedAcc &&
      (typeof selectedAcc.five_hour_remaining_pct === "number" ||
        typeof selectedAcc.weekly_remaining_pct === "number")
    ) {
      return selectedAcc;
    }
    if (
      cli &&
      (typeof cli.five_hour_remaining_pct === "number" ||
        typeof cli.weekly_remaining_pct === "number")
    ) {
      return cli;
    }
    return (
      accounts.find(
        (a) =>
          typeof a.five_hour_remaining_pct === "number" ||
          typeof a.weekly_remaining_pct === "number",
      ) ?? null
    );
  }, [accounts, cli, selectedAcc]);

  const h5Rem =
    typeof activeQuotaSource?.five_hour_remaining_pct === "number"
      ? activeQuotaSource.five_hour_remaining_pct
      : null;
  const h5Used = h5Rem !== null ? 100 - h5Rem : null;

  const wkRem =
    typeof activeQuotaSource?.weekly_remaining_pct === "number"
      ? activeQuotaSource.weekly_remaining_pct
      : null;
  const wkUsed = wkRem !== null ? 100 - wkRem : null;

  const h5Colors = barColors(h5Rem);
  const wkColors = barColors(wkRem);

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
    const cliTarget = target === "agy" ? "cli" : target;
    const needsDeviceVerify =
      target !== "ide" && Boolean(deviceVerification?.needs_verification);

    const executeSwitch = () => {
      onSelectEmail(email);
      const flags: Record<string, unknown> = { target: cliTarget };
      if (target === "agy") {
        flags["no-sync"] = true;
      }
      runAndRefresh({
        command: "switch",
        args: [email],
        flags,
        showOutputDrawer: target !== "agy" || needsDeviceVerify,
        onDone: (code) => {
          if (needsDeviceVerify) {
            onRefreshInfo?.();
          }
          if (code === 0 && target === "agy") {
            window.setTimeout(() => onReloadAccounts(true), 900);
          }
        },
      });
    };

    if (needsDeviceVerify) {
      onConfirm({
        title: "Önce Cihaz Doğrulaması Gerekli",
        description: `Bu cihazda Antigravity CLI ilk giriş & cihaz onayı henüz yapılmamış (${deviceVerification?.reason || "agy login gerekli"}). Devam ettiğinizde önce tarayıcıda resmi giriş ve cihaz onayı açılacak, ardından otomatik olarak ${email} hesabına geçiş yapılacaktır.`,
        commandPreview: `anti switch ${email} --target ${cliTarget}${target === "agy" ? " --no-sync" : ""}`,
        confirmLabel: "Tarayıcıda Doğrula ve Geçiş Yap",
        variant: "default",
        onConfirm: executeSwitch,
      });
      return;
    }

    if (target !== "agy" && appStatus?.running) {
      onConfirm({
        title:
          target === "ide"
            ? "Antigravity IDE Hesabı Değiştirilsin mi?"
            : "CLI ve Antigravity IDE Hesabı Değiştirilsin mi?",
        description: `Açık olan Antigravity IDE penceresi kapatılıp ${email} hesabıyla yeniden başlatılacak. Kaydedilmemiş açık işiniz varsa önce kaydedin.`,
        commandPreview: `anti switch ${email} --target ${cliTarget}`,
        confirmLabel: "Geç ve Yeniden Başlat",
        variant: "destructive",
        onConfirm: executeSwitch,
      });
      return;
    }

    executeSwitch();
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
      {/* Hero Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            2. Hesaplar &amp; View Usage
          </h1>
          <p className="text-xs text-muted-foreground">
            Sol listeden hesap seçip 5 saatlik ve haftalık kullanımını inceleyin, tek tıkla geçiş yapın veya yeni oturum ekleyin.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                size="sm"
                disabled={runningCommand}
                onClick={() =>
                  runAndRefresh({ command: "login", showOutputDrawer: true })
                }
                className="gap-1.5"
              >
                <LogIn className="h-3.5 w-3.5" />
                <span>Login (Yeni Hesap)</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>
              [Orta Risk] Tarayıcı üzerinden Google OAuth girişi başlatır (anti login)
            </TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={runningCommand}
                onClick={() => setRegisterOpen(true)}
                className="gap-1.5"
              >
                <UserPlus className="h-3.5 w-3.5 text-primary" />
                <span>Hesap Tanımla (Havuz)</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>
              Şifre almadan bir veya birden fazla e-posta ve plan tanımlayın; girilmemiş hesapları kontrol edin
            </TooltipContent>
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
            <TooltipContent>
              [En Güvenli] Açık Antigravity IDE oturumunu dış istek olmadan içe aktarır (anti import-ide)
            </TooltipContent>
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
            <TooltipContent>
              [En Güvenli] Antigravity CLI kimlik deposundan salt-okunur içe aktarır (anti import-cli)
            </TooltipContent>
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
                  className={cn(
                    "h-3.5 w-3.5",
                    runningCommand && "animate-spin",
                  )}
                />
                <span>Tüm Kotaları Yenile</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>
              [Orta Risk · API] Tüm hesapların kota verisini günceller (429 soğuma &amp; token korumalı)
            </TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={runningCommand || accounts.length === 0}
                onClick={() => runAndRefresh({ command: "validate" })}
                className="gap-1.5"
              >
                <ShieldCheck className="h-3.5 w-3.5 text-success" />
                <span>Tokenları Doğrula</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>
              [Orta Risk · API] Süresi dolan 1 saatlik erişim tokenlarını kayıtlı OAuth refresh token ile yeniler (anti validate)
            </TooltipContent>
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
            <TooltipContent>
              En yüksek kotaya sahip hesaba geçer (anti auto-switch)
            </TooltipContent>
          </Tooltip>

          {appStatus && (appStatus.available || appStatus.running) ? (
            <div className="flex items-center gap-1 rounded-md border border-border bg-surface px-1.5 py-1">
              <span
                className={cn(
                  "h-2 w-2 rounded-full",
                  appStatus.running ? "bg-success" : "bg-muted-foreground/60",
                )}
              />
              <Button
                variant="ghost"
                size="sm"
                disabled={appBusy}
                onClick={() =>
                  onControlApp(appStatus.running ? "stop" : "start")
                }
                className={cn(
                  "h-6 gap-1 px-2 text-[11px]",
                  appStatus.running &&
                    "text-destructive hover:text-destructive",
                )}
              >
                {appBusy ? (
                  <Loader2 className="h-3 w-3 animate-spin" />
                ) : (
                  <Power className="h-3 w-3" />
                )}
                <span>
                  {appStatus.running ? "Antigravity Kapat" : "Antigravity Aç"}
                </span>
              </Button>
              {appStatus.running ? (
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon"
                      disabled={appBusy}
                      onClick={() => onControlApp("restart")}
                      aria-label="Antigravity yeniden başlat"
                      className="h-6 w-6"
                    >
                      <RotateCw className="h-3 w-3" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>Antigravity IDE&apos;yi yeniden başlat</TooltipContent>
                </Tooltip>
              ) : null}
            </div>
          ) : null}

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                disabled={loading}
                onClick={() => onReloadAccounts(true)}
                aria-label="Listeyi yenile"
                className="h-8 w-8"
              >
                <RefreshCw
                  className={cn("h-3.5 w-3.5", loading && "animate-spin")}
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent>
              Canlı limitleri ve hesap listesini yenile
            </TooltipContent>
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
                    : terminal.error ||
                      lastTerminalLine ||
                      "Komut hata ile sonlandı."}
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

      {/* Priority Alert Banner for Blocked / Paid-Disabled Accounts */}
      <AccountAlertsBanner
        accounts={accounts}
        runningCommand={runningCommand}
        onRefreshAccount={(email) =>
          runAndRefresh({ command: "refresh", args: [email], showOutputDrawer: true })
        }
        onSetTier={onSetTier}
        onSelectEmail={onSelectEmail}
      />

      {/* Missing / Unauthenticated Accounts Checker Banner */}
      {missingAuthAccounts.length > 0 ? (
        <div className="rounded-lg border border-warning/40 bg-warning/10 px-3.5 py-2.5 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex min-w-0 items-center gap-2">
              <AlertCircle className="h-4 w-4 shrink-0 text-warning" />
              <div className="space-y-0.5">
                <p className="font-semibold text-foreground">
                  {missingAuthAccounts.length} hesap henüz giriş yapılmamış veya yeniden oturum gerektiriyor
                </p>
                <p className="text-[11px] text-muted-foreground">
                  Her hesap için bir kez resmi Google OAuth girişi tamamladığınızda şifreli refresh token otomatik yenilenir.
                </p>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              {sequentialLogin.active ? (
                <Button
                  size="sm"
                  variant="destructive"
                  onClick={onCancelSequentialLogin}
                  className="h-7 gap-1.5 px-2.5 text-[11px]"
                >
                  <Loader2 className="h-3 w-3 animate-spin" />
                  <span>
                    Sırayı Durdur ({sequentialLogin.doneCount + 1}/
                    {sequentialLogin.totalCount}
                    {sequentialLogin.currentEmail
                      ? ` · ${sequentialLogin.currentEmail}`
                      : ""}
                    )
                  </span>
                </Button>
              ) : (
                <Button
                  size="sm"
                  disabled={runningCommand}
                  onClick={() =>
                    onStartSequentialLogin(
                      missingAuthAccounts.map((a) => a.email),
                    )
                  }
                  className="h-7 gap-1.5 px-2.5 text-[11px]"
                >
                  <LogIn className="h-3 w-3" />
                  <span>
                    Eksik Hesaplara Sırayla Giriş Yap (
                    {missingAuthAccounts.length})
                  </span>
                </Button>
              )}

              <Button
                size="sm"
                variant="outline"
                disabled={runningCommand}
                onClick={() => runAndRefresh({ command: "validate" })}
                className="h-7 gap-1.5 px-2.5 text-[11px]"
              >
                <ShieldCheck className="h-3 w-3 text-success" />
                <span>Tümünü Kontrol Et</span>
              </Button>
            </div>
          </div>

          <div className="mt-2 flex flex-wrap gap-1.5">
            {missingAuthAccounts.map((acc) => {
              const tMeta = getTierMeta(acc.tier);
              const isReauth = getAccountAuthState(acc) === "reauth_required";
              return (
                <button
                  key={acc.email}
                  type="button"
                  disabled={runningCommand}
                  onClick={() => onQuickLoginEmail(acc.email)}
                  className="inline-flex items-center gap-1.5 rounded-md border border-border/80 bg-surface px-2 py-1 text-[11px] transition-colors hover:border-primary/60 hover:bg-surface-elevated"
                >
                  {tMeta ? (
                    <span
                      className={cn(
                        "rounded border px-1 py-0 text-[9px] font-semibold uppercase",
                        tMeta.pillClass,
                      )}
                    >
                      {tMeta.shortLabel}
                    </span>
                  ) : null}
                  <span className="font-mono text-foreground">{acc.email}</span>
                  <span
                    className={cn(
                      "text-[10px] font-medium",
                      isReauth ? "text-destructive" : "text-warning",
                    )}
                  >
                    · {isReauth ? "Tekrar Giriş" : "Giriş Yap"}
                  </span>
                </button>
              );
            })}
          </div>
        </div>
      ) : null}

      {/* 4 Summary KPI Cards */}
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-4">
        <div className="rounded-lg border border-border bg-surface p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-[11px] font-medium text-muted-foreground">
              Aktif CLI (agy)
            </span>
            <div className="flex items-center gap-1">
              {cli && getTierMeta(cli.tier) ? (
                <span
                  className={cn(
                    "inline-flex h-5 items-center rounded border px-1.5 text-[9.5px] font-semibold uppercase",
                    getTierMeta(cli.tier)!.pillClass,
                  )}
                >
                  {getTierMeta(cli.tier)!.shortLabel}
                </span>
              ) : null}
              <Badge
                variant={cli ? "default" : "outline"}
                className="h-5 px-1.5 text-[10px]"
              >
                {cli ? "AKTİF" : "YOK"}
              </Badge>
            </div>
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
            <div className="flex items-center gap-1">
              {ide && getTierMeta(ide.tier) ? (
                <span
                  className={cn(
                    "inline-flex h-5 items-center rounded border px-1.5 text-[9.5px] font-semibold uppercase",
                    getTierMeta(ide.tier)!.pillClass,
                  )}
                >
                  {getTierMeta(ide.tier)!.shortLabel}
                </span>
              ) : null}
              <Badge
                variant={ide ? "secondary" : "outline"}
                className="h-5 px-1.5 text-[10px]"
              >
                {ide ? "AKTİF" : "YOK"}
              </Badge>
            </div>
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
            <span className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
              <Clock className="h-3 w-3" />
              <span>5 Saatlik Limit</span>
            </span>
            {h5Rem !== null && h5Used !== null ? (
              <span className="font-mono text-[11px]">
                <span className={cn("font-semibold", h5Colors.text)}>
                  Kalan %{h5Rem}
                </span>
                <span className="text-muted-foreground"> · %{h5Used}</span>
              </span>
            ) : (
              <span className="font-mono text-[11px] text-muted-foreground">
                —
              </span>
            )}
          </div>
          <div className="mt-2 flex h-2 w-full overflow-hidden rounded-full bg-surface-sunken">
            <div
              className={cn("h-full transition-all duration-300", h5Colors.bar)}
              style={{ width: `${h5Rem ?? 0}%` }}
            />
            {h5Used !== null && h5Used > 0 ? (
              <div
                className="h-full bg-destructive/20 transition-all duration-300"
                style={{ width: `${h5Used}%` }}
              />
            ) : null}
          </div>
        </div>

        <div className="rounded-lg border border-border bg-surface p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
              <CalendarClock className="h-3 w-3" />
              <span>Haftalık Limit</span>
            </span>
            {wkRem !== null && wkUsed !== null ? (
              <span className="font-mono text-[11px]">
                <span className={cn("font-semibold", wkColors.text)}>
                  Kalan %{wkRem}
                </span>
                <span className="text-muted-foreground"> · %{wkUsed}</span>
              </span>
            ) : (
              <span className="font-mono text-[11px] text-muted-foreground">
                —
              </span>
            )}
          </div>
          <div className="mt-2 flex h-2 w-full overflow-hidden rounded-full bg-surface-sunken">
            <div
              className={cn("h-full transition-all duration-300", wkColors.bar)}
              style={{ width: `${wkRem ?? 0}%` }}
            />
            {wkUsed !== null && wkUsed > 0 ? (
              <div
                className="h-full bg-destructive/20 transition-all duration-300"
                style={{ width: `${wkUsed}%` }}
              />
            ) : null}
          </div>
        </div>
      </div>

      {/* Error banner */}
      {error ? (
        <div className="flex items-start gap-2.5 rounded-lg border border-destructive/40 bg-destructive/10 px-3.5 py-2.5 text-xs text-destructive">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
          <div className="min-w-0 flex-1 space-y-0.5">
            <p className="font-medium">
              Hesap listesi alınırken bir sorun oluştu
            </p>
            <p className="selectable break-all font-mono text-[11px] opacity-90">
              {error}
            </p>
          </div>
        </div>
      ) : null}

      {/* Loading Skeleton */}
      {loading && accounts.length === 0 ? (
        <Card className="border-border bg-surface">
          <CardHeader className="space-y-2">
            <Skeleton className="h-5 w-64" />
            <Skeleton className="h-4 w-44" />
          </CardHeader>
          <CardContent className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Skeleton className="h-28 w-full" />
            <Skeleton className="h-28 w-full" />
          </CardContent>
        </Card>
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
                onClick={() =>
                  runAndRefresh({ command: "login", showOutputDrawer: true })
                }
                className="gap-1.5"
              >
                <LogIn className="h-3.5 w-3.5" />
                <span>Tarayıcı ile Giriş (anti login)</span>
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

      {/* Smart Recommendation & Safety Risk Guide */}
      <SmartRecommendationCard
        accounts={accounts}
        activeCli={cli}
        runningCommand={runningCommand}
        onFastSwitchCLI={(email) => handleSwitch(email, "agy")}
        onSelectEmail={onSelectEmail}
      />

      {/* Weekly Quota Cycle Tracker & Opt-In Paced Starter */}
      <WeeklyCycleCard
        accounts={accounts}
        runningCommand={runningCommand}
        onFastSwitchCLI={(email) => handleSwitch(email, "agy")}
        onRunCommand={onRunCommand}
        onReloadAccounts={onReloadAccounts}
        onConfirm={onConfirm}
      />

      {/* Selected Account `View Usage` Hero Card */}
      {selectedAcc ? (() => {
        const tags = parseAccountStatusTags(selectedAcc.status);
        const selectedAuthState = getAccountAuthState(selectedAcc);
        const isSelectedPending = selectedAuthState === "pending_login";
        const isSelectedBlocked = selectedAuthState === "blocked";
        const isSelectedPaidOff = selectedAuthState === "paid_disabled";
        const isSelectedReauth = selectedAuthState === "reauth_required";
        const isCliActive = Boolean(selectedAcc.active_cli || tags.includes("cli"));
        const isIdeActive = Boolean(selectedAcc.active_ide || tags.includes("ide"));
        const isExpired = Boolean(
          !isSelectedPending &&
            (selectedAcc.token_expired || tags.includes("token-exp")),
        );
        const usageGroups = selectedAcc.usage_groups ?? [];
        const models = selectedAcc.models ?? [];
        const selectedTierMeta = getTierMeta(selectedAcc.tier);

        return (
          <Card className="border-primary/40 bg-surface shadow-sm">
            <CardHeader className="border-b border-border/60 pb-3">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0 space-y-1.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <Sparkles className="h-4 w-4 shrink-0 text-primary" />
                    <span className="text-[11px] font-semibold uppercase tracking-wider text-primary">
                      View Usage
                    </span>
                    <span className="selectable truncate font-mono text-sm font-semibold text-foreground">
                      {selectedAcc.email}
                    </span>
                    {selectedTierMeta ? (
                      <span
                        className={cn(
                          "inline-flex h-5 items-center rounded border px-1.5 text-[10px] font-semibold uppercase tracking-wide",
                          selectedTierMeta.pillClass,
                        )}
                      >
                        {selectedTierMeta.label}
                      </span>
                    ) : null}
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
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
                    <select
                      aria-label="Hesap planı"
                      value={selectedAcc.tier ?? ""}
                      onChange={(e) =>
                        void onSetTier(
                          selectedAcc.email,
                          e.target.value as AccountTier,
                        )
                      }
                      className="h-5 rounded border border-border bg-surface-sunken px-1.5 text-[10.5px] font-medium text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                    >
                      <option value="">Plan seç…</option>
                      {ACCOUNT_TIERS.map((t) => (
                        <option key={t.id} value={t.id}>
                          {t.label}
                        </option>
                      ))}
                    </select>
                    {!isExpired && selectedAcc.token_expiry ? (
                      <Badge variant="outline" className="h-5 px-1.5 text-[10px]">
                        Token: {formatShortDate(selectedAcc.token_expiry)}
                      </Badge>
                    ) : null}
                    {selectedAcc.cooldown_until &&
                    formatRelativeReset(selectedAcc.cooldown_until) &&
                    formatRelativeReset(selectedAcc.cooldown_until) !== "Süresi doldu" ? (
                      <Badge variant="warning" className="h-5 px-1.5 text-[10px]">
                        Soğuma: {formatRelativeReset(selectedAcc.cooldown_until)}
                      </Badge>
                    ) : null}
                    {(isExpired || isSelectedPending || isSelectedReauth) ? (
                      <Button
                        variant={isSelectedPending || isSelectedReauth ? "default" : "outline"}
                        size="sm"
                        disabled={runningCommand}
                        onClick={() => onQuickLoginEmail(selectedAcc.email)}
                        className="h-5 gap-1 px-1.5 text-[10px]"
                      >
                        <LogIn className="h-2.5 w-2.5" />
                        <span>
                          {isSelectedPending ? "Google ile Giriş Yap" : "Tekrar Giriş"}
                        </span>
                      </Button>
                    ) : null}
                    {selectedAcc.quota_updated_at ? (
                      <span className="text-[11px] text-muted-foreground">
                        Son güncelleme:{" "}
                        {formatShortDate(selectedAcc.quota_updated_at)}
                      </span>
                    ) : null}
                  </div>
                </div>

                {/* One-Click Actions for Selected Account */}
                <div className="flex flex-wrap items-center gap-1.5">
                  <RiskBadge command="switch" target="agy" compact />
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant={isCliActive ? "secondary" : "default"}
                        size="sm"
                        disabled={runningCommand || isSelectedPending}
                        onClick={() => handleSwitch(selectedAcc.email, "agy")}
                        className="h-8 gap-1.5 px-3 text-xs"
                      >
                        <Terminal className="h-3.5 w-3.5" />
                        <span>{isCliActive ? "CLI Aktif (Yenile)" : "CLI Geç"}</span>
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>
                      [Düşük Risk] anti switch {selectedAcc.email} --target cli (--no-sync · IDE&apos;yi kapatmaz)
                    </TooltipContent>
                  </Tooltip>

                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant={isIdeActive ? "secondary" : "outline"}
                        size="sm"
                        disabled={runningCommand || isSelectedPending}
                        onClick={() => handleSwitch(selectedAcc.email, "ide")}
                        className="h-8 gap-1.5 px-3 text-xs"
                      >
                        <Monitor className="h-3.5 w-3.5" />
                        <span>IDE Geç</span>
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>
                      [Orta Risk] anti switch {selectedAcc.email} --target ide (Antigravity&apos;yi günceller ve yeniden başlatır)
                    </TooltipContent>
                  </Tooltip>

                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={runningCommand || isSelectedPending}
                        onClick={() => handleSwitch(selectedAcc.email, "all")}
                        className="h-8 gap-1.5 px-2.5 text-xs"
                      >
                        <Layers className="h-3.5 w-3.5" />
                        <span>Hepsi</span>
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>
                      [Orta Risk] anti switch {selectedAcc.email} --target all (CLI ve IDE birlikte değiştirir)
                    </TooltipContent>
                  </Tooltip>

                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="outline"
                        size="icon"
                        disabled={runningCommand || isSelectedPending}
                        onClick={() =>
                          runAndRefresh({
                            command: "refresh",
                            args: [selectedAcc.email],
                          })
                        }
                        aria-label={`${selectedAcc.email} kotasını yenile`}
                        className="h-8 w-8"
                      >
                        <RefreshCw className="h-3.5 w-3.5" />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>Kotayı yenile (anti refresh)</TooltipContent>
                  </Tooltip>

                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="outline"
                        size="icon"
                        disabled={runningCommand}
                        onClick={() =>
                          void onRunCommand({
                            command: "info",
                            args: [selectedAcc.email],
                            showOutputDrawer: true,
                          })
                        }
                        aria-label={`${selectedAcc.email} detayları`}
                        className="h-8 w-8"
                      >
                        <Info className="h-3.5 w-3.5" />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>CLI info çıktısı</TooltipContent>
                  </Tooltip>

                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="outline"
                        size="icon"
                        disabled={runningCommand}
                        onClick={() => handleRemove(selectedAcc.email)}
                        aria-label={`${selectedAcc.email} hesabını sil`}
                        className="h-8 w-8 text-destructive hover:bg-destructive/10 hover:text-destructive"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>Hesabı sil (anti remove --yes)</TooltipContent>
                  </Tooltip>
                </div>
              </div>
            </CardHeader>

            <CardContent className="space-y-4 pt-4">
              {isSelectedBlocked || isSelectedPaidOff ? (
                <div
                  className={cn(
                    "flex flex-wrap items-center justify-between gap-3 rounded-lg border px-3.5 py-2.5 text-xs",
                    isSelectedBlocked
                      ? "border-destructive/40 bg-destructive/10"
                      : "border-warning/40 bg-warning/10",
                  )}
                >
                  <div className="min-w-0 flex-1 space-y-0.5">
                    <p
                      className={cn(
                        "font-semibold",
                        isSelectedBlocked ? "text-destructive" : "text-warning",
                      )}
                    >
                      {isSelectedBlocked
                        ? "Bu hesap Antigravity tarafından bloke veya kısıtlanmış görünüyor"
                        : "Bu hesabın ücretli (Paid / Pro / Student) özellikleri kapanmış görünüyor"}
                    </p>
                    {selectedAcc.status_reason ? (
                      <p className="font-mono text-[11px] text-foreground/90">
                        {selectedAcc.status_reason}
                      </p>
                    ) : null}
                  </div>
                  <div className="flex shrink-0 items-center gap-1.5">
                    {isSelectedPaidOff && selectedAcc.tier !== "free" ? (
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={runningCommand}
                        onClick={() => void onSetTier(selectedAcc.email, "free")}
                        className="h-7 px-2.5 text-[11px]"
                      >
                        Planı Free Yap
                      </Button>
                    ) : null}
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={runningCommand}
                      onClick={() =>
                        runAndRefresh({
                          command: "refresh",
                          args: [selectedAcc.email],
                          showOutputDrawer: true,
                        })
                      }
                      className="h-7 gap-1 px-2.5 text-[11px]"
                    >
                      <RefreshCw className="h-3 w-3" />
                      <span>Kontrol Et</span>
                    </Button>
                  </div>
                </div>
              ) : null}

              {isSelectedReauth ? (
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-destructive/40 bg-destructive/10 px-3.5 py-2.5 text-xs">
                  <div className="space-y-0.5">
                    <p className="font-semibold text-destructive">
                      Bu hesabın yenileme tokenı geçersiz veya iptal edilmiş
                    </p>
                    {selectedAcc.status_reason ? (
                      <p className="font-mono text-[11px] text-destructive/90">
                        {selectedAcc.status_reason}
                      </p>
                    ) : null}
                  </div>
                  <Button
                    size="sm"
                    disabled={runningCommand}
                    onClick={() => onQuickLoginEmail(selectedAcc.email)}
                    className="gap-1.5"
                  >
                    <LogIn className="h-3.5 w-3.5" />
                    <span>Tekrar Giriş Yap (login_hint)</span>
                  </Button>
                </div>
              ) : null}

              {isSelectedPending ? (
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed border-warning/50 bg-warning/10 px-4 py-4">
                  <div className="max-w-xl space-y-1 text-xs">
                    <p className="font-semibold text-foreground">
                      Bu hesap havuzda tanımlı — henüz resmi Google OAuth girişi yapılmadı
                    </p>
                    <p className="text-[11px] leading-relaxed text-muted-foreground">
                      Aşağıdaki butona bastığınızda Google giriş ekranı{" "}
                      <code className="font-mono text-foreground">{selectedAcc.email}</code>{" "}
                      önceden seçili olarak açılır. Bir kez onayladığınızda şifreli refresh token kaydedilir ve kota bilgileri görünür.
                    </p>
                  </div>
                  <Button
                    size="sm"
                    disabled={runningCommand}
                    onClick={() => onQuickLoginEmail(selectedAcc.email)}
                    className="gap-1.5"
                  >
                    <LogIn className="h-3.5 w-3.5" />
                    <span>Google ile Giriş Yap (login_hint)</span>
                  </Button>
                </div>
              ) : usageGroups.length > 0 ? (
                <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
                  {usageGroups.map((group) => (
                    <div
                      key={group.name}
                      className="space-y-3 rounded-lg border border-border bg-surface-sunken/50 p-3.5"
                    >
                      <div className="space-y-0.5">
                        <h3 className="text-xs font-semibold text-foreground">
                          {formatGroupTitle(group.name)}
                        </h3>
                        {group.description ? (
                          <p className="text-[11px] leading-snug text-muted-foreground">
                            {group.description}
                          </p>
                        ) : null}
                      </div>

                      <div className="space-y-3">
                        {group.buckets.map((b) => (
                          <QuotaBar
                            key={b.id || b.name}
                            label={formatBucketLabel(b)}
                            numericPct={b.remaining_pct}
                            resetTime={b.reset_time}
                            description={b.description}
                            icon={
                              b.window === "weekly" ? (
                                <CalendarClock className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                              ) : (
                                <Clock className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                              )
                            }
                          />
                        ))}
                      </div>
                    </div>
                  ))}
                </div>
              ) : (
                <div className="space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed border-border bg-surface-sunken/50 px-3.5 py-3">
                    <div className="space-y-0.5 text-xs">
                      <p className="font-medium text-foreground">
                        Bu hesabın canlı 5 saatlik ve haftalık limitleri henüz çekilmedi
                      </p>
                      <p className="text-[11px] text-muted-foreground">
                        Antigravity CLI yalnızca aktif hesaptan canlı kullanım döndürür. Tek tıkla geçiş yaparak gerçek kalan ve kullanılan limitlerini hemen görebilirsiniz.
                      </p>
                    </div>
                    <Button
                      size="sm"
                      disabled={runningCommand}
                      onClick={() => handleSwitch(selectedAcc.email, "agy")}
                      className="gap-1.5"
                    >
                      <Terminal className="h-3.5 w-3.5" />
                      <span>CLI Geç ve Kullanımı Gör</span>
                    </Button>
                  </div>

                  <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                    <QuotaBar
                      label="Gemini Pro"
                      rawValue={selectedAcc.gem_pro}
                      numericPct={selectedAcc.gem_pro_pct}
                    />
                    <QuotaBar
                      label="Gemini Flash"
                      rawValue={selectedAcc.gem_flash}
                      numericPct={selectedAcc.gem_flash_pct}
                    />
                    <QuotaBar
                      label="Claude"
                      rawValue={selectedAcc.claude}
                      numericPct={selectedAcc.claude_pct}
                    />
                  </div>
                </div>
              )}

              {models.length > 0 ? (
                <div>
                  <button
                    type="button"
                    onClick={() => setModelsExpanded((prev) => !prev)}
                    className="flex w-full items-center justify-between rounded-md border border-border/80 bg-surface-sunken/60 px-3 py-1.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
                  >
                    <span>Model Bazlı Detay ({models.length} model)</span>
                    {modelsExpanded ? (
                      <ChevronUp className="h-4 w-4" />
                    ) : (
                      <ChevronDown className="h-4 w-4" />
                    )}
                  </button>

                  {modelsExpanded ? (
                    <div className="mt-2 grid max-h-64 grid-cols-1 gap-2 overflow-y-auto rounded-md border border-border/80 bg-surface-sunken/50 p-3 md:grid-cols-2">
                      {models.map((m) => (
                        <div
                          key={m.name}
                          className="space-y-1 rounded border border-border/50 bg-surface/70 p-2 text-[11px]"
                        >
                          <div className="flex items-center justify-between gap-2">
                            <span
                              className="truncate font-mono text-foreground"
                              title={m.name}
                            >
                              {m.name}
                            </span>
                            <span className="shrink-0 font-mono">
                              <span className="text-success">
                                %{m.remaining_pct}
                              </span>
                              {" / "}
                              <span className="text-warning">%{m.used_pct}</span>
                            </span>
                          </div>
                          <div className="flex h-1 w-full overflow-hidden rounded-full bg-surface-sunken">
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
          </Card>
        );
      })() : null}

      {/* All Accounts Comparison Table (Sorted) */}
      {accounts.length > 0 ? (
        <Card className="border-border bg-surface">
          <CardHeader className="pb-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-xs font-semibold text-foreground">
                  Tüm Hesaplar — Sıralı Görünüm ({accounts.length})
                </h2>
                <p className="text-[11px] text-muted-foreground">
                  Satıra tıklayarak View Usage görünümüne geçin veya tek tıkla CLI geçişi yapın.
                </p>
              </div>
              <select
                aria-label="Tablo sıralama"
                value={sortMode}
                onChange={(e) =>
                  onSortModeChange(e.target.value as AccountSortMode)
                }
                className="h-7 rounded border border-border bg-surface-sunken px-2 text-xs font-medium text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                <option value="recommended">Akıllı Sıra (Genel Verimlilik)</option>
                <option value="smart_gemini">Akıllı Sıra (Gemini Modelleri)</option>
                <option value="smart_claude">Akıllı Sıra (Claude / GPT)</option>
                <option value="tier">Plan (AI Ultra → AI Pro → Student → AI Plus)</option>
                <option value="weekly_reset">Haftalık Sıfırlama Zamanı</option>
                <option value="weekly">Haftalık Limite Göre</option>
                <option value="five_hour">5 Saatlik Limite Göre</option>
                <option value="expiry">Süre / Sıfırlama Yakınlığı</option>
              </select>
            </div>
          </CardHeader>

          <CardContent>
            <div className="overflow-x-auto rounded-md border border-border">
              <table className="w-full border-collapse text-left text-xs">
                <thead>
                  <tr className="border-b border-border bg-surface-sunken/80 text-[10.5px] font-medium text-muted-foreground">
                    <th className="px-1.5 py-2">Hesap</th>
                    <th className="px-1.5 py-2">Plan</th>
                    <th className="px-1.5 py-2">Durum</th>
                    <th className="whitespace-nowrap px-1.5 py-2">5 Saat</th>
                    <th className="whitespace-nowrap px-1.5 py-2">Hafta</th>
                    <th className="whitespace-nowrap px-1.5 py-2">Sıfırlama</th>
                    <th className="whitespace-nowrap px-1.5 py-2 text-right">İşlemler</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border/70">
                  {accounts.map((acc, idx) => {
                    const tags = parseAccountStatusTags(acc.status);
                    const isSelected = selectedAcc?.email === acc.email;
                    const h5 = acc.five_hour_remaining_pct;
                    const wk = acc.weekly_remaining_pct;
                    const resets = getAccountResetBreakdown(acc);
                    const h5ResetLabel = formatRelativeReset(resets.fiveHourIso);
                    const wkResetLabel = formatRelativeReset(resets.weeklyIso);
                    const rowTierMeta = getTierMeta(acc.tier);
                    const isSmartMode =
                      sortMode === "recommended" ||
                      sortMode === "smart_gemini" ||
                      sortMode === "smart_claude";
                    const eff = computeAccountEfficiency(
                      acc,
                      sortMode === "smart_gemini"
                        ? "gemini"
                        : sortMode === "smart_claude"
                          ? "claude"
                          : "all",
                    );

                    return (
                      <tr
                        key={acc.email}
                        onClick={() => onSelectEmail(acc.email)}
                        className={cn(
                          "cursor-pointer transition-colors hover:bg-accent/40",
                          isSelected && "bg-primary/5",
                        )}
                      >
                        <td
                          title={acc.email}
                          className="max-w-[140px] truncate px-1.5 py-2 font-mono text-[10.5px] font-medium text-foreground"
                        >
                          {isSmartMode && idx === 0 && eff.band === 1 ? (
                            <span
                              title={eff.reason}
                              className="mr-1 inline-block rounded bg-success/15 px-1 py-0 text-[9px] font-bold text-success"
                            >
                              #1
                            </span>
                          ) : null}
                          {acc.email}
                        </td>
                        <td
                          className="px-1.5 py-2"
                          onClick={(e) => e.stopPropagation()}
                        >
                          <select
                            aria-label={`${acc.email} planı`}
                            value={acc.tier ?? ""}
                            onChange={(e) =>
                              void onSetTier(
                                acc.email,
                                e.target.value as AccountTier,
                              )
                            }
                            className={cn(
                              "h-6 rounded border px-1 text-[10px] font-semibold focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                              rowTierMeta
                                ? rowTierMeta.pillClass
                                : "border-border bg-surface-sunken text-muted-foreground",
                            )}
                          >
                            <option value="">Seç…</option>
                            {ACCOUNT_TIERS.map((t) => (
                              <option key={t.id} value={t.id}>
                                {t.label}
                              </option>
                            ))}
                          </select>
                        </td>
                        <td className="px-1.5 py-2">
                          <div className="flex flex-wrap gap-1">
                            {tags.length > 0 ? (
                              tags.map((t) => <StatusBadge key={t} tag={t} />)
                            ) : (
                              <Badge
                                variant="outline"
                                className="h-5 px-1.5 text-[10px] text-muted-foreground"
                              >
                                pasif
                              </Badge>
                            )}
                          </div>
                        </td>
                        <td
                          title={
                            typeof h5 === "number"
                              ? `5 saatlik kalan %${h5} / kullanım %${100 - h5}`
                              : undefined
                          }
                          className="whitespace-nowrap px-1.5 py-2 font-mono text-[10.5px]"
                        >
                          {typeof h5 === "number" ? (
                            <span className={barColors(h5).text}>%{h5}</span>
                          ) : (
                            <span className="text-muted-foreground">—</span>
                          )}
                        </td>
                        <td
                          title={
                            typeof wk === "number"
                              ? `Haftalık kalan %${wk} / kullanım %${100 - wk}`
                              : undefined
                          }
                          className="whitespace-nowrap px-1.5 py-2 font-mono text-[10.5px]"
                        >
                          {typeof wk === "number" ? (
                            <span className={barColors(wk).text}>%{wk}</span>
                          ) : (
                            <span className="text-muted-foreground">—</span>
                          )}
                        </td>
                        <td className="whitespace-nowrap px-1.5 py-1.5 text-[10px] leading-tight text-muted-foreground">
                          <div className="flex flex-col gap-0.5">
                            <span>
                              5s:{" "}
                              <span className="font-mono text-foreground/90">
                                {h5ResetLabel || "Hazır"}
                              </span>
                            </span>
                            {wkResetLabel ? (
                              <span>
                                Hf:{" "}
                                <span className="font-mono text-primary">
                                  {wkResetLabel}
                                </span>
                              </span>
                            ) : resets.hasLiveUsage ? (
                              <span className="font-medium text-warning">
                                Hf: Başlatılmadı
                              </span>
                            ) : (
                              <span>Hf: —</span>
                            )}
                          </div>
                        </td>
                        <td
                          className="whitespace-nowrap px-1.5 py-2 text-right"
                          onClick={(e) => e.stopPropagation()}
                        >
                          <div className="inline-flex items-center gap-1">
                            {getAccountAuthState(acc) === "pending_login" ||
                            getAccountAuthState(acc) === "reauth_required" ? (
                              <Button
                                variant="default"
                                size="sm"
                                disabled={runningCommand}
                                onClick={() => onQuickLoginEmail(acc.email)}
                                className="h-6 px-2 text-[10.5px]"
                              >
                                Giriş Yap
                              </Button>
                            ) : (
                              <Button
                                variant="outline"
                                size="sm"
                                disabled={runningCommand}
                                onClick={() => handleSwitch(acc.email, "agy")}
                                className="h-6 px-2 text-[10.5px]"
                              >
                                CLI Geç
                              </Button>
                            )}
                            <Button
                              variant="ghost"
                              size="icon"
                              disabled={runningCommand}
                              onClick={() => handleRemove(acc.email)}
                              aria-label={`${acc.email} sil`}
                              className="h-6 w-6 text-destructive hover:text-destructive"
                            >
                              <Trash2 className="h-3 w-3" />
                            </Button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </CardContent>
        </Card>
      ) : null}

      <RegisterAccountsDialog
        open={registerOpen}
        onClose={() => setRegisterOpen(false)}
        onSubmit={onRegisterAccounts}
        onSubmitAndLogin={async (entry) => {
          await onRegisterAccounts([entry]);
          onQuickLoginEmail(entry.email);
        }}
      />
    </div>
  );
}
