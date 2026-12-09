import * as React from "react";
import {
  AlertTriangle,
  ChevronDown,
  ChevronRight,
  Clock,
  Loader2,
  Play,
  RefreshCw,
  Search,
  SlidersHorizontal,
  X,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useToast } from "@/components/ui/toast";
import { LiveTerminal } from "@/components/LiveTerminal";
import { RiskBadge } from "@/components/RiskBadge";
import type {
  ConfirmOptions,
  RunCommandOptions,
  TerminalJobState,
} from "@/components/shared";
import { bridge } from "@/lib/bridge";
import type {
  AccountSummary,
  CommandDetail,
  CommandSpec,
  FlagSpec,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface CommandsPageProps {
  commands: CommandSpec[];
  loadingCommands: boolean;
  commandsError?: string | null;
  accounts: AccountSummary[];
  selectedCommandName: string | null;
  onClearSelectedCommand: () => void;
  onRefreshCommands: (force?: boolean) => Promise<void>;
  terminal: TerminalJobState;
  onRunCommand: (opts: RunCommandOptions) => Promise<void>;
  onStopJob: () => void;
  onClearTerminal: () => void;
  onConfirm: (opts: ConfirmOptions) => void;
}

const ACCOUNT_DATALIST_ID = "anti-accounts-datalist";

function isAccountArgName(name: string): boolean {
  const lower = name.toLowerCase();
  return (
    lower.includes("email") ||
    lower.includes("alias") ||
    lower.includes("account")
  );
}

export function CommandsPage({
  commands,
  loadingCommands,
  commandsError = null,
  accounts,
  selectedCommandName,
  onClearSelectedCommand,
  onRefreshCommands,
  terminal,
  onRunCommand,
  onStopJob,
  onClearTerminal,
  onConfirm,
}: CommandsPageProps) {
  const { toast } = useToast();
  const [search, setSearch] = React.useState("");
  const [activeCategory, setActiveCategory] = React.useState<string>("Tümü");

  const [detail, setDetail] = React.useState<CommandDetail | null>(null);
  const [loadingDetail, setLoadingDetail] = React.useState(false);
  const [argValues, setArgValues] = React.useState<string[]>([]);
  const [flagValues, setFlagValues] = React.useState<Record<string, unknown>>({});
  const [showGlobalFlags, setShowGlobalFlags] = React.useState(false);
  const [showRawHelp, setShowRawHelp] = React.useState(false);

  const categories = React.useMemo(() => {
    const unique = Array.from(new Set(commands.map((c) => c.category))).filter(
      Boolean,
    );
    return ["Tümü", ...unique];
  }, [commands]);

  const filteredCommands = React.useMemo(() => {
    const q = search.trim().toLowerCase();
    return commands.filter((cmd) => {
      if (activeCategory !== "Tümü" && cmd.category !== activeCategory) {
        return false;
      }
      if (!q) {
        return true;
      }
      return (
        cmd.name.toLowerCase().includes(q) ||
        cmd.description.toLowerCase().includes(q) ||
        cmd.category.toLowerCase().includes(q)
      );
    });
  }, [activeCategory, commands, search]);

  const openCommandConfig = React.useCallback(
    async (cmdName: string) => {
      setLoadingDetail(true);
      setShowGlobalFlags(false);
      setShowRawHelp(false);
      try {
        const fetched = await bridge.getCommandDetail(cmdName);
        setDetail(fetched);
        setArgValues((fetched.args ?? []).map(() => ""));
        const initialFlags: Record<string, unknown> = {};
        for (const f of fetched.flags ?? []) {
          if (f.name === "help" || f.name === "version") {
            continue;
          }
          if (f.type === "bool") {
            initialFlags[f.name] = f.default === "true";
          } else {
            initialFlags[f.name] = "";
          }
        }
        setFlagValues(initialFlags);
      } catch (err) {
        toast({
          title: "Komut bilgisi yüklenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setLoadingDetail(false);
      }
    },
    [toast],
  );

  React.useEffect(() => {
    if (selectedCommandName) {
      void openCommandConfig(selectedCommandName);
      onClearSelectedCommand();
    }
  }, [onClearSelectedCommand, openCommandConfig, selectedCommandName]);

  const executeWithOptionalConfirm = React.useCallback(
    (
      cmdName: string,
      dangerous: boolean,
      args: string[] = [],
      flags: Record<string, unknown> = {},
    ) => {
      const previewParts = [`anti ${cmdName}`];
      for (const [k, v] of Object.entries(flags)) {
        if (typeof v === "boolean") {
          if (v) {
            previewParts.push(`--${k}`);
          }
        } else if (typeof v === "string" && v.trim()) {
          previewParts.push(`--${k} ${v.trim()}`);
        }
      }
      for (const a of args) {
        if (a.trim()) {
          previewParts.push(a.trim());
        }
      }

      const runNow = (confirmed: boolean) => {
        void onRunCommand({
          command: cmdName,
          args,
          flags,
          confirm: confirmed,
        });
      };

      if (dangerous) {
        onConfirm({
          title: `Tehlikeli Komutu Çalıştır: anti ${cmdName}`,
          description:
            "Bu komut yerel yapılandırmayı veya aktif hesap durumunu değiştirebilir. Devam etmek istiyor musunuz?",
          commandPreview: previewParts.join(" "),
          confirmLabel: "Çalıştır",
          variant: "destructive",
          onConfirm: () => runNow(true),
        });
        return;
      }

      runNow(false);
    },
    [onConfirm, onRunCommand],
  );

  const handleCardPrimaryClick = (cmd: CommandSpec) => {
    if (cmd.needs_args) {
      void openCommandConfig(cmd.name);
      return;
    }
    executeWithOptionalConfirm(cmd.name, cmd.dangerous);
  };

  const handleSubmitForm = (e: React.FormEvent) => {
    e.preventDefault();
    if (!detail) {
      return;
    }

    const argsSpec = detail.args ?? [];
    for (let i = 0; i < argsSpec.length; i += 1) {
      if (argsSpec[i].required && !(argValues[i] ?? "").trim()) {
        toast({
          title: "Eksik zorunlu parametre",
          description: `"${argsSpec[i].name}" alanı boş bırakılamaz.`,
          variant: "warning",
        });
        return;
      }
    }

    const cleanArgs = argValues.map((v) => v.trim());
    const cleanFlags: Record<string, unknown> = {};
    for (const f of detail.flags ?? []) {
      if (f.name === "help" || f.name === "version") {
        continue;
      }
      const val = flagValues[f.name];
      if (f.type === "bool") {
        const defaultBool = f.default === "true";
        if (Boolean(val) !== defaultBool) {
          cleanFlags[f.name] = Boolean(val);
        }
      } else if (typeof val === "string" && val.trim() !== "") {
        cleanFlags[f.name] = val.trim();
      }
    }

    executeWithOptionalConfirm(detail.name, detail.dangerous, cleanArgs, cleanFlags);
  };

  const commandFlags = React.useMemo(
    () =>
      (detail?.flags ?? []).filter(
        (f) => !f.global && f.name !== "help" && f.name !== "version",
      ),
    [detail],
  );
  const globalFlags = React.useMemo(
    () =>
      (detail?.flags ?? []).filter(
        (f) => f.global && f.name !== "help" && f.name !== "version",
      ),
    [detail],
  );

  const renderFlagField = (flag: FlagSpec) => {
    if (flag.type === "bool") {
      return (
        <div
          key={flag.name}
          className="flex items-center justify-between gap-3 rounded-md border border-border/80 bg-surface-sunken/60 px-3 py-2"
        >
          <div className="min-w-0">
            <div className="flex items-center gap-1.5 font-mono text-xs font-medium text-foreground">
              <span>--{flag.name}</span>
              {flag.shorthand ? (
                <span className="text-[10px] text-muted-foreground">
                  (-{flag.shorthand})
                </span>
              ) : null}
            </div>
            {flag.description ? (
              <p className="text-[11px] text-muted-foreground">
                {flag.description}
              </p>
            ) : null}
          </div>
          <Switch
            checked={Boolean(flagValues[flag.name])}
            onCheckedChange={(checked) =>
              setFlagValues((prev) => ({ ...prev, [flag.name]: checked }))
            }
          />
        </div>
      );
    }

    if (flag.options && flag.options.length > 0) {
      return (
        <div key={flag.name} className="space-y-1">
          <label className="flex items-center gap-1.5 font-mono text-xs font-medium text-foreground">
            <span>--{flag.name}</span>
            {flag.shorthand ? (
              <span className="text-[10px] text-muted-foreground">
                (-{flag.shorthand})
              </span>
            ) : null}
          </label>
          <select
            value={String(flagValues[flag.name] ?? "")}
            onChange={(e) =>
              setFlagValues((prev) => ({ ...prev, [flag.name]: e.target.value }))
            }
            className="h-8 w-full rounded-md border border-input bg-surface-sunken px-2.5 text-xs text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
          >
            <option value="">
              Varsayılan{flag.default ? ` (${flag.default})` : ""}
            </option>
            {flag.options.map((opt) => (
              <option key={opt} value={opt}>
                {opt}
              </option>
            ))}
          </select>
          {flag.description ? (
            <p className="text-[11px] text-muted-foreground">
              {flag.description}
            </p>
          ) : null}
        </div>
      );
    }

    return (
      <div key={flag.name} className="space-y-1">
        <label className="flex items-center gap-1.5 font-mono text-xs font-medium text-foreground">
          <span>--{flag.name}</span>
          {flag.shorthand ? (
            <span className="text-[10px] text-muted-foreground">
              (-{flag.shorthand})
            </span>
          ) : null}
          <span className="text-[10px] font-normal text-muted-foreground">
            ({flag.type})
          </span>
        </label>
        <Input
          value={String(flagValues[flag.name] ?? "")}
          onChange={(e) =>
            setFlagValues((prev) => ({ ...prev, [flag.name]: e.target.value }))
          }
          placeholder={
            flag.default ? `Varsayılan: ${flag.default}` : `${flag.type} değeri`
          }
          className="h-8 text-xs font-mono"
        />
        {flag.description ? (
          <p className="text-[11px] text-muted-foreground">
            {flag.description}
          </p>
        ) : null}
      </div>
    );
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <datalist id={ACCOUNT_DATALIST_ID}>
        {accounts.map((acc) => (
          <option key={acc.email} value={acc.email} />
        ))}
      </datalist>

      {/* Header + Search */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            Komut Merkezi
          </h1>
          <p className="text-xs text-muted-foreground">
            <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
              anti --help
            </code>{" "}
            üzerinden dinamik yüklenen CLI komutlarını doğrudan çalıştırın veya yapılandırın.
          </p>
        </div>

        <div className="flex w-full items-center gap-2 sm:w-auto">
          <div className="relative flex-1 sm:w-60">
            <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-muted-foreground" />
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Komut ara..."
              className="h-8 pl-8 text-xs"
            />
          </div>
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="icon"
                onClick={() => void onRefreshCommands(true)}
                disabled={loadingCommands}
                aria-label="Komut listesini yenile"
                className="h-8 w-8 shrink-0"
              >
                <RefreshCw
                  className={cn(
                    "h-3.5 w-3.5",
                    loadingCommands && "animate-spin",
                  )}
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Komut listesini yeniden tara</TooltipContent>
          </Tooltip>
        </div>
      </div>

      {/* Category Filter Pills */}
      <div className="flex flex-wrap items-center gap-1.5">
        {categories.map((cat) => (
          <button
            key={cat}
            type="button"
            onClick={() => setActiveCategory(cat)}
            className={cn(
              "rounded-md border px-2.5 py-1 text-xs font-medium transition-colors",
              activeCategory === cat
                ? "border-primary/40 bg-primary/15 text-primary"
                : "border-border bg-surface text-muted-foreground hover:bg-accent hover:text-foreground",
            )}
          >
            {cat}
          </button>
        ))}
      </div>

      {/* Command Grid */}
      {loadingCommands && commands.length === 0 ? (
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
          <Skeleton className="h-20 w-full" />
          <Skeleton className="h-20 w-full" />
          <Skeleton className="h-20 w-full" />
          <Skeleton className="h-20 w-full" />
          <Skeleton className="h-20 w-full" />
          <Skeleton className="h-20 w-full" />
        </div>
      ) : commandsError && commands.length === 0 ? (
        <div className="flex flex-col items-center justify-center gap-3 rounded-lg border border-destructive/35 bg-destructive/10 px-4 py-8 text-center text-xs">
          <div className="flex items-center gap-2 font-medium text-destructive">
            <AlertTriangle className="h-4 w-4 shrink-0" />
            <span>Komut listesi yüklenemedi</span>
          </div>
          <p className="selectable max-w-md text-[11px] text-muted-foreground">
            {commandsError}
          </p>
          <Button
            variant="outline"
            size="sm"
            onClick={() => void onRefreshCommands(true)}
            disabled={loadingCommands}
            className="gap-1.5"
          >
            <RefreshCw
              className={cn("h-3.5 w-3.5", loadingCommands && "animate-spin")}
            />
            <span>Tekrar Dene</span>
          </Button>
        </div>
      ) : filteredCommands.length === 0 ? (
        <div className="rounded-lg border border-dashed border-border bg-surface/60 px-4 py-8 text-center text-xs text-muted-foreground">
          Arama kriterlerinize uygun komut bulunamadı.
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
          {filteredCommands.map((cmd) => {
            const isSelected = detail?.name === cmd.name;
            return (
              <div
                key={cmd.name}
                className={cn(
                  "flex items-stretch justify-between gap-2 rounded-lg border bg-surface p-2.5 transition-colors",
                  isSelected
                    ? "border-primary/50 bg-surface-elevated"
                    : "border-border hover:border-border/90 hover:bg-surface-elevated/40",
                )}
              >
                <button
                  type="button"
                  disabled={terminal.status === "running" && !cmd.needs_args}
                  onClick={() => handleCardPrimaryClick(cmd)}
                  className="flex min-w-0 flex-1 flex-col justify-between text-left focus-visible:outline-none"
                >
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="font-mono text-xs font-semibold text-foreground">
                      {cmd.name}
                    </span>
                    <RiskBadge command={cmd.name} compact />
                    {cmd.dangerous ? (
                      <Badge variant="destructive" className="h-4 px-1 text-[9px]">
                        Onaylı
                      </Badge>
                    ) : null}
                    {cmd.long_running ? (
                      <Badge variant="warning" className="h-4 px-1 text-[9px]">
                        Canlı
                      </Badge>
                    ) : null}
                    {cmd.needs_args ? (
                      <Badge variant="secondary" className="h-4 px-1 text-[9px]">
                        Form
                      </Badge>
                    ) : null}
                  </div>
                  <p className="mt-1 line-clamp-2 text-[11px] leading-snug text-muted-foreground">
                    {cmd.description || cmd.category}
                  </p>
                </button>

                <div className="flex shrink-0 flex-col items-end justify-between gap-1">
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon"
                        onClick={() => void openCommandConfig(cmd.name)}
                        aria-label={`${cmd.name} parametrelerini aç`}
                        className="h-7 w-7 text-muted-foreground hover:text-foreground"
                      >
                        <SlidersHorizontal className="h-3.5 w-3.5" />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>Parametre ve bayrak formu</TooltipContent>
                  </Tooltip>

                  {!cmd.needs_args ? (
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          disabled={terminal.status === "running"}
                          onClick={() =>
                            executeWithOptionalConfirm(cmd.name, cmd.dangerous)
                          }
                          aria-label={`${cmd.name} çalıştır`}
                          className="h-7 w-7 text-primary hover:bg-primary/15"
                        >
                          <Play className="h-3.5 w-3.5" />
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>Hemen çalıştır</TooltipContent>
                    </Tooltip>
                  ) : null}
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* Inline Parameter & Flag Form */}
      {loadingDetail ? (
        <Card className="border-border bg-surface">
          <CardContent className="flex items-center gap-2 p-4 text-xs text-muted-foreground">
            <Loader2 className="h-4 w-4 animate-spin text-primary" />
            <span>Komut parametreleri yükleniyor...</span>
          </CardContent>
        </Card>
      ) : detail ? (
        <Card className="border-primary/35 bg-surface">
          <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-2 pb-3">
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <CardTitle className="font-mono text-sm">
                  anti {detail.name}
                </CardTitle>
                <RiskBadge command={detail.name} />
                {detail.aliases?.map((al) => (
                  <Badge key={al} variant="outline" className="h-5 px-1.5 text-[10px] font-mono">
                    {al}
                  </Badge>
                ))}
                {detail.dangerous ? (
                  <Badge variant="destructive" className="h-5 gap-1 px-1.5 text-[10px]">
                    <AlertTriangle className="h-3 w-3" />
                    Tehlikeli
                  </Badge>
                ) : null}
                {detail.long_running ? (
                  <Badge variant="warning" className="h-5 gap-1 px-1.5 text-[10px]">
                    <Clock className="h-3 w-3" />
                    Uzun Süren
                  </Badge>
                ) : null}
              </div>
              <p className="text-xs text-muted-foreground">
                {detail.description}
              </p>
              {detail.usage ? (
                <code className="selectable block font-mono text-[11px] text-primary/90">
                  {detail.usage}
                </code>
              ) : null}
            </div>

            <Button
              variant="ghost"
              size="icon"
              onClick={() => setDetail(null)}
              aria-label="Formu kapat"
              className="h-7 w-7 shrink-0"
            >
              <X className="h-3.5 w-3.5" />
            </Button>
          </CardHeader>

          <CardContent>
            <form onSubmit={handleSubmitForm} className="space-y-4">
              {/* Positional Arguments */}
              {detail.args && detail.args.length > 0 ? (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  {detail.args.map((arg, idx) => (
                    <div key={`${arg.name}-${idx}`} className="space-y-1">
                      <label className="flex items-center gap-1 text-xs font-medium text-foreground">
                        <span className="font-mono">{arg.name}</span>
                        {arg.required ? (
                          <span className="text-destructive">*</span>
                        ) : (
                          <span className="text-[10px] text-muted-foreground">
                            (isteğe bağlı)
                          </span>
                        )}
                      </label>
                      <Input
                        list={
                          isAccountArgName(arg.name)
                            ? ACCOUNT_DATALIST_ID
                            : undefined
                        }
                        value={argValues[idx] ?? ""}
                        onChange={(e) =>
                          setArgValues((prev) => {
                            const next = [...prev];
                            next[idx] = e.target.value;
                            return next;
                          })
                        }
                        placeholder={arg.raw}
                        className="h-8 font-mono text-xs"
                      />
                    </div>
                  ))}
                </div>
              ) : null}

              {/* Command Flags */}
              {commandFlags.length > 0 ? (
                <div className="space-y-2">
                  <div className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                    Komut Bayrakları
                  </div>
                  <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                    {commandFlags.map(renderFlagField)}
                  </div>
                </div>
              ) : null}

              {/* Global Flags Collapsible */}
              {globalFlags.length > 0 ? (
                <div>
                  <button
                    type="button"
                    onClick={() => setShowGlobalFlags((v) => !v)}
                    className="flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground"
                  >
                    {showGlobalFlags ? (
                      <ChevronDown className="h-3.5 w-3.5" />
                    ) : (
                      <ChevronRight className="h-3.5 w-3.5" />
                    )}
                    <span>Genel Bayraklar ({globalFlags.length})</span>
                  </button>
                  {showGlobalFlags ? (
                    <div className="mt-2 grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                      {globalFlags.map(renderFlagField)}
                    </div>
                  ) : null}
                </div>
              ) : null}

              {/* Raw Help Preview */}
              {detail.raw_help ? (
                <div>
                  <button
                    type="button"
                    onClick={() => setShowRawHelp((v) => !v)}
                    className="flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground"
                  >
                    {showRawHelp ? (
                      <ChevronDown className="h-3.5 w-3.5" />
                    ) : (
                      <ChevronRight className="h-3.5 w-3.5" />
                    )}
                    <span>Ham Yardım Çıktısı (--help)</span>
                  </button>
                  {showRawHelp ? (
                    <pre className="selectable mt-2 max-h-40 overflow-auto rounded-md border border-border bg-surface-sunken p-2.5 font-mono text-[11px] text-muted-foreground">
                      {detail.raw_help}
                    </pre>
                  ) : null}
                </div>
              ) : null}

              <div className="flex items-center justify-end gap-2 pt-1">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setDetail(null)}
                >
                  Kapat
                </Button>
                <Button
                  type="submit"
                  size="sm"
                  disabled={terminal.status === "running"}
                  variant={detail.dangerous ? "destructive" : "default"}
                  className="gap-1.5"
                >
                  <Play className="h-3.5 w-3.5" />
                  <span>Çalıştır</span>
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>
      ) : null}

      {/* Integrated Live Terminal Output */}
      <LiveTerminal
        terminal={terminal}
        onStop={onStopJob}
        onClear={onClearTerminal}
        className="min-h-[220px] flex-1"
      />
    </div>
  );
}
