import { motion } from "framer-motion";
import {
  AlertTriangle,
  ArrowRightLeft,
  Bookmark,
  CheckCircle2,
  FolderCog,
  Loader2,
  LogIn,
  Power,
  RotateCw,
  Terminal,
  Users,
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
  computeAccountEfficiency,
  formatRelativeReset,
  formatShortDate,
  getAccountAuthState,
  getAccountResetBreakdown,
  getTierMeta,
  parseAccountStatusTags,
  type NavTabId,
} from "@/components/shared";
import type {
  AccountSortMode,
  AccountSummary,
  AppControlAction,
  AppStatusResponse,
  InfoResponse,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface SidebarProps {
  activeTab: NavTabId;
  onSelectTab: (tab: NavTabId) => void;
  accounts: AccountSummary[];
  selectedEmail: string | null;
  onSelectAccount: (email: string) => void;
  onQuickSwitchCLI: (email: string) => void;
  onQuickLoginEmail: (email: string) => void;
  sortMode: AccountSortMode;
  onSortModeChange: (mode: AccountSortMode) => void;
  info: InfoResponse | null;
  appStatus: AppStatusResponse | null;
  appBusy: boolean;
  onControlApp: (action: AppControlAction) => void;
  runningCommand: boolean;
}

const TAB_ICONS: Record<NavTabId, typeof Users> = {
  setup: FolderCog,
  accounts: Users,
  commands: Terminal,
  aliases: Bookmark,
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

export function Sidebar({
  activeTab,
  onSelectTab,
  accounts,
  selectedEmail,
  onSelectAccount,
  onQuickSwitchCLI,
  onQuickLoginEmail,
  sortMode,
  onSortModeChange,
  info,
  appStatus,
  appBusy,
  onControlApp,
  runningCommand,
}: SidebarProps) {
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

  return (
    <aside className="flex w-60 shrink-0 flex-col overflow-hidden border-r border-border bg-surface/75 p-2.5 lg:w-64">
      {/* Top Navigation */}
      <nav aria-label="Ana menü" className="shrink-0 space-y-1">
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
                    "relative flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-1.5 text-left text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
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
                        "h-4 w-4 shrink-0 transition-colors",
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

      <Separator className="my-2.5 shrink-0 bg-border/70" />

      {/* Middle: Stacked Sortable Accounts List */}
      <div className="flex min-h-0 flex-1 flex-col">
        <div className="mb-2 flex items-center justify-between gap-1.5 px-0.5">
          <span className="text-[10.5px] font-semibold uppercase tracking-wider text-muted-foreground">
            Hesaplar ({accounts.length})
          </span>
          <select
            aria-label="Hesap sıralama ölçütü"
            value={sortMode}
            onChange={(e) => onSortModeChange(e.target.value as AccountSortMode)}
            className="h-6 max-w-[140px] truncate rounded border border-border bg-surface-sunken px-1.5 text-[10.5px] font-medium text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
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

        <div className="min-h-0 flex-1 space-y-1.5 overflow-y-auto pr-0.5">
          {accounts.length === 0 ? (
            <div className="rounded-md border border-dashed border-border bg-surface-sunken/40 p-2.5 text-center text-[11px] text-muted-foreground">
              Henüz hesap yok.
            </div>
          ) : (
            accounts.map((acc, idx) => {
              const tags = parseAccountStatusTags(acc.status);
              const isCli = Boolean(acc.active_cli || tags.includes("cli"));
              const isIde = Boolean(acc.active_ide || tags.includes("ide"));
              const authState = getAccountAuthState(acc);
              const isPending = authState === "pending_login";
              const isBlocked = authState === "blocked";
              const isPaidOff = authState === "paid_disabled";
              const isReauth = authState === "reauth_required";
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
              const isTopPick =
                (sortMode === "recommended" ||
                  sortMode === "smart_gemini" ||
                  sortMode === "smart_claude") &&
                idx === 0 &&
                eff.band === 1;
              const isSelected = selectedEmail === acc.email;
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

              return (
                <div
                  key={acc.email}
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
                    "group cursor-pointer rounded-lg border p-2 transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                    isSelected
                      ? "border-primary/60 bg-surface-elevated shadow-sm"
                      : "border-border/80 bg-surface-sunken/40 hover:border-border-strong hover:bg-surface-elevated/60",
                  )}
                >
                  <div className="flex items-start justify-between gap-1.5">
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
                          <Badge
                            variant="default"
                            className="h-4 px-1 text-[9px] uppercase"
                          >
                            CLI
                          </Badge>
                        ) : null}
                        {isIde ? (
                          <Badge
                            variant="secondary"
                            className="h-4 px-1 text-[9px] uppercase"
                          >
                            IDE
                          </Badge>
                        ) : null}
                        {isBlocked ? (
                          <Badge
                            variant="destructive"
                            title={acc.status_reason || eff.reason}
                            className="h-4 px-1 text-[9px] uppercase"
                          >
                            Bloke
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
                          <Badge
                            variant="warning"
                            className="h-4 px-1 text-[9px]"
                          >
                            Giriş Bekliyor
                          </Badge>
                        ) : null}
                        {isReauth ? (
                          <Badge
                            variant="destructive"
                            className="h-4 px-1 text-[9px]"
                          >
                            Tekrar Giriş
                          </Badge>
                        ) : null}
                        {!isPending && !isBlocked && !isPaidOff && !isReauth && isTopPick ? (
                          <Badge
                            variant="success"
                            title={eff.reason}
                            className="h-4 px-1 text-[9px]"
                          >
                            #1 Önerilen
                          </Badge>
                        ) : null}
                        {!isPending && !isBlocked && !isPaidOff && !isReauth && isExpired ? (
                          <Badge
                            variant="destructive"
                            className="h-4 px-1 text-[9px]"
                          >
                            Süre Doldu
                          </Badge>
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
                      {!isPending ? (
                        <div
                          title={timerTooltip}
                          className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[9.5px]"
                        >
                          <span className="text-muted-foreground">
                            5s:{" "}
                            <span className="font-mono text-foreground/90">
                              {h5ResetLabel || "Hazır"}
                            </span>
                          </span>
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
                            "mt-1 truncate text-[9.5px] font-medium",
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
                              : isCli
                                ? "default"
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
                              : `${acc.email} CLI geçişi yap`
                          }
                          className="h-6 w-6 shrink-0"
                        >
                          {isPending || isReauth ? (
                            <LogIn className="h-3 w-3" />
                          ) : (
                            <ArrowRightLeft className="h-3 w-3" />
                          )}
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent side="right">
                        {isPending || isReauth
                          ? `Google ile giriş yap (${acc.email})`
                          : isCli
                            ? "Aktif CLI hesabı (yeniden uygula)"
                            : `Tek tıkla CLI geç (${acc.email})`}
                      </TooltipContent>
                    </Tooltip>
                  </div>
                </div>
              );
            })
          )}
        </div>
      </div>

      {/* Bottom Compact Status & Antigravity Aç/Kapa */}
      <div className="mt-2.5 shrink-0 space-y-2 rounded-lg border border-border bg-surface-elevated/60 p-2.5">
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
