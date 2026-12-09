import type {
  AccountAuthState,
  AccountSortMode,
  AccountSummary,
  AccountTier,
} from "@/lib/types";

export interface AccountTierMeta {
  id: Exclude<AccountTier, "">;
  label: string;
  shortLabel: string;
  rank: number;
  pillClass: string;
}

export const ACCOUNT_TIERS: AccountTierMeta[] = [
  {
    id: "ultra",
    label: "AI Ultra",
    shortLabel: "Ultra",
    rank: 1,
    pillClass:
      "border-purple-500/40 bg-purple-500/15 text-purple-600 dark:text-purple-300",
  },
  {
    id: "pro",
    label: "AI Pro",
    shortLabel: "Pro",
    rank: 2,
    pillClass: "border-primary/40 bg-primary/15 text-primary",
  },
  {
    id: "student",
    label: "Student",
    shortLabel: "Student",
    rank: 3,
    pillClass:
      "border-amber-500/40 bg-amber-500/15 text-amber-600 dark:text-amber-300",
  },
  {
    id: "plus",
    label: "AI Plus",
    shortLabel: "Plus",
    rank: 4,
    pillClass: "border-success/40 bg-success/15 text-success",
  },
  {
    id: "free",
    label: "Free",
    shortLabel: "Free",
    rank: 5,
    pillClass: "border-border bg-surface-sunken text-muted-foreground",
  },
];

export function getTierMeta(tier?: string): AccountTierMeta | null {
  const key = (tier ?? "").trim().toLowerCase();
  return ACCOUNT_TIERS.find((t) => t.id === key) ?? null;
}

export function accountTierRank(tier?: string): number {
  return getTierMeta(tier)?.rank ?? 99;
}

export type OperationRiskLevel = "low" | "medium" | "high";

export interface OperationRiskMeta {
  level: OperationRiskLevel;
  shortLabel: string;
  label: string;
  summary: string;
  detail: string;
  pillClass: string;
}

export function getCommandRiskMeta(
  cmdName: string,
  extraTarget?: string,
): OperationRiskMeta {
  const key = cmdName.trim().toLowerCase();
  const targetKey = (extraTarget ?? "").trim().toLowerCase();

  if (key === "switch") {
    if (targetKey === "ide" || targetKey === "all") {
      return {
        level: "medium",
        shortLabel: "Orta Risk (IDE DB)",
        label: "Orta Risk — IDE Veritabanı Yazımı",
        summary: "Antigravity IDE'yi kapatıp dahili state.vscdb'ye yazar.",
        detail:
          "Açık Antigravity IDE penceresini güvenli şekilde kapatır, yedeğini alır, yeni OAuth tokenını state.vscdb içine yazar ve PRAGMA quick_check bütünlük doğrulaması yapar.",
        pillClass: "border-warning/40 bg-warning/10 text-warning",
      };
    }
    return {
      level: "low",
      shortLabel: "Düşük Risk (CLI)",
      label: "Düşük Risk — Hızlı CLI Geçişi",
      summary: "Windows Credential Manager'a yazar; IDE'yi kapatmaz.",
      detail:
        "Yalnızca resmi agy CLI kimlik deposunu (gemini:antigravity) günceller. Açık IDE oturumuna veya dahili state.vscdb'ye dokunmaz; hızlı ve geri alınabilir.",
      pillClass: "border-success/40 bg-success/10 text-success",
    };
  }

  if (key === "import-cli" || key === "import-ide") {
    return {
      level: "low",
      shortLabel: "En Güvenli (İçe Aktar)",
      label: "En Güvenli — Salt-Okunur İçe Aktarım",
      summary: "Resmi Antigravity oturumunuzu dışarıdan istek atmadan kaydeder.",
      detail:
        "Resmi IDE veya agy CLI üzerinde zaten açtığınız oturumu okur ve yerel kasaya kopyalar. Ban riski en düşük hesap ekleme yöntemidir.",
      pillClass: "border-success/40 bg-success/10 text-success",
    };
  }

  if (key === "login" || key === "add") {
    return {
      level: "medium",
      shortLabel: "Orta Risk (OAuth)",
      label: "Orta Risk — Dahili Google OAuth Girişi",
      summary: "Tarayıcı üzerinden resmi Google OAuth onayı ile token alır.",
      detail:
        "Antigravity istemcisiyle uyumlu OAuth akışıyla yalnızca bir kez token alır. Alternatif olarak resmi IDE/CLI'dan giriş yapıp 'IDE'den Al / CLI'dan Al' kullanabilirsiniz.",
      pillClass: "border-warning/40 bg-warning/10 text-warning",
    };
  }

  if (key === "refresh" || key === "refresh-all" || key === "validate" || key === "watch") {
    return {
      level: "medium",
      shortLabel: "Orta Risk (API)",
      label: "Orta Risk — Google API Kota / Token İsteği",
      summary: "Geçerli token'ı korur; 429 soğuma & devre kesici aktif.",
      detail:
        "Süresi dolmamış erişim tokenlarını yeniden kullanır (gereksiz OAuth yenilemez). HTTP 429 gelirse hesabı otomatik soğumaya (cooldown) alır; geçersiz token'da isteği durdurur.",
      pillClass: "border-warning/40 bg-warning/10 text-warning",
    };
  }

  if (key === "auto-switch") {
    return {
      level: "medium",
      shortLabel: "Orta Risk (Oto Geçiş)",
      label: "Orta Risk — Otomatik Hesap Geçişi",
      summary: "5s/Haftalık gerçek kota + plan sırasına göre en uygun hesaba geçer.",
      detail:
        "Bekleyen, soğumadaki (cooldown) ve tekrar giriş isteyen hesapları otomatik atlar; gerçek 5 saatlik ve haftalık limitlere göre geçiş yapar.",
      pillClass: "border-warning/40 bg-warning/10 text-warning",
    };
  }

  if (key === "warmup") {
    return {
      level: "high",
      shortLabel: "Orta-Yüksek Risk (Prompt)",
      label: "Orta-Yüksek Risk — Kontrollü Haftalık Sayaç Başlatıcı",
      summary: "Seçili hesaplara tek seferlik hafif prompt ile 7 günlük sayacı başlatır.",
      detail:
        "Arka planda gizli döngü kurmaz. Yalnızca sizin onayınızla, hesap başına 60sn zorunlu soğuma aralığı ve tek seferde en fazla 3 hesap sınırıyla resmi agy CLI üzerinden en hafif modeli çalıştırır; 429 gelirse anında durur ve başlangıç CLI hesabınızı geri yükler.",
      pillClass: "border-destructive/40 bg-destructive/10 text-destructive",
    };
  }

  if (key === "remove" || key === "rm") {
    return {
      level: "high",
      shortLabel: "Yüksek Etki (Silme)",
      label: "Yüksek Etki — Kalıcı Yerel Silme",
      summary: "Hesabı yerel veritabanından kalıcı olarak kaldırır.",
      detail:
        "Google hesabınızı veya IDE'deki mevcut oturumu silmez; ancak anti içindeki kayıtlı şifreli OAuth tokenını kalıcı olarak kaldırır.",
      pillClass: "border-destructive/40 bg-destructive/10 text-destructive",
    };
  }

  if (key === "app-control") {
    return {
      level: "high",
      shortLabel: "Yüksek Etki (Süreç)",
      label: "Yüksek Etki — Antigravity IDE Kapat/Yeniden Başlat",
      summary: "Açık Antigravity IDE pencerelerini sonlandırır.",
      detail:
        "Açık IDE pencerelerinde kaydedilmemiş değişiklikleriniz varsa önce kaydetmeniz önerilir.",
      pillClass: "border-destructive/40 bg-destructive/10 text-destructive",
    };
  }

  if (key === "backup-zip") {
    return {
      level: "high",
      shortLabel: "Hassas Yedek",
      label: "Hassas Veri — Şifreli DB + .mk Anahtarı",
      summary: "Hem veritabanını hem .mk şifreleme anahtarını içerir.",
      detail:
        "Taşınabilir arşiv tüm oturumların çözülebilmesini sağlayan .mk anahtarını içerir; güvenli yerde saklayın ve kimseyle paylaşmayın.",
      pillClass: "border-destructive/40 bg-destructive/10 text-destructive",
    };
  }

  return {
    level: "low",
    shortLabel: "Düşük Risk (Yerel)",
    label: "Düşük Risk — Yerel / Salt-Okunur İşlem",
    summary: "Harici Google sunucusuna yoğun yazma veya riskli değişiklik yapmaz.",
    detail:
      "Yalnızca yerel SQLite/yapılandırma üzerinde güvenli okuma, listeleme, plan etiketleme veya tanılama uygular.",
    pillClass: "border-success/40 bg-success/10 text-success",
  };
}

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

export function getAccountAuthState(acc: AccountSummary): AccountAuthState {
  if (acc.auth_state) {
    return acc.auth_state;
  }
  const tags = parseAccountStatusTags(acc.status);
  if (acc.logged_in === false || tags.includes("pending")) {
    return "pending_login";
  }
  if (tags.includes("reauth")) {
    return "reauth_required";
  }
  return "logged_in";
}

function accountAuthRank(acc: AccountSummary): number {
  const st = getAccountAuthState(acc);
  if (st === "logged_in") {
    const expired =
      Boolean(acc.token_expired) ||
      parseAccountStatusTags(acc.status).includes("token-exp");
    return expired ? 1 : 0;
  }
  if (st === "reauth_required") {
    return 2;
  }
  return 3;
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

export interface AccountResetBreakdown {
  fiveHourIso: string | null;
  weeklyIso: string | null;
  geminiWeeklyIso: string | null;
  claudeWeeklyIso: string | null;
  hasLiveUsage: boolean;
  weeklyStarted: boolean;
}

function earlierFutureISO(cur: string | null, cand?: string): string | null {
  if (!cand) {
    return cur;
  }
  const candMs = Date.parse(cand);
  if (Number.isNaN(candMs) || candMs <= Date.now()) {
    return cur;
  }
  if (!cur) {
    return cand;
  }
  const curMs = Date.parse(cur);
  return Number.isNaN(curMs) || candMs < curMs ? cand : cur;
}

export function getAccountResetBreakdown(
  acc: AccountSummary,
): AccountResetBreakdown {
  let fiveHourIso: string | null = earlierFutureISO(null, acc.five_hour_reset_time);
  let weeklyIso: string | null = earlierFutureISO(null, acc.weekly_reset_time);
  let geminiWeeklyIso: string | null = earlierFutureISO(
    null,
    acc.gemini_weekly_reset_time,
  );
  let claudeWeeklyIso: string | null = earlierFutureISO(
    null,
    acc.claude_weekly_reset_time,
  );

  const groups = acc.usage_groups ?? [];
  for (const g of groups) {
    const low = g.name.toLowerCase();
    const isGem = low.includes("gemini");
    const isClaude = low.includes("claude") || low.includes("gpt");
    for (const b of g.buckets) {
      if (!b.reset_time) {
        continue;
      }
      if (b.window === "5h") {
        fiveHourIso = earlierFutureISO(fiveHourIso, b.reset_time);
      } else if (b.window === "weekly") {
        weeklyIso = earlierFutureISO(weeklyIso, b.reset_time);
        if (isGem) {
          geminiWeeklyIso = earlierFutureISO(geminiWeeklyIso, b.reset_time);
        }
        if (isClaude) {
          claudeWeeklyIso = earlierFutureISO(claudeWeeklyIso, b.reset_time);
        }
      }
    }
  }

  const hasLiveUsage = Boolean(acc.has_live_usage) || groups.length > 0;
  const weeklyStarted = Boolean(acc.weekly_started) || Boolean(weeklyIso);

  return {
    fiveHourIso,
    weeklyIso,
    geminiWeeklyIso,
    claudeWeeklyIso,
    hasLiveUsage,
    weeklyStarted,
  };
}

export function getEarliestResetTime(acc: AccountSummary): string | null {
  const groups = acc.usage_groups ?? [];
  let earliestMs: number | null = null;
  let earliestIso: string | null = null;
  const now = Date.now();
  for (const g of groups) {
    for (const b of g.buckets) {
      if (!b.reset_time) {
        continue;
      }
      const ms = Date.parse(b.reset_time);
      if (Number.isNaN(ms) || ms <= now) {
        continue;
      }
      if (earliestMs === null || ms < earliestMs) {
        earliestMs = ms;
        earliestIso = b.reset_time;
      }
    }
  }
  if (earliestIso) {
    return earliestIso;
  }
  const models = acc.models ?? [];
  for (const m of models) {
    if (!m.reset_time) {
      continue;
    }
    const ms = Date.parse(m.reset_time);
    if (Number.isNaN(ms) || ms <= now) {
      continue;
    }
    if (earliestMs === null || ms < earliestMs) {
      earliestMs = ms;
      earliestIso = m.reset_time;
    }
  }
  return earliestIso;
}

export function formatRelativeReset(iso?: string | null): string {
  if (!iso) {
    return "";
  }
  const ms = Date.parse(iso);
  if (Number.isNaN(ms)) {
    return "";
  }
  const diffMs = ms - Date.now();
  if (diffMs <= 0) {
    return "Süresi doldu";
  }
  const totalMin = Math.floor(diffMs / 60000);
  const days = Math.floor(totalMin / (60 * 24));
  const hours = Math.floor((totalMin % (60 * 24)) / 60);
  const mins = totalMin % 60;
  if (days > 0) {
    return hours > 0 ? `${days}g ${hours}s` : `${days}g`;
  }
  if (hours > 0) {
    return mins > 0 ? `${hours}s ${mins}dk` : `${hours}s`;
  }
  return `${Math.max(1, mins)}dk`;
}

function accountWeeklyScore(acc: AccountSummary): number {
  if (typeof acc.weekly_remaining_pct === "number") {
    return acc.weekly_remaining_pct;
  }
  return -1;
}

function accountFiveHourScore(acc: AccountSummary): number {
  if (typeof acc.five_hour_remaining_pct === "number") {
    return acc.five_hour_remaining_pct;
  }
  return -1;
}

function accountRecommendedScore(acc: AccountSummary): number {
  const wk = typeof acc.weekly_remaining_pct === "number" ? acc.weekly_remaining_pct : null;
  const h5 = typeof acc.five_hour_remaining_pct === "number" ? acc.five_hour_remaining_pct : null;
  if (wk !== null && h5 !== null) {
    return wk * 0.6 + h5 * 0.4;
  }
  if (wk !== null) {
    return wk;
  }
  if (h5 !== null) {
    return h5;
  }
  if (typeof acc.avg_remaining_pct === "number") {
    return acc.avg_remaining_pct;
  }
  return -1;
}

function accountExpiryRank(acc: AccountSummary): number {
  const tags = parseAccountStatusTags(acc.status);
  if (acc.token_expired || tags.includes("token-exp")) {
    return 0; // expired token first so user notices it immediately
  }
  const earliest = getEarliestResetTime(acc);
  if (earliest) {
    const ms = Date.parse(earliest);
    if (!Number.isNaN(ms)) {
      return ms;
    }
  }
  if (acc.token_expiry) {
    const ms = Date.parse(acc.token_expiry);
    if (!Number.isNaN(ms)) {
      return ms;
    }
  }
  return Number.MAX_SAFE_INTEGER;
}

export function sortAccounts(
  accounts: AccountSummary[],
  mode: AccountSortMode,
): AccountSummary[] {
  const copy = [...accounts];
  copy.sort((a, b) => {
    const aExp = a.token_expired || parseAccountStatusTags(a.status).includes("token-exp");
    const bExp = b.token_expired || parseAccountStatusTags(b.status).includes("token-exp");

    switch (mode) {
      case "weekly": {
        const diff = accountWeeklyScore(b) - accountWeeklyScore(a);
        if (diff !== 0) return diff;
        if (aExp !== bExp) return aExp ? 1 : -1;
        return a.email.localeCompare(b.email);
      }
      case "five_hour": {
        const diff = accountFiveHourScore(b) - accountFiveHourScore(a);
        if (diff !== 0) return diff;
        if (aExp !== bExp) return aExp ? 1 : -1;
        return a.email.localeCompare(b.email);
      }
      case "expiry": {
        const diff = accountExpiryRank(a) - accountExpiryRank(b);
        if (diff !== 0) return diff;
        return a.email.localeCompare(b.email);
      }
      case "weekly_reset": {
        const ra = getAccountResetBreakdown(a);
        const rb = getAccountResetBreakdown(b);
        const aPend = getAccountAuthState(a) !== "logged_in";
        const bPend = getAccountAuthState(b) !== "logged_in";
        if (aPend !== bPend) return aPend ? 1 : -1;
        const aMs = ra.weeklyIso ? Date.parse(ra.weeklyIso) : Number.MAX_SAFE_INTEGER;
        const bMs = rb.weeklyIso ? Date.parse(rb.weeklyIso) : Number.MAX_SAFE_INTEGER;
        if (aMs !== bMs) return aMs - bMs;
        if (ra.hasLiveUsage !== rb.hasLiveUsage) return ra.hasLiveUsage ? -1 : 1;
        return a.email.localeCompare(b.email);
      }
      case "tier": {
        const rankDiff = accountTierRank(a.tier) - accountTierRank(b.tier);
        if (rankDiff !== 0) return rankDiff;
        const authDiff = accountAuthRank(a) - accountAuthRank(b);
        if (authDiff !== 0) return authDiff;
        const aHasLive = (a.usage_groups?.length ?? 0) > 0 ? 1 : 0;
        const bHasLive = (b.usage_groups?.length ?? 0) > 0 ? 1 : 0;
        if (aHasLive !== bHasLive) return bHasLive - aHasLive;
        const diff = accountRecommendedScore(b) - accountRecommendedScore(a);
        if (diff !== 0) return diff;
        return a.email.localeCompare(b.email);
      }
      case "recommended":
      default: {
        if (aExp !== bExp) return aExp ? 1 : -1;
        const aHasLive = (a.usage_groups?.length ?? 0) > 0 ? 1 : 0;
        const bHasLive = (b.usage_groups?.length ?? 0) > 0 ? 1 : 0;
        if (aHasLive !== bHasLive) return bHasLive - aHasLive;
        const diff = accountRecommendedScore(b) - accountRecommendedScore(a);
        if (diff !== 0) return diff;
        return a.email.localeCompare(b.email);
      }
    }
  });
  return copy;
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
