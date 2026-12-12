import { motion } from "framer-motion";
import {
  Cpu,
  Layers,
  Loader2,
  Moon,
  Power,
  Search,
  Server,
  Sun,
  Terminal,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { bridge } from "@/lib/bridge";
import { useTheme } from "@/lib/theme";
import type {
  AppControlAction,
  AppStatusResponse,
  GatewayProxyStatus,
  InfoResponse,
  TopWorkspaceMode,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface TitlebarProps {
  topMode: TopWorkspaceMode;
  onChangeTopMode: (mode: TopWorkspaceMode) => void;
  info: InfoResponse | null;
  appStatus: AppStatusResponse | null;
  appBusy: boolean;
  onControlApp: (action: AppControlAction) => void;
  proxyStatus: GatewayProxyStatus | null;
  proxyBusy: boolean;
  onToggleProxy: () => void;
  gatewayConnectionCount: number;
  onOpenCommandPalette: () => void;
  onRequestClose?: () => void;
}

export function Titlebar({
  topMode,
  onChangeTopMode,
  info,
  appStatus,
  appBusy,
  onControlApp,
  proxyStatus,
  proxyBusy,
  onToggleProxy,
  gatewayConnectionCount,
  onOpenCommandPalette,
  onRequestClose,
}: TitlebarProps) {
  const { theme, toggleTheme } = useTheme();

  const cliVersionLabel = info?.cli_version
    ? info.cli_version.replace(/^anti\s+/i, "")
    : info && !info.anti_found
      ? "CLI Yok"
      : null;

  const proxyRunning = Boolean(proxyStatus?.running);
  const proxyPort = proxyStatus?.port || 20128;

  return (
    <header className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border bg-surface/90 px-3 fluent-glass">
      {/* Left: Brand + Top-Level Mode Switcher */}
      <div className="flex min-w-0 items-center gap-2.5">
        <div className="flex min-w-0 items-center gap-2">
          <div className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-primary/15 text-primary ring-1 ring-primary/25">
            <Terminal className="h-3.5 w-3.5" />
          </div>
          <span className="text-sm font-semibold tracking-tight text-foreground">
            anti
          </span>
          {info?.gui_version ? (
            <span className="hidden text-[11px] font-mono text-muted-foreground xl:inline">
              {info.gui_version}
            </span>
          ) : null}
          {cliVersionLabel ? (
            <Badge
              variant={info?.anti_found ? "secondary" : "destructive"}
              className="hidden h-5 px-1.5 text-[10px] font-mono xl:inline-flex"
            >
              CLI {cliVersionLabel}
            </Badge>
          ) : null}
          {info ? (
            <Badge
              variant={info.portable ? "default" : "outline"}
              className="hidden h-5 px-1.5 text-[10px] lg:inline-flex"
            >
              {info.portable ? "Taşınabilir" : "Standart"}
            </Badge>
          ) : null}
        </div>

        {/* Top-Level Workspace Tabs */}
        <nav
          aria-label="Çalışma Alanı Modu"
          className="flex items-center gap-0.5 rounded-lg border border-border bg-surface-sunken/80 p-0.5"
        >
          {(
            [
              {
                id: "antigravity" as TopWorkspaceMode,
                label: "Antigravity",
                Icon: Layers,
              },
              {
                id: "gateway" as TopWorkspaceMode,
                label: "API Gateway",
                Icon: Cpu,
              },
            ] as const
          ).map(({ id, label, Icon }) => {
            const active = topMode === id;
            return (
              <button
                key={id}
                type="button"
                onClick={() => onChangeTopMode(id)}
                className={cn(
                  "relative flex h-6 items-center gap-1.5 rounded-md px-2.5 text-[11px] font-medium transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                  active
                    ? "text-foreground"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {active ? (
                  <motion.span
                    layoutId="titlebar-top-mode-pill"
                    transition={{ type: "spring", stiffness: 460, damping: 36 }}
                    className="absolute inset-0 rounded-md border border-border bg-surface-elevated shadow-sm"
                  />
                ) : null}
                <Icon
                  className={cn(
                    "relative z-10 h-3 w-3 shrink-0",
                    active ? "text-primary" : "text-muted-foreground",
                  )}
                />
                <span className="relative z-10 whitespace-nowrap">{label}</span>
                {id === "gateway" && proxyRunning ? (
                  <span
                    className="relative z-10 h-1.5 w-1.5 rounded-full bg-emerald-500"
                    title={`Proxy aktif (${proxyStatus?.base_url})`}
                  />
                ) : id === "gateway" && gatewayConnectionCount > 0 ? (
                  <span className="relative z-10 rounded bg-surface px-1 font-mono text-[9.5px] text-muted-foreground">
                    {gatewayConnectionCount}
                  </span>
                ) : null}
              </button>
            );
          })}
        </nav>
      </div>

      {/* Center: Command Palette Search Trigger */}
      <div className="flex flex-1 justify-center px-1">
        <Tooltip>
          <TooltipTrigger asChild>
            <button
              type="button"
              onClick={onOpenCommandPalette}
              className="group flex h-7 w-full max-w-[230px] items-center justify-between gap-2 rounded-md border border-border bg-surface-sunken/80 px-2.5 text-xs text-muted-foreground transition-colors hover:border-primary/40 hover:bg-surface-elevated hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
            >
              <span className="flex min-w-0 items-center gap-1.5 truncate">
                <Search className="h-3.5 w-3.5 shrink-0 text-muted-foreground group-hover:text-primary" />
                <span className="truncate">Ara...</span>
              </span>
              <kbd className="hidden shrink-0 rounded border border-border bg-surface px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground sm:inline-block">
                Ctrl+K
              </kbd>
            </button>
          </TooltipTrigger>
          <TooltipContent side="bottom">
            Komut Paletini Aç (Ctrl+K)
          </TooltipContent>
        </Tooltip>
      </div>

      {/* Right: Gateway Proxy Toggle + Antigravity Toggle + Theme Toggle + Server Shutdown */}
      <div className="flex shrink-0 items-center gap-1">
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant="outline"
              size="sm"
              disabled={proxyBusy}
              onClick={onToggleProxy}
              className={cn(
                "h-7 gap-1.5 px-2 text-[11px] font-medium",
                proxyRunning
                  ? "border-emerald-500/45 bg-emerald-500/10 text-foreground hover:border-destructive/40 hover:bg-destructive/10 hover:text-destructive"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              {proxyBusy ? (
                <Loader2 className="h-3 w-3 animate-spin" />
              ) : (
                <span
                  className={cn(
                    "h-2 w-2 rounded-full",
                    proxyRunning ? "bg-emerald-500" : "bg-muted-foreground/50",
                  )}
                />
              )}
              <Server className="hidden h-3 w-3 sm:inline" />
              <span className="whitespace-nowrap font-mono">
                GW :{proxyPort}
              </span>
            </Button>
          </TooltipTrigger>
          <TooltipContent side="bottom">
            {proxyRunning
              ? `Yerel API Gateway aktif (${proxyStatus?.base_url}). Durdurmak için tıklayın.`
              : `Yerel OpenAI-uyumlu API Gateway'i (127.0.0.1:${proxyPort}) başlat`}
          </TooltipContent>
        </Tooltip>

        {appStatus ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={appBusy || (!appStatus.available && !appStatus.running)}
                onClick={() =>
                  onControlApp(appStatus.running ? "stop" : "start")
                }
                className={cn(
                  "mr-1 h-7 gap-1.5 px-2 text-[11px] font-medium",
                  appStatus.running
                    ? "border-success/40 bg-success/10 text-foreground hover:bg-destructive/10 hover:text-destructive hover:border-destructive/40"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {appBusy ? (
                  <Loader2 className="h-3 w-3 animate-spin" />
                ) : (
                  <span
                    className={cn(
                      "h-2 w-2 rounded-full",
                      appStatus.running
                        ? "bg-success"
                        : appStatus.available
                          ? "bg-muted-foreground/60"
                          : "bg-destructive/50",
                    )}
                  />
                )}
                <Power className="hidden h-3 w-3 sm:inline" />
                <span className="whitespace-nowrap">
                  {appStatus.running
                    ? "IDE Açık"
                    : appStatus.available
                      ? "IDE Aç"
                      : "IDE Yok"}
                </span>
              </Button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              {appStatus.running
                ? `Antigravity IDE çalışıyor (${appStatus.process_count} süreç). Kapatmak için tıklayın.`
                : appStatus.available
                  ? `Antigravity IDE'yi başlat (${appStatus.exe_path}).`
                  : "Antigravity IDE kurulumu bulunamadı"}
            </TooltipContent>
          </Tooltip>
        ) : null}

        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant="ghost"
              size="icon"
              onClick={toggleTheme}
              aria-label="Temayı değiştir"
              className="mr-1 h-7 w-7 text-muted-foreground hover:text-foreground"
            >
              {theme === "dark" ? (
                <Sun className="h-3.5 w-3.5" />
              ) : (
                <Moon className="h-3.5 w-3.5" />
              )}
            </Button>
          </TooltipTrigger>
          <TooltipContent side="bottom">
            {theme === "dark" ? "Açık Tema" : "Koyu Tema"} (Ctrl+Shift+L)
          </TooltipContent>
        </Tooltip>

        <div className="flex h-10 items-stretch -mr-3">
          <Tooltip>
            <TooltipTrigger asChild>
              <button
                type="button"
                onClick={() => {
                  if (onRequestClose) {
                    onRequestClose();
                  } else {
                    void bridge.window.close();
                  }
                }}
                aria-label="Kapat"
                className="flex w-11 items-center justify-center text-muted-foreground transition-colors hover:bg-destructive hover:text-destructive-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                <svg
                  width="10"
                  height="10"
                  viewBox="0 0 10 10"
                  fill="none"
                  aria-hidden="true"
                >
                  <path
                    d="M1.5 1.5L8.5 8.5M8.5 1.5L1.5 8.5"
                    stroke="currentColor"
                    strokeWidth="1.2"
                  />
                </svg>
              </button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              {info?.tray_active
                ? "anti-gui ve API Proxy'yi tamamen kapat (arka planda sistem tepsisinde çalışmaya devam etmesi için yalnızca pencereyi kapatın)"
                : "anti-gui sunucusunu güvenle kapat"}
            </TooltipContent>
          </Tooltip>
        </div>
      </div>
    </header>
  );
}
