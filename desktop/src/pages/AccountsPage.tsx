import * as React from "react";
import {
  Activity,
  AlertCircle,
  Ban,
  Check,
  ChevronDown,
  ChevronUp,
  Copy,
  Download,
  Loader2,
  LogIn,
  Power,
  RefreshCw,
  RotateCw,
  ShieldCheck,
  Square,
  Terminal,
  Trash2,
  UserPlus,
  Users,
  X,
} from "lucide-react";
import { AccountAlertsBanner } from "@/components/AccountAlertsBanner";
import { AccountAnalyticsPanel } from "@/components/AccountAnalyticsPanel";
import { RegisterAccountsDialog } from "@/components/RegisterAccountsDialog";
import { SmartRecommendationCard } from "@/components/SmartRecommendationCard";
import { WarmupProgressCard } from "@/components/WarmupProgressCard";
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
  copyToClipboard,
  findActiveTargetAccounts,
  formatRelativeReset,
  getAccountAuthState,
  getAccountResetBreakdown,
  getTierMeta,
  isAccountFirstUseUnverified,
  parseAccountStatusTags,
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
  RegisterAccountEntry,
} from "@/lib/types";
import { isWarmupCommandLine } from "@/lib/warmupProgress";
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
  onOpenLoginDialog: (email?: string) => void;
  onVerifyAccount: (account: AccountSummary) => void;
  onOpenGoogleService: (email: string, service: "one" | "gemini") => void;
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
  onClearTerminal?: () => void;
  onConfirm: (opts: ConfirmOptions) => void;
}

function StatusBadge({ tag }: { tag: string }) {
  switch (tag) {
    case "cli":
      return (
        <Badge variant="default" className="h-5 whitespace-nowrap px-1.5 text-[10px] uppercase">
          cli
        </Badge>
      );
    case "ide":
      return (
        <Badge variant="secondary" className="h-5 whitespace-nowrap px-1.5 text-[10px] uppercase">
          ide
        </Badge>
      );
    case "active":
      return (
        <Badge variant="success" className="h-5 whitespace-nowrap px-1.5 text-[10px]">
          aktif
        </Badge>
      );
    case "pending":
      return (
        <Badge variant="warning" className="h-5 whitespace-nowrap px-1.5 text-[10px]">
          giriş bekliyor
        </Badge>
      );
    case "verify":
      return (
        <Badge variant="warning" className="h-5 whitespace-nowrap px-1.5 text-[10px]">
          onay gerekli
        </Badge>
      );
    case "blocked":
      return (
        <Badge variant="destructive" className="h-5 gap-1 whitespace-nowrap px-1.5 text-[10px] uppercase">
          <Ban className="h-2.5 w-2.5" />
          Askıda / Bloke
        </Badge>
      );
    case "paid-off":
      return (
        <Badge variant="warning" className="h-5 whitespace-nowrap px-1.5 text-[10px]">
          paid kapandı
        </Badge>
      );
    case "reauth":
      return (
        <Badge variant="destructive" className="h-5 whitespace-nowrap px-1.5 text-[10px]">
          tekrar giriş
        </Badge>
      );
    case "token-exp":
      return (
        <Badge
          variant="outline"
          title="1 saatlik erişim bileti beklemede; geçiş veya yenilemede refresh_token ile otomatik yenilenir"
          className="h-5 whitespace-nowrap px-1.5 text-[10px] text-muted-foreground"
        >
          oto-yenilenir
        </Badge>
      );
    case "cooldown":
      return (
        <Badge variant="warning" className="h-5 whitespace-nowrap px-1.5 text-[10px]">
          soğuma (429)
        </Badge>
      );
    default:
      return (
        <Badge variant="outline" className="h-5 whitespace-nowrap px-1.5 text-[10px]">
          {tag}
        </Badge>
      );
  }
}

function quotaTextTone(pct: number | null): string {
  if (pct === null) {
    return "text-muted-foreground";
  }
  if (pct >= 60) {
    return "text-success";
  }
  if (pct >= 25) {
    return "text-warning";
  }
  return "text-destructive";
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
  onOpenLoginDialog,
  onVerifyAccount,
  onOpenGoogleService,
  sequentialLogin,
  onStartSequentialLogin,
  onCancelSequentialLogin,
  onRunCommand,
  onStopJob,
  onClearTerminal,
  onConfirm,
}: AccountsPageProps) {
  const [registerOpen, setRegisterOpen] = React.useState(false);
  const [tableExpanded, setTableExpanded] = React.useState(false);
  const [copiedOutput, setCopiedOutput] = React.useState(false);
  const [copiedAuthUrl, setCopiedAuthUrl] = React.useState(false);
  const [warmupDismissed, setWarmupDismissed] = React.useState(false);
  const preRef = React.useRef<HTMLPreElement | null>(null);
  const runningCommand = terminal.status === "running";
  const isWarmupTerminal = isWarmupCommandLine(terminal.commandLine);
  const oauthUrlInOutput = React.useMemo(() => {
    const match = (terminal.output || "").match(
      /https:\/\/accounts\.google\.com\/[^\s]+/,
    );
    return match?.[0] ?? null;
  }, [terminal.output]);

  React.useEffect(() => {
    if (terminal.status === "running" && isWarmupTerminal) {
      setWarmupDismissed(false);
    }
  }, [terminal.jobId, terminal.status, isWarmupTerminal]);

  React.useEffect(() => {
    const el = preRef.current;
    if (!el) return;
    if (terminal.status === "running") {
      el.scrollTop = el.scrollHeight;
    } else if (el.scrollHeight <= el.clientHeight + 32) {
      el.scrollTop = 0;
    }
  }, [terminal.output, terminal.status]);

  const missingAuthAccounts = React.useMemo(
    () =>
      accounts.filter((acc) => {
        const st = getAccountAuthState(acc);
        return st === "pending_login" || st === "reauth_required";
      }),
    [accounts],
  );

  const { cli } = findActiveTargetAccounts(accounts);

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

  const isSmartMode =
    sortMode === "recommended" ||
    sortMode === "smart_gemini" ||
    sortMode === "smart_claude";

  const smartFocus =
    sortMode === "smart_gemini"
      ? "gemini"
      : sortMode === "smart_claude"
        ? "claude"
        : "all";

  const topRecommendedEmail = React.useMemo(() => {
    if (!isSmartMode || accounts.length === 0) {
      return null;
    }
    const first = accounts[0];
    const eff = computeAccountEfficiency(first, smartFocus);
    return eff.band === 1 ? first.email : null;
  }, [accounts, isSmartMode, smartFocus]);

  const portfolioStats = React.useMemo(() => {
    let ready = 0;
    let pausedOrExhausted = 0;
    let pendingAuth = 0;
    let weeklySum = 0;
    let weeklyCount = 0;

    for (const acc of accounts) {
      const auth = getAccountAuthState(acc);
      const eff = computeAccountEfficiency(acc, "all");
      if (auth === "pending_login" || auth === "reauth_required") {
        pendingAuth += 1;
      } else if (eff.band === 1) {
        ready += 1;
      } else {
        pausedOrExhausted += 1;
      }
      if (typeof eff.weeklyPct === "number") {
        weeklySum += eff.weeklyPct;
        weeklyCount += 1;
      }
    }

    return {
      total: accounts.length,
      ready,
      pausedOrExhausted,
      pendingAuth,
      avgWeekly: weeklyCount > 0 ? Math.round(weeklySum / weeklyCount) : null,
    };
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

  const handleSwitch = React.useCallback(
    (email: string, target: "agy" | "ide" | "all") => {
      const cliTarget = target === "agy" ? "cli" : target;
      const needsDeviceVerify =
        target !== "ide" && Boolean(deviceVerification?.needs_verification);

      const executeSwitch = (restartIDE = false) => {
        onSelectEmail(email);
        const flags: Record<string, unknown> = { target: cliTarget };
        if (target === "agy") {
          flags["no-sync"] = true;
          if (restartIDE) {
            flags["restart-ide"] = true;
          }
        }
        runAndRefresh({
          command: "switch",
          args: [email],
          flags,
          showOutputDrawer: false,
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

      const targetAcc = accounts.find(
        (a) => a.email.toLowerCase() === email.toLowerCase(),
      );
      const isFirstUseAccount = Boolean(
        targetAcc && isAccountFirstUseUnverified(targetAcc),
      );
      const firstUseNote = isFirstUseAccount
        ? ` Not: ${email} bu cihazda Antigravity ile ilk kez kullanılacak; açıldığında hesap/cihaz doğrulaması istenebilir (onay sonrası Yenile'ye basın).`
        : "";
      if (targetAcc && getAccountAuthState(targetAcc) === "validation_required") {
        const ideRunning = Boolean(appStatus?.running);
        const ideNote = ideRunning
          ? " Ayrıca Antigravity şu an açık; geçiş yaparsanız çakışmayı önlemek için açık pencere kapatılıp yeniden başlatılacaktır."
          : "";
        onConfirm({
          title: "Bu Hesap İçin Tarayıcı Doğrulaması Gerekli",
          description: `${email} hesabı Antigravity sunucusu tarafından "Onay Gerekli" olarak işaretlenmiş (${targetAcc.status_reason || "ilk kullanım / hesap doğrulaması"}). Geçiş yapmadan önce doğru Google hesabıyla tarayıcı doğrulamasını tamamlamanız önerilir.${ideNote}`,
          commandPreview: `anti verify-account ${email}`,
          confirmLabel: "Tarayıcıda Doğrula",
          secondaryLabel: ideRunning
            ? target === "agy"
              ? "Yine de IDE Kapat & CLI Geç"
              : "Yine de IDE Kapat & Geç"
            : "Yine de Geçiş Yap",
          variant: "default",
          onConfirm: () => onVerifyAccount(targetAcc),
          onSecondary: () => executeSwitch(target === "agy" && ideRunning),
        });
        return;
      }

      if (targetAcc && getAccountAuthState(targetAcc) === "blocked") {
        const ideRunning = Boolean(appStatus?.running);
        onConfirm({
          title: "Bu Hesap Askıda / Bloke Edilmiş",
          description: `${email} hesabı Antigravity tarafından askıya alınmış veya erişimi durdurulmuş görünüyor (${targetAcc.status_reason || "403 / erişim engeli"}). Yine de geçiş yapmak veya blok işaretini kaldırmak ister misiniz?`,
          commandPreview: `anti unblock ${email}`,
          confirmLabel: "Bloku Kaldır (Aktif Et)",
          secondaryLabel: "Yine de Geçiş Yap",
          variant: "destructive",
          onConfirm: () => {
            runAndRefresh({
              command: "unblock",
              args: [email],
            });
          },
          onSecondary: () => executeSwitch(target === "agy" && ideRunning),
        });
        return;
      }

      if (target === "agy" && appStatus?.running) {
        const verifyNote = needsDeviceVerify
          ? ` Ayrıca bu cihazda ilk CLI cihaz onayı henüz yapılmadığı için önce tarayıcıda onay penceresi açılacaktır.`
          : "";
        onConfirm({
          title: isFirstUseAccount
            ? "İlk Kullanım & Güvenli CLI Geçişi"
            : "Antigravity Açık — Güvenli CLI Geçişi",
          description: `Antigravity şu an çalışıyor ve CLI ile aynı kimlik deposunu paylaşıyor. Açıkken geçiş yapmak token çakışmasına veya oturum karışmasına yol açabilir. Önerilen yöntem: Antigravity'yi kapatıp ${email} hesabına geçmek ve yeniden açmaktır.${verifyNote}${firstUseNote}`,
          commandPreview: `anti switch ${email} --target cli --restart-ide --no-sync`,
          confirmLabel: "Kapat, Geç ve Yeniden Aç",
          secondaryLabel: "Açık Bırak, Sadece CLI",
          variant: "default",
          onConfirm: () => executeSwitch(true),
          onSecondary: () => executeSwitch(false),
        });
        return;
      }

      if (needsDeviceVerify) {
        onConfirm({
          title: "Önce Cihaz Doğrulaması Gerekli",
          description: `Bu cihazda Antigravity CLI ilk giriş & cihaz onayı henüz yapılmamış (${deviceVerification?.reason || "agy login gerekli"}). Devam ettiğinizde önce tarayıcıda resmi giriş ve cihaz onayı açılacak, ardından otomatik olarak ${email} hesabına geçiş yapılacaktır.${firstUseNote}`,
          commandPreview: `anti switch ${email} --target ${cliTarget}${target === "agy" ? " --no-sync" : ""}`,
          confirmLabel: "Tarayıcıda Doğrula ve Geçiş Yap",
          variant: "default",
          onConfirm: () => executeSwitch(false),
        });
        return;
      }

      if (target !== "agy" && appStatus?.running) {
        onConfirm({
          title:
            target === "ide"
              ? "Antigravity IDE Hesabı Değiştirilsin mi?"
              : "CLI ve Antigravity IDE Hesabı Değiştirilsin mi?",
          description: `Açık olan Antigravity IDE penceresi kapatılıp ${email} hesabıyla yeniden başlatılacak. Kaydedilmemiş açık işiniz varsa önce kaydedin.${firstUseNote}`,
          commandPreview: `anti switch ${email} --target ${cliTarget}`,
          confirmLabel: "Geç ve Yeniden Başlat",
          variant: "destructive",
          onConfirm: () => executeSwitch(false),
        });
        return;
      }

      if (isFirstUseAccount) {
        onConfirm({
          title: "İlk Kullanım — Antigravity Doğrulaması Gerekebilir",
          description: `${email} hesabı bu cihazda Antigravity ile daha önce hiç doğrulanmamış görünüyor (canlı kullanım verisi yok). Geçiş yaptıktan sonra Antigravity açıldığında ilk hesap/cihaz onayı istenebilir; onayı tamamlayıp 'Yenile' butonuna bastığınızda bu uyarı kalkacaktır.`,
          commandPreview: `anti switch ${email} --target ${cliTarget}${target === "agy" ? " --no-sync" : ""}`,
          confirmLabel: "Anladım, Geçiş Yap",
          variant: "default",
          onConfirm: () => executeSwitch(false),
        });
        return;
      }

      executeSwitch(false);
    },
    [
      appStatus?.running,
      accounts,
      deviceVerification?.needs_verification,
      deviceVerification?.reason,
      onConfirm,
      onRefreshInfo,
      onReloadAccounts,
      onSelectEmail,
      onVerifyAccount,
      runAndRefresh,
    ],
  );

  const handleRemove = React.useCallback(
    (email: string) => {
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
    },
    [onConfirm, runAndRefresh],
  );

  const handleCopyTerminalOutput = async () => {
    const text = terminal.output || terminal.error || "";
    if (!text) return;
    const ok = await copyToClipboard(text);
    if (ok) {
      setCopiedOutput(true);
      window.setTimeout(() => setCopiedOutput(false), 1600);
    }
  };

  const handleCopyAuthUrl = async () => {
    if (!oauthUrlInOutput) return;
    const ok = await copyToClipboard(oauthUrlInOutput);
    if (ok) {
      setCopiedAuthUrl(true);
      window.setTimeout(() => setCopiedAuthUrl(false), 1800);
    }
  };

  const terminalBadge =
    terminal.status === "running"
      ? { label: "Çalışıyor", variant: "default" as const }
      : terminal.status === "success"
        ? { label: "Tamamlandı", variant: "success" as const }
        : terminal.status === "stopped"
          ? { label: "Durduruldu", variant: "warning" as const }
          : { label: "Hata", variant: "destructive" as const };

  return (
    <div className="space-y-4">
      {/* Compact Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            Hesap Özeti &amp; Canlı Analiz
          </h1>
          <p className="text-xs text-muted-foreground">
            Soldan hesap seçin veya proje işlemlerini tetikleyin; canlı kotalar ve çıktılar burada görünür.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                size="sm"
                disabled={runningCommand}
                onClick={() => onOpenLoginDialog("")}
                className="gap-1.5"
              >
                <LogIn className="h-3.5 w-3.5" />
                <span>Login (Tarayıcı / Profil Seç)</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>
              [Orta Risk] Chrome/Edge profilinizi otomatik eşleştirir veya 2 adımlı (Önce Mail → Sonra OAuth) giriş penceresini açar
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
                <span>Hesap Tanımla</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>
              Şifre almadan bir veya birden fazla e-posta ve plan tanımlayın
            </TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={loading}
                onClick={() => onReloadAccounts(true)}
                className="gap-1.5"
              >
                <RefreshCw
                  className={cn("h-3.5 w-3.5", loading && "animate-spin")}
                />
                <span>Yenile</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>
              Canlı limitleri ve hesap listesini yenile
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
        </div>
      </div>

      {/* Live Graphical Weekly Warmup Progress Bar & Summary Alert */}
      {isWarmupTerminal && terminal.status !== "idle" && !warmupDismissed ? (
        <WarmupProgressCard
          terminal={terminal}
          onStop={onStopJob}
          onDismiss={() => setWarmupDismissed(true)}
        />
      ) : null}

      {/* Inline Right-Pane Project Action / CLI Result Card */}
      {terminal.status !== "idle" ? (
        <Card
          className={cn(
            "border bg-surface shadow-sm",
            terminal.status === "running"
              ? "border-primary/45"
              : terminal.status === "success"
                ? "border-success/40"
                : terminal.status === "stopped"
                  ? "border-warning/40"
                  : "border-destructive/45",
          )}
        >
          <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 border-b border-border/60 px-3.5 py-2.5">
            <div className="flex min-w-0 flex-1 items-center gap-2">
              {terminal.status === "running" ? (
                <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-primary" />
              ) : (
                <Activity className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
              )}
              <span className="text-xs font-semibold text-foreground">
                Sağ Panel İşlem Sonucu
              </span>
              {terminal.commandLine ? (
                <code className="selectable truncate rounded bg-surface-sunken px-1.5 py-0.5 font-mono text-[11px] text-foreground">
                  {terminal.commandLine}
                </code>
              ) : null}
              <Badge
                variant={terminalBadge.variant}
                className="h-5 px-1.5 text-[10px]"
              >
                {terminalBadge.label}
              </Badge>
            </div>

            <div className="flex shrink-0 items-center gap-1">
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

              {oauthUrlInOutput ? (
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => void handleCopyAuthUrl()}
                  className="h-6 gap-1 px-2 text-[11px]"
                >
                  {copiedAuthUrl ? (
                    <Check className="h-3 w-3 text-success" />
                  ) : (
                    <Copy className="h-3 w-3" />
                  )}
                  <span>{copiedAuthUrl ? "Link Kopyalandı" : "Giriş Linki"}</span>
                </Button>
              ) : null}

              <Button
                size="sm"
                variant="outline"
                disabled={!terminal.output && !terminal.error}
                onClick={() => void handleCopyTerminalOutput()}
                className="h-6 gap-1 px-2 text-[11px]"
              >
                {copiedOutput ? (
                  <Check className="h-3 w-3 text-success" />
                ) : (
                  <Copy className="h-3 w-3" />
                )}
                <span>{copiedOutput ? "Kopyalandı" : "Kopyala"}</span>
              </Button>

              {onClearTerminal ? (
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={terminal.status === "running"}
                  onClick={onClearTerminal}
                  className="h-6 gap-1 px-2 text-[11px] text-muted-foreground hover:text-foreground"
                >
                  <X className="h-3 w-3" />
                  <span>Temizle</span>
                </Button>
              ) : null}
            </div>
          </CardHeader>

          <CardContent className="p-0">
            <pre
              ref={preRef}
              className="selectable max-h-64 overflow-auto bg-surface-sunken/70 p-3 font-mono text-[11.5px] leading-relaxed text-foreground whitespace-pre-wrap break-words"
            >
              {terminal.output ||
                (terminal.error
                  ? `Hata: ${terminal.error}`
                  : terminal.status === "running"
                    ? "Komut çıktısı bekleniyor…"
                    : "Çıktı üretilmedi.")}
            </pre>
          </CardContent>
        </Card>
      ) : null}

      {/* Priority Alert Banner for Blocked / Paid-Disabled Accounts */}
      <AccountAlertsBanner
        accounts={accounts}
        runningCommand={runningCommand}
        onRefreshAccount={(email) =>
          runAndRefresh({
            command: "refresh",
            args: [email],
            showOutputDrawer: false,
          })
        }
        onSetTier={onSetTier}
        onSelectEmail={onSelectEmail}
      />

      {/* Compact Missing / Unauthenticated Accounts Banner */}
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
                  Her hesap için bir kez resmi Google OAuth girişi tamamladığınızda token otomatik yenilenir.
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
                    Sırayla Giriş Yap ({missingAuthAccounts.length})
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
                <span>Kontrol Et</span>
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

      {/* Error Banner */}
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
            <Skeleton className="h-40 w-full" />
            <Skeleton className="h-40 w-full" />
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
                  runAndRefresh({ command: "login", showOutputDrawer: false })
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

      {/* Main Hero: Selected Account Live Analytics Panel */}
      {selectedAcc ? (
        <AccountAnalyticsPanel
          account={selectedAcc}
          isTopRecommended={selectedAcc.email === topRecommendedEmail}
          runningCommand={runningCommand}
          onSwitch={handleSwitch}
          onRefreshAccount={(email) =>
            runAndRefresh({
              command: "refresh",
              args: [email],
              showOutputDrawer: false,
            })
          }
          onProbeAccount={(email) =>
            runAndRefresh({
              command: "probe",
              args: [email],
              showOutputDrawer: true,
            })
          }
          onToggleBlocked={(email, currentlyBlocked) =>
            runAndRefresh({
              command: currentlyBlocked ? "unblock" : "block",
              args: [email],
              showOutputDrawer: false,
            })
          }
          onShowInfo={(email) =>
            void onRunCommand({
              command: "info",
              args: [email],
              showOutputDrawer: false,
            })
          }
          onRemoveAccount={handleRemove}
          onSetTier={onSetTier}
          onQuickLoginEmail={onQuickLoginEmail}
          onVerifyAccount={onVerifyAccount}
          onOpenGoogleService={onOpenGoogleService}
        />
      ) : null}

      {/* Simplified Gemini-only Weekly Cycle Tracker */}
      <WeeklyCycleCard
        accounts={accounts}
        runningCommand={runningCommand}
        onFastSwitchCLI={(email) => handleSwitch(email, "agy")}
        onRunCommand={onRunCommand}
        onReloadAccounts={onReloadAccounts}
        onConfirm={onConfirm}
      />

      {/* Compact 1-Strip Portfolio Summary */}
      {accounts.length > 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-surface px-3.5 py-2 text-xs">
          <span className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
            Portföy Özeti
          </span>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 font-mono text-[11.5px]">
            <span>
              <span className="text-muted-foreground">Toplam:</span>{" "}
              <strong className="text-foreground">{portfolioStats.total}</strong>
            </span>
            <span>
              <span className="text-muted-foreground">Hazır:</span>{" "}
              <strong className="text-success">{portfolioStats.ready}</strong>
            </span>
            <span>
              <span className="text-muted-foreground">Mola/Bitti:</span>{" "}
              <strong className="text-warning">
                {portfolioStats.pausedOrExhausted}
              </strong>
            </span>
            <span>
              <span className="text-muted-foreground">Giriş Bekliyor:</span>{" "}
              <strong
                className={
                  portfolioStats.pendingAuth > 0
                    ? "text-destructive"
                    : "text-foreground"
                }
              >
                {portfolioStats.pendingAuth}
              </strong>
            </span>
            <span>
              <span className="text-muted-foreground">Ort. Haftalık:</span>{" "}
              <strong className={quotaTextTone(portfolioStats.avgWeekly)}>
                {portfolioStats.avgWeekly !== null
                  ? `%${portfolioStats.avgWeekly}`
                  : "—"}
              </strong>
            </span>
          </div>
        </div>
      ) : null}

      {/* Compact Smart Recommendation */}
      <SmartRecommendationCard
        accounts={accounts}
        activeCli={cli}
        runningCommand={runningCommand}
        onFastSwitchCLI={(email) => handleSwitch(email, "agy")}
        onSelectEmail={onSelectEmail}
      />

      {/* Collapsed-by-default All Accounts Comparison Table */}
      {accounts.length > 0 ? (
        <div className="space-y-2">
          <button
            type="button"
            aria-expanded={tableExpanded}
            onClick={() => setTableExpanded((prev) => !prev)}
            className="flex w-full items-center justify-between rounded-lg border border-border bg-surface px-3.5 py-2 text-xs font-medium text-muted-foreground transition-colors hover:bg-surface-elevated hover:text-foreground"
          >
            <span>Tüm Hesaplar Tablosu ({accounts.length})</span>
            {tableExpanded ? (
              <ChevronUp className="h-4 w-4" />
            ) : (
              <ChevronDown className="h-4 w-4" />
            )}
          </button>

          {tableExpanded ? (
            <Card className="border-border bg-surface">
              <CardHeader className="pb-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h2 className="text-xs font-semibold text-foreground">
                      Tüm Hesaplar — Sıralı Görünüm ({accounts.length})
                    </h2>
                    <p className="text-[11px] text-muted-foreground">
                      Satıra tıklayarak üstteki canlı analiz paneline yükleyin veya hızlı CLI geçişi yapın.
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
                        <th className="whitespace-nowrap px-1.5 py-2 text-right">
                          İşlemler
                        </th>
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
                        const eff = computeAccountEfficiency(acc, smartFocus);
                        const auth = getAccountAuthState(acc);

                        return (
                          <tr
                            key={acc.email}
                            onClick={() => onSelectEmail(acc.email)}
                            className={cn(
                              "cursor-pointer transition-colors hover:bg-accent/40",
                              auth === "blocked" && "bg-destructive/[0.03] opacity-75",
                              isSelected && "bg-primary/5",
                            )}
                          >
                            <td
                              title={acc.email}
                              className="max-w-[190px] truncate px-1.5 py-2 font-mono text-[10.5px] font-medium text-foreground"
                            >
                              {auth === "blocked" ? (
                                <span
                                  title={acc.status_reason || "Hesap Antigravity tarafından askıya alındı / bloke edildi"}
                                  className="mr-1 inline-flex items-center gap-0.5 rounded border border-destructive/40 bg-destructive/15 px-1 py-0 text-[9px] font-semibold uppercase text-destructive"
                                >
                                  <Ban className="h-2.5 w-2.5" />
                                  Askıda
                                </span>
                              ) : null}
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
                                  "h-6 whitespace-nowrap rounded border px-1 text-[10px] font-semibold focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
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
                            <td className="whitespace-nowrap px-1.5 py-2 font-mono text-[10.5px]">
                              {typeof h5 === "number" ? (
                                <span className={quotaTextTone(h5)}>%{h5}</span>
                              ) : (
                                <span className="text-muted-foreground">—</span>
                              )}
                            </td>
                            <td className="whitespace-nowrap px-1.5 py-2 font-mono text-[10.5px]">
                              {typeof wk === "number" ? (
                                <span className={quotaTextTone(wk)}>%{wk}</span>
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
                                {auth === "pending_login" ||
                                auth === "reauth_required" ? (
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
                                  title={
                                    auth === "blocked"
                                      ? "Bloku Kaldır (Aktif Et)"
                                      : "Askıda / Bloke Olarak İşaretle"
                                  }
                                  onClick={() =>
                                    runAndRefresh({
                                      command: auth === "blocked" ? "unblock" : "block",
                                      args: [acc.email],
                                    })
                                  }
                                  aria-label={
                                    auth === "blocked"
                                      ? `${acc.email} blokunu kaldır`
                                      : `${acc.email} bloke olarak işaretle`
                                  }
                                  className={cn(
                                    "h-6 w-6",
                                    auth === "blocked"
                                      ? "text-success hover:text-success"
                                      : "text-muted-foreground hover:text-destructive",
                                  )}
                                >
                                  {auth === "blocked" ? (
                                    <ShieldCheck className="h-3 w-3" />
                                  ) : (
                                    <Ban className="h-3 w-3" />
                                  )}
                                </Button>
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
        </div>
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
