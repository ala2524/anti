import * as React from "react";
import {
  ArrowRightLeft,
  ChevronDown,
  ChevronUp,
  Info,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Zap,
} from "lucide-react";
import { RiskBadge } from "@/components/RiskBadge";
import {
  accountTierRank,
  getAccountAuthState,
  getTierMeta,
  parseAccountStatusTags,
} from "@/components/shared";
import { Button } from "@/components/ui/button";
import type { AccountSummary } from "@/lib/types";
import { cn } from "@/lib/utils";

interface SmartRecommendationCardProps {
  accounts: AccountSummary[];
  activeCli: AccountSummary | null;
  runningCommand: boolean;
  onFastSwitchCLI: (email: string) => void;
  onSelectEmail: (email: string) => void;
}

function getGroupMinPct(acc: AccountSummary, keyword: "gemini" | "claude"): number | null {
  const groups = acc.usage_groups ?? [];
  const vals: number[] = [];
  for (const g of groups) {
    const low = g.name.toLowerCase();
    const match =
      keyword === "gemini"
        ? low.includes("gemini")
        : low.includes("claude") || low.includes("gpt");
    if (!match) {
      continue;
    }
    for (const b of g.buckets) {
      vals.push(b.remaining_pct);
    }
  }
  if (vals.length === 0) {
    return null;
  }
  return Math.min(...vals);
}

function isAccountHealthy(acc: AccountSummary): boolean {
  if (getAccountAuthState(acc) !== "logged_in") {
    return false;
  }
  if (acc.cooldown_until) {
    const ms = Date.parse(acc.cooldown_until);
    if (!Number.isNaN(ms) && ms > Date.now()) {
      return false;
    }
  }
  const tags = parseAccountStatusTags(acc.status);
  return !tags.includes("cooldown") && !tags.includes("reauth");
}

function accountCombinedScore(acc: AccountSummary): number {
  const wk = typeof acc.weekly_remaining_pct === "number" ? acc.weekly_remaining_pct : null;
  const h5 = typeof acc.five_hour_remaining_pct === "number" ? acc.five_hour_remaining_pct : null;
  if (wk !== null && h5 !== null) {
    return wk * 0.6 + h5 * 0.4;
  }
  return wk ?? h5 ?? acc.avg_remaining_pct ?? -1;
}

export function SmartRecommendationCard({
  accounts,
  activeCli,
  runningCommand,
  onFastSwitchCLI,
  onSelectEmail,
}: SmartRecommendationCardProps) {
  const [guideOpen, setGuideOpen] = React.useState(false);

  const recommendation = React.useMemo(() => {
    if (accounts.length === 0) {
      return null;
    }

    if (activeCli) {
      const gemMin = getGroupMinPct(activeCli, "gemini");
      const claudeMin = getGroupMinPct(activeCli, "claude");

      if (gemMin !== null && claudeMin !== null) {
        if (gemMin <= 20 && claudeMin >= 50) {
          return {
            kind: "model_switch" as const,
            tone: "success" as const,
            title: `Sıfır Risk Önerisi: Aynı hesapta Claude & GPT (%${claudeMin}) kullanın`,
            description: `${activeCli.email} hesabında Gemini kotası %${gemMin} seviyesinde, ancak Claude & GPT havuzu %${claudeMin} dolu. Hesap değiştirmeden aynı hesap içinde model grubu değiştirmek en hızlı ve en güvenli seçenektir.`,
          };
        }
        if (claudeMin <= 20 && gemMin >= 50) {
          return {
            kind: "model_switch" as const,
            tone: "success" as const,
            title: `Sıfır Risk Önerisi: Aynı hesapta Gemini (%${gemMin}) kullanın`,
            description: `${activeCli.email} hesabında Claude & GPT kotası %${claudeMin} seviyesinde, ancak Gemini havuzu %${gemMin} dolu. Hesap değiştirmeye gerek olmadan Gemini modellerine geçebilirsiniz.`,
          };
        }
      }
    }

    // Find best healthy candidate different from activeCli (or best overall if none active).
    const activeScore = activeCli ? accountCombinedScore(activeCli) : -1;
    const candidates = accounts
      .filter((a) => isAccountHealthy(a) && (!activeCli || a.email !== activeCli.email))
      .sort((a, b) => {
        const tierDiff = accountTierRank(a.tier) - accountTierRank(b.tier);
        const sA = accountCombinedScore(a);
        const sB = accountCombinedScore(b);
        if (tierDiff !== 0 && sA >= 50 && sB >= 50) {
          return tierDiff;
        }
        return sB - sA;
      });

    const best = candidates[0];
    const activeNeedsSwitch =
      !activeCli ||
      !isAccountHealthy(activeCli) ||
      (activeScore >= 0 && activeScore <= 25);

    if (best && activeNeedsSwitch && accountCombinedScore(best) > activeScore + 15) {
      return {
        kind: "account_switch" as const,
        tone: "warning" as const,
        candidate: best,
        title: `Önerilen Sonraki Hesap: ${best.email}`,
        description: `${activeCli ? `${activeCli.email} kotası düşük veya kısıtlı.` : "Aktif CLI hesabı seçili değil."} Sağlıklı durumdaki bu hesaba IDE'yi kapatmadan hızlı CLI geçişi yapabilirsiniz.`,
      };
    }

    if (activeCli && isAccountHealthy(activeCli)) {
      return {
        kind: "healthy" as const,
        tone: "info" as const,
        title: `Aktif oturum sağlıklı (${activeCli.email})`,
        description:
          "Akıllı token yenileme (sadece süre dolunca), 429 soğuma koruması ve IDE SQLite bütünlük kontrolü (PRAGMA quick_check) etkin.",
      };
    }

    return null;
  }, [accounts, activeCli]);

  if (!recommendation) {
    return null;
  }

  const candidateTier =
    recommendation.kind === "account_switch"
      ? getTierMeta(recommendation.candidate.tier)
      : null;

  return (
    <div
      className={cn(
        "rounded-lg border px-3.5 py-2.5 text-xs",
        recommendation.tone === "success"
          ? "border-success/35 bg-success/10"
          : recommendation.tone === "warning"
            ? "border-warning/40 bg-warning/10"
            : "border-border bg-surface",
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex min-w-0 flex-1 items-start gap-2">
          <div className="mt-0.5 shrink-0">
            {recommendation.tone === "success" ? (
              <Sparkles className="h-4 w-4 text-success" />
            ) : recommendation.tone === "warning" ? (
              <Zap className="h-4 w-4 text-warning" />
            ) : (
              <ShieldCheck className="h-4 w-4 text-primary" />
            )}
          </div>
          <div className="min-w-0 space-y-0.5">
            <div className="flex flex-wrap items-center gap-1.5">
              <p className="font-semibold text-foreground">
                {recommendation.title}
              </p>
              {candidateTier ? (
                <span
                  className={cn(
                    "inline-flex h-4 items-center rounded border px-1 text-[9px] font-semibold uppercase",
                    candidateTier.pillClass,
                  )}
                >
                  {candidateTier.shortLabel}
                </span>
              ) : null}
              {recommendation.kind === "account_switch" ? (
                <RiskBadge command="switch" target="agy" compact />
              ) : null}
            </div>
            <p className="text-[11px] leading-snug text-muted-foreground">
              {recommendation.description}
            </p>
          </div>
        </div>

        <div className="flex shrink-0 flex-wrap items-center gap-1.5">
          {recommendation.kind === "account_switch" ? (
            <>
              <Button
                size="sm"
                disabled={runningCommand}
                onClick={() => onFastSwitchCLI(recommendation.candidate.email)}
                className="h-7 gap-1.5 px-2.5 text-[11px]"
              >
                <ArrowRightLeft className="h-3 w-3" />
                <span>Hızlı CLI Geç</span>
              </Button>
              <Button
                variant="outline"
                size="sm"
                onClick={() => onSelectEmail(recommendation.candidate.email)}
                className="h-7 px-2 text-[11px]"
              >
                İncele
              </Button>
            </>
          ) : null}

          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setGuideOpen((prev) => !prev)}
            className="h-7 gap-1 px-2 text-[11px] text-muted-foreground hover:text-foreground"
          >
            <Info className="h-3 w-3" />
            <span>Risk Rehberi</span>
            {guideOpen ? (
              <ChevronUp className="h-3 w-3" />
            ) : (
              <ChevronDown className="h-3 w-3" />
            )}
          </Button>
        </div>
      </div>

      {guideOpen ? (
        <div className="mt-2.5 grid grid-cols-1 gap-2 border-t border-border/60 pt-2.5 md:grid-cols-3">
          <div className="rounded-md border border-success/30 bg-surface/80 p-2 text-[11px]">
            <div className="mb-1 flex items-center gap-1.5 font-semibold text-success">
              <ShieldCheck className="h-3.5 w-3.5" />
              <span>En Güvenli / Düşük Risk</span>
            </div>
            <p className="leading-snug text-muted-foreground">
              <strong>CLI Geç (agy)</strong> ve <strong>IDE/CLI&apos;dan Al</strong>: Windows Credential Manager veya salt-okunur oturum kullanır; IDE&apos;yi kapatmaz, ban riski taşımaz.
            </p>
          </div>
          <div className="rounded-md border border-warning/30 bg-surface/80 p-2 text-[11px]">
            <div className="mb-1 flex items-center gap-1.5 font-semibold text-warning">
              <ShieldAlert className="h-3.5 w-3.5" />
              <span>Orta Risk (API / IDE DB)</span>
            </div>
            <p className="leading-snug text-muted-foreground">
              <strong>Yenile / Doğrula / IDE Geç</strong>: Google API çağrısı veya IDE <code>state.vscdb</code> yazımı yapar. Token yeniden kullanımı, 429 soğuma ve <code>PRAGMA quick_check</code> korumalıdır.
            </p>
          </div>
          <div className="rounded-md border border-destructive/30 bg-surface/80 p-2 text-[11px]">
            <div className="mb-1 flex items-center gap-1.5 font-semibold text-destructive">
              <Info className="h-3.5 w-3.5" />
              <span>Yüksek Etki / Hassas</span>
            </div>
            <p className="leading-snug text-muted-foreground">
              <strong>Hesabı Sil / Antigravity Kapat / Tam .zip Yedek</strong>: Kalıcı yerel silme, çalışan IDE sürecini sonlandırma veya <code>.mk</code> şifreleme anahtarını dışa aktarma işlemleridir.
            </p>
          </div>
        </div>
      ) : null}
    </div>
  );
}
