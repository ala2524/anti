import { AlertTriangle, ShieldAlert, ShieldCheck } from "lucide-react";
import { getCommandRiskMeta } from "@/components/shared";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

interface RiskBadgeProps {
  command: string;
  target?: string;
  compact?: boolean;
  className?: string;
}

export function RiskBadge({
  command,
  target,
  compact = false,
  className,
}: RiskBadgeProps) {
  const meta = getCommandRiskMeta(command, target);
  const Icon =
    meta.level === "low"
      ? ShieldCheck
      : meta.level === "medium"
        ? ShieldAlert
        : AlertTriangle;

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className={cn(
            "inline-flex cursor-help items-center gap-1 rounded border px-1.5 py-0.5 text-[10px] font-medium whitespace-nowrap",
            meta.pillClass,
            className,
          )}
        >
          <Icon className="h-3 w-3 shrink-0" />
          <span>{compact ? meta.shortLabel : meta.label}</span>
        </span>
      </TooltipTrigger>
      <TooltipContent className="max-w-xs space-y-1 p-2.5 text-left">
        <p className="text-[11px] font-semibold text-foreground">{meta.label}</p>
        <p className="text-[11px] leading-snug text-muted-foreground">
          {meta.detail}
        </p>
      </TooltipContent>
    </Tooltip>
  );
}
