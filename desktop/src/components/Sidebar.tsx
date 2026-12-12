import { useMemo, useState } from "react";
import { motion } from "framer-motion";
import {
  Activity,
  AlertTriangle,
  ArrowRightLeft,
  Ban,
  Bookmark,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Download,
  Flame,
  FolderCog,
  Loader2,
  LogIn,
  Power,
  RefreshCw,
  RotateCw,
  ShieldCheck,
  Terminal,
  Users,
  Wrench,
  Zap,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  NAV_ITEMS,
  PROJECT_QUICK_ACTIONS,
  computeAccountEfficiency,
  formatRelativeReset,
  formatShortDate,
  getAccountAuthState,
  getAccountResetBreakdown,
  getTierMeta,
  isAccountFirstUseUnverified,
  parseAccountStatusTags,
  splitActiveAndOptimalAccounts,
  type NavTabId,
  type ProjectQuickAction,
} from "@/components/shared";
import type {
  AccountSortMode,
  AccountSummary,
  AppControlAction,
  AppStatusResponse,
  InfoResponse,
} from "@/lib/types";
import { cn } from "@/lib/utils";

export interface SidebarProps {
  activeTab: NavTabId;
  onSelectTab: (tab: NavTabId) => void;
  accounts: AccountSummary[];
  selectedEmail: string | null;
  onSelectAccount: (email: string) => void;
  onQuickSwitchCLI: (email: string) => void;
  onQuickLoginEmail: (email: string) => void;
  onRunProjectAction: (action: ProjectQuickAction) => void;
  sortMode: AccountSortMode;
  onSortModeChange: (mode: AccountSortMode) => void;
  info: InfoResponse | null;
  appStatus: AppStatusResponse | null;
  appBusy: boolean;
  onControlApp: (action: AppControlAction) => void;
  runningCommand: boolean;
  warmupRunning?: boolean;
}

const TAB_ICONS: Record<NavTabId, typeof Users> = {
  setup: FolderCog,
  accounts: Users,
  usage: Activity,
  commands: Terminal,
  aliases: Bookmark,
};

const ACTION_ICONS: Record<string, typeof Zap> = {
  "warmup": Flame,
  "auto-switch": Zap,
  "refresh-all": RefreshCw,
  validate: ShieldCheck,
  "verify-device": CheckCircle2,
  doctor: Wrench,
  sync: ArrowRightLeft,
  status: Activity,
  "import-cli": Download,
};

function pillTone(pct?: number | null): string {
  if (typeof pct !== "number") {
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

function barFillTone(pct?: number | null): string {
  if (typeof pct !== "number") {
    return "bg-muted-foreground/25";
  }
  if (pct >= 60) {
    return "bg-success";
  }
  if (pct >= 25) {
    return "bg-warning";
  }
  return "bg-destructive";
}

interface SidebarAccountCardProps {
  acc: AccountSummary;
  isSelected: boolean;
  isActiveSection: boolean;
  isTopPick: boolean;
  sortMode: AccountSortMode;
  runningCommand: boolean;
  onSelectAccount: (email: string) => void;
  onQuickSwitchCLI: (email: string) => void;
  onQuickLoginEmail: (email: string) => void;
}

function SidebarAccountCard({
  acc,
  isSelected,
  isActiveSection,
  isTopPick,
  sortMode,
  runningCommand,
  onSelectAccount,
  onQuickSwitchCLI,
  onQuickLoginEmail,
}: SidebarAccountCardProps) {
  const tags = parseAccountStatusTags(acc.status);
  const isCli = Boolean(acc.active_cli || tags.includes("cli"));
  const isIde = Boolean(acc.active_ide || tags.includes("ide"));
  const authState = getAccountAuthState(acc);
  const isPending = authState === "pending_login";
  const isValidation = authState === "validation_required";
  const isBlocked = authState === "blocked";
  const isPaidOff = authState === "paid_disabled";
  const isReauth = authState === "reauth_required";
  const isFirstUse = isAccountFirstUseUnverified(acc);
  const isExpired = Boolean(
    !isPending && (acc.token_expired || tags.includes("token-exp")),
  );
  const focus =
    sortMode === "smart_gemini"
      ? "gemini"
      : sortMode === "smart_claude"
        ? "claude"
        : "all";
  const eff = computeAccountEfficiency(acc, focus);
  const h5 = acc.five_hour_remaining_pct;
  const wk = acc.weekly_remaining_pct;
  const resets = getAccountResetBreakdown(acc);
  const h5ResetLabel = formatRelativeReset(resets.fiveHourIso);
  const wkResetLabel = formatRelativeReset(resets.weeklyIso);
  const gemResetLabel = formatRelativeReset(resets.geminiWeeklyIso);
  const claudeResetLabel = formatRelativeReset(resets.claudeWeeklyIso);
  const timerTooltip = [
    resets.fiveHourIso
      ? `5 Saatlik: ${formatShortDate(resets.fiveHourIso)}`
      : "5 Saatlik: Hazır / aktif pencere yok",
    resets.geminiWeeklyIso
      ? `Gemini Haftalık: ${formatShortDate(resets.geminiWeeklyIso)} (${gemResetLabel})`
      : resets.hasLiveUsage
        ? "Gemini Haftalık: Başlatılmadı"
        : "Gemini Haftalık: Canlı veri çekilmedi",
    resets.claudeWeeklyIso
      ? `Claude/GPT Haftalık: ${formatShortDate(resets.claudeWeeklyIso)} (${claudeResetLabel})`
      : resets.hasLiveUsage
        ? "Claude/GPT Haftalık: Başlatılmadı"
        : "Claude/GPT Haftalık: Canlı veri çekilmedi",
  ].join("\n");
  const tierMeta = getTierMeta(acc.tier);

  const cardSurfaceClass = isActiveSection
    ? isSelected
      ? isCli
        ? "border-emerald-500/80 bg-surface-elevated shadow-sm ring-1 ring-emerald-500/30"
        : "border-primary/80 bg-surface-elevated shadow-sm ring-1 ring-primary/30"
      : isCli
        ? "border-emerald-500/45 bg-emerald-500/[0.06] hover:border-emerald-500/75 hover:bg-emerald-500/[0.1]"
        : "border-primary/45 bg-primary/[0.05] hover:border-primary/75 hover:bg-primary/[0.09]"
    : isBlocked
      ? isSelected
        ? "border-destructive/75 bg-destructive/[0.08] shadow-sm"
        : "border-destructive/40 bg-destructive/[0.03] opacity-75 hover:border-destructive/65 hover:bg-destructive/[0.06]"
      : isSelected
        ? "border-primary/70 bg-surface-elevated shadow-sm"
        : "border-border/80 bg-surface-sunken/40 hover:border-border-strong hover:bg-surface-elevated/60";

  const showDualBars =
    !isPending && (typeof h5 === "number" || typeof wk === "number");

  return (
    <div
      role="button"
      tabIndex={0}
      onClick={() => onSelectAccount(acc.email)}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onSelectAccount(acc.email);
        }
      }}
      className={cn(
        "group min-w-0 cursor-pointer rounded-lg border p-2 transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
        cardSurfaceClass,
      )}
    >
      <div className="flex min-w-0 items-start justify-between gap-1.5">
        <div className="min-w-0 flex-1">
          <p
            title={acc.email}
            className="truncate font-mono text-[11px] font-semibold text-foreground"
          >
            {acc.email}
          </p>
          <div className="mt-1 flex flex-wrap items-center gap-1">
            {tierMeta ? (
              <span
                className={cn(
                  "inline-flex h-4 items-center rounded border px-1 text-[9px] font-semibold uppercase tracking-wide",
                  tierMeta.pillClass,
                )}
              >
                {tierMeta.shortLabel}
              </span>
            ) : null}
            {isCli ? (
              <span className="inline-flex h-4 items-center rounded border border-emerald-500/45 bg-emerald-500/15 px-1 text-[9px] font-semibold uppercase text-emerald-600 dark:text-emerald-300">
                CLI
              </span>
            ) : null}
            {isIde ? (
              <Badge
                variant="secondary"
                className="h-4 px-1 text-[9px] uppercase"
              >
                IDE
              </Badge>
            ) : null}
            {isValidation ? (
              <Badge
                variant="warning"
                title={acc.status_reason || eff.reason}
                className="h-4 px-1 text-[9px] uppercase"
              >
                Onay Gerekli
              </Badge>
            ) : null}
            {isFirstUse ? (
              <Badge
                variant="warning"
                title="Bu hesap bu cihazda Antigravity ile ilk kez kullanılacak — ilk geçişte doğrulama/onay isteyebilir"
                className="h-4 px-1 text-[9px]"
              >
                İlk Doğrulama
              </Badge>
            ) : null}
            {isBlocked ? (
              <Badge
                variant="destructive"
                title={acc.status_reason || eff.reason}
                className="h-4 gap-0.5 px-1 text-[9px] uppercase"
              >
                <Ban className="h-2.5 w-2.5" />
                Askıda / Bloke
              </Badge>
            ) : null}
            {isPaidOff ? (
              <Badge
                variant="warning"
                title={acc.status_reason || eff.reason}
                className="h-4 px-1 text-[9px] uppercase"
              >
                Paid Kapandı
              </Badge>
            ) : null}
            {isPending ? (
              <Badge variant="warning" className="h-4 px-1 text-[9px]">
                Giriş Bekliyor
              </Badge>
            ) : null}
            {isReauth ? (
              <Badge variant="destructive" className="h-4 px-1 text-[9px]">
                Tekrar Giriş
              </Badge>
            ) : null}
            {!isActiveSection &&
            !isPending &&
            !isValidation &&
            !isBlocked &&
            !isPaidOff &&
            !isReauth &&
            isTopPick ? (
              <Badge
                variant="success"
                title={eff.reason}
                className="h-4 px-1 text-[9px]"
              >
                #1 Önerilen
              </Badge>
            ) : null}
            {!isPending && !isValidation && !isBlocked && !isPaidOff && !isReauth && isExpired ? (
              <span
                title="1 saatlik erişim bileti beklemede; geçiş veya yenilemede refresh_token ile otomatik yenilenir"
                className="sr-only"
              >
                Oto-Yenilenir
              </span>
            ) : null}
            {!isPending && typeof h5 === "number" ? (
              <span
                className={cn(
                  "rounded border px-1 py-0 font-mono text-[9.5px] font-medium",
                  pillTone(h5),
                )}
              >
                5s %{h5}
              </span>
            ) : null}
            {!isPending && typeof wk === "number" ? (
              <span
                className={cn(
                  "rounded border px-1 py-0 font-mono text-[9.5px] font-medium",
                  pillTone(wk),
                )}
              >
                Hf %{wk}
              </span>
            ) : null}
            {!isPending &&
            typeof h5 !== "number" &&
            typeof wk !== "number" ? (
              <span className="text-[9.5px] text-muted-foreground">
                Önbellek
              </span>
            ) : null}
          </div>

          {showDualBars ? (
            <div
              className="mt-1.5 grid grid-cols-2 gap-1.5"
              title={`5 Saatlik: ${typeof h5 === "number" ? `%${h5}` : "—"} · Haftalık: ${typeof wk === "number" ? `%${wk}` : "—"}`}
            >
              <div className="h-1 w-full overflow-hidden rounded-full bg-surface-sunken">
                <div
                  className={cn(
                    "h-full rounded-full transition-all",
                    barFillTone(h5),
                  )}
                  style={{ width: `${typeof h5 === "number" ? h5 : 0}%` }}
                />
              </div>
              <div className="h-1 w-full overflow-hidden rounded-full bg-surface-sunken">
                <div
                  className={cn(
                    "h-full rounded-full transition-all",
                    barFillTone(wk),
                  )}
                  style={{ width: `${typeof wk === "number" ? wk : 0}%` }}
                />
              </div>
            </div>
          ) : null}

          {!isPending ? (
            <div
              title={timerTooltip}
              className="mt-1 flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[9.5px]"
            >
              <span className="text-muted-foreground">
                5s:{" "}
                <span className="font-mono text-foreground/90">
                  {h5ResetLabel || "Hazır"}
                </span>
              </span>
              <span className="text-muted-foreground/60">·</span>
              {wkResetLabel ? (
                <span className="text-muted-foreground">
                  Hf:{" "}
                  <span className="font-mono font-medium text-primary">
                    {wkResetLabel}
                  </span>
                </span>
              ) : resets.hasLiveUsage ? (
                <span className="font-medium text-warning">
                  Hf: Başlatılmadı
                </span>
              ) : (
                <span className="text-muted-foreground">Hf: Veri yok</span>
              )}
            </div>
          ) : null}

          {eff.band === 2 || eff.band === 4 || eff.groupHint ? (
            <p
              title={eff.reason}
              className={cn(
                "mt-0.5 truncate text-[9.5px] font-medium",
                eff.band === 4
                  ? "text-destructive"
                  : eff.band === 2
                    ? "text-warning"
                    : "text-primary",
              )}
            >
              {eff.groupHint ?? eff.shortBadge}
            </p>
          ) : null}
        </div>

        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant={
                isPending || isReauth
                  ? "default"
                  : isActiveSection && isCli
                    ? "secondary"
                    : "ghost"
              }
              size="icon"
              disabled={runningCommand}
              onClick={(e) => {
                e.stopPropagation();
                if (isPending || isReauth) {
                  onQuickLoginEmail(acc.email);
                } else {
                  onQuickSwitchCLI(acc.email);
                }
              }}
              aria-label={
                isPending || isReauth
                  ? `${acc.email} Google OAuth girişi yap`
                  : isActiveSection && isCli
                    ? `${acc.email} aktif CLI oturumunu yeniden uygula`
                    : `${acc.email} CLI geçişi yap`
              }
              className="h-6 w-6 shrink-0"
            >
              {isPending || isReauth ? (
                <LogIn className="h-3 w-3" />
              ) : isActiveSection && isCli ? (
                <RotateCw className="h-3 w-3" />
              ) : (
                <ArrowRightLeft className="h-3 w-3" />
              )}
            </Button>
          </TooltipTrigger>
          <TooltipContent side="right">
            {isPending || isReauth
              ? `Google ile giriş yap (${acc.email})`
              : isActiveSection && isCli
                ? "Aktif CLI hesabı (yeniden uygula)"
                : `Tek tıkla CLI geç (${acc.email})`}
          </TooltipContent>
        </Tooltip>
      </div>
    </div>
  );
}

export function Sidebar({
  activeTab,
  onSelectTab,
  accounts,
  selectedEmail,
  onSelectAccount,
  onQuickSwitchCLI,
  onQuickLoginEmail,
  onRunProjectAction,
  sortMode,
  onSortModeChange,
  info,
  appStatus,
  appBusy,
  onControlApp,
  runningCommand,
  warmupRunning = false,
}: SidebarProps) {
  const [actionsOpen, setActionsOpen] = useState(true);

  const { active, optimal } = useMemo(
    () => splitActiveAndOptimalAccounts(accounts, sortMode),
    [accounts, sortMode],
  );

  const { unstartedWarmupCount, loggedInHealthyCount, startedWarmupCount } =
    useMemo(() => {
      let unstarted = 0;
      let total = 0;
      for (const acc of accounts) {
        if (getAccountAuthState(acc) !== "logged_in") {
          continue;
        }
        if (acc.cooldown_until) {
          const ms = Date.parse(acc.cooldown_until);
          if (!Number.isNaN(ms) && ms > Date.now()) {
            continue;
          }
        }
        total += 1;
        const rb = getAccountResetBreakdown(acc);
        if (!rb.hasLiveUsage || !rb.geminiWeeklyIso) {
          unstarted += 1;
        }
      }
      return {
        unstartedWarmupCount: unstarted,
        loggedInHealthyCount: total,
        startedWarmupCount: Math.max(0, total - unstarted),
      };
    }, [accounts]);

  const pathBadgeVariant = !info
    ? "secondary"
    : !info.path_supported
      ? "outline"
      : info.path_installed
        ? "success"
        : "warning";

  const pathBadgeText = !info
    ? "PATH..."
    : !info.path_supported
      ? "PATH N/A"
      : info.path_installed
        ? "PATH Kurulu"
        : "PATH Eksik";

  const focusForSort =
    sortMode === "smart_gemini"
      ? "gemini"
      : sortMode === "smart_claude"
        ? "claude"
        : "all";
  const canHighlightTopPick =
    sortMode === "recommended" ||
    sortMode === "smart_gemini" ||
    sortMode === "smart_claude";

  return (
    <aside className="flex w-60 shrink-0 flex-col overflow-hidden border-r border-border bg-surface/75 p-2.5 lg:w-64">
      {/* Top: Project Quick Actions */}
      <div className="shrink-0 rounded-lg border border-border bg-surface-elevated/50 p-2">
        <button
          type="button"
          onClick={() => setActionsOpen((prev) => !prev)}
          aria-expanded={actionsOpen}
          className="flex w-full items-center justify-between gap-1.5 rounded px-0.5 py-0.5 text-left focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
        >
          <span className="truncate text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
            Proje İşlemleri
          </span>
          {actionsOpen ? (
            <ChevronDown className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          ) : (
            <ChevronRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          )}
        </button>

        {actionsOpen ? (
          <div className="mt-1.5 grid grid-cols-2 gap-1">
            {PROJECT_QUICK_ACTIONS.map((action) => {
              const Icon = ACTION_ICONS[action.id] ?? Terminal;
              const isWarmup = action.id === "warmup";
              return (
                <Tooltip key={action.id}>
                  <TooltipTrigger asChild>
                    <button
                      type="button"
                      disabled={runningCommand}
                      onClick={() => onRunProjectAction(action)}
                      title={action.description}
                      className={cn(
                        "flex h-7 min-w-0 items-center justify-between gap-1.5 rounded border px-2 text-left text-[10px] font-medium transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50",
                        action.featured && "col-span-2 h-8",
                        isWarmup
                          ? unstartedWarmupCount > 0
                            ? "border-warning/50 bg-warning/10 text-foreground hover:border-warning/80 hover:bg-warning/15"
                            : "border-emerald-500/35 bg-emerald-500/5 text-foreground hover:border-emerald-500/60 hover:bg-emerald-500/10"
                          : action.dangerous
                            ? "border-border/80 bg-surface-sunken/70 text-foreground hover:border-warning/60 hover:bg-warning/10"
                            : "border-border/80 bg-surface-sunken/70 text-foreground hover:border-primary/50 hover:bg-surface-elevated",
                      )}
                    >
                      <span className="flex min-w-0 items-center gap-1.5">
                        {isWarmup && warmupRunning ? (
                          <Loader2 className="h-3 w-3 shrink-0 animate-spin text-primary" />
                        ) : (
                          <Icon
                            className={cn(
                              "h-3 w-3 shrink-0",
                              isWarmup
                                ? unstartedWarmupCount > 0
                                  ? "text-warning"
                                  : "text-emerald-500"
                                : action.dangerous
                                  ? "text-warning"
                                  : "text-muted-foreground",
                            )}
                          />
                        )}
                        <span className="truncate">{action.label}</span>
                      </span>
                      {isWarmup ? (
                        <span
                          className={cn(
                            "shrink-0 rounded px-1 py-0 font-mono text-[9px] font-semibold",
                            warmupRunning
                              ? "bg-primary/20 text-primary"
                              : unstartedWarmupCount > 0
                                ? "bg-warning/20 text-warning"
                                : "bg-emerald-500/15 text-emerald-600 dark:text-emerald-300",
                          )}
                        >
                          {warmupRunning
                            ? "Çalışıyor…"
                            : unstartedWarmupCount > 0
                              ? `${unstartedWarmupCount} Bekleyen`
                              : `${startedWarmupCount}/${loggedInHealthyCount} Başladı`}
                        </span>
                      ) : null}
                    </button>
                  </TooltipTrigger>
                  <TooltipContent side="right" className="max-w-[230px]">
                    {action.description}
                  </TooltipContent>
                </Tooltip>
              );
            })}
          </div>
        ) : null}
      </div>

      <Separator className="my-2 shrink-0 bg-border/70" />

      {/* Middle: Scrollable Active & Optimal Accounts List */}
      <div className="min-h-0 flex-1 space-y-2.5 overflow-y-auto pr-0.5">
        {active.length > 0 ? (
          <section aria-label="Şu an kullanılan hesaplar" className="space-y-1.5">
            <div className="flex items-center justify-between gap-1 px-0.5">
              <span className="truncate text-[10px] font-semibold uppercase tracking-wider text-emerald-600 dark:text-emerald-400">
                Şu An Kullanılan
              </span>
              <span className="rounded bg-emerald-500/15 px-1.5 py-0 font-mono text-[9.5px] font-semibold text-emerald-600 dark:text-emerald-300">
                {active.length}
              </span>
            </div>
            <div className="space-y-1.5">
              {active.map((acc) => (
                <SidebarAccountCard
                  key={`active-${acc.email}`}
                  acc={acc}
                  isSelected={selectedEmail === acc.email}
                  isActiveSection
                  isTopPick={false}
                  sortMode={sortMode}
                  runningCommand={runningCommand}
                  onSelectAccount={onSelectAccount}
                  onQuickSwitchCLI={onQuickSwitchCLI}
                  onQuickLoginEmail={onQuickLoginEmail}
                />
              ))}
            </div>
          </section>
        ) : null}

        <section aria-label="Optimal hesap sıralaması" className="space-y-1.5">
          <div className="flex items-center justify-between gap-1 px-0.5">
            <span className="truncate text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
              Optimal ({optimal.length})
            </span>
            <select
              aria-label="Hesap sıralama ölçütü"
              value={sortMode}
              onChange={(e) => onSortModeChange(e.target.value as AccountSortMode)}
              className="h-6 max-w-[116px] shrink-0 truncate rounded border border-border bg-surface-sunken px-1 text-[10px] font-medium text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
            >
              <option value="recommended">Akıllı (Genel)</option>
              <option value="smart_gemini">Akıllı (Gemini)</option>
              <option value="smart_claude">Akıllı (Claude/GPT)</option>
              <option value="tier">Plan (Ultra→Plus)</option>
              <option value="weekly_reset">Haftalık Sıfırlama</option>
              <option value="weekly">Haftalık ↓</option>
              <option value="five_hour">5 Saatlik ↓</option>
              <option value="expiry">Süre / Sıfırlama</option>
            </select>
          </div>

          {accounts.length === 0 ? (
            <div className="rounded-md border border-dashed border-border bg-surface-sunken/40 p-2.5 text-center text-[11px] text-muted-foreground">
              Henüz hesap yok.
            </div>
          ) : optimal.length === 0 ? (
            <div className="rounded-md border border-dashed border-border bg-surface-sunken/40 p-2 text-center text-[10.5px] text-muted-foreground">
              Tüm hesaplar aktif kullanımda.
            </div>
          ) : (
            <div className="space-y-1.5">
              {optimal.map((acc, idx) => {
                const eff = computeAccountEfficiency(acc, focusForSort);
                const isTopPick =
                  canHighlightTopPick && idx === 0 && eff.band === 1;
                return (
                  <SidebarAccountCard
                    key={acc.email}
                    acc={acc}
                    isSelected={selectedEmail === acc.email}
                    isActiveSection={false}
                    isTopPick={isTopPick}
                    sortMode={sortMode}
                    runningCommand={runningCommand}
                    onSelectAccount={onSelectAccount}
                    onQuickSwitchCLI={onQuickSwitchCLI}
                    onQuickLoginEmail={onQuickLoginEmail}
                  />
                );
              })}
            </div>
          )}
        </section>
      </div>

      <Separator className="my-2 shrink-0 bg-border/70" />

      {/* Navigation Pages (moved below account list) */}
      <nav aria-label="Ana menü" className="shrink-0 space-y-0.5">
        {NAV_ITEMS.map((item) => {
          const Icon = TAB_ICONS[item.id];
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
                      layoutId="sidebar-active-pill"
                      transition={{
                        type: "spring",
                        stiffness: 440,
                        damping: 36,
                      }}
                      className="absolute inset-0 rounded-md border border-border bg-surface-elevated shadow-sm"
                    />
                  ) : null}

                  <span className="relative z-10 flex min-w-0 items-center gap-2">
                    <Icon
                      className={cn(
                        "h-3.5 w-3.5 shrink-0 transition-colors",
                        isActive ? "text-primary" : "text-muted-foreground",
                      )}
                    />
                    <span className="truncate">{item.label}</span>
                  </span>

                  <span className="relative z-10 flex shrink-0 items-center gap-1">
                    {item.id === "setup" &&
                    ((info?.path_supported && !info.path_installed) ||
                      Boolean(info?.device_verification?.needs_verification)) ? (
                      <span
                        className="h-2 w-2 rounded-full bg-warning"
                        title="PATH kurulumu veya ilk cihaz onayı gerekiyor"
                      />
                    ) : null}
                    {item.id === "accounts" && accounts.length > 0 ? (
                      <span className="rounded bg-surface-sunken px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                        {accounts.length}
                      </span>
                    ) : null}
                    <kbd className="hidden rounded border border-border/80 bg-surface-sunken px-1 py-0.5 font-mono text-[10px] text-muted-foreground lg:inline-block">
                      {item.shortcut}
                    </kbd>
                  </span>
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">
                {item.label} ({item.shortcut})
              </TooltipContent>
            </Tooltip>
          );
        })}
      </nav>

      {/* Bottom Compact Status & Antigravity Aç/Kapa */}
      <div className="mt-2 shrink-0 space-y-2 rounded-lg border border-border bg-surface-elevated/60 p-2.5">
        <div className="flex items-center justify-between gap-1.5">
          <span className="whitespace-nowrap text-[10.5px] font-semibold uppercase tracking-wider text-muted-foreground">
            Sistem
          </span>
          <button
            type="button"
            onClick={() => onSelectTab("setup")}
            className="shrink-0 rounded focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
          >
            <Badge
              variant={pathBadgeVariant}
              className="h-5 whitespace-nowrap px-1.5 text-[10px]"
            >
              {info?.path_installed ? (
                <CheckCircle2 className="h-2.5 w-2.5" />
              ) : info?.path_supported ? (
                <AlertTriangle className="h-2.5 w-2.5" />
              ) : null}
              {pathBadgeText}
            </Badge>
          </button>
        </div>

        <Separator className="bg-border/70" />

        <div className="flex items-center justify-between gap-1.5">
          <div className="flex min-w-0 items-center gap-1.5 text-[11px]">
            <span
              className={cn(
                "h-2 w-2 shrink-0 rounded-full",
                appStatus?.running
                  ? "bg-success"
                  : appStatus?.available
                    ? "bg-muted-foreground/60"
                    : "bg-destructive/50",
              )}
            />
            <span className="truncate font-medium text-foreground">
              {appStatus?.running
                ? "Antigravity Açık"
                : appStatus?.available
                  ? "Antigravity Kapalı"
                  : "IDE Bulunamadı"}
            </span>
          </div>

          {appStatus && (appStatus.available || appStatus.running) ? (
            <div className="flex shrink-0 items-center gap-1">
              {appStatus.running ? (
                <>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon"
                        disabled={appBusy}
                        onClick={() => onControlApp("restart")}
                        aria-label="Antigravity IDE yeniden başlat"
                        className="h-6 w-6"
                      >
                        <RotateCw
                          className={cn("h-3 w-3", appBusy && "animate-spin")}
                        />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent side="right">Yeniden Başlat</TooltipContent>
                  </Tooltip>
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={appBusy}
                    onClick={() => onControlApp("stop")}
                    className="h-6 px-2 text-[10.5px] text-destructive hover:text-destructive"
                  >
                    Kapat
                  </Button>
                </>
              ) : (
                <Button
                  variant="outline"
                  size="sm"
                  disabled={appBusy}
                  onClick={() => onControlApp("start")}
                  className="h-6 gap-1 px-2 text-[10.5px]"
                >
                  {appBusy ? (
                    <Loader2 className="h-2.5 w-2.5 animate-spin" />
                  ) : (
                    <Power className="h-2.5 w-2.5" />
                  )}
                  <span>Aç</span>
                </Button>
              )}
            </div>
          ) : null}
        </div>

        {info && !info.anti_found ? (
          <div className="rounded-md border border-destructive/30 bg-destructive/10 px-2 py-1.5 text-[11px] leading-snug text-destructive">
            <code className="rounded bg-destructive/15 px-1 py-0.5 font-semibold">
              anti
            </code>{" "}
            CLI ikili dosyası bulunamadı.
          </div>
        ) : null}
      </div>
    </aside>
  );
}
