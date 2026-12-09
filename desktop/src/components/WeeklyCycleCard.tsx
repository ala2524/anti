import * as React from "react";
import { CalendarClock, ChevronDown, ChevronRight, Flame, Terminal } from "lucide-react";
import { RiskBadge } from "@/components/RiskBadge";
import {
  getAccountAuthState,
  getAccountResetBreakdown,
  getTierMeta,
  parseAccountStatusTags,
} from "@/components/shared";
import { Button } from "@/components/ui/button";
import type { ConfirmOptions, RunCommandOptions } from "@/components/shared";
import type { AccountSummary } from "@/lib/types";
import { cn } from "@/lib/utils";

interface WeeklyCycleCardProps {
  accounts: AccountSummary[];
  runningCommand: boolean;
  onFastSwitchCLI: (email: string) => void;
  onRunCommand: (opts: RunCommandOptions) => Promise<void>;
  onReloadAccounts: (live?: boolean) => void;
  onConfirm: (opts: ConfirmOptions) => void;
}

type WarmupGroupChoice = "gemini" | "claude" | "both";
type WarmupBatchChoice = "3" | "5" | "all";

function isCooldownOrReauth(acc: AccountSummary): boolean {
  if (getAccountAuthState(acc) !== "logged_in") {
    return true;
  }
  if (acc.cooldown_until) {
    const ms = Date.parse(acc.cooldown_until);
    if (!Number.isNaN(ms) && ms > Date.now()) {
      return true;
    }
  }
  const tags = parseAccountStatusTags(acc.status);
  return tags.includes("cooldown") || tags.includes("reauth");
}

export function WeeklyCycleCard({
  accounts,
  runningCommand,
  onFastSwitchCLI,
  onRunCommand,
  onReloadAccounts,
  onConfirm,
}: WeeklyCycleCardProps) {
  const [group, setGroup] = React.useState<WarmupGroupChoice>("gemini");
  const [batch, setBatch] = React.useState<WarmupBatchChoice>("3");
  const [showAutoWarmup, setShowAutoWarmup] = React.useState(false);
  const userPickedGroupRef = React.useRef(false);

  const stats = React.useMemo(() => {
    const healthy = accounts.filter((a) => !isCooldownOrReauth(a));
    const gemUnstarted = healthy.filter((a) => {
      const rb = getAccountResetBreakdown(a);
      return !rb.hasLiveUsage || !rb.geminiWeeklyIso;
    });
    const claudeUnstarted = healthy.filter((a) => {
      const rb = getAccountResetBreakdown(a);
      return !rb.hasLiveUsage || !rb.claudeWeeklyIso;
    });
    const bothUnstarted = healthy.filter((a) => {
      const rb = getAccountResetBreakdown(a);
      return !rb.hasLiveUsage || !rb.geminiWeeklyIso || !rb.claudeWeeklyIso;
    });
    const gemStartedCount = healthy.length - gemUnstarted.length;
    const claudeStartedCount = healthy.length - claudeUnstarted.length;
    const unstarted =
      group === "claude"
        ? claudeUnstarted
        : group === "both"
          ? bothUnstarted
          : gemUnstarted;

    return {
      healthy,
      gemUnstarted,
      claudeUnstarted,
      bothUnstarted,
      gemStartedCount,
      claudeStartedCount,
      unstarted,
    };
  }, [accounts, group]);

  React.useEffect(() => {
    if (userPickedGroupRef.current) {
      return;
    }
    if (stats.gemUnstarted.length === 0 && stats.claudeUnstarted.length > 0) {
      setGroup("claude");
    } else if (stats.gemUnstarted.length > 0 && group !== "gemini") {
      setGroup("gemini");
    }
  }, [group, stats.claudeUnstarted.length, stats.gemUnstarted.length]);

  if (
    stats.healthy.length === 0 ||
    (stats.gemUnstarted.length === 0 && stats.claudeUnstarted.length === 0)
  ) {
    return null;
  }

  const allTargetCount = Math.min(50, stats.unstarted.length);
  const requestedMax = batch === "all" ? Math.max(1, allTargetCount) : Number(batch);
  const targetCount = Math.min(requestedMax, stats.unstarted.length);
  const selectedTargets = stats.unstarted.slice(0, targetCount);
  const previewEmails =
    selectedTargets.length <= 5
      ? selectedTargets.map((a) => a.email).join(", ")
      : `${selectedTargets
          .slice(0, 4)
          .map((a) => a.email)
          .join(", ")} ve ${selectedTargets.length - 4} hesap daha`;

  const handleConfirmWarmup = () => {
    const waitMinutes = targetCount > 1 ? ` (yaklaşık ${targetCount - 1} dk bekleme)` : "";
    onConfirm({
      title: "Haftalık Kota Sayaçlarını Başlat (Kontrollü)",
      description: `Seçili '${group}' grubu için haftalık sayacı henüz başlamamış ${targetCount} sağlıklı hesaba (${previewEmails}) sırayla resmi agy CLI üzerinden tek hafif kontrol isteği gönderilecek. Hesaplar arası 60 sn zorunlu bekleme uygulanır, hata/429 gelirse anında durur; istediğiniz an Durdur ile iptal edebilirsiniz ve bitişte aktif CLI hesabınız otomatik geri yüklenir${waitMinutes}.`,
      commandPreview: `anti warmup --group ${group} --delay 60 --max ${targetCount} --yes`,
      confirmLabel: "Kontrollü Başlat",
      variant: "destructive",
      onConfirm: () =>
        onRunCommand({
          command: "warmup",
          flags: {
            group,
            delay: 60,
            max: targetCount,
            yes: true,
          },
          confirm: true,
          showOutputDrawer: true,
          onDone: () => {
            onReloadAccounts(true);
          },
        }),
    });
  };

  return (
    <div className="rounded-lg border border-border bg-surface px-3.5 py-2.5 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex min-w-0 flex-1 items-start gap-2">
          <CalendarClock className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
          <div className="min-w-0 space-y-0.5">
            <div className="flex flex-wrap items-center gap-1.5">
              <p className="font-semibold text-foreground">
                Haftalık Sayaç Takibi: Gemini {stats.gemStartedCount}/{stats.healthy.length} · Claude {stats.claudeStartedCount}/{stats.healthy.length}{" "}
                {stats.unstarted.length > 0 ? (
                  <span className="text-warning">
                    ({stats.unstarted.length} hesap {group} başlatılmadı)
                  </span>
                ) : (
                  <span className="text-success">({group} tamamı aktif)</span>
                )}
              </p>
              <RiskBadge command="warmup" compact />
            </div>
            <p className="text-[11px] leading-snug text-muted-foreground">
              7 günlük sıfırlama sayacı ilk istekten sonra başlar. Sıfır riskle tek tek{" "}
              <strong>CLI Geç</strong> yapabilir veya onaylı &amp; 60sn aralıklı kontrollü başlatıcıyı kullanabilirsiniz.
            </p>
          </div>
        </div>

        <div className="flex shrink-0 flex-wrap items-center gap-1.5">
          <select
            aria-label="Haftalık başlatma model grubu"
            value={group}
            onChange={(e) => {
              userPickedGroupRef.current = true;
              setGroup(e.target.value as WarmupGroupChoice);
            }}
            className="h-7 rounded border border-border bg-surface-sunken px-2 text-[11px] font-medium text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
          >
            <option value="gemini">Gemini</option>
            <option value="claude">Claude / GPT</option>
            <option value="both">İkisi (Gemini+Claude)</option>
          </select>

          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() => setShowAutoWarmup((prev) => !prev)}
            className="h-7 gap-1 border-warning/40 px-2.5 text-[11px] text-foreground hover:bg-warning/10"
          >
            {showAutoWarmup ? (
              <ChevronDown className="h-3 w-3 text-warning" />
            ) : (
              <ChevronRight className="h-3 w-3 text-warning" />
            )}
            <span>Kontrollü Otomatik Başlatıcı (Orta-Yüksek Risk)</span>
          </Button>
        </div>
      </div>

      <div className="mt-2 flex flex-wrap gap-1.5">
        {stats.unstarted.map((acc) => {
          const tMeta = getTierMeta(acc.tier);
          const rb = getAccountResetBreakdown(acc);
          return (
            <button
              key={acc.email}
              type="button"
              disabled={runningCommand}
              onClick={() => onFastSwitchCLI(acc.email)}
              title="Sıfır risk: CLI üzerinden bu hesaba geçip ilk isteği kendiniz atabilirsiniz"
              className={cn(
                "inline-flex items-center gap-1.5 rounded-md border border-border/80 bg-surface-sunken/70 px-2 py-1 text-[11px] transition-colors hover:border-primary/60 hover:bg-surface-elevated",
              )}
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
              <span className="inline-flex items-center gap-0.5 text-[10px] text-primary">
                <Terminal className="h-2.5 w-2.5" />
                {rb.hasLiveUsage ? "CLI Geç · Başlatılmadı" : "CLI Geç · Veri Yok"}
              </span>
            </button>
          );
        })}
      </div>

      {showAutoWarmup ? (
        <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2">
          <p className="min-w-0 flex-1 text-[11px] leading-snug text-muted-foreground">
            Resmi <code className="font-mono text-foreground">agy --print</code> ile her hesap için 1 hafif istek gönderir;{" "}
            <strong className="text-foreground">60sn zorunlu bekleme + 429&apos;da anında durma</strong> korumalıdır.
          </p>

          <div className="flex shrink-0 flex-wrap items-center gap-1.5">
            <select
              aria-label="Başlatılacak hesap sayısı"
              value={batch}
              onChange={(e) => setBatch(e.target.value as WarmupBatchChoice)}
              className="h-7 rounded border border-border bg-surface-sunken px-2 text-[11px] font-medium text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
            >
              <option value="3">Maks 3 hesap</option>
              <option value="5">Maks 5 hesap</option>
              <option value="all">Tümü ({allTargetCount} hesap)</option>
            </select>

            <Button
              size="sm"
              variant="outline"
              disabled={runningCommand || stats.unstarted.length === 0}
              onClick={handleConfirmWarmup}
              className="h-7 gap-1.5 border-destructive/40 px-2.5 text-[11px] text-foreground hover:bg-destructive/10"
            >
              <Flame className="h-3 w-3 text-destructive" />
              <span>
                {stats.unstarted.length > 0
                  ? batch === "all"
                    ? `Tümünü Başlat (${targetCount} · 60sn)`
                    : `Haftalık Sayaçları Başlat (60sn · Maks ${targetCount})`
                  : `${group} Tümü Başlatıldı`}
              </span>
            </Button>
          </div>
        </div>
      ) : null}
    </div>
  );
}
