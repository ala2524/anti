import { Ban, CreditCard, Eye, Globe, RefreshCw, ShieldAlert } from "lucide-react";
import { getAccountAuthState, getTierMeta } from "@/components/shared";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { AccountSummary, AccountTier } from "@/lib/types";
import { cn } from "@/lib/utils";

interface AccountAlertsBannerProps {
  accounts: AccountSummary[];
  runningCommand: boolean;
  onRefreshAccount: (email: string) => void;
  onSetTier: (email: string, tier: AccountTier) => Promise<void>;
  onSelectEmail: (email: string) => void;
}

export function AccountAlertsBanner({
  accounts,
  runningCommand,
  onRefreshAccount,
  onSetTier,
  onSelectEmail,
}: AccountAlertsBannerProps) {
  const flagged = accounts.filter((acc) => {
    const st = getAccountAuthState(acc);
    return st === "blocked" || st === "paid_disabled" || st === "validation_required";
  });

  if (flagged.length === 0) {
    return null;
  }

  const validationCount = flagged.filter(
    (a) => getAccountAuthState(a) === "validation_required",
  ).length;
  const blockedCount = flagged.filter(
    (a) => getAccountAuthState(a) === "blocked",
  ).length;
  const paidOffCount = flagged.length - blockedCount - validationCount;

  return (
    <div className="rounded-lg border border-destructive/50 bg-destructive/10 px-3.5 py-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <ShieldAlert className="h-4 w-4 shrink-0 text-destructive" />
          <p className="font-semibold text-foreground">
            Öncelikli Hesap Uyarısı:{" "}
            {[
              validationCount > 0 ? `${validationCount} onay gerekli` : "",
              blockedCount > 0 ? `${blockedCount} bloke` : "",
              paidOffCount > 0 ? `${paidOffCount} paid özelliği kapanmış` : "",
            ]
              .filter(Boolean)
              .join(" · ")}{" "}
            hesap
          </p>
        </div>
        <span className="text-[11px] text-muted-foreground">
          Otomatik geçiş ve akıllı öneriler bu hesapları rota dışına alır.
        </span>
      </div>

      <div className="mt-2.5 space-y-2">
        {flagged.map((acc) => {
          const authState = getAccountAuthState(acc);
          const isBlocked = authState === "blocked";
          const isValidation = authState === "validation_required";
          const tMeta = getTierMeta(acc.tier);

          return (
            <div
              key={acc.email}
              className={cn(
                "flex flex-wrap items-center justify-between gap-2 rounded-md border bg-surface/90 px-3 py-2",
                isBlocked ? "border-destructive/40" : "border-warning/40",
              )}
            >
              <div className="min-w-0 flex-1 space-y-1">
                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge
                    variant={isBlocked ? "destructive" : "warning"}
                    className="h-5 gap-1 px-1.5 text-[10px] font-semibold uppercase"
                  >
                    {isBlocked ? (
                      <Ban className="h-2.5 w-2.5" />
                    ) : isValidation ? (
                      <Globe className="h-2.5 w-2.5" />
                    ) : (
                      <CreditCard className="h-2.5 w-2.5" />
                    )}
                    <span>
                      {isBlocked
                        ? "BLOKE / YASAKLI"
                        : isValidation
                          ? "ONAY GEREKLİ"
                          : "PAID KAPANDI"}
                    </span>
                  </Badge>
                  {tMeta ? (
                    <span
                      className={cn(
                        "inline-flex h-4 items-center rounded border px-1 text-[9px] font-semibold uppercase",
                        tMeta.pillClass,
                      )}
                    >
                      {tMeta.shortLabel}
                    </span>
                  ) : null}
                  <span className="selectable font-mono text-xs font-semibold text-foreground">
                    {acc.email}
                  </span>
                </div>
                <p className="text-[11px] leading-snug text-muted-foreground">
                  {acc.status_reason ||
                    (isBlocked
                      ? "Antigravity sunucusu hesap erişimini kısıtladı."
                      : "Ücretli veya promosyon plan özellikleri kapanmış.")}
                </p>
              </div>

              <div className="flex shrink-0 flex-wrap items-center gap-1.5">
                {!isBlocked && !isValidation && acc.tier !== "free" ? (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={runningCommand}
                    onClick={() => void onSetTier(acc.email, "free")}
                    className="h-7 gap-1 px-2 text-[11px]"
                  >
                    <span>Planı Free Yap</span>
                  </Button>
                ) : null}
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={runningCommand}
                  onClick={() => onRefreshAccount(acc.email)}
                  className="h-7 gap-1 px-2 text-[11px]"
                >
                  <RefreshCw className="h-3 w-3" />
                  <span>Kontrol Et</span>
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => onSelectEmail(acc.email)}
                  className="h-7 gap-1 px-2 text-[11px]"
                >
                  <Eye className="h-3 w-3" />
                  <span>İncele</span>
                </Button>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
