import * as React from "react";
import {
  Check,
  Copy,
  Square,
  Terminal,
  Trash2,
  X,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useToast } from "@/components/ui/toast";
import {
  copyToClipboard,
  stripAnsi,
  type TerminalJobState,
} from "@/components/shared";
import { cn } from "@/lib/utils";

interface LiveTerminalProps {
  terminal: TerminalJobState;
  onStop: () => void;
  onClear: () => void;
  onClose?: () => void;
  className?: string;
  bodyClassName?: string;
  title?: string;
}

export function LiveTerminal({
  terminal,
  onStop,
  onClear,
  onClose,
  className,
  bodyClassName,
  title = "Canlı Terminal Çıktısı",
}: LiveTerminalProps) {
  const { toast } = useToast();
  const scrollRef = React.useRef<HTMLPreElement | null>(null);
  const [copied, setCopied] = React.useState(false);

  const cleanOutput = React.useMemo(
    () => stripAnsi(terminal.output),
    [terminal.output],
  );

  React.useEffect(() => {
    const el = scrollRef.current;
    if (el) {
      el.scrollTop = el.scrollHeight;
    }
  }, [cleanOutput]);

  const handleCopy = async () => {
    if (!cleanOutput) {
      return;
    }
    const ok = await copyToClipboard(cleanOutput);
    if (ok) {
      setCopied(true);
      toast({
        title: "Çıktı kopyalandı",
        variant: "success",
        durationMs: 2000,
      });
      window.setTimeout(() => setCopied(false), 1800);
    }
  };

  const statusMeta = (() => {
    switch (terminal.status) {
      case "running":
        return { label: "Çalışıyor", variant: "default" as const };
      case "success":
        return {
          label: `Tamamlandı (${terminal.exitCode ?? 0})`,
          variant: "success" as const,
        };
      case "stopped":
        return { label: "Durduruldu", variant: "warning" as const };
      case "error":
        return {
          label:
            terminal.exitCode !== null
              ? `Hata (${terminal.exitCode})`
              : "Hata",
          variant: "destructive" as const,
        };
      default:
        return { label: "Hazır", variant: "secondary" as const };
    }
  })();

  return (
    <div
      className={cn(
        "flex min-h-0 flex-col overflow-hidden rounded-lg border border-border bg-surface shadow-sm",
        className,
      )}
    >
      {/* Header Bar */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-surface-elevated/70 px-3 py-2">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <Terminal className="h-3.5 w-3.5 shrink-0 text-primary" />
          <span className="shrink-0 text-xs font-semibold text-foreground">
            {title}
          </span>
          <Badge variant={statusMeta.variant} className="h-5 shrink-0 px-1.5 text-[10px]">
            {terminal.status === "running" ? (
              <span className="mr-0.5 inline-block h-1.5 w-1.5 animate-pulse rounded-full bg-current" />
            ) : null}
            {statusMeta.label}
          </Badge>
          {terminal.commandLine ? (
            <code className="selectable hidden truncate rounded bg-surface-sunken px-2 py-0.5 font-mono text-[11px] text-muted-foreground sm:inline-block">
              $ {terminal.commandLine}
            </code>
          ) : null}
        </div>

        <div className="flex shrink-0 items-center gap-1">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                onClick={onStop}
                disabled={terminal.status !== "running"}
                className="h-7 gap-1 px-2 text-xs text-destructive hover:text-destructive disabled:opacity-40"
              >
                <Square className="h-3 w-3 fill-current" />
                <span>Durdur</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Çalışan işlemi durdur</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="sm"
                onClick={handleCopy}
                disabled={!cleanOutput}
                className="h-7 gap-1 px-2 text-xs"
              >
                {copied ? (
                  <Check className="h-3.5 w-3.5 text-success" />
                ) : (
                  <Copy className="h-3.5 w-3.5" />
                )}
                <span>Kopyala</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Terminal çıktısını kopyala</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="sm"
                onClick={onClear}
                disabled={!cleanOutput && terminal.status !== "running"}
                className="h-7 gap-1 px-2 text-xs"
              >
                <Trash2 className="h-3.5 w-3.5" />
                <span>Temizle</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Terminal çıktısını temizle</TooltipContent>
          </Tooltip>

          {onClose ? (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={onClose}
                  aria-label="Paneli kapat"
                  className="h-7 w-7"
                >
                  <X className="h-3.5 w-3.5" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Paneli gizle</TooltipContent>
            </Tooltip>
          ) : null}
        </div>
      </div>

      {/* Command line preview on narrow viewports */}
      {terminal.commandLine ? (
        <div className="selectable border-b border-border/60 bg-surface-sunken/70 px-3 py-1 font-mono text-[11px] text-muted-foreground sm:hidden">
          $ {terminal.commandLine}
        </div>
      ) : null}

      {/* Monospace Output Area */}
      <pre
        ref={scrollRef}
        className={cn(
          "selectable min-h-[160px] flex-1 overflow-auto whitespace-pre-wrap break-words bg-surface-sunken p-3 font-mono text-xs leading-relaxed text-foreground",
          bodyClassName,
        )}
      >
        {cleanOutput ? (
          cleanOutput
        ) : (
          <span className="text-muted-foreground/70">
            {terminal.status === "running"
              ? "Çıktı bekleniyor..."
              : "Henüz çıktı yok. Bir komut çalıştırdığınızda canlı çıktı burada akar."}
          </span>
        )}
      </pre>
    </div>
  );
}
