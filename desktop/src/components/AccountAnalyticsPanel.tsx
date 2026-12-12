import * as React from "react";
import {
  Activity,
  AlertTriangle,
  Ban,
  CalendarClock,
  ChevronDown,
  ChevronUp,
  Clock,
  CreditCard,
  ExternalLink,
  Globe,
  Info,
  Layers,
  LogIn,
  Monitor,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Terminal,
  Trash2,
} from "lucide-react";
import { RiskBadge } from "@/components/RiskBadge";
import {
  ACCOUNT_TIERS,
  computeAccountEfficiency,
  formatRelativeReset,
  formatShortDate,
  getAccountAuthState,
  getAccountResetBreakdown,
  getTierMeta,
  isAccountFirstUseUnverified,
  parseAccountStatusTags,
  parseQuotaPercent,
} from "@/components/shared";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import type { AccountSummary, AccountTier, QuotaBucket } from "@/lib/types";
import { cn } from "@/lib/utils";

export interface AccountAnalyticsPanelProps {
  account: AccountSummary;
  isTopRecommended?: boolean;
  runningCommand: boolean;
  onSwitch: (email: string, target: "agy" | "ide" | "all") => void;
  onRefreshAccount: (email: string) => void;
  onProbeAccount: (email: string) => void;
  onToggleBlocked: (email: string, currentlyBlocked: boolean) => void;
  onShowInfo: (email: string) => void;
  onRemoveAccount: (email: string) => void;
  onSetTier: (email: string, tier: AccountTier) => Promise<void>;
  onQuickLoginEmail: (email: string) => void;
  onVerifyAccount: (account: AccountSummary) => void;
  onOpenGoogleService: (email: string, service: "one" | "gemini") => void;
}

function quotaTone(pct: number | null): {
  stroke: string;
  text: string;
  badgeVariant: "success" | "warning" | "destructive" | "outline";
} {
  if (pct === null) {
    return {
      stroke: "hsl(var(--muted-foreground) / 0.25)",
      text: "text-muted-foreground",
      badgeVariant: "outline",
    };
  }
  if (pct >= 60) {
    return {
      stroke: "hsl(var(--success))",
      text: "text-success",
      badgeVariant: "success",
    };
  }
  if (pct >= 25) {
    return {
      stroke: "hsl(var(--warning))",
      text: "text-warning",
      badgeVariant: "warning",
    };
  }
  return {
    stroke: "hsl(var(--destructive))",
    text: "text-destructive",
    badgeVariant: "destructive",
  };
}

function StatusTagBadge({ tag }: { tag: string }) {
  switch (tag) {
    case "cli":
      return (
        <Badge variant="default" className="h-5 px-1.5 text-[10px] uppercase">
          CLI Aktif
        </Badge>
      );
    case "ide":
      return (
        <Badge variant="secondary" className="h-5 px-1.5 text-[10px] uppercase">
          IDE Aktif
        </Badge>
      );
    case "active":
      return (
        <Badge variant="success" className="h-5 px-1.5 text-[10px]">
          Aktif
        </Badge>
      );
    case "pending":
      return (
        <Badge variant="warning" className="h-5 px-1.5 text-[10px]">
          Giriş Bekliyor
        </Badge>
      );
    case "verify":
      return (
        <Badge variant="warning" className="h-5 px-1.5 text-[10px]">
          Onay Gerekli
        </Badge>
      );
    case "blocked":
      return (
        <Badge variant="destructive" className="h-5 px-1.5 text-[10px] uppercase">
          Bloke
        </Badge>
      );
    case "paid-off":
      return (
        <Badge variant="warning" className="h-5 px-1.5 text-[10px]">
          Paid Kapandı
        </Badge>
      );
    case "reauth":
      return (
        <Badge variant="destructive" className="h-5 px-1.5 text-[10px]">
          Tekrar Giriş
        </Badge>
      );
    case "token-exp":
      return (
        <Badge
          variant="outline"
          title="1 saatlik Google erişim bileti beklemede; geçiş veya yenilemede refresh_token ile otomatik yenilenir"
          className="h-5 whitespace-nowrap px-1.5 text-[10px] text-muted-foreground"
        >
          Oto-Yenilenir
        </Badge>
      );
    case "cooldown":
      return (
        <Badge variant="warning" className="h-5 px-1.5 text-[10px]">
          Soğuma (429)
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

function DonutGauge({
  title,
  pct,
  resetLabel,
  resetTitle,
  icon,
}: {
  title: string;
  pct: number | null;
  resetLabel: string;
  resetTitle?: string;
  icon: React.ReactNode;
}) {
  const clamped = pct !== null ? Math.max(0, Math.min(100, pct)) : 0;
  const used = pct !== null ? Math.max(0, 100 - clamped) : null;
  const tone = quotaTone(pct);

  const radius = 44;
  const strokeWidth = 9;
  const circumference = 2 * Math.PI * radius;
  const dashOffset =
    pct !== null ? circumference * (1 - clamped / 100) : circumference;

  return (
    <div className="flex flex-col items-center rounded-lg border border-border/80 bg-surface-elevated/40 p-3 text-center">
      <div className="mb-1.5 flex items-center gap-1.5 text-[11px] font-semibold text-foreground">
        {icon}
        <span>{title}</span>
      </div>

      <div className="relative flex h-28 w-28 items-center justify-center">
        <svg
          viewBox="0 0 112 112"
          className="h-full w-full"
          role="img"
          aria-label={`${title}: ${pct !== null ? `Kalan %${clamped}` : "Veri yok"}`}
        >
          <circle
            cx="56"
            cy="56"
            r={radius}
            fill="none"
            stroke="hsl(var(--surface-sunken))"
            strokeWidth={strokeWidth}
          />
          <circle
            cx="56"
            cy="56"
            r={radius}
            fill="none"
            stroke="hsl(var(--border))"
            strokeWidth={1}
            opacity={0.55}
          />
          {pct !== null && used !== null && used > 0 ? (
            <circle
              cx="56"
              cy="56"
              r={radius}
              fill="none"
              stroke="hsl(var(--destructive) / 0.22)"
              strokeWidth={strokeWidth}
              strokeDasharray={circumference}
              strokeDashoffset={0}
              transform="rotate(-90 56 56)"
            />
          ) : null}
          <circle
            cx="56"
            cy="56"
            r={radius}
            fill="none"
            stroke={tone.stroke}
            strokeWidth={strokeWidth}
            strokeLinecap="round"
            strokeDasharray={circumference}
            strokeDashoffset={dashOffset}
            transform="rotate(-90 56 56)"
            className="transition-all duration-500 ease-out"
          />
        </svg>

        <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
          <span
            className={cn(
              "font-mono text-xl font-bold tracking-tight",
              tone.text,
            )}
          >
            {pct !== null ? `%${clamped}` : "—"}
          </span>
          <span className="text-[10px] font-medium text-muted-foreground">
            {used !== null ? `Kullanılan: %${used}` : "Veri yok"}
          </span>
        </div>
      </div>

      <div
        title={resetTitle}
        className="mt-1.5 inline-flex items-center gap-1 rounded-md border border-border/70 bg-surface px-2 py-0.5 text-[10.5px] font-medium text-foreground"
      >
        <span className="text-muted-foreground">Sıfırlama:</span>
        <span className="font-mono">{resetLabel}</span>
      </div>
    </div>
  );
}

function SvgHorizontalQuotaBar({
  label,
  pct,
  resetTime,
  emptyHint,
}: {
  label: string;
  pct: number | null;
  resetTime?: string;
  emptyHint?: string;
}) {
  const clamped = pct !== null ? Math.max(0, Math.min(100, pct)) : null;
  const used = clamped !== null ? Math.max(0, 100 - clamped) : null;
  const tone = quotaTone(clamped);
  const rel = formatRelativeReset(resetTime);

  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between gap-2 text-[11px]">
        <span className="font-medium text-foreground">{label}</span>
        {clamped !== null && used !== null ? (
          <span className="font-mono text-[10.5px]">
            <span className={cn("font-semibold", tone.text)}>%{clamped}</span>
            <span className="text-muted-foreground"> / %{used} kul.</span>
          </span>
        ) : (
          <span className="font-mono text-[10.5px] text-muted-foreground">
            —
          </span>
        )}
      </div>

      <svg
        viewBox="0 0 300 10"
        preserveAspectRatio="none"
        className="h-2.5 w-full overflow-hidden rounded-full border border-border/50"
        role="img"
        aria-label={`${label} ${clamped !== null ? `%${clamped} kalan` : "veri yok"}`}
      >
        <rect
          x="0"
          y="0"
          width="300"
          height="10"
          fill="hsl(var(--surface-sunken))"
        />
        {clamped !== null && used !== null && used > 0 ? (
          <rect
            x={clamped * 3}
            y="0"
            width={used * 3}
            height="10"
            fill="hsl(var(--destructive) / 0.22)"
          />
        ) : null}
        {clamped !== null && clamped > 0 ? (
          <rect
            x="0"
            y="0"
            width={clamped * 3}
            height="10"
            rx="4"
            fill={tone.stroke}
          />
        ) : null}
      </svg>

      <div className="flex items-center justify-between gap-2 text-[10px] text-muted-foreground">
        <span>
          {resetTime
            ? `Sıfırlama: ${formatShortDate(resetTime)}${rel ? ` (${rel})` : ""}`
            : emptyHint ?? (clamped === 100 ? "Tam dolu" : "Canlı veri yok")}
        </span>
      </div>
    </div>
  );
}

function formatGroupTitle(name: string): string {
  const low = name.toLowerCase();
  if (low.includes("gemini")) {
    return "Gemini Modelleri";
  }
  if (low.includes("claude") || low.includes("gpt")) {
    return "Claude & GPT Modelleri";
  }
  return name;
}

function formatBucketLabel(bucket: QuotaBucket): string {
  if (bucket.window === "5h") {
    return "5 Saatlik Limit";
  }
  if (bucket.window === "weekly") {
    return "Haftalık Limit";
  }
  return bucket.name;
}

export function AccountAnalyticsPanel({
  account,
  isTopRecommended = false,
  runningCommand,
  onSwitch,
  onRefreshAccount,
  onProbeAccount,
  onToggleBlocked,
  onShowInfo,
  onRemoveAccount,
  onSetTier,
  onQuickLoginEmail,
  onVerifyAccount,
  onOpenGoogleService,
}: AccountAnalyticsPanelProps) {
  const [modelsExpanded, setModelsExpanded] = React.useState(false);

  const tags = parseAccountStatusTags(account.status);
  const authState = getAccountAuthState(account);
  const isPending = authState === "pending_login";
  const isValidation = authState === "validation_required";
  const isBlocked = authState === "blocked";
  const isPaidOff = authState === "paid_disabled";
  const isReauth = authState === "reauth_required";
  const isFirstUse = isAccountFirstUseUnverified(account);
  const isCliActive = Boolean(account.active_cli || tags.includes("cli"));
  const isIdeActive = Boolean(account.active_ide || tags.includes("ide"));
  const isExpired = Boolean(
    !isPending && (account.token_expired || tags.includes("token-exp")),
  );
  const cooldownRel = formatRelativeReset(account.cooldown_until);
  const inCooldown = Boolean(
    account.cooldown_until && cooldownRel && cooldownRel !== "Süresi doldu",
  );

  const eff = computeAccountEfficiency(account, "all");
  const resets = getAccountResetBreakdown(account);
  const tierMeta = getTierMeta(account.tier);
  const usageGroups = account.usage_groups ?? [];
  const models = account.models ?? [];

  const h5Pct = eff.fiveHourPct;
  const wkPct = eff.weeklyPct;

  const h5RelRaw = formatRelativeReset(resets.fiveHourIso);
  const h5ResetLabel =
    h5RelRaw && h5RelRaw !== "Süresi doldu"
      ? h5RelRaw
      : h5Pct !== null
        ? "Hazır"
        : "Veri yok";

  const wkRelRaw = formatRelativeReset(resets.weeklyIso);
  const wkResetLabel =
    wkRelRaw && wkRelRaw !== "Süresi doldu"
      ? wkRelRaw
      : resets.hasLiveUsage || typeof wkPct === "number"
        ? "Başlatılmadı"
        : "Veri yok";

  const healthLabel = isValidation
    ? "Onay Gerekli"
    : isBlocked
      ? "Bloke"
      : isPaidOff
        ? "Paid Kapandı"
        : isReauth
          ? "Tekrar Giriş"
          : isPending
            ? "Giriş Bekliyor"
            : inCooldown
              ? `Soğuma (${cooldownRel})`
              : isExpired
                ? "Sağlıklı (Oto-Yenilenir)"
                : "Sağlıklı";

  const healthClass =
    isBlocked || isReauth
      ? "text-destructive"
      : isValidation || isPaidOff || isPending || inCooldown
        ? "text-warning"
        : "text-success";

  // Exclude tags already represented by header badges or eff.shortBadge to avoid duplicates.
  const duplicateEffTags = new Set([
    "cli",
    "ide",
    ...(isPending ? ["pending"] : []),
    ...(isValidation ? ["verify"] : []),
    ...(isBlocked ? ["blocked"] : []),
    ...(isPaidOff ? ["paid-off"] : []),
    ...(isReauth ? ["reauth"] : []),
    ...(inCooldown ? ["cooldown"] : []),
  ]);
  const statusTags = tags.filter((t) => !duplicateEffTags.has(t));

  return (
    <Card className="border-primary/35 bg-surface shadow-sm">
      {/* Header */}
      <CardHeader className="border-b border-border/60 pb-3.5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1 space-y-2">
            <div className="flex flex-wrap items-center gap-2">
              <Sparkles className="h-4 w-4 shrink-0 text-primary" />
              <span className="selectable truncate font-mono text-sm font-semibold text-foreground">
                {account.email}
              </span>

              {isCliActive ? (
                <Badge
                  variant="default"
                  className="h-5 px-1.5 text-[10px] font-semibold uppercase"
                >
                  CLI Aktif
                </Badge>
              ) : null}
              {isIdeActive ? (
                <Badge
                  variant="secondary"
                  className="h-5 px-1.5 text-[10px] font-semibold uppercase"
                >
                  IDE Aktif
                </Badge>
              ) : null}

              {tierMeta ? (
                <span
                  className={cn(
                    "inline-flex h-5 items-center rounded border px-1.5 text-[10px] font-semibold uppercase tracking-wide",
                    tierMeta.pillClass,
                  )}
                >
                  {tierMeta.label}
                </span>
              ) : null}

              <select
                aria-label="Hesap planı"
                value={account.tier ?? ""}
                onChange={(e) =>
                  void onSetTier(account.email, e.target.value as AccountTier)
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

              <span className="inline-flex shrink-0 items-center gap-1">
                <Tooltip>
                  <TooltipTrigger asChild>
                    <button
                      type="button"
                      onClick={() => onOpenGoogleService(account.email, "one")}
                      className="inline-flex h-5 items-center gap-1 rounded border border-border bg-surface-sunken px-1.5 text-[10px] font-medium text-muted-foreground transition-colors hover:border-primary/50 hover:text-foreground"
                    >
                      <ExternalLink className="h-2.5 w-2.5" />
                      <span>Google One</span>
                    </button>
                  </TooltipTrigger>
                  <TooltipContent>
                    {account.email} için one.google.com adresini aç (?authuser) — tarayıcıda oturum açıksa doğrudan hesap detayını gösterir
                  </TooltipContent>
                </Tooltip>

                <Tooltip>
                  <TooltipTrigger asChild>
                    <button
                      type="button"
                      onClick={() => onOpenGoogleService(account.email, "gemini")}
                      className="inline-flex h-5 items-center gap-1 rounded border border-border bg-surface-sunken px-1.5 text-[10px] font-medium text-muted-foreground transition-colors hover:border-primary/50 hover:text-foreground"
                    >
                      <ExternalLink className="h-2.5 w-2.5" />
                      <span>Gemini</span>
                    </button>
                  </TooltipTrigger>
                  <TooltipContent>
                    {account.email} için gemini.google.com adresini aç (?authuser) — tarayıcıda oturum açıksa doğrudan o hesapla açılır
                  </TooltipContent>
                </Tooltip>
              </span>
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              <Badge
                variant={
                  eff.tone === "success"
                    ? "success"
                    : eff.tone === "warning"
                      ? "warning"
                      : eff.tone === "destructive"
                        ? "destructive"
                        : "outline"
                }
                title={eff.reason}
                className="h-5 px-1.5 font-mono text-[10px]"
              >
                Skor: {eff.score}
              </Badge>

              {isTopRecommended && eff.band === 1 ? (
                <Badge variant="success" className="h-5 px-1.5 text-[10px]">
                  #1 Önerilen
                </Badge>
              ) : (
                <Badge
                  variant={
                    eff.tone === "success"
                      ? "outline"
                      : eff.tone === "warning"
                        ? "warning"
                        : eff.tone === "destructive"
                          ? "destructive"
                          : "outline"
                  }
                  className="h-5 px-1.5 text-[10px]"
                >
                  {eff.shortBadge}
                </Badge>
              )}

              {statusTags.map((tag) => (
                <StatusTagBadge key={tag} tag={tag} />
              ))}

              {isFirstUse ? (
                <Badge
                  variant="warning"
                  title="Bu hesap bu cihazda Antigravity ile henüz canlı doğrulanmadı — ilk geçişte doğrulama istenebilir"
                  className="h-5 px-1.5 text-[10px]"
                >
                  İlk Doğrulama Gerekli
                </Badge>
              ) : null}

              {!isCliActive && !isIdeActive && statusTags.length === 0 && !isFirstUse ? (
                <Badge
                  variant="outline"
                  className="h-5 px-1.5 text-[10px] text-muted-foreground"
                >
                  Pasif
                </Badge>
              ) : null}
            </div>
          </div>

          {/* Primary Action Buttons */}
          <div className="flex flex-wrap items-center gap-1.5">
            <RiskBadge command="switch" target="agy" compact />

            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant={isCliActive ? "secondary" : "default"}
                  size="sm"
                  disabled={runningCommand || isPending}
                  onClick={() => onSwitch(account.email, "agy")}
                  className="h-8 gap-1.5 px-2.5 text-xs"
                >
                  <Terminal className="h-3.5 w-3.5" />
                  <span>CLI Geç</span>
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                [Düşük Risk] anti switch {account.email} --target cli --no-sync (IDE&apos;yi kapatmaz)
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant={isIdeActive ? "secondary" : "outline"}
                  size="sm"
                  disabled={runningCommand || isPending}
                  onClick={() => onSwitch(account.email, "ide")}
                  className="h-8 gap-1.5 px-2.5 text-xs"
                >
                  <Monitor className="h-3.5 w-3.5" />
                  <span>IDE Geç</span>
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                [Orta Risk] anti switch {account.email} --target ide (Antigravity IDE&apos;yi günceller)
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={runningCommand || isPending}
                  onClick={() => onSwitch(account.email, "all")}
                  className="h-8 gap-1.5 px-2 text-xs"
                >
                  <Layers className="h-3.5 w-3.5" />
                  <span className="hidden sm:inline">Hepsi</span>
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                [Orta Risk] CLI ve IDE birlikte değiştir (anti switch --target all)
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={runningCommand || isPending}
                  onClick={() => onRefreshAccount(account.email)}
                  className="h-8 gap-1 px-2 text-xs"
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                  <span className="hidden md:inline">Yenile</span>
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                Seçili hesabın kotasını ve token durumunu yenile (anti refresh)
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={runningCommand || isPending}
                  onClick={() => onProbeAccount(account.email)}
                  className="h-8 gap-1 px-2 text-xs"
                >
                  <Activity className="h-3.5 w-3.5 text-warning" />
                  <span className="hidden md:inline">Askı Testi</span>
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                Seçili hesaba tek seferlik hafif prompt göndererek askıya alınma (403 / erişim durdurma) durumunu canlı test et (anti probe)
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant={isBlocked ? "secondary" : "outline"}
                  size="sm"
                  disabled={runningCommand}
                  onClick={() => onToggleBlocked(account.email, isBlocked)}
                  className={cn(
                    "h-8 gap-1 px-2 text-xs",
                    isBlocked
                      ? "text-success hover:text-success"
                      : "text-destructive hover:bg-destructive/10 hover:text-destructive",
                  )}
                >
                  {isBlocked ? (
                    <ShieldCheck className="h-3.5 w-3.5" />
                  ) : (
                    <Ban className="h-3.5 w-3.5" />
                  )}
                  <span className="hidden md:inline">
                    {isBlocked ? "Bloku Kaldır" : "Askıda İşaretle"}
                  </span>
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                {isBlocked
                  ? "Hesap üzerindeki Askıda / Bloke işaretini kaldır (anti unblock)"
                  : "Antigravity tarafından durdurulan hesabı Askıda / Bloke olarak işaretle ve en alta al (anti block)"}
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={runningCommand}
                  onClick={() => onShowInfo(account.email)}
                  className="h-8 gap-1 px-2 text-xs"
                >
                  <Info className="h-3.5 w-3.5" />
                  <span className="hidden md:inline">Info</span>
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                CLI hesap detay çıktısını görüntüle (anti info)
              </TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={runningCommand}
                  onClick={() => onRemoveAccount(account.email)}
                  className="h-8 gap-1 px-2 text-xs text-destructive hover:bg-destructive/10 hover:text-destructive"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  <span className="hidden md:inline">Sil</span>
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                Hesabı yerel kasadan sil (anti remove --yes)
              </TooltipContent>
            </Tooltip>
          </div>
        </div>
      </CardHeader>

      <CardContent className="space-y-4 pt-4">
        {/* Priority Inline Status Alerts */}
        {isBlocked ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-destructive/50 bg-destructive/10 px-3.5 py-2.5 text-xs">
            <div className="flex min-w-0 flex-1 items-start gap-2.5">
              <Ban className="mt-0.5 h-4 w-4 shrink-0 text-destructive" />
              <div className="min-w-0 space-y-0.5">
                <p className="font-semibold text-destructive">
                  Hesap Askıda / Erişim Durduruldu
                </p>
                <p className="text-[11px] leading-relaxed text-muted-foreground">
                  {account.status_reason ||
                    "Bu hesap Antigravity tarafından askıya alınmış / bloke edilmiş olarak işaretlendi ve sıralamada en alta alındı."}
                </p>
              </div>
            </div>
            <Button
              size="sm"
              variant="outline"
              disabled={runningCommand}
              onClick={() => onToggleBlocked(account.email, true)}
              className="h-7 shrink-0 gap-1.5 border-destructive/40 text-xs hover:bg-destructive/15"
            >
              <ShieldCheck className="h-3.5 w-3.5" />
              <span>Bloku Kaldır</span>
            </Button>
          </div>
        ) : null}

        {isFirstUse ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-warning/45 bg-warning/10 px-3.5 py-2.5 text-xs">
            <div className="flex min-w-0 flex-1 items-start gap-2.5">
              <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0 text-warning" />
              <div className="min-w-0 space-y-0.5">
                <p className="font-semibold text-warning">
                  İlk Kullanım: Bu hesap bu cihazda Antigravity ile henüz doğrulanmadı
                </p>
                <p className="text-[11px] leading-relaxed text-muted-foreground">
                  <code className="font-mono text-foreground">{account.email}</code> için Google OAuth kaydı tamamlandı ancak Antigravity üzerinden henüz canlı oturum/kota verisi alınmadı. İlk geçişte Antigravity açılıp hesap/cihaz onayı isteyebilir; onayı tamamladıktan sonra <strong>Yenile</strong> butonuna basın.
                </p>
              </div>
            </div>
            <Button
              size="sm"
              variant="outline"
              disabled={runningCommand}
              onClick={() => onRefreshAccount(account.email)}
              className="h-7 shrink-0 gap-1 px-2.5 text-[11px]"
            >
              <RefreshCw className="h-3 w-3" />
              <span>Doğrulamayı Kontrol Et</span>
            </Button>
          </div>
        ) : null}

        {isValidation ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-warning/55 bg-warning/10 px-3.5 py-3 text-xs">
            <div className="flex min-w-0 flex-1 items-start gap-2.5">
              <Globe className="mt-0.5 h-4 w-4 shrink-0 text-warning" />
              <div className="min-w-0 space-y-1">
                <p className="font-semibold text-warning">
                  Bu hesap için ilk kullanım / Google tarayıcı doğrulaması gerekiyor
                </p>
                {account.status_reason ? (
                  <p className="selectable font-mono text-[11px] text-foreground/90">
                    {account.status_reason}
                  </p>
                ) : null}
                <p className="text-[10.5px] leading-relaxed text-muted-foreground">
                  Doğrulama adresi tarayıcıda{" "}
                  <code className="font-mono text-foreground">{account.email}</code>{" "}
                  hesabını hedefleyecek şekilde (<code className="font-mono">AccountChooser</code>) açılır. Onayı tamamladıktan sonra{" "}
                  <strong>Kontrol Et</strong>&apos;e basın.
                </p>
              </div>
            </div>
            <div className="flex shrink-0 flex-wrap items-center gap-1.5">
              <Button
                size="sm"
                disabled={runningCommand}
                onClick={() => onVerifyAccount(account)}
                className="h-7 gap-1.5 px-2.5 text-[11px]"
              >
                <Globe className="h-3.5 w-3.5" />
                <span>Tarayıcıda Doğrula</span>
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={runningCommand}
                onClick={() => onRefreshAccount(account.email)}
                className="h-7 gap-1 px-2.5 text-[11px]"
              >
                <RefreshCw className="h-3 w-3" />
                <span>Tamamladım — Kontrol Et</span>
              </Button>
            </div>
          </div>
        ) : null}

        {isBlocked || isPaidOff ? (
          <div
            className={cn(
              "flex flex-wrap items-center justify-between gap-3 rounded-lg border px-3.5 py-2.5 text-xs",
              isBlocked
                ? "border-destructive/45 bg-destructive/10"
                : "border-warning/45 bg-warning/10",
            )}
          >
            <div className="flex min-w-0 flex-1 items-start gap-2">
              {isBlocked ? (
                <Ban className="mt-0.5 h-4 w-4 shrink-0 text-destructive" />
              ) : (
                <CreditCard className="mt-0.5 h-4 w-4 shrink-0 text-warning" />
              )}
              <div className="min-w-0 space-y-0.5">
                <p
                  className={cn(
                    "font-semibold",
                    isBlocked ? "text-destructive" : "text-warning",
                  )}
                >
                  {isBlocked
                    ? "Bu hesap Antigravity tarafından bloke veya kısıtlanmış görünüyor"
                    : "Bu hesabın ücretli (Paid / Pro / Student) özellikleri kapanmış görünüyor"}
                </p>
                {account.status_reason ? (
                  <p className="selectable font-mono text-[11px] text-foreground/90">
                    {account.status_reason}
                  </p>
                ) : null}
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              {isPaidOff && account.tier !== "free" ? (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={runningCommand}
                  onClick={() => void onSetTier(account.email, "free")}
                  className="h-7 px-2.5 text-[11px]"
                >
                  Planı Free Yap
                </Button>
              ) : null}
              <Button
                size="sm"
                variant="outline"
                disabled={runningCommand}
                onClick={() => onRefreshAccount(account.email)}
                className="h-7 gap-1 px-2.5 text-[11px]"
              >
                <RefreshCw className="h-3 w-3" />
                <span>Kontrol Et</span>
              </Button>
            </div>
          </div>
        ) : null}

        {isReauth ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-destructive/45 bg-destructive/10 px-3.5 py-2.5 text-xs">
            <div className="flex min-w-0 flex-1 items-start gap-2">
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-destructive" />
              <div className="min-w-0 space-y-0.5">
                <p className="font-semibold text-destructive">
                  Bu hesabın OAuth yenileme tokenı geçersiz veya iptal edilmiş
                </p>
                {account.status_reason ? (
                  <p className="selectable font-mono text-[11px] text-destructive/90">
                    {account.status_reason}
                  </p>
                ) : null}
              </div>
            </div>
            <Button
              size="sm"
              disabled={runningCommand}
              onClick={() => onQuickLoginEmail(account.email)}
              className="h-7 gap-1.5 px-2.5 text-[11px]"
            >
              <LogIn className="h-3.5 w-3.5" />
              <span>Google ile Giriş Yap</span>
            </Button>
          </div>
        ) : null}

        {isPending ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed border-warning/50 bg-warning/10 px-4 py-3.5 text-xs">
            <div className="max-w-xl space-y-1">
              <p className="font-semibold text-foreground">
                Bu hesap havuzda tanımlı — henüz Google OAuth girişi yapılmadı
              </p>
              <p className="text-[11px] leading-relaxed text-muted-foreground">
                Tarayıcıda{" "}
                <code className="font-mono text-foreground">{account.email}</code>{" "}
                hesabıyla tek seferlik giriş yaptığınızda şifreli token kaydedilir ve canlı kota grafikleri görünür.
              </p>
            </div>
            <Button
              size="sm"
              disabled={runningCommand}
              onClick={() => onQuickLoginEmail(account.email)}
              className="gap-1.5"
            >
              <LogIn className="h-3.5 w-3.5" />
              <span>Google ile Giriş Yap</span>
            </Button>
          </div>
        ) : null}

        {/* Visual Charts Grid (2 columns on xl, 1 on narrower) */}
        {!isPending ? (
          <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
            {/* Left Card: 5h & Weekly Circular Donut Gauges */}
            <div className="flex flex-col justify-between rounded-lg border border-border bg-surface-sunken/35 p-3.5">
              <div className="mb-3 flex items-center justify-between gap-2">
                <div>
                  <h3 className="text-xs font-semibold text-foreground">
                    5 Saatlik &amp; Haftalık Kota Halkaları
                  </h3>
                  <p className="text-[11px] text-muted-foreground">
                    Kalan kapasite ve aktif pencere sıfırlama sayaçları
                  </p>
                </div>
                {eff.usableNow !== null ? (
                  <Badge
                    variant={quotaTone(eff.usableNow).badgeVariant}
                    className="h-5 px-1.5 font-mono text-[10px]"
                  >
                    Darboğaz: %{eff.usableNow}
                  </Badge>
                ) : null}
              </div>

              <div className="grid grid-cols-2 gap-3">
                <DonutGauge
                  title="5 Saatlik Kota"
                  pct={h5Pct}
                  resetLabel={h5ResetLabel}
                  resetTitle={
                    resets.fiveHourIso
                      ? `5 Saatlik sıfırlama: ${formatShortDate(resets.fiveHourIso)}`
                      : undefined
                  }
                  icon={<Clock className="h-3.5 w-3.5 text-muted-foreground" />}
                />
                <DonutGauge
                  title="Haftalık Kota"
                  pct={wkPct}
                  resetLabel={wkResetLabel}
                  resetTitle={
                    resets.weeklyIso
                      ? `Haftalık sıfırlama: ${formatShortDate(resets.weeklyIso)}`
                      : undefined
                  }
                  icon={
                    <CalendarClock className="h-3.5 w-3.5 text-muted-foreground" />
                  }
                />
              </div>
            </div>

            {/* Right Card: Model Group & Bottleneck Graph */}
            <div className="flex flex-col justify-between rounded-lg border border-border bg-surface-sunken/35 p-3.5">
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                <div>
                  <h3 className="text-xs font-semibold text-foreground">
                    Model Grubu &amp; Darboğaz Grafiği
                  </h3>
                  <p className="text-[11px] text-muted-foreground">
                    {usageGroups.length > 0
                      ? "Canlı 5s ve haftalık grup kırılımı"
                      : "Önbellek model kotası (canlı grup verisi henüz çekilmedi)"}
                  </p>
                </div>

                <div className="inline-flex items-center gap-1.5 rounded-md border border-border bg-surface px-2 py-0.5 text-[11px]">
                  <span className="text-muted-foreground">
                    Anlık Kullanılabilir:
                  </span>
                  <span
                    className={cn(
                      "font-mono font-bold",
                      quotaTone(eff.usableNow).text,
                    )}
                  >
                    {eff.usableNow !== null ? `%${eff.usableNow}` : "—"}
                  </span>
                </div>
              </div>

              {usageGroups.length > 0 ? (
                <div className="space-y-3">
                  {usageGroups.map((group) => (
                    <div
                      key={group.name}
                      className="space-y-2 rounded-md border border-border/70 bg-surface/80 p-2.5"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="shrink-0 whitespace-nowrap text-[11.5px] font-semibold text-foreground">
                          {formatGroupTitle(group.name)}
                        </span>
                        {group.description ? (
                          <span className="truncate text-[10px] text-muted-foreground">
                            {group.description}
                          </span>
                        ) : null}
                      </div>

                      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                        {group.buckets.map((bucket) => (
                          <SvgHorizontalQuotaBar
                            key={bucket.id || bucket.name}
                            label={formatBucketLabel(bucket)}
                            pct={bucket.remaining_pct}
                            resetTime={bucket.reset_time}
                            emptyHint={
                              bucket.window === "weekly" &&
                              bucket.remaining_pct === 100
                                ? "Başlatılmadı (tam dolu)"
                                : undefined
                            }
                          />
                        ))}
                      </div>
                    </div>
                  ))}
                  {eff.groupHint ? (
                    <p className="rounded border border-primary/25 bg-primary/5 px-2.5 py-1 text-[11px] font-medium text-primary">
                      {eff.groupHint}
                    </p>
                  ) : null}
                </div>
              ) : (
                <div className="flex flex-1 flex-col justify-between space-y-3">
                  <div className="space-y-2.5 rounded-md border border-border/70 bg-surface/80 p-3">
                    <SvgHorizontalQuotaBar
                      label="Gemini Pro"
                      pct={
                        typeof account.gem_pro_pct === "number"
                          ? account.gem_pro_pct
                          : parseQuotaPercent(account.gem_pro)
                      }
                    />
                    <SvgHorizontalQuotaBar
                      label="Gemini Flash"
                      pct={
                        typeof account.gem_flash_pct === "number"
                          ? account.gem_flash_pct
                          : parseQuotaPercent(account.gem_flash)
                      }
                    />
                    <SvgHorizontalQuotaBar
                      label="Claude"
                      pct={
                        typeof account.claude_pct === "number"
                          ? account.claude_pct
                          : parseQuotaPercent(account.claude)
                      }
                    />
                  </div>

                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-dashed border-border bg-surface/60 px-3 py-2">
                    <span className="text-[11px] text-muted-foreground">
                      Canlı 5s/haftalık kırılım için CLI oturumunu aktifleştirin.
                    </span>
                    <Button
                      size="sm"
                      disabled={runningCommand}
                      onClick={() => onSwitch(account.email, "agy")}
                      className="h-7 gap-1.5 px-2.5 text-[11px]"
                    >
                      <Terminal className="h-3 w-3" />
                      <span>CLI Geç ve Kullanımı Gör</span>
                    </Button>
                  </div>
                </div>
              )}
            </div>
          </div>
        ) : null}

        {/* 4 Compact Stat Tiles */}
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-4">
          <div className="rounded-lg border border-border/80 bg-surface-sunken/35 p-2.5">
            <div className="flex items-center justify-between gap-1.5 text-[11px] font-medium text-muted-foreground">
              <span>Anlık Kullanılabilir</span>
              <Sparkles className="h-3 w-3 text-primary" />
            </div>
            <p
              className={cn(
                "mt-1 font-mono text-base font-bold",
                quotaTone(eff.usableNow).text,
              )}
            >
              {eff.usableNow !== null ? `%${eff.usableNow}` : "—"}
            </p>
            <p
              title={eff.reason}
              className="mt-0.5 truncate text-[10.5px] text-muted-foreground"
            >
              {eff.reason}
            </p>
          </div>

          <div className="rounded-lg border border-border/80 bg-surface-sunken/35 p-2.5">
            <div className="flex items-center justify-between gap-1.5 text-[11px] font-medium text-muted-foreground">
              <span>5 Saatlik Sıfırlama</span>
              <Clock className="h-3 w-3 text-muted-foreground" />
            </div>
            <p className="mt-1 font-mono text-base font-bold text-foreground">
              {h5ResetLabel}
            </p>
            <p className="mt-0.5 truncate text-[10.5px] text-muted-foreground">
              {resets.fiveHourIso
                ? formatShortDate(resets.fiveHourIso)
                : "Aktif pencere yok"}
            </p>
          </div>

          <div className="rounded-lg border border-border/80 bg-surface-sunken/35 p-2.5">
            <div className="flex items-center justify-between gap-1.5 text-[11px] font-medium text-muted-foreground">
              <span>Haftalık Sıfırlama</span>
              <CalendarClock className="h-3 w-3 text-muted-foreground" />
            </div>
            <p className="mt-1 font-mono text-base font-bold text-foreground">
              {wkResetLabel}
            </p>
            <p className="mt-0.5 truncate text-[10.5px] text-muted-foreground">
              {resets.weeklyIso
                ? formatShortDate(resets.weeklyIso)
                : "İlk istek ile başlar"}
            </p>
          </div>

          <div className="rounded-lg border border-border/80 bg-surface-sunken/35 p-2.5">
            <div className="flex items-center justify-between gap-1.5 text-[11px] font-medium text-muted-foreground">
              <span>Oturum &amp; Token Sağlığı</span>
              <ShieldCheck className="h-3 w-3 text-muted-foreground" />
            </div>
            <p className={cn("mt-1 text-sm font-bold", healthClass)}>
              {healthLabel}
            </p>
            <p className="mt-0.5 truncate font-mono text-[10.5px] text-muted-foreground">
              {isExpired
                ? "Geçiş/yenilemede oto-yenilenir (refresh_token aktif)"
                : account.token_expiry
                  ? `Token: ${formatShortDate(account.token_expiry)}`
                  : account.quota_updated_at
                    ? `Kota: ${formatShortDate(account.quota_updated_at)}`
                    : "Tarih bilgisi yok"}
            </p>
          </div>
        </div>

        {/* Collapsible Model-level Detail */}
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
              <div className="mt-2 grid max-h-64 grid-cols-1 gap-2 overflow-y-auto rounded-md border border-border/80 bg-surface-sunken/40 p-3 md:grid-cols-2">
                {models.map((m) => {
                  const tone = quotaTone(m.remaining_pct);
                  return (
                    <div
                      key={`${m.provider}-${m.name}`}
                      className="space-y-1.5 rounded border border-border/60 bg-surface/80 p-2 text-[11px]"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span
                          className="truncate font-mono text-foreground"
                          title={m.name}
                        >
                          {m.name}
                        </span>
                        <span className="shrink-0 font-mono">
                          <span className={cn("font-semibold", tone.text)}>
                            %{m.remaining_pct}
                          </span>
                          <span className="text-muted-foreground">
                            {" / "}%{m.used_pct}
                          </span>
                        </span>
                      </div>
                      <svg
                        viewBox="0 0 200 6"
                        preserveAspectRatio="none"
                        className="h-1.5 w-full overflow-hidden rounded-full"
                      >
                        <rect
                          x="0"
                          y="0"
                          width="200"
                          height="6"
                          fill="hsl(var(--surface-sunken))"
                        />
                        {m.used_pct > 0 ? (
                          <rect
                            x={m.remaining_pct * 2}
                            y="0"
                            width={m.used_pct * 2}
                            height="6"
                            fill="hsl(var(--destructive) / 0.25)"
                          />
                        ) : null}
                        {m.remaining_pct > 0 ? (
                          <rect
                            x="0"
                            y="0"
                            width={m.remaining_pct * 2}
                            height="6"
                            fill={tone.stroke}
                          />
                        ) : null}
                      </svg>
                      {m.reset_time ? (
                        <p className="text-[10px] text-muted-foreground">
                          Sıfırlama: {formatShortDate(m.reset_time)}
                        </p>
                      ) : null}
                    </div>
                  );
                })}
              </div>
            ) : null}
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}
