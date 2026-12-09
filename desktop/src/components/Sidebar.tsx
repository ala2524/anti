import { motion } from "framer-motion";
import {
  AlertTriangle,
  Bookmark,
  CheckCircle2,
  FolderCog,
  Terminal,
  Users,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Separator } from "@/components/ui/separator";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  NAV_ITEMS,
  findActiveTargetAccounts,
  type NavTabId,
} from "@/components/shared";
import type { AccountSummary, InfoResponse } from "@/lib/types";
import { cn } from "@/lib/utils";

interface SidebarProps {
  activeTab: NavTabId;
  onSelectTab: (tab: NavTabId) => void;
  accounts: AccountSummary[];
  info: InfoResponse | null;
}

const TAB_ICONS: Record<NavTabId, typeof Users> = {
  setup: FolderCog,
  accounts: Users,
  commands: Terminal,
  aliases: Bookmark,
};

export function Sidebar({
  activeTab,
  onSelectTab,
  accounts,
  info,
}: SidebarProps) {
  const { cli, ide } = findActiveTargetAccounts(accounts);

  const pathBadgeVariant = !info
    ? "secondary"
    : !info.path_supported
      ? "outline"
      : info.path_installed
        ? "success"
        : "warning";

  const pathBadgeText = !info
    ? "PATH..."
    : !info.path_supported
      ? "PATH N/A"
      : info.path_installed
        ? "PATH Kurulu"
        : "PATH Eksik";

  return (
    <aside className="flex w-52 shrink-0 flex-col justify-between border-r border-border bg-surface/75 p-2.5 lg:w-56">
      <nav aria-label="Ana menü" className="space-y-1">
        {NAV_ITEMS.map((item) => {
          const Icon = TAB_ICONS[item.id];
          const isActive = activeTab === item.id;

          return (
            <Tooltip key={item.id}>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  onClick={() => onSelectTab(item.id)}
                  className={cn(
                    "relative flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-2 text-left text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                    isActive
                      ? "text-foreground"
                      : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
                  )}
                >
                  {isActive ? (
                    <motion.div
                      layoutId="sidebar-active-pill"
                      transition={{
                        type: "spring",
                        stiffness: 440,
                        damping: 36,
                      }}
                      className="absolute inset-0 rounded-md border border-border bg-surface-elevated shadow-sm"
                    />
                  ) : null}

                  <span className="relative z-10 flex min-w-0 items-center gap-2">
                    <Icon
                      className={cn(
                        "h-4 w-4 shrink-0 transition-colors",
                        isActive ? "text-primary" : "text-muted-foreground",
                      )}
                    />
                    <span className="truncate">{item.label}</span>
                  </span>

                  <span className="relative z-10 flex shrink-0 items-center gap-1">
                    {item.id === "setup" && info?.path_supported && !info.path_installed ? (
                      <span
                        className="h-2 w-2 rounded-full bg-warning"
                        title="PATH kurulumu önerilir"
                      />
                    ) : null}
                    {item.id === "accounts" && accounts.length > 0 ? (
                      <span className="rounded bg-surface-sunken px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                        {accounts.length}
                      </span>
                    ) : null}
                    <kbd className="hidden rounded border border-border/80 bg-surface-sunken px-1 py-0.5 font-mono text-[10px] text-muted-foreground lg:inline-block">
                      {item.shortcut}
                    </kbd>
                  </span>
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">
                {item.label} ({item.shortcut})
              </TooltipContent>
            </Tooltip>
          );
        })}
      </nav>

      {/* Bottom Status Card */}
      <div className="mt-4 space-y-2 rounded-lg border border-border bg-surface-elevated/60 p-2.5">
        <div className="flex items-center justify-between gap-1.5">
          <span className="whitespace-nowrap text-[10.5px] font-semibold uppercase tracking-wider text-muted-foreground">
            Aktif Oturum
          </span>
          <button
            type="button"
            onClick={() => onSelectTab("setup")}
            className="shrink-0 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring rounded"
          >
            <Badge variant={pathBadgeVariant} className="h-5 whitespace-nowrap px-1.5 text-[10px]">
              {info?.path_installed ? (
                <CheckCircle2 className="h-2.5 w-2.5" />
              ) : info?.path_supported ? (
                <AlertTriangle className="h-2.5 w-2.5" />
              ) : null}
              {pathBadgeText}
            </Badge>
          </button>
        </div>

        <Separator className="bg-border/70" />

        <div className="space-y-2 text-xs">
          <div className="space-y-0.5">
            <div className="flex items-center justify-between gap-1">
              <span className="text-[11px] font-medium text-muted-foreground">
                CLI (agy)
              </span>
              {cli ? (
                <Badge variant="default" className="h-4 px-1 text-[9px]">
                  cli
                </Badge>
              ) : null}
            </div>
            <p
              title={cli?.email ?? "Seçili hesap yok"}
              className="selectable truncate font-mono text-[11px] text-foreground"
            >
              {cli?.email ?? "Seçili değil"}
            </p>
          </div>

          <div className="space-y-0.5">
            <div className="flex items-center justify-between gap-1">
              <span className="text-[11px] font-medium text-muted-foreground">
                IDE
              </span>
              {ide ? (
                <Badge variant="secondary" className="h-4 px-1 text-[9px]">
                  ide
                </Badge>
              ) : null}
            </div>
            <p
              title={ide?.email ?? "Seçili hesap yok"}
              className="selectable truncate font-mono text-[11px] text-foreground"
            >
              {ide?.email ?? "Seçili değil"}
            </p>
          </div>
        </div>

        {info && !info.anti_found ? (
          <div className="rounded-md border border-destructive/30 bg-destructive/10 px-2 py-1.5 text-[11px] leading-snug text-destructive">
            <code className="rounded bg-destructive/15 px-1 py-0.5 font-semibold">
              anti
            </code>{" "}
            CLI ikili dosyası bulunamadı.
          </div>
        ) : null}
      </div>
    </aside>
  );
}
