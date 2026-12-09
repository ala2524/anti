import * as React from "react";
import { Moon, Search, Sun, Terminal } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { bridge } from "@/lib/bridge";
import { useTheme } from "@/lib/theme";
import type { InfoResponse } from "@/lib/types";

interface TitlebarProps {
  info: InfoResponse | null;
  onOpenCommandPalette: () => void;
}

export function Titlebar({ info, onOpenCommandPalette }: TitlebarProps) {
  const { theme, toggleTheme } = useTheme();
  const [maximized, setMaximized] = React.useState(false);

  React.useEffect(() => {
    let mounted = true;
    void bridge.window.isMaximized().then((val) => {
      if (mounted) {
        setMaximized(val);
      }
    });
    const unlisten = bridge.window.onResized(() => {
      void bridge.window.isMaximized().then((val) => {
        if (mounted) {
          setMaximized(val);
        }
      });
    });
    return () => {
      mounted = false;
      unlisten();
    };
  }, []);

  const handleDragMouseDown = (e: React.MouseEvent<HTMLElement>) => {
    if (e.button !== 0) {
      return;
    }
    const target = e.target as HTMLElement | null;
    if (
      target?.closest(
        "button, input, textarea, select, a, [role='button'], [data-no-drag='true']",
      )
    ) {
      return;
    }
    void bridge.window.startDragging();
  };

  const handleDragDoubleClick = (e: React.MouseEvent<HTMLElement>) => {
    const target = e.target as HTMLElement | null;
    if (
      target?.closest(
        "button, input, textarea, select, a, [role='button'], [data-no-drag='true']",
      )
    ) {
      return;
    }
    void bridge.window.toggleMaximize();
  };

  const cliVersionLabel = info?.cli_version
    ? info.cli_version.replace(/^anti\s+/i, "")
    : info && !info.anti_found
      ? "CLI Yok"
      : null;

  return (
    <header
      data-tauri-drag-region
      onMouseDown={handleDragMouseDown}
      onDoubleClick={handleDragDoubleClick}
      className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border bg-surface/90 px-3 fluent-glass"
    >
      {/* Left: Brand & Version/Mode Badges */}
      <div
        data-tauri-drag-region
        className="flex min-w-0 items-center gap-2"
      >
        <div className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-primary/15 text-primary ring-1 ring-primary/25">
          <Terminal className="h-3.5 w-3.5" />
        </div>
        <span className="text-sm font-semibold tracking-tight text-foreground">
          anti
        </span>
        {info?.gui_version ? (
          <span className="hidden text-[11px] font-mono text-muted-foreground sm:inline">
            {info.gui_version}
          </span>
        ) : null}
        {cliVersionLabel ? (
          <Badge
            variant={info?.anti_found ? "secondary" : "destructive"}
            className="hidden h-5 px-1.5 text-[10px] font-mono md:inline-flex"
          >
            CLI {cliVersionLabel}
          </Badge>
        ) : null}
        {info ? (
          <Badge
            variant={info.portable ? "default" : "outline"}
            className="h-5 px-1.5 text-[10px]"
          >
            {info.portable ? "Taşınabilir" : "Standart"}
          </Badge>
        ) : null}
      </div>

      {/* Center: Command Palette Search Trigger */}
      <div className="flex flex-1 justify-center px-2" data-tauri-drag-region>
        <Tooltip>
          <TooltipTrigger asChild>
            <button
              type="button"
              data-no-drag="true"
              onClick={onOpenCommandPalette}
              className="group flex h-7 w-full max-w-xs items-center justify-between gap-2 rounded-md border border-border bg-surface-sunken/80 px-2.5 text-xs text-muted-foreground transition-colors hover:border-primary/40 hover:bg-surface-elevated hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
            >
              <span className="flex min-w-0 items-center gap-1.5 truncate">
                <Search className="h-3.5 w-3.5 shrink-0 text-muted-foreground group-hover:text-primary" />
                <span className="truncate">Komut veya ekran ara...</span>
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

      {/* Right: Theme Toggle + Windows 11 Fluent Window Controls */}
      <div className="flex shrink-0 items-center" data-no-drag="true">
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
                onClick={() => void bridge.window.minimize()}
                aria-label="Küçült"
                className="flex w-11 items-center justify-center text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                <svg
                  width="10"
                  height="10"
                  viewBox="0 0 10 10"
                  fill="none"
                  aria-hidden="true"
                >
                  <path d="M1 5H9" stroke="currentColor" strokeWidth="1.2" />
                </svg>
              </button>
            </TooltipTrigger>
            <TooltipContent side="bottom">Küçült</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <button
                type="button"
                onClick={() => void bridge.window.toggleMaximize()}
                aria-label={maximized ? "Önceki Boyut" : "Büyüt"}
                className="flex w-11 items-center justify-center text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                {maximized ? (
                  <svg
                    width="10"
                    height="10"
                    viewBox="0 0 10 10"
                    fill="none"
                    aria-hidden="true"
                  >
                    <path
                      d="M3 1.5H8.5V7M1.5 3H7V8.5H1.5V3Z"
                      stroke="currentColor"
                      strokeWidth="1.1"
                    />
                  </svg>
                ) : (
                  <svg
                    width="10"
                    height="10"
                    viewBox="0 0 10 10"
                    fill="none"
                    aria-hidden="true"
                  >
                    <rect
                      x="1.5"
                      y="1.5"
                      width="7"
                      height="7"
                      stroke="currentColor"
                      strokeWidth="1.1"
                    />
                  </svg>
                )}
              </button>
            </TooltipTrigger>
            <TooltipContent side="bottom">
              {maximized ? "Önceki Boyut" : "Büyüt"}
            </TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <button
                type="button"
                onClick={() => void bridge.window.close()}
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
            <TooltipContent side="bottom">Kapat</TooltipContent>
          </Tooltip>
        </div>
      </div>
    </header>
  );
}
