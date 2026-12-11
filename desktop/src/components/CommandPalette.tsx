import * as React from "react";
import {
  ArrowRight,
  ArrowRightLeft,
  FolderOpen,
  LogIn,
  Moon,
  RefreshCw,
  Search,
  Sun,
  Terminal,
  TerminalSquare,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  NAV_ITEMS,
  getAccountAuthState,
  getTierMeta,
  type NavTabId,
} from "@/components/shared";
import { useTheme } from "@/lib/theme";
import type { AccountSummary, CommandSpec, InfoResponse, TopWorkspaceMode } from "@/lib/types";
import { cn } from "@/lib/utils";

interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  commands: CommandSpec[];
  accounts: AccountSummary[];
  info: InfoResponse | null;
  onNavigate: (tab: NavTabId) => void;
  onSwitchTopMode?: (mode: TopWorkspaceMode) => void;
  onOpenCodexLogin?: () => void;
  onSelectCliCommand: (cmd: CommandSpec) => void;
  onQuickSwitchCLI: (email: string) => void;
  onQuickLoginEmail: (email: string) => void;
  onRefreshAccounts: () => void;
  onInstallPath: () => void;
  onOpenFolder: () => void;
  onQuickLogin?: () => void;
}

interface PaletteItem {
  id: string;
  group: "Hesaplar (Hızlı Geçiş)" | "Ekranlar" | "Hızlı İşlemler" | "CLI Komutları";
  title: string;
  subtitle: string;
  shortcut?: string;
  badge?: string;
  badgeVariant?: "default" | "secondary" | "destructive" | "warning";
  tierPill?: { label: string; className: string };
  icon: "account" | "login" | "nav" | "theme" | "refresh" | "path" | "folder" | "cli";
  keywords: string;
  onSelect: () => void;
}

export function CommandPalette({
  open,
  onOpenChange,
  commands,
  accounts,
  info,
  onNavigate,
  onSwitchTopMode,
  onOpenCodexLogin,
  onSelectCliCommand,
  onQuickSwitchCLI,
  onQuickLoginEmail,
  onRefreshAccounts,
  onInstallPath,
  onOpenFolder,
  onQuickLogin,
}: CommandPaletteProps) {
  const { theme, toggleTheme } = useTheme();
  const [query, setQuery] = React.useState("");
  const [activeIndex, setActiveIndex] = React.useState(0);
  const inputRef = React.useRef<HTMLInputElement | null>(null);
  const listRef = React.useRef<HTMLDivElement | null>(null);

  React.useEffect(() => {
    if (open) {
      setQuery("");
      setActiveIndex(0);
      window.setTimeout(() => inputRef.current?.focus(), 20);
    }
  }, [open]);

  const allItems = React.useMemo<PaletteItem[]>(() => {
    const items: PaletteItem[] = [];

    for (const acc of accounts) {
      const authState = getAccountAuthState(acc);
      const tierMeta = getTierMeta(acc.tier);
      const h5 = typeof acc.five_hour_remaining_pct === "number" ? `5s %${acc.five_hour_remaining_pct}` : null;
      const wk = typeof acc.weekly_remaining_pct === "number" ? `Hf %${acc.weekly_remaining_pct}` : null;
      const quotaText = [h5, wk].filter(Boolean).join(" · ") || "Önbellek";

      items.push({
        id: `acc-${acc.email}`,
        group: "Hesaplar (Hızlı Geçiş)",
        title: acc.email,
        subtitle:
          authState === "pending_login"
            ? "Giriş bekliyor — Enter ile Google OAuth ekranını aç"
            : authState === "reauth_required"
              ? "Tekrar giriş gerekiyor — Enter ile OAuth yenile"
              : `${quotaText} · Hızlı CLI Geçişi (Düşük Risk, IDE kapatılmaz)`,
        badge:
          authState === "pending_login"
            ? "Giriş Bekliyor"
            : authState === "reauth_required"
              ? "Tekrar Giriş"
              : acc.active_cli
                ? "CLI Aktif"
                : "Düşük Risk",
        badgeVariant:
          authState === "pending_login"
            ? "warning"
            : authState === "reauth_required"
              ? "destructive"
              : acc.active_cli
                ? "default"
                : "secondary",
        tierPill: tierMeta
          ? { label: tierMeta.shortLabel, className: tierMeta.pillClass }
          : undefined,
        icon: authState === "pending_login" || authState === "reauth_required" ? "login" : "account",
        keywords: `${acc.email} ${acc.name ?? ""} ${tierMeta?.label ?? ""} ${quotaText} switch geç hesap`,
        onSelect: () => {
          onOpenChange(false);
          if (authState === "pending_login" || authState === "reauth_required") {
            onQuickLoginEmail(acc.email);
          } else {
            onQuickSwitchCLI(acc.email);
          }
        },
      });
    }

    for (const nav of NAV_ITEMS) {
      items.push({
        id: `nav-${nav.id}`,
        group: "Ekranlar",
        title: nav.label,
        subtitle: nav.description,
        shortcut: nav.shortcut,
        icon: "nav",
        keywords: `${nav.label} ${nav.description} ${nav.id}`,
        onSelect: () => {
          onNavigate(nav.id);
          onOpenChange(false);
        },
      });
    }

    if (onSwitchTopMode) {
      items.push({
        id: "action-switch-gateway",
        group: "Ekranlar",
        title: "API Gateway (Codex & OpenAI-Uyumlu Proxy)",
        subtitle: "Codex OAuth, çalışma alanları, yerel API anahtarları ve kullanım logları",
        icon: "nav",
        keywords: "gateway codex openai proxy api key workspace",
        onSelect: () => {
          onSwitchTopMode("gateway");
          onOpenChange(false);
        },
      });
    }

    if (onOpenCodexLogin) {
      items.push({
        id: "action-codex-login",
        group: "Hızlı İşlemler",
        title: "Codex OAuth Hesabı Ekle",
        subtitle: "Mail ve tarayıcı profili seçerek OpenAI Codex hesabı bağla",
        icon: "login",
        keywords: "codex oauth chatgpt login mail workspace",
        onSelect: () => {
          onOpenCodexLogin();
          onOpenChange(false);
        },
      });
    }

    if (onQuickLogin) {
      items.push({
        id: "action-quick-login",
        group: "Hızlı İşlemler",
        title: "Yeni Hesap Ekle (anti login)",
        subtitle: "Tarayıcı üzerinden Google OAuth girişi başlat",
        icon: "cli",
        keywords: "login add hesap giriş oauth ekle",
        onSelect: () => {
          onQuickLogin();
          onOpenChange(false);
        },
      });
    }

    items.push({
      id: "action-theme",
      group: "Hızlı İşlemler",
      title: theme === "dark" ? "Açık Temaya Geç" : "Koyu Temaya Geç",
      subtitle: "Görünüm temasını değiştir",
      shortcut: "Ctrl+Shift+L",
      icon: "theme",
      keywords: "tema theme dark light koyu açık",
      onSelect: () => {
        toggleTheme();
        onOpenChange(false);
      },
    });

    items.push({
      id: "action-refresh-accounts",
      group: "Hızlı İşlemler",
      title: "Hesap Listesini Yenile",
      subtitle: "Kayıtlı hesap ve kota özetini güncelle",
      icon: "refresh",
      keywords: "hesap yenile list accounts refresh",
      onSelect: () => {
        onRefreshAccounts();
        onOpenChange(false);
      },
    });

    items.push({
      id: "action-open-data-folder",
      group: "Hızlı İşlemler",
      title: "Veri Klasörünü Aç",
      subtitle: info?.data_dir ?? "Aktif veri klasörünü dosya yöneticisinde aç",
      icon: "folder",
      keywords: "klasör folder data dir open",
      onSelect: () => {
        onOpenFolder();
        onOpenChange(false);
      },
    });

    if (info?.path_supported && !info.path_installed) {
      items.push({
        id: "action-install-path",
        group: "Hızlı İşlemler",
        title: "anti'yi PATH'e Kur",
        subtitle: "Windows kullanıcı PATH ortam değişkenine ekle",
        icon: "path",
        keywords: "path kur install env windows",
        onSelect: () => {
          onInstallPath();
          onOpenChange(false);
        },
      });
    }

    for (const cmd of commands) {
      items.push({
        id: `cli-${cmd.name}`,
        group: "CLI Komutları",
        title: `anti ${cmd.name}`,
        subtitle: cmd.description || cmd.category,
        badge: cmd.dangerous
          ? "Onaylı"
          : cmd.needs_args
            ? "Parametreli"
            : "Anlık",
        badgeVariant: cmd.dangerous
          ? "destructive"
          : cmd.needs_args
            ? "secondary"
            : "default",
        icon: "cli",
        keywords: `${cmd.name} ${cmd.description} ${cmd.category}`,
        onSelect: () => {
          onOpenChange(false);
          onSelectCliCommand(cmd);
        },
      });
    }

    return items;
  }, [
    accounts,
    commands,
    info?.data_dir,
    info?.path_installed,
    info?.path_supported,
    onInstallPath,
    onNavigate,
    onOpenChange,
    onOpenFolder,
    onQuickLogin,
    onQuickLoginEmail,
    onQuickSwitchCLI,
    onRefreshAccounts,
    onSelectCliCommand,
    theme,
    toggleTheme,
  ]);

  const filtered = React.useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) {
      return allItems;
    }
    return allItems.filter(
      (item) =>
        item.title.toLowerCase().includes(q) ||
        item.subtitle.toLowerCase().includes(q) ||
        item.keywords.toLowerCase().includes(q),
    );
  }, [allItems, query]);

  React.useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  React.useEffect(() => {
    const activeEl = listRef.current?.querySelector<HTMLElement>(
      `[data-palette-index="${activeIndex}"]`,
    );
    activeEl?.scrollIntoView({ block: "nearest" });
  }, [activeIndex]);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setActiveIndex((prev) =>
        filtered.length === 0 ? 0 : (prev + 1) % filtered.length,
      );
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActiveIndex((prev) =>
        filtered.length === 0
          ? 0
          : (prev - 1 + filtered.length) % filtered.length,
      );
    } else if (e.key === "Enter") {
      e.preventDefault();
      const target = filtered[activeIndex];
      if (target) {
        target.onSelect();
      }
    }
  };

  const renderIcon = (icon: PaletteItem["icon"]) => {
    switch (icon) {
      case "account":
        return <ArrowRightLeft className="h-3.5 w-3.5 text-success" />;
      case "login":
        return <LogIn className="h-3.5 w-3.5 text-warning" />;
      case "theme":
        return theme === "dark" ? (
          <Sun className="h-3.5 w-3.5 text-warning" />
        ) : (
          <Moon className="h-3.5 w-3.5 text-primary" />
        );
      case "refresh":
        return <RefreshCw className="h-3.5 w-3.5 text-primary" />;
      case "path":
        return <TerminalSquare className="h-3.5 w-3.5 text-warning" />;
      case "folder":
        return <FolderOpen className="h-3.5 w-3.5 text-primary" />;
      case "cli":
        return <Terminal className="h-3.5 w-3.5 text-muted-foreground" />;
      default:
        return <ArrowRight className="h-3.5 w-3.5 text-primary" />;
    }
  };

  const groups: PaletteItem["group"][] = [
    "Hesaplar (Hızlı Geçiş)",
    "Ekranlar",
    "Hızlı İşlemler",
    "CLI Komutları",
  ];

  let runningIndex = -1;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-xl gap-0 overflow-hidden border-border bg-popover p-0 [&>button]:hidden">
        <DialogTitle className="sr-only">Komut Paleti</DialogTitle>
        <DialogDescription className="sr-only">
          Ekranlar, hızlı işlemler ve CLI komutları arasında arama yapın
        </DialogDescription>

        {/* Search Input */}
        <div className="flex items-center gap-2.5 border-b border-border px-3.5 py-2.5">
          <Search className="h-4 w-4 shrink-0 text-muted-foreground" />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder="Ekran, işlem veya anti komutu yazın..."
            className="selectable h-7 w-full bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
          />
          <kbd className="shrink-0 rounded border border-border bg-surface-sunken px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
            ESC
          </kbd>
        </div>

        {/* Results */}
        <div
          ref={listRef}
          className="max-h-[360px] overflow-y-auto p-2"
        >
          {filtered.length === 0 ? (
            <div className="py-10 text-center text-xs text-muted-foreground">
              &ldquo;{query}&rdquo; ile eşleşen komut veya ekran bulunamadı.
            </div>
          ) : (
            groups.map((groupName) => {
              const groupItems = filtered.filter((i) => i.group === groupName);
              if (groupItems.length === 0) {
                return null;
              }
              return (
                <div key={groupName} className="mb-2 last:mb-0">
                  <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                    {groupName}
                  </div>
                  <div className="space-y-0.5">
                    {groupItems.map((item) => {
                      runningIndex += 1;
                      const idx = runningIndex;
                      const isSelected = idx === activeIndex;

                      return (
                        <button
                          key={item.id}
                          type="button"
                          data-palette-index={idx}
                          onMouseEnter={() => setActiveIndex(idx)}
                          onClick={item.onSelect}
                          className={cn(
                            "flex w-full items-center justify-between gap-3 rounded-md px-2.5 py-2 text-left transition-colors",
                            isSelected
                              ? "bg-accent text-accent-foreground"
                              : "text-foreground/90 hover:bg-accent/60",
                          )}
                        >
                          <div className="flex min-w-0 items-center gap-2.5">
                            <div className="flex h-6 w-6 shrink-0 items-center justify-center rounded border border-border/70 bg-surface-sunken">
                              {renderIcon(item.icon)}
                            </div>
                            <div className="min-w-0">
                              <div className="truncate text-xs font-medium">
                                {item.title}
                              </div>
                              <div className="truncate text-[11px] text-muted-foreground">
                                {item.subtitle}
                              </div>
                            </div>
                          </div>

                          <div className="flex shrink-0 items-center gap-1.5">
                            {item.tierPill ? (
                              <span
                                className={cn(
                                  "rounded border px-1 py-0.5 text-[9px] font-semibold uppercase",
                                  item.tierPill.className,
                                )}
                              >
                                {item.tierPill.label}
                              </span>
                            ) : null}
                            {item.badge ? (
                              <Badge
                                variant={item.badgeVariant ?? "secondary"}
                                className="h-5 px-1.5 text-[10px]"
                              >
                                {item.badge}
                              </Badge>
                            ) : null}
                            {item.shortcut ? (
                              <kbd className="rounded border border-border bg-surface-sunken px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                                {item.shortcut}
                              </kbd>
                            ) : null}
                          </div>
                        </button>
                      );
                    })}
                  </div>
                </div>
              );
            })
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
