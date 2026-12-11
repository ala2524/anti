import * as React from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Clock,
  Flame,
  Loader2,
  Square,
  Timer,
  X,
} from "lucide-react";
import { getTierMeta, type TerminalJobState } from "@/components/shared";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  formatWarmupDuration,
  parseWarmupProgress,
  type WarmupTargetItem,
} from "@/lib/warmupProgress";
import { cn } from "@/lib/utils";

interface WarmupProgressCardProps {
  terminal: TerminalJobState;
  onStop: () => void;
  onDismiss: () => void;
}

function targetChipStyle(item: WarmupTargetItem): {
  cls: string;
  label: string;
} {
  switch (item.status) {
    case "started":
      return {
        cls: "border-emerald-500/45 bg-emerald-500/10 text-emerald-600 dark:text-emerald-300",
        label: "Başlatıldı",
      };
    case "already_active":
      return {
        cls: "border-primary/40 bg-primary/10 text-primary",
        label: "Zaten Aktif",
      };
    case "sending":
      return {
        cls: "border-warning/60 bg-warning/15 text-warning",
        label: item.model ? `${item.model}…` : "İstek Atılıyor…",
      };
    case "checking":
      return {
        cls: "border-primary/50 bg-primary/10 text-foreground",
        label: "Kontrol…",
      };
    case "stopped":
      return {
        cls: "border-warning/40 bg-warning/10 text-warning",
        label: "Durduruldu",
      };
    case "error":
      return {
        cls: "border-destructive/50 bg-destructive/10 text-destructive",
        label: "Hata / 429",
      };
    case "queued":
    default:
      return {
        cls: "border-border/80 bg-surface-sunken/70 text-muted-foreground",
        label: "Sırada",
      };
  }
}

export function WarmupProgressCard({
  terminal,
  onStop,
  onDismiss,
}: WarmupProgressCardProps) {
  const base = React.useMemo(
    () => parseWarmupProgress(terminal, 0),
    [terminal],
  );

  const waitStartRef = React.useRef<{ key: string; atMs: number } | null>(null);
  const [waitElapsedSec, setWaitElapsedSec] = React.useState(0);

  const waitKey =
    base && base.status === "running" && base.phase === "waiting" && base.waitTotalSec > 0
      ? `${terminal.jobId ?? "job"}-${base.waitOccurrence}-${base.waitTotalSec}`
      : "";

  React.useEffect(() => {
    if (!waitKey) {
      waitStartRef.current = null;
      setWaitElapsedSec(0);
      return;
    }
    if (!waitStartRef.current || waitStartRef.current.key !== waitKey) {
      waitStartRef.current = { key: waitKey, atMs: Date.now() };
      setWaitElapsedSec(0);
    }
    const timer = window.setInterval(() => {
      if (!waitStartRef.current) {
        return;
      }
      const elapsed = Math.max(0, (Date.now() - waitStartRef.current.atMs) / 1000);
      setWaitElapsedSec(elapsed);
    }, 250);
    return () => window.clearInterval(timer);
  }, [waitKey]);

  const progress = React.useMemo(
    () => parseWarmupProgress(terminal, waitElapsedSec),
    [terminal, waitElapsedSec],
  );

  if (!progress) {
    return null;
  }

  const isRunning = progress.status === "running";
  const isWaiting = isRunning && progress.phase === "waiting" && progress.waitTotalSec > 0;
  const waitRemainingSec = isWaiting
    ? Math.max(0, Math.ceil(progress.waitTotalSec - waitElapsedSec))
    : 0;
  const waitFillPct = isWaiting
    ? Math.max(
        2,
        Math.min(100, Math.round((waitElapsedSec / progress.waitTotalSec) * 100)),
      )
    : 0;

  const remainingAccountsAfterCurrent = Math.max(
    0,
    progress.totalTargets - progress.currentIndex,
  );
  const estimatedRemainingSec = isRunning
    ? (isWaiting ? waitRemainingSec : 0) +
      Math.max(0, remainingAccountsAfterCurrent - (isWaiting ? 1 : 0)) *
        progress.delaySec
    : 0;

  const borderTone =
    progress.phase === "error"
      ? "border-destructive/50 bg-destructive/5"
      : progress.phase === "stopped"
        ? "border-warning/50 bg-warning/5"
        : progress.status === "success"
          ? "border-emerald-500/45 bg-emerald-500/5"
          : "border-primary/45 bg-surface-elevated/50";

  const barColor =
    progress.phase === "error"
      ? "bg-destructive"
      : progress.phase === "stopped"
        ? "bg-warning"
        : progress.status === "success"
          ? "bg-emerald-500"
          : "bg-primary";

  const statusText = (() => {
    switch (progress.phase) {
      case "preparing":
        return "Uygun hesaplar taranıyor…";
      case "checking":
        return `${progress.currentEmail ?? "Hesap"} canlı haftalık durumu kontrol ediliyor…`;
      case "sending":
        return `${progress.currentEmail ?? "Hesap"} için ${progress.currentModel ?? "Gemini"} hafif başlatma isteği gönderiliyor…`;
      case "waiting":
        return `Güvenlik beklemesi (ban/429 koruması): Sonraki hesaba ${waitRemainingSec}sn kaldı`;
      case "dry_run_completed":
        return `${progress.totalTargets} hesap başlatılmaya aday (önizleme — hiç istek gönderilmedi).`;
      case "none_eligible":
        return "Tüm uygun hesapların haftalık sayacı zaten başlamış durumda (ek istek gerekmedi).";
      case "completed":
        return `Tamamlandı: ${progress.startedCount} hesap başlatıldı${
          progress.alreadyActiveCount > 0
            ? `, ${progress.alreadyActiveCount} hesap zaten aktifti`
            : ""
        }.${progress.restoredEmail ? ` Aktif CLI (${progress.restoredEmail}) geri yüklendi.` : ""}`;
      case "stopped":
        return progress.failureMessage ?? "İşlem durduruldu.";
      case "error":
        return progress.failureMessage ?? "İşlem hata ile sonlandı.";
    }
  })();

  return (
    <div className={cn("rounded-lg border px-3.5 py-3 text-xs", borderTone)}>
      {/* Header Row */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          {isRunning ? (
            <Loader2 className="h-4 w-4 shrink-0 animate-spin text-primary" />
          ) : progress.phase === "error" || progress.phase === "stopped" ? (
            <AlertTriangle
              className={cn(
                "h-4 w-4 shrink-0",
                progress.phase === "error" ? "text-destructive" : "text-warning",
              )}
            />
          ) : (
            <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-500" />
          )}

          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            <span className="font-semibold text-foreground">
              {progress.isDryRun
                ? "Haftalık Sayaç Önizlemesi"
                : isRunning
                  ? "Haftalık Sayaç Başlatıcı (Kontrollü · 60sn Aralık)"
                  : progress.phase === "error"
                    ? "Haftalık Sayaç Başlatma Hatası"
                    : progress.phase === "stopped"
                      ? "Haftalık Sayaç Durduruldu"
                      : "Haftalık Sayaç İşlemi Tamamlandı"}
            </span>
            {progress.totalTargets > 0 ? (
              <Badge variant="outline" className="h-5 px-1.5 font-mono text-[10px]">
                {isRunning
                  ? `${Math.min(progress.currentIndex || 1, progress.totalTargets)} / ${progress.totalTargets}`
                  : `${progress.totalTargets} Hesap`}
              </Badge>
            ) : null}
            {!isRunning && !progress.isDryRun && progress.status === "success" ? (
              <Badge variant="success" className="h-5 px-1.5 font-mono text-[10px]">
                %{progress.progressPct}
              </Badge>
            ) : isRunning ? (
              <Badge variant="default" className="h-5 px-1.5 font-mono text-[10px]">
                %{progress.progressPct}
              </Badge>
            ) : null}
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          {isRunning && estimatedRemainingSec > 0 ? (
            <span className="inline-flex items-center gap-1 rounded border border-border/80 bg-surface px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
              <Clock className="h-3 w-3" />
              ~{formatWarmupDuration(estimatedRemainingSec)} kaldı
            </span>
          ) : null}
          {isRunning ? (
            <Button
              size="sm"
              variant="destructive"
              onClick={onStop}
              className="h-6 gap-1 px-2 text-[10.5px]"
            >
              <Square className="h-2.5 w-2.5 fill-current" />
              <span>Durdur</span>
            </Button>
          ) : (
            <button
              type="button"
              onClick={onDismiss}
              aria-label="Haftalık sayaç özetini kapat"
              className="rounded p-1 text-muted-foreground transition-colors hover:bg-surface-sunken hover:text-foreground"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      </div>

      {/* Main Graphical Progress Bar */}
      <div className="mt-2.5 space-y-1.5">
        <div
          role="progressbar"
          aria-valuenow={progress.progressPct}
          aria-valuemin={0}
          aria-valuemax={100}
          className="h-2.5 w-full overflow-hidden rounded-full border border-border/60 bg-surface-sunken"
        >
          <div
            className={cn(
              "h-full rounded-full transition-all duration-500 ease-out",
              barColor,
            )}
            style={{ width: `${progress.progressPct}%` }}
          />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
          <span className="font-medium text-foreground">{statusText}</span>
          {!isRunning && !progress.isDryRun && progress.status === "success" ? (
            <span className="font-mono text-[10.5px] text-emerald-600 dark:text-emerald-300">
              {progress.startedCount} başlatıldı · {progress.alreadyActiveCount} zaten aktif
            </span>
          ) : null}
        </div>
      </div>

      {/* Cooldown Sub-Progress Bar during 60s Delay */}
      {isWaiting ? (
        <div className="mt-2 rounded-md border border-warning/35 bg-warning/10 px-2.5 py-1.5">
          <div className="flex items-center justify-between gap-2 text-[10.5px] text-warning">
            <span className="inline-flex items-center gap-1 font-medium">
              <Timer className="h-3 w-3" />
              Sonraki hesap öncesi güvenlik aralığı
            </span>
            <span className="font-mono font-semibold">
              {waitRemainingSec}sn / {progress.waitTotalSec}sn
            </span>
          </div>
          <div className="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-surface-sunken">
            <div
              className="h-full rounded-full bg-warning transition-all duration-200 ease-linear"
              style={{ width: `${waitFillPct}%` }}
            />
          </div>
        </div>
      ) : null}

      {/* Per-Account Step Chips */}
      {progress.targets.length > 0 ? (
        <div className="mt-2.5 flex flex-wrap gap-1.5">
          {progress.targets.map((item) => {
            const st = targetChipStyle(item);
            const tMeta = getTierMeta(item.tier);
            return (
              <div
                key={item.email}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-md border px-2 py-1 text-[10.5px]",
                  st.cls,
                )}
              >
                {item.status === "checking" || item.status === "sending" ? (
                  <Loader2 className="h-3 w-3 shrink-0 animate-spin" />
                ) : item.status === "started" ? (
                  <Flame className="h-3 w-3 shrink-0" />
                ) : item.status === "already_active" ? (
                  <CheckCircle2 className="h-3 w-3 shrink-0" />
                ) : item.status === "error" || item.status === "stopped" ? (
                  <AlertTriangle className="h-3 w-3 shrink-0" />
                ) : (
                  <Clock className="h-3 w-3 shrink-0 opacity-70" />
                )}

                {tMeta ? (
                  <span className="font-semibold uppercase opacity-80">
                    {tMeta.shortLabel}
                  </span>
                ) : null}
                <span className="font-mono">{item.email}</span>
                <span className="font-medium opacity-85">· {st.label}</span>
              </div>
            );
          })}
        </div>
      ) : null}
    </div>
  );
}
