import type { AccountSummary } from "@/lib/types";

export type NavTabId = "setup" | "accounts" | "commands" | "aliases";

export interface NavItemMeta {
  id: NavTabId;
  label: string;
  shortcut: string;
  description: string;
}

export const NAV_ITEMS: NavItemMeta[] = [
  {
    id: "setup",
    label: "Gereklilikler & PATH",
    shortcut: "Alt+1",
    description: "İlk kurulum, PATH ortam değişkeni, sistem kontrolü ve taşınabilir klasör",
  },
  {
    id: "accounts",
    label: "Hesaplar & Kota",
    shortcut: "Alt+2",
    description: "Tek tuşla Login, Switch, Remove, kalan ve kullanılan kota takibi",
  },
  {
    id: "commands",
    label: "Komut Merkezi",
    shortcut: "Alt+3",
    description: "Dinamik CLI komutları ve canlı terminal",
  },
  {
    id: "aliases",
    label: "Kısayollar & Yedek",
    shortcut: "Alt+4",
    description: "Takma adlar, yedekleme ve klavye kısayolları",
  },
];

export interface KeyboardShortcutSpec {
  keys: string[];
  label: string;
  description: string;
}

export const KEYBOARD_SHORTCUTS: KeyboardShortcutSpec[] = [
  {
    keys: ["Ctrl", "K"],
    label: "Komut Paleti",
    description: "Herhangi bir ekrandan hızlı arama, gezinme ve komut çalıştırma",
  },
  {
    keys: ["Ctrl", "Shift", "L"],
    label: "Tema Değiştir",
    description: "Koyu ve açık tema arasında anında geçiş yapar",
  },
  {
    keys: ["Alt", "1"],
    label: "Gereklilikler & PATH",
    description: "İlk kurulum, PATH ve sistem gereklilikleri ekranına geçer",
  },
  {
    keys: ["Alt", "2"],
    label: "Hesaplar & Kota",
    description: "Hesaplar, tek tuşla geçiş ve kota ekranına geçer",
  },
  {
    keys: ["Alt", "3"],
    label: "Komut Merkezi",
    description: "Komut Merkezi ekranına geçer",
  },
  {
    keys: ["Alt", "4"],
    label: "Kısayollar & Yedek",
    description: "Kısayollar & Yedek ekranına geçer",
  },
  {
    keys: ["Esc"],
    label: "Kapat",
    description: "Açık olan komut paletini veya onay penceresini kapatır",
  },
];

export type TerminalStatus = "idle" | "running" | "success" | "error" | "stopped";

export interface TerminalJobState {
  jobId: string | null;
  commandLine: string;
  output: string;
  status: TerminalStatus;
  exitCode: number | null;
  error: string | null;
}

export const INITIAL_TERMINAL_STATE: TerminalJobState = {
  jobId: null,
  commandLine: "",
  output: "",
  status: "idle",
  exitCode: null,
  error: null,
};

export interface ConfirmOptions {
  title: string;
  description: string;
  commandPreview?: string;
  confirmLabel?: string;
  cancelLabel?: string;
  variant?: "destructive" | "default";
  onConfirm: () => Promise<void> | void;
}

export interface RunCommandOptions {
  command: string;
  args?: string[];
  flags?: Record<string, unknown>;
  confirm?: boolean;
  clearBeforeRun?: boolean;
  showOutputDrawer?: boolean;
  onSuccess?: (output: string) => void;
  onDone?: (exitCode: number, output: string) => void;
}

// eslint-disable-next-line no-control-regex
const ANSI_CSI_OSC_RE = /\x1b(?:\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))/g;

export function stripAnsi(input: string): string {
  return input
    .replace(ANSI_CSI_OSC_RE, "")
    .replace(/\r\n/g, "\n")
    .replace(/\r/g, "\n");
}

export function parseQuotaPercent(raw?: string): number | null {
  if (!raw) {
    return null;
  }
  const cleaned = raw.trim();
  if (!cleaned || cleaned === "-") {
    return null;
  }
  const match = cleaned.match(/(\d+(?:\.\d+)?)/);
  if (!match) {
    return null;
  }
  const val = Math.round(Number(match[1]));
  if (Number.isNaN(val)) {
    return null;
  }
  return Math.max(0, Math.min(100, val));
}

export function parseAccountStatusTags(status?: string): string[] {
  if (!status) {
    return [];
  }
  return status
    .split(",")
    .map((part) => part.trim().toLowerCase())
    .filter(Boolean);
}

export function findActiveTargetAccounts(accounts: AccountSummary[]): {
  cli: AccountSummary | null;
  ide: AccountSummary | null;
} {
  let cli: AccountSummary | null = null;
  let ide: AccountSummary | null = null;
  let fallbackActive: AccountSummary | null = null;

  for (const acc of accounts) {
    const tags = parseAccountStatusTags(acc.status);
    if (acc.active_cli || tags.includes("cli")) {
      cli = acc;
    }
    if (acc.active_ide || tags.includes("ide")) {
      ide = acc;
    }
    if (tags.includes("active") && !fallbackActive) {
      fallbackActive = acc;
    }
  }

  return {
    cli: cli ?? fallbackActive,
    ide: ide ?? fallbackActive,
  };
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return "0 B";
  }
  const units = ["B", "KB", "MB", "GB"];
  let value = bytes;
  let unitIdx = 0;
  while (value >= 1024 && unitIdx < units.length - 1) {
    value /= 1024;
    unitIdx += 1;
  }
  return `${value >= 10 || unitIdx === 0 ? Math.round(value) : value.toFixed(1)} ${units[unitIdx]}`;
}

export function formatShortDate(iso?: string): string {
  if (!iso) {
    return "—";
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  return date.toLocaleString("tr-TR", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export async function copyToClipboard(text: string): Promise<boolean> {
  if (!text) {
    return false;
  }
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fallback below
  }
  try {
    const textarea = document.createElement("textarea");
    textarea.value = text;
    textarea.setAttribute("readonly", "true");
    textarea.style.position = "fixed";
    textarea.style.left = "-9999px";
    document.body.appendChild(textarea);
    textarea.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(textarea);
    return ok;
  } catch {
    return false;
  }
}
