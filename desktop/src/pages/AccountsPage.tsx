import * as React from "react";
import {
  Activity,
  AlertCircle,
  Download,
  Info,
  Layers,
  Monitor,
  Plus,
  RefreshCw,
  Sparkles,
  Terminal,
  Trash2,
  UserPlus,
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
  parseAccountStatusTags,
  parseQuotaPercent,
  type ConfirmOptions,
  type RunCommandOptions,
} from "@/components/shared";
import type { AccountSummary } from "@/lib/types";
import { cn } from "@/lib/utils";

interface AccountsPageProps {
  accounts: AccountSummary[];
  loading: boolean;
  error: string | null;
  runningCommand: boolean;
  onReloadAccounts: () => void;
  onRunCommand: (opts: RunCommandOptions) => Promise<void>;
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

function QuotaBar({ label, rawValue }: { label: string; rawValue?: string }) {
  const pct = parseQuotaPercent(rawValue);
  const display = rawValue && rawValue.trim() ? rawValue.trim() : "—";

  const barColor =
    pct === null
      ? "bg-muted-foreground/25"
      : pct >= 60
        ? "bg-success"
        : pct >= 25
          ? "bg-warning"
          : "bg-destructive";

  const textColor =
    pct === null
      ? "text-muted-foreground"
      : pct >= 60
        ? "text-success"
        : pct >= 25
          ? "text-warning"
          : "text-destructive";

  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between text-[11px]">
        <span className="font-medium text-muted-foreground">{label}</span>
        <span className={cn("font-mono font-semibold", textColor)}>
          {display}
        </span>
      </div>
      <div className="h-1.5 w-full overflow-hidden rounded-full bg-surface-sunken">
        <div
          className={cn(
            "h-full rounded-full transition-all duration-300",
            barColor,
          )}
          style={{ width: `${pct ?? 0}%` }}
        />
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
        <Skeleton className="h-5 w-full" />
        <Skeleton className="h-5 w-full" />
        <Skeleton className="h-5 w-full" />
      </CardContent>
      <CardFooter className="gap-1.5 border-t border-border/60 pt-3">
        <Skeleton className="h-7 flex-1" />
        <Skeleton className="h-7 flex-1" />
        <Skeleton className="h-7 flex-1" />
      </CardFooter>
    </Card>
  );
}

export function AccountsPage({
  accounts,
  loading,
  error,
  runningCommand,
  onReloadAccounts,
  onRunCommand,
  onConfirm,
}: AccountsPageProps) {
  const runAndRefresh = React.useCallback(
    (opts: RunCommandOptions) => {
      void onRunCommand({
        showOutputDrawer: true,
        ...opts,
        onDone: (code, output) => {
          opts.onDone?.(code, output);
          if (code === 0) {
            onReloadAccounts();
          }
        },
      });
    },
    [onReloadAccounts, onRunCommand],
  );

  const handleAutoSwitch = () => {
    onConfirm({
      title: "Otomatik Hesap Geçişi",
      description:
        "Mevcut kotalara göre en yüksek kullanılabilir kotaya sahip hesaba CLI ve IDE için otomatik geçiş yapılsın mı?",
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

  const handleRemoveAccount = (email: string) => {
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

  return (
    <div className="space-y-4">
      {/* Page Header & Top Action Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            Hesaplar
          </h1>
          <p className="text-xs text-muted-foreground">
            Kayıtlı Google hesaplarınızı, model kotalarınızı ve aktif CLI / IDE hedeflerini yönetin.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <Button
            size="sm"
            onClick={() => runAndRefresh({ command: "login" })}
            disabled={runningCommand}
            className="gap-1.5"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>Yeni Hesap</span>
          </Button>

          <Button
            variant="outline"
            size="sm"
            onClick={() => runAndRefresh({ command: "refresh-all" })}
            disabled={runningCommand || accounts.length === 0}
            className="gap-1.5"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            <span>Tümünü Yenile</span>
          </Button>

          <Button
            variant="outline"
            size="sm"
            onClick={handleAutoSwitch}
            disabled={runningCommand || accounts.length === 0}
            className="gap-1.5"
          >
            <Zap className="h-3.5 w-3.5 text-warning" />
            <span>Otomatik Geçiş</span>
          </Button>

          <Button
            variant="outline"
            size="sm"
            onClick={() =>
              void onRunCommand({
                command: "status",
                showOutputDrawer: true,
              })
            }
            disabled={runningCommand}
            className="gap-1.5"
          >
            <Activity className="h-3.5 w-3.5" />
            <span>Durum</span>
          </Button>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                onClick={onReloadAccounts}
                disabled={loading}
                aria-label="Hesap listesini yenile"
                className="h-8 w-8"
              >
                <RefreshCw
                  className={cn("h-3.5 w-3.5", loading && "animate-spin")}
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Listeyi yenile (anti list)</TooltipContent>
          </Tooltip>
        </div>
      </div>

      {/* Error Banner */}
      {error ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-destructive/35 bg-destructive/10 px-3.5 py-2.5 text-xs">
          <div className="flex items-center gap-2 text-destructive">
            <AlertCircle className="h-4 w-4 shrink-0" />
            <span className="selectable">{error}</span>
          </div>
          <Button variant="outline" size="sm" onClick={onReloadAccounts}>
            Tekrar Dene
          </Button>
        </div>
      ) : null}

      {/* Loading Skeletons */}
      {loading && accounts.length === 0 ? (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          <AccountCardSkeleton />
          <AccountCardSkeleton />
          <AccountCardSkeleton />
        </div>
      ) : null}

      {/* Empty State */}
      {!loading && accounts.length === 0 ? (
        <Card className="border-dashed border-border bg-surface/70">
          <CardContent className="flex flex-col items-center justify-center px-6 py-12 text-center">
            <div className="mb-4 flex h-12 w-12 items-center justify-center rounded-xl border border-primary/25 bg-primary/10 text-primary">
              <Users className="h-6 w-6" />
            </div>
            <h2 className="text-sm font-semibold text-foreground">
              Henüz kayıtlı hesap bulunmuyor
            </h2>
            <p className="mt-1.5 max-w-md text-xs leading-relaxed text-muted-foreground">
              Başlamak için tarayıcı üzerinden yeni bir Google hesabı bağlayın veya
              bilgisayarınızdaki mevcut Antigravity IDE / CLI oturumunu doğrudan içe
              aktarın.
            </p>

            <div className="mt-5 flex flex-wrap items-center justify-center gap-2">
              <Button
                onClick={() => runAndRefresh({ command: "login" })}
                disabled={runningCommand}
                className="gap-1.5"
              >
                <UserPlus className="h-4 w-4" />
                <span>Tarayıcı ile Giriş (login)</span>
              </Button>
              <Button
                variant="outline"
                onClick={() => runAndRefresh({ command: "import-ide" })}
                disabled={runningCommand}
                className="gap-1.5"
              >
                <Monitor className="h-4 w-4" />
                <span>IDE&apos;den İçe Aktar (import-ide)</span>
              </Button>
              <Button
                variant="outline"
                onClick={() => runAndRefresh({ command: "import-cli" })}
                disabled={runningCommand}
                className="gap-1.5"
              >
                <Download className="h-4 w-4" />
                <span>CLI&apos;dan İçe Aktar (import-cli)</span>
              </Button>
            </div>
          </CardContent>
        </Card>
      ) : null}

      {/* Accounts Grid */}
      {accounts.length > 0 ? (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          {accounts.map((acc) => {
            const tags = parseAccountStatusTags(acc.status);
            const isActiveTarget =
              tags.includes("cli") ||
              tags.includes("ide") ||
              tags.includes("active");

            return (
              <Card
                key={acc.email}
                className={cn(
                  "flex flex-col justify-between border-border bg-surface transition-colors hover:border-border/90",
                  isActiveTarget && "border-primary/35",
                )}
              >
                <CardHeader className="space-y-2 pb-3">
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <div
                        className={cn(
                          "flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-xs font-semibold uppercase",
                          isActiveTarget
                            ? "bg-primary/15 text-primary"
                            : "bg-surface-elevated text-muted-foreground",
                        )}
                      >
                        {acc.email.slice(0, 1)}
                      </div>
                      <div className="min-w-0">
                        <p
                          title={acc.email}
                          className="selectable truncate text-xs font-semibold text-foreground"
                        >
                          {acc.email}
                        </p>
                      </div>
                    </div>
                    {isActiveTarget ? (
                      <Sparkles className="h-3.5 w-3.5 shrink-0 text-primary" />
                    ) : null}
                  </div>

                  <div className="flex min-h-[20px] flex-wrap items-center gap-1">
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
                  <QuotaBar label="Gemini Pro" rawValue={acc.gem_pro} />
                  <QuotaBar label="Gemini Flash" rawValue={acc.gem_flash} />
                  <QuotaBar label="Claude" rawValue={acc.claude} />
                </CardContent>

                <CardFooter className="flex flex-wrap items-center justify-between gap-1.5 border-t border-border/60 pt-3">
                  <div className="flex flex-wrap items-center gap-1">
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant="secondary"
                          size="sm"
                          disabled={runningCommand}
                          onClick={() =>
                            runAndRefresh({
                              command: "switch",
                              args: [acc.email],
                              flags: { target: "agy" },
                            })
                          }
                          className="h-7 gap-1 px-2 text-[11px]"
                        >
                          <Terminal className="h-3 w-3" />
                          <span>CLI Geç</span>
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>
                        switch --target agy ({acc.email})
                      </TooltipContent>
                    </Tooltip>

                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant="secondary"
                          size="sm"
                          disabled={runningCommand}
                          onClick={() =>
                            runAndRefresh({
                              command: "switch",
                              args: [acc.email],
                              flags: { target: "ide" },
                            })
                          }
                          className="h-7 gap-1 px-2 text-[11px]"
                        >
                          <Monitor className="h-3 w-3" />
                          <span>IDE Geç</span>
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>
                        switch --target ide ({acc.email})
                      </TooltipContent>
                    </Tooltip>

                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant="outline"
                          size="sm"
                          disabled={runningCommand}
                          onClick={() =>
                            runAndRefresh({
                              command: "switch",
                              args: [acc.email],
                              flags: { target: "all" },
                            })
                          }
                          className="h-7 gap-1 px-2 text-[11px]"
                        >
                          <Layers className="h-3 w-3" />
                          <span>Hepsi</span>
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>
                        switch --target all ({acc.email})
                      </TooltipContent>
                    </Tooltip>
                  </div>

                  <div className="flex items-center gap-0.5">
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
                      <TooltipContent>Yenile (refresh)</TooltipContent>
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
                      <TooltipContent>Detay (info)</TooltipContent>
                    </Tooltip>

                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          disabled={runningCommand}
                          onClick={() => handleRemoveAccount(acc.email)}
                          aria-label={`${acc.email} hesabını sil`}
                          className="h-7 w-7 text-muted-foreground hover:bg-destructive/15 hover:text-destructive"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>Sil (remove)</TooltipContent>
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
