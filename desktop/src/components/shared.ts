import type {
  AccountAuthState,
  AccountSortMode,
  AccountSummary,
  AccountTier,
  GatewayTabId,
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
        "Arka planda gizli döngü kurmaz. Yalnızca sizin onayınızla, hesap başına en az 30sn (varsayılan 60sn) zorunlu bekleme aralığıyla resmi agy CLI üzerinden en hafif modeli çalıştırır; 429 gelirse anında durur ve başlangıç CLI hesabınızı geri yükler.",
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

  if (key === "provider-codex") {
    return {
      level: "medium",
      shortLabel: "Orta Risk (Codex OAuth)",
      label: "Orta Risk — ChatGPT / Codex OAuth & Workspace",
      summary: "Resmi OpenAI OAuth PKCE ile tek oturum alır; kontrollü RPM & 429 cooldown aktif.",
      detail:
        "ChatGPT/Codex uç noktaları dahili servislerdir. Sabitlenmiş hesap/workspace, single-flight token yenileme ve sıkı hız limitleri ile güvenli kullanım sağlar.",
      pillClass: "border-warning/40 bg-warning/10 text-warning",
    };
  }

  if (key === "provider-compat" || key === "api-key" || key === "gateway-proxy") {
    return {
      level: "low",
      shortLabel: "En Güvenli (Yerel Gateway)",
      label: "En Güvenli — Yerel 127.0.0.1 OpenAI-Uyumlu Proxy",
      summary: "Yalnızca localhost üzerinde dinler; tüm anahtarlar .mk ile şifrelenir.",
      detail:
        "Harici ağa açılmaz. Tüm API anahtarları SHA-256 ile saklanır; RPM, günlük istek tavanı ve minimum kota eşiği ile tam kontrollü çalışır.",
      pillClass: "border-success/40 bg-success/10 text-success",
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

export interface ProjectQuickAction {
  id: string;
  label: string;
  command: string;
  args?: string[];
  flags?: Record<string, unknown>;
  confirm?: boolean;
  dangerous?: boolean;
  featured?: boolean;
  description: string;
}

export const PROJECT_QUICK_ACTIONS: ProjectQuickAction[] = [
  {
    id: "warmup",
    label: "Haftalık Sayaç Başlat",
    command: "warmup",
    flags: { group: "gemini", delay: 60, max: 50 },
    confirm: true,
    dangerous: true,
    featured: true,
    description:
      "Haftalık kotası başlamamış tüm sağlıklı hesaplara (Gemini) 60sn aralıkla küçük bir kontrol isteği atıp 7 günlük yenileme süresini başlatır.",
  },
  {
    id: "auto-switch",
    label: "Oto Geçiş",
    command: "auto-switch",
    confirm: true,
    dangerous: true,
    description:
      "5 saatlik ve haftalık kotalara göre en verimli hesaba otomatik CLI/IDE geçişi yapar.",
  },
  {
    id: "refresh-all",
    label: "Kota Yenile",
    command: "refresh-all",
    description:
      "Tüm kayıtlı hesapların canlı 5 saatlik ve haftalık kota bilgilerini yeniler.",
  },
  {
    id: "validate",
    label: "Bloke Tara",
    command: "validate",
    description:
      "Tüm hesapların OAuth token geçerliliğini, bloke ve oturum durumlarını tarar.",
  },
  {
    id: "verify-device",
    label: "Cihaz Onayı",
    command: "verify-device",
    flags: { check: true },
    description:
      "Mevcut cihaz kimliğini ve oturum doğrulama durumunu kontrol eder.",
  },
  {
    id: "doctor",
    label: "Tanılama",
    command: "doctor",
    description:
      "PATH, agy CLI, IDE veritabanı ve yerel yapılandırma sağlığını tanılar.",
  },
  {
    id: "sync",
    label: "Eşitleme",
    command: "sync",
    description:
      "IDE ve CLI oturum durumlarını yerel kasa ile güvenli şekilde eşitler.",
  },
  {
    id: "status",
    label: "Durum Özeti",
    command: "status",
    description:
      "Aktif CLI/IDE hesaplarını ve kasa özetini terminal çıktısı olarak gösterir.",
  },
  {
    id: "import-cli",
    label: "CLI'dan Al",
    command: "import-cli",
    description:
      "Resmi agy CLI üzerinde açık olan aktif oturumu yerel kasaya içe aktarır.",
  },
];

export type NavTabId = "setup" | "accounts" | "usage" | "commands" | "aliases";

export interface GatewayNavItemMeta {
  id: GatewayTabId;
  label: string;
  shortcut: string;
  description: string;
}

export const GATEWAY_NAV_ITEMS: GatewayNavItemMeta[] = [
  {
    id: "connections",
    label: "Bağlantılar & Workspace",
    shortcut: "Alt+1",
    description: "Codex OAuth çalışma alanları ve OpenAI-uyumlu sağlayıcılar",
  },
  {
    id: "keys",
    label: "API Anahtarları & Proxy",
    shortcut: "Alt+2",
    description: "Yerel 127.0.0.1 OpenAI-uyumlu proxy, anti_sk_ anahtarları ve hız limitleri",
  },
  {
    id: "usage",
    label: "Kullanım & Loglar",
    shortcut: "Alt+3",
    description: "Anahtar, sağlayıcı ve workspace bazlı istek, token ve gecikme özeti",
  },
];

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
    id: "usage",
    label: "Kullanım & Loglar",
    shortcut: "Alt+3",
    description: "Antigravity hesap havuzu kota analizi, tüketim grafiği ve işlem geçmişi",
  },
  {
    id: "commands",
    label: "Komut Merkezi",
    shortcut: "Alt+4",
    description: "Dinamik CLI komutları ve canlı terminal",
  },
  {
    id: "aliases",
    label: "Kısayollar & Yedek",
    shortcut: "Alt+5",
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
    label: "Kullanım & Loglar",
    description: "Hesap havuzu kota ve kullanım analizi ekranına geçer",
  },
  {
    keys: ["Alt", "4"],
    label: "Komut Merkezi",
    description: "Komut Merkezi ekranına geçer",
  },
  {
    keys: ["Alt", "5"],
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
  secondaryLabel?: string;
  cancelLabel?: string;
  variant?: "destructive" | "default";
  onConfirm: () => Promise<void> | void;
  onSecondary?: () => Promise<void> | void;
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
  if (acc.health_status === "validation_required" || tags.includes("verify")) {
    return "validation_required";
  }
  if (acc.health_status === "blocked" || tags.includes("blocked")) {
    return "blocked";
  }
  if (acc.health_status === "paid_disabled" || tags.includes("paid-off")) {
    return "paid_disabled";
  }
  if (tags.includes("reauth")) {
    return "reauth_required";
  }
  return "logged_in";
}

/**
 * Reports whether a logged-in account has never completed a live Antigravity/CLI
 * usage sync on this machine yet, meaning its first switch may trigger
 * Antigravity's first-time account/device confirmation screen.
 */
export function isAccountFirstUseUnverified(acc: AccountSummary): boolean {
  if (getAccountAuthState(acc) !== "logged_in") {
    return false;
  }
  const hasGroups = Array.isArray(acc.usage_groups) && acc.usage_groups.length > 0;
  return !acc.has_live_usage && !hasGroups;
}

function accountAuthRank(acc: AccountSummary): number {
  const st = getAccountAuthState(acc);
  if (st === "logged_in") {
    const expired =
      Boolean(acc.token_expired) ||
      parseAccountStatusTags(acc.status).includes("token-exp");
    return expired ? 1 : 0;
  }
  if (st === "paid_disabled") {
    return 2;
  }
  if (st === "validation_required") {
    return 3;
  }
  if (st === "reauth_required") {
    return 4;
  }
  if (st === "blocked") {
    return 5;
  }
  return 6;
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

export interface AccountEfficiencyResult {
  band: 1 | 2 | 3 | 4 | 5 | 6 | 7;
  score: number;
  usableNow: number | null;
  weeklyPct: number | null;
  fiveHourPct: number | null;
  weeklyResetMs: number;
  fiveHourResetMs: number;
  shortBadge: string;
  reason: string;
  tone: "success" | "warning" | "destructive" | "muted";
  groupHint?: string;
}

function isAccountInActiveCooldown(acc: AccountSummary): boolean {
  if (acc.cooldown_until) {
    const ms = Date.parse(acc.cooldown_until);
    if (!Number.isNaN(ms) && ms > Date.now()) {
      return true;
    }
  }
  return parseAccountStatusTags(acc.status).includes("cooldown");
}

function extractGroupStats(
  acc: AccountSummary,
  focus: "all" | "gemini" | "claude",
): {
  weeklyPct: number | null;
  fiveHourPct: number | null;
  weeklyResetIso: string | null;
  fiveHourResetIso: string | null;
  avgPct: number | null;
} {
  const groups = acc.usage_groups ?? [];
  const wkVals: number[] = [];
  const h5Vals: number[] = [];
  let weeklyResetIso: string | null = null;
  let fiveHourResetIso: string | null = null;

  for (const g of groups) {
    const low = g.name.toLowerCase();
    if (focus === "gemini" && !low.includes("gemini")) {
      continue;
    }
    if (focus === "claude" && !low.includes("claude") && !low.includes("gpt")) {
      continue;
    }
    for (const b of g.buckets) {
      const win = (b.window || "").toLowerCase();
      if (win === "weekly") {
        wkVals.push(b.remaining_pct);
        if (b.reset_time) {
          weeklyResetIso = earlierFutureISO(weeklyResetIso, b.reset_time);
        }
      } else if (win === "5h") {
        h5Vals.push(b.remaining_pct);
        if (b.reset_time) {
          fiveHourResetIso = earlierFutureISO(fiveHourResetIso, b.reset_time);
        }
      }
    }
  }

  let weeklyPct: number | null =
    wkVals.length > 0 ? Math.min(...wkVals) : null;
  let fiveHourPct: number | null =
    h5Vals.length > 0 ? Math.min(...h5Vals) : null;

  if (focus === "all") {
    if (weeklyPct === null && typeof acc.weekly_remaining_pct === "number") {
      weeklyPct = acc.weekly_remaining_pct;
    }
    if (fiveHourPct === null && typeof acc.five_hour_remaining_pct === "number") {
      fiveHourPct = acc.five_hour_remaining_pct;
    }
    if (!weeklyResetIso && acc.weekly_reset_time) {
      weeklyResetIso = earlierFutureISO(null, acc.weekly_reset_time);
    }
    if (!fiveHourResetIso && acc.five_hour_reset_time) {
      fiveHourResetIso = earlierFutureISO(null, acc.five_hour_reset_time);
    }
  }

  const avgPct =
    typeof acc.avg_remaining_pct === "number" ? acc.avg_remaining_pct : null;
  return { weeklyPct, fiveHourPct, weeklyResetIso, fiveHourResetIso, avgPct };
}

function getGroupBottleneck(
  acc: AccountSummary,
  group: "gemini" | "claude",
): number | null {
  if (group === "gemini" && typeof acc.gemini_usable_pct === "number") {
    return acc.gemini_usable_pct;
  }
  if (group === "claude" && typeof acc.claude_usable_pct === "number") {
    return acc.claude_usable_pct;
  }
  const st = extractGroupStats(acc, group);
  if (st.weeklyPct !== null && st.fiveHourPct !== null) {
    return Math.min(st.weeklyPct, st.fiveHourPct);
  }
  return st.weeklyPct ?? st.fiveHourPct;
}

export function computeAccountEfficiency(
  acc: AccountSummary,
  focus: "all" | "gemini" | "claude" = "all",
): AccountEfficiencyResult {
  const authState = getAccountAuthState(acc);
  const { weeklyPct, fiveHourPct, weeklyResetIso, fiveHourResetIso, avgPct } =
    extractGroupStats(acc, focus);
  const weeklyResetMs = weeklyResetIso
    ? Date.parse(weeklyResetIso)
    : Number.MAX_SAFE_INTEGER;
  const fiveHourResetMs = fiveHourResetIso
    ? Date.parse(fiveHourResetIso)
    : Number.MAX_SAFE_INTEGER;

  const gemBot = getGroupBottleneck(acc, "gemini");
  const claudeBot = getGroupBottleneck(acc, "claude");
  let groupHint: string | undefined;
  if (gemBot !== null && claudeBot !== null) {
    if (gemBot <= 5 && claudeBot >= 40) {
      groupHint = `Gemini Bitti · Claude %${claudeBot}`;
    } else if (claudeBot <= 5 && gemBot >= 40) {
      groupHint = `Claude Bitti · Gemini %${gemBot}`;
    }
  }

  if (authState === "blocked") {
    return {
      band: 7,
      score: -1000,
      usableNow: 0,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: "Askıda / Bloke",
      reason: acc.status_reason || "Antigravity tarafından askıya alındı / bloke edildi",
      tone: "destructive",
      groupHint,
    };
  }
  if (authState === "paid_disabled") {
    return {
      band: 6,
      score: -950,
      usableNow: weeklyPct !== null && fiveHourPct !== null ? Math.min(weeklyPct, fiveHourPct) : weeklyPct,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: "Paid Kapandı",
      reason: acc.status_reason || "Ücretli özellikler kapanmış (Free)",
      tone: "warning",
      groupHint,
    };
  }
  if (authState === "reauth_required") {
    return {
      band: 6,
      score: -900,
      usableNow: 0,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: "Tekrar Giriş",
      reason: acc.status_reason || "OAuth oturumu geçersiz",
      tone: "destructive",
      groupHint,
    };
  }
  if (authState === "validation_required") {
    return {
      band: 5,
      score: -875,
      usableNow: null,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: "Onay Gerekli",
      reason:
        acc.status_reason ||
        "Google / Antigravity tarayıcı doğrulaması gerekiyor",
      tone: "warning",
      groupHint,
    };
  }
  if (authState === "pending_login") {
    return {
      band: 5,
      score: -850,
      usableNow: null,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: "Giriş Bekliyor",
      reason: "OAuth girişi henüz yapılmadı",
      tone: "warning",
      groupHint,
    };
  }
  if (isAccountInActiveCooldown(acc)) {
    const rem = formatRelativeReset(acc.cooldown_until);
    return {
      band: 5,
      score: -800,
      usableNow: 0,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: rem ? `Soğuma · ${rem}` : "429 Soğuma",
      reason: "429 hız sınırı nedeniyle geçici beklemede",
      tone: "warning",
      groupHint,
    };
  }

  if (weeklyPct !== null && weeklyPct <= 0) {
    const rel = formatRelativeReset(weeklyResetIso);
    return {
      band: 4,
      score: 0,
      usableNow: 0,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: rel ? `Haftalık Bitti · ${rel}` : "Haftalık Bitti",
      reason: rel
        ? `Haftalık limit %0 (${rel} sonra sıfırlanır)`
        : "Haftalık limit tükendi",
      tone: "destructive",
      groupHint,
    };
  }

  if (weeklyPct !== null && weeklyPct <= 3) {
    return {
      band: 3,
      score: weeklyPct,
      usableNow: fiveHourPct !== null ? Math.min(weeklyPct, fiveHourPct) : weeklyPct,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: `Haftalık %${weeklyPct}`,
      reason: `Haftalık kota %${weeklyPct} ile bitmek üzere (5s limit önemsiz)`,
      tone: "warning",
      groupHint,
    };
  }

  if (fiveHourPct !== null && fiveHourPct < 15) {
    const rel = formatRelativeReset(fiveHourResetIso);
    const usableNow = weeklyPct !== null ? Math.min(weeklyPct, fiveHourPct) : fiveHourPct;
    return {
      band: 2,
      score: (weeklyPct ?? 0) * 0.25 + usableNow,
      usableNow,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: rel ? `5s Mola · ${rel}` : "5s Mola",
      reason: rel
        ? `5 saatlik mola (${rel} sonra devam, Haftalık %${weeklyPct ?? "?"})`
        : "5 saatlik pencere doldu, kısa mola bekleniyor",
      tone: "warning",
      groupHint,
    };
  }

  const usableNow =
    weeklyPct !== null && fiveHourPct !== null
      ? Math.min(weeklyPct, fiveHourPct)
      : weeklyPct ?? fiveHourPct ?? avgPct;
  const effWeekly = weeklyPct ?? usableNow;

  if (usableNow === null || effWeekly === null) {
    return {
      band: 1,
      score: 50 - accountTierRank(acc.tier),
      usableNow: null,
      weeklyPct,
      fiveHourPct,
      weeklyResetMs,
      fiveHourResetMs,
      shortBadge: "Hazır · Veri Yok",
      reason: "Sağlıklı hesap (canlı kota verisi bekleniyor)",
      tone: "muted",
      groupHint,
    };
  }

  const now = Date.now();
  let burnUrgency = 0;
  let urgencyNote = "";
  if (weeklyResetIso && weeklyResetMs > now && weeklyResetMs < Number.MAX_SAFE_INTEGER) {
    const daysLeft = Math.max(0.35, (weeklyResetMs - now) / (1000 * 60 * 60 * 24));
    burnUrgency = Math.min(25, (effWeekly / daysLeft) * 0.35);
    const rel = formatRelativeReset(weeklyResetIso);
    if (daysLeft <= 2.5 && rel) {
      urgencyNote = ` · ${rel} içinde sıfırlanacak (önce tüket)`;
    }
  }

  const tierBonusMap: Record<string, number> = {
    ultra: 10,
    pro: 7,
    student: 5,
    plus: 3,
    free: 0,
  };
  const tierBonus = tierBonusMap[(acc.tier ?? "").toLowerCase()] ?? 0;
  const activeBonus = acc.active_cli ? 4 : 0;
  const score =
    Math.round(
      (usableNow * 0.65 + effWeekly * 0.2 + burnUrgency + tierBonus + activeBonus) *
        10,
    ) / 10;

  return {
    band: 1,
    score,
    usableNow,
    weeklyPct,
    fiveHourPct,
    weeklyResetMs,
    fiveHourResetMs,
    shortBadge: `Efektif %${usableNow}`,
    reason: `Anlık kullanılabilir %${usableNow} (Hf %${effWeekly}${fiveHourPct !== null ? ` / 5s %${fiveHourPct}` : ""})${urgencyNote}`,
    tone: usableNow >= 50 ? "success" : "warning",
    groupHint,
  };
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
    const aBlocked = getAccountAuthState(a) === "blocked";
    const bBlocked = getAccountAuthState(b) === "blocked";
    if (aBlocked !== bBlocked) return aBlocked ? 1 : -1;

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
        const ea = computeAccountEfficiency(a, "all");
        const eb = computeAccountEfficiency(b, "all");
        if (ea.band !== eb.band) return ea.band - eb.band;
        if (eb.score !== ea.score) return eb.score - ea.score;
        return a.email.localeCompare(b.email);
      }
      case "smart_gemini":
      case "smart_claude":
      case "recommended":
      default: {
        const focus =
          mode === "smart_gemini"
            ? "gemini"
            : mode === "smart_claude"
              ? "claude"
              : "all";
        const ea = computeAccountEfficiency(a, focus);
        const eb = computeAccountEfficiency(b, focus);
        if (ea.band !== eb.band) return ea.band - eb.band;
        if (ea.band === 2) {
          if (ea.fiveHourResetMs !== eb.fiveHourResetMs) {
            return ea.fiveHourResetMs - eb.fiveHourResetMs;
          }
          return (eb.weeklyPct ?? -1) - (ea.weeklyPct ?? -1);
        }
        if (ea.band === 4) {
          if (ea.weeklyResetMs !== eb.weeklyResetMs) {
            return ea.weeklyResetMs - eb.weeklyResetMs;
          }
        }
        if (eb.score !== ea.score) return eb.score - ea.score;
        return a.email.localeCompare(b.email);
      }
    }
  });
  return copy;
}

export function splitActiveAndOptimalAccounts(
  accounts: AccountSummary[],
  mode: AccountSortMode,
): { active: AccountSummary[]; optimal: AccountSummary[] } {
  const active: AccountSummary[] = [];
  const rest: AccountSummary[] = [];

  for (const a of accounts) {
    const tags = parseAccountStatusTags(a.status);
    const isActive = Boolean(
      a.active_cli ||
        tags.includes("cli") ||
        a.active_ide ||
        tags.includes("ide"),
    );
    if (isActive) {
      active.push(a);
    } else {
      rest.push(a);
    }
  }

  active.sort((a, b) => {
    const aTags = parseAccountStatusTags(a.status);
    const bTags = parseAccountStatusTags(b.status);
    const aCli = Boolean(a.active_cli || aTags.includes("cli"));
    const bCli = Boolean(b.active_cli || bTags.includes("cli"));
    if (aCli !== bCli) {
      return aCli ? -1 : 1;
    }
    const aIde = Boolean(a.active_ide || aTags.includes("ide"));
    const bIde = Boolean(b.active_ide || bTags.includes("ide"));
    if (aIde !== bIde) {
      return aIde ? -1 : 1;
    }
    return a.email.localeCompare(b.email);
  });

  return {
    active,
    optimal: sortAccounts(rest, mode),
  };
}

export function buildGoogleServiceURL(
  email: string,
  service: "one" | "gemini",
): string {
  const base =
    service === "one"
      ? "https://one.google.com/"
      : "https://gemini.google.com/app";
  const cleaned = email.trim();
  if (!cleaned) {
    return base;
  }
  return `${base}?authuser=${encodeURIComponent(cleaned)}`;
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
