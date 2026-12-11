import * as React from "react";
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  Copy,
  ExternalLink,
  Globe,
  Loader2,
  LogIn,
  Mail,
  RefreshCw,
  ShieldCheck,
} from "lucide-react";
import { copyToClipboard, type TerminalJobState } from "@/components/shared";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { bridge } from "@/lib/bridge";
import type { BrowserInfo, BrowserProfileInfo } from "@/lib/types";
import { cn } from "@/lib/utils";

export type BrowserDialogPurpose =
  | "login"
  | "codex_login"
  | "verify_account"
  | "verify_device";

export interface BrowserLoginLaunchOptions {
  purpose: BrowserDialogPurpose;
  email: string;
  browser: string;
  profileDir: string;
  noOpen: boolean;
  incognito: boolean;
  restartIDE?: boolean;
  forceDevice?: boolean;
  validationUrl?: string;
}

interface BrowserLoginDialogProps {
  open: boolean;
  purpose?: BrowserDialogPurpose;
  initialEmail?: string;
  validationUrl?: string;
  forceDevice?: boolean;
  ideRunning?: boolean;
  browsers: BrowserInfo[];
  loadingBrowsers?: boolean;
  terminal: TerminalJobState;
  onRefreshBrowsers: () => void;
  onOpenChange: (open: boolean) => void;
  onStartLogin: (opts: BrowserLoginLaunchOptions) => void;
  onStopJob: () => void;
}

type LoginMode = "direct" | "two_step";

function findMatchingProfile(
  browsers: BrowserInfo[],
  email: string,
  preferredBrowser: string,
): BrowserProfileInfo | null {
  const clean = email.trim().toLowerCase();
  if (!clean) {
    return null;
  }
  const search = (onlyBrowser?: string): BrowserProfileInfo | null => {
    for (const b of browsers) {
      if (onlyBrowser && b.id !== onlyBrowser) {
        continue;
      }
      for (const p of b.profiles ?? []) {
        if ((p.email ?? "").trim().toLowerCase() === clean) {
          return p;
        }
      }
    }
    return null;
  };
  if (
    preferredBrowser &&
    preferredBrowser !== "auto" &&
    preferredBrowser !== "default"
  ) {
    const m = search(preferredBrowser);
    if (m) return m;
  }
  return search();
}

export function BrowserLoginDialog({
  open,
  purpose = "login",
  initialEmail = "",
  validationUrl = "",
  forceDevice = false,
  ideRunning = false,
  browsers,
  loadingBrowsers = false,
  terminal,
  onRefreshBrowsers,
  onOpenChange,
  onStartLogin,
  onStopJob,
}: BrowserLoginDialogProps) {
  const [email, setEmail] = React.useState(initialEmail);
  const [selectedBrowser, setSelectedBrowser] = React.useState<string>("auto");
  const [selectedProfile, setSelectedProfile] = React.useState<string>("");
  const [mode, setMode] = React.useState<LoginMode>("direct");
  const [incognito, setIncognito] = React.useState(false);
  const [restartIDE, setRestartIDE] = React.useState(ideRunning);
  const [twoStepStarted, setTwoStepStarted] = React.useState(false);
  const [mailOpened, setMailOpened] = React.useState(false);
  const [copiedUrl, setCopiedUrl] = React.useState(false);
  const [actionError, setActionError] = React.useState<string | null>(null);

  const running = terminal.status === "running";
  const detectedUrlFromOutput = React.useMemo(() => {
    const out = terminal.output || "";
    if (purpose === "codex_login") {
      const m = out.match(/https:\/\/auth\.openai\.com\/[^\s]+/);
      return m?.[0] ?? null;
    }
    const m = out.match(/https:\/\/accounts\.google\.com\/[^\s]+/);
    return m?.[0] ?? null;
  }, [purpose, terminal.output]);

  const effectiveTargetUrl =
    purpose === "verify_account"
      ? validationUrl || detectedUrlFromOutput
      : detectedUrlFromOutput;

  // Reset state whenever dialog opens for a new email/purpose
  React.useEffect(() => {
    if (!open) {
      return;
    }
    setEmail(initialEmail);
    setIncognito(false);
    setRestartIDE(ideRunning);
    setTwoStepStarted(false);
    setMailOpened(false);
    setCopiedUrl(false);
    setActionError(null);

    const matched = findMatchingProfile(browsers, initialEmail, "auto");
    if (matched) {
      setSelectedBrowser(matched.browser_id);
      setSelectedProfile(matched.profile_dir);
      setMode("direct");
    } else {
      const preferred = browsers[0]?.id ?? "auto";
      setSelectedBrowser(preferred);
      setSelectedProfile("");
      setMode(
        purpose === "codex_login" || (purpose !== "verify_device" && initialEmail)
          ? "two_step"
          : "direct",
      );
    }
  }, [open, initialEmail, purpose, ideRunning, browsers]);

  const matchedProfile = React.useMemo(
    () => findMatchingProfile(browsers, email, selectedBrowser),
    [browsers, email, selectedBrowser],
  );

  React.useEffect(() => {
    if (!open) return;
    if (matchedProfile) {
      setSelectedBrowser(matchedProfile.browser_id);
      setSelectedProfile(matchedProfile.profile_dir);
    }
  }, [matchedProfile, open]);

  // Auto-close dialog cleanly when 2-step login finishes successfully
  React.useEffect(() => {
    if (
      open &&
      (purpose === "login" || purpose === "codex_login") &&
      twoStepStarted &&
      terminal.status === "success" &&
      /(?:^|\s)(login|add-codex)(?:\s|$)/i.test(terminal.commandLine)
    ) {
      setTwoStepStarted(false);
      onOpenChange(false);
    }
  }, [
    open,
    purpose,
    twoStepStarted,
    terminal.status,
    terminal.commandLine,
    onOpenChange,
  ]);

  const activeBrowserObj = React.useMemo(() => {
    if (selectedBrowser === "auto" || selectedBrowser === "default") {
      return null;
    }
    return browsers.find((b) => b.id === selectedBrowser) ?? null;
  }, [browsers, selectedBrowser]);

  const availableProfiles = activeBrowserObj?.profiles ?? [];

  const handleBrowserChange = (nextBrowser: string) => {
    setSelectedBrowser(nextBrowser);
    setSelectedProfile("");
    const m = findMatchingProfile(browsers, email, nextBrowser);
    if (m && (nextBrowser === "auto" || m.browser_id === nextBrowser)) {
      setSelectedProfile(m.profile_dir);
    }
  };

  const handleDirectStart = () => {
    setActionError(null);
    onStartLogin({
      purpose,
      email: email.trim(),
      browser: selectedBrowser,
      profileDir: selectedProfile,
      noOpen: false,
      incognito,
      restartIDE: purpose === "verify_device" ? restartIDE : false,
      forceDevice,
      validationUrl,
    });
    onOpenChange(false);
  };

  const handleStep1OpenMailAndPrepare = async () => {
    setActionError(null);
    const cleanEmail = email.trim();
    const mailUrl = cleanEmail
      ? `https://accounts.google.com/AccountChooser?Email=${encodeURIComponent(cleanEmail)}&continue=${encodeURIComponent("https://mail.google.com/mail/")}`
      : "https://mail.google.com/";

    try {
      await bridge.openExternalUrl(mailUrl, {
        browser: selectedBrowser === "auto" ? undefined : selectedBrowser,
        profileDir: selectedProfile || undefined,
        autoMatchEmail: cleanEmail || undefined,
        incognito,
      });
      setMailOpened(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
      return;
    }

    if ((purpose === "login" || purpose === "codex_login") && (!running || !effectiveTargetUrl)) {
      setTwoStepStarted(true);
      onStartLogin({
        purpose,
        email: cleanEmail,
        browser: selectedBrowser,
        profileDir: selectedProfile,
        noOpen: true,
        incognito,
      });
    } else if (purpose === "verify_account" && !effectiveTargetUrl && !running) {
      setTwoStepStarted(true);
      onStartLogin({
        purpose: "verify_account",
        email: cleanEmail,
        browser: selectedBrowser,
        profileDir: selectedProfile,
        noOpen: true,
        incognito,
      });
    }
  };

  const handleStep2OpenTarget = async () => {
    if (!effectiveTargetUrl) {
      setActionError(
        purpose === "verify_account"
          ? "Doğrulama linki henüz hazır değil — önce Adım 1'i başlatın."
          : "OAuth linki henüz hazır değil — önce Adım 1'i başlatın.",
      );
      return;
    }
    setActionError(null);
    try {
      await bridge.openExternalUrl(effectiveTargetUrl, {
        email: email.trim() || undefined,
        accountChooser: purpose === "verify_account",
        browser: selectedBrowser === "auto" ? undefined : selectedBrowser,
        profileDir: selectedProfile || undefined,
        autoMatchEmail: email.trim() || undefined,
        incognito,
      });
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    }
  };

  const handleCopyTarget = async () => {
    if (!effectiveTargetUrl) return;
    const ok = await copyToClipboard(effectiveTargetUrl);
    if (ok) {
      setCopiedUrl(true);
      window.setTimeout(() => setCopiedUrl(false), 1800);
    }
  };

  const totalProfileCount = browsers.reduce(
    (acc, b) => acc + (b.profiles?.length ?? 0),
    0,
  );

  const dialogTitle =
    purpose === "verify_account"
      ? "Tarayıcı & Profil Seçerek Hesap Doğrulama"
      : purpose === "verify_device"
        ? "Tarayıcı & Profil Seçerek Cihaz Onayı (agy login)"
        : purpose === "codex_login"
          ? "Tarayıcı & Profil Seçerek Codex / ChatGPT OAuth"
          : "Tarayıcı & Profil Seçerek Google Girişi";

  const dialogDesc =
    purpose === "verify_account"
      ? "Google / Antigravity hesap doğrulama sayfasını hesabın kendi Chrome/Edge profilinde veya 2 adımlı (önce mail girişi) olarak açın."
      : purpose === "verify_device"
        ? "Bu bilgisayarın ilk Antigravity CLI cihaz onayını (agy login) seçtiğiniz tarayıcı profilinde veya isteğe bağlı gizli pencerede tamamlayın."
        : purpose === "codex_login"
          ? "OpenAI Codex / ChatGPT hesabınızı e-posta ile tarayıcı profilinde veya gizli pencerede OAuth PKCE ile bağlayın; çalışma alanları (workspace) otomatik keşfedilir."
          : "Hesabın kendi Chrome/Edge profilinde normal modda açıldığında Google oturumu zaten güvende olduğu için şifre/çoklu hesap hatası oluşmaz.";

  const directBtnLabel =
    purpose === "verify_account"
      ? "Profilde Doğrulamayı Aç"
      : purpose === "verify_device"
        ? "Cihaz Onayını Başlat (agy login)"
        : purpose === "codex_login"
          ? "Codex OAuth Girişi Başlat"
          : "Profilde Giriş Başlat";

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-lg border-border bg-popover p-5">
        <DialogHeader className="space-y-1.5">
          <div className="flex items-center justify-between gap-2 pr-6">
            <div className="flex items-center gap-2">
              <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-primary/15 text-primary">
                <Globe className="h-4 w-4" />
              </div>
              <DialogTitle className="text-sm font-semibold">
                {dialogTitle}
              </DialogTitle>
            </div>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              onClick={onRefreshBrowsers}
              disabled={loadingBrowsers}
              title="Tarayıcı profillerini yeniden tara"
              className="h-7 w-7"
            >
              <RefreshCw
                className={cn("h-3.5 w-3.5", loadingBrowsers && "animate-spin")}
              />
            </Button>
          </div>
          <DialogDescription className="text-xs leading-relaxed text-muted-foreground">
            {dialogDesc}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-3 text-xs">
          {/* Email input */}
          <div className="space-y-1">
            <div className="flex items-center justify-between gap-2">
              <label
                htmlFor="browser-login-email"
                className="font-medium text-foreground"
              >
                {purpose === "verify_device"
                  ? "Profil Eşleştirme E-postası (isteğe bağlı)"
                  : "Hedef E-posta (isteğe bağlı)"}
              </label>
              {matchedProfile ? (
                <Badge
                  variant="success"
                  className="h-5 gap-1 px-1.5 text-[10px]"
                >
                  <CheckCircle2 className="h-3 w-3" />
                  <span>
                    Otomatik Eşleşti: {matchedProfile.browser_name} (
                    {matchedProfile.profile_dir})
                  </span>
                </Badge>
              ) : email.trim() ? (
                <Badge
                  variant="outline"
                  className="h-5 px-1.5 text-[10px] text-muted-foreground"
                >
                  Eşleşen profil bulunamadı
                </Badge>
              ) : null}
            </div>
            <input
              id="browser-login-email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="ornek@gmail.com"
              className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
            />
          </div>

          {/* Browser + Profile selectors */}
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
            <div className="space-y-1">
              <label
                htmlFor="browser-login-browser"
                className="font-medium text-foreground"
              >
                Tarayıcı ({browsers.length} bulundu)
              </label>
              <select
                id="browser-login-browser"
                value={selectedBrowser}
                onChange={(e) => handleBrowserChange(e.target.value)}
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2 text-xs text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                <option value="auto">
                  Otomatik (E-posta Eşleştir · {totalProfileCount} profil)
                </option>
                {browsers.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.name}
                    {b.profiles?.length ? ` (${b.profiles.length} profil)` : ""}
                    {b.is_default ? " ★" : ""}
                  </option>
                ))}
                <option value="default">Sistem Varsayılan Tarayıcısı</option>
              </select>
            </div>

            <div className="space-y-1">
              <label
                htmlFor="browser-login-profile"
                className="font-medium text-foreground"
              >
                Tarayıcı Profili
              </label>
              <select
                id="browser-login-profile"
                value={selectedProfile}
                onChange={(e) => setSelectedProfile(e.target.value)}
                disabled={availableProfiles.length === 0}
                className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2 text-xs text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:opacity-50"
              >
                <option value="">
                  {availableProfiles.length > 0
                    ? "Otomatik / Varsayılan Profil"
                    : "Profil seçimi yok"}
                </option>
                {availableProfiles.map((p) => (
                  <option
                    key={`${p.browser_id}-${p.profile_dir}`}
                    value={p.profile_dir}
                  >
                    {p.email
                      ? `${p.email} (${p.profile_dir})`
                      : `${p.display_name} (${p.profile_dir})`}
                  </option>
                ))}
              </select>
            </div>
          </div>

          {/* Open Antigravity guard for verify_device */}
          {purpose === "verify_device" && ideRunning ? (
            <label className="flex cursor-pointer items-start gap-2 rounded-lg border border-warning/45 bg-warning/10 p-2.5 text-[11px] text-foreground">
              <input
                type="checkbox"
                checked={restartIDE}
                onChange={(e) => setRestartIDE(e.target.checked)}
                className="mt-0.5 h-3.5 w-3.5 shrink-0 rounded border-border accent-primary"
              />
              <span className="leading-snug">
                <strong className="inline-flex items-center gap-1 text-warning">
                  <AlertTriangle className="h-3 w-3" />
                  Antigravity şu an açık:
                </strong>{" "}
                Kimlik çakışmasını önlemek için cihaz onayı öncesi kapatıp bitince otomatik yeniden aç (<code className="font-mono">--restart-ide</code>).
              </span>
            </label>
          ) : null}

          {/* Mode Selector (for login & verify_account) */}
          {purpose !== "verify_device" ? (
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <button
                type="button"
                onClick={() => setMode("direct")}
                className={cn(
                  "rounded-lg border p-2.5 text-left transition-colors",
                  mode === "direct"
                    ? "border-primary/70 bg-primary/10"
                    : "border-border bg-surface-sunken/50 hover:border-border-strong",
                )}
              >
                <div className="flex items-center gap-1.5 font-semibold text-foreground">
                  <ShieldCheck className="h-3.5 w-3.5 text-primary" />
                  <span>
                    {purpose === "verify_account"
                      ? "Tek Tıkla Profilde Doğrula"
                      : "Tek Tıkla Profilde Giriş"}
                  </span>
                </div>
                <p className="mt-1 text-[10.5px] leading-snug text-muted-foreground">
                  {purpose === "verify_account"
                    ? "Profilde Google oturumu açıksa doğrulama ekranını doğrudan açar."
                    : "Profilde Google oturumu zaten açıksa doğrudan OAuth onay ekranını açar."}
                </p>
              </button>

              <button
                type="button"
                onClick={() => setMode("two_step")}
                className={cn(
                  "rounded-lg border p-2.5 text-left transition-colors",
                  mode === "two_step"
                    ? "border-primary/70 bg-primary/10"
                    : "border-border bg-surface-sunken/50 hover:border-border-strong",
                )}
              >
                <div className="flex items-center gap-1.5 font-semibold text-foreground">
                  <Mail className="h-3.5 w-3.5 text-warning" />
                  <span>
                    {purpose === "codex_login"
                      ? "Bağlantıyı Kopyala (Outlook / Manuel)"
                      : purpose === "verify_account"
                        ? "2 Adımlı: Önce Mail → Doğrula"
                        : "2 Adımlı: Önce Mail → Onay"}
                  </span>
                </div>
                <p className="mt-1 text-[10.5px] leading-snug text-muted-foreground">
                  {purpose === "codex_login"
                    ? "Tarayıcı açmadan OAuth linki üretir; Outlook/ChatGPT hesabınızın açık olduğu tarayıcıya yapıştırabilirsiniz."
                    : (
                      <>
                        Önce Gmail&apos;e normal giriş yapıp doğrulamayı geçin, sonra{" "}
                        {purpose === "verify_account" ? "doğrulama sayfasını" : "OAuth onayını"} açın.
                      </>
                    )}
                </p>
              </button>
            </div>
          ) : null}

          {/* Codex Manual URL Copy / 2-Step Guided Panel */}
          {purpose === "codex_login" && mode === "two_step" ? (
            <div className="space-y-2.5 rounded-lg border border-primary/40 bg-primary/5 p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="space-y-0.5">
                  <p className="font-semibold text-foreground">
                    1. Codex OAuth Linkini Oluştur (localhost:1455)
                  </p>
                  <p className="text-[10.5px] text-muted-foreground">
                    Outlook veya profilde bulunamayan hesaplar için linki üretip istediğiniz tarayıcıya yapıştırın.
                  </p>
                </div>
                <Button
                  type="button"
                  size="sm"
                  disabled={twoStepStarted && running}
                  onClick={() => {
                    setActionError(null);
                    setTwoStepStarted(true);
                    onStartLogin({
                      purpose: "codex_login",
                      email: email.trim(),
                      browser: selectedBrowser,
                      profileDir: selectedProfile,
                      noOpen: true,
                      incognito,
                    });
                  }}
                  className="h-7 gap-1.5 px-2.5 text-[11px]"
                >
                  {twoStepStarted && running ? (
                    <Loader2 className="h-3 w-3 animate-spin" />
                  ) : (
                    <ExternalLink className="h-3 w-3" />
                  )}
                  <span>
                    {twoStepStarted && running
                      ? "Bağlantı Dinleniyor…"
                      : "OAuth Linki Oluştur"}
                  </span>
                </Button>
              </div>

              {effectiveTargetUrl ? (
                <div className="space-y-2 border-t border-border/60 pt-2.5">
                  <p className="text-[10.5px] font-medium text-foreground">
                    Link hazır! Kopyalayıp Outlook/ChatGPT oturumunuzun açık olduğu tarayıcıya yapıştırın:
                  </p>
                  <div className="max-h-20 overflow-y-auto break-all rounded border border-border bg-surface-sunken p-2 font-mono text-[10px] text-foreground select-all">
                    {effectiveTargetUrl}
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Button
                      type="button"
                      size="sm"
                      onClick={() => void handleCopyTarget()}
                      className="h-7 gap-1 px-2.5 text-[11px]"
                    >
                      {copiedUrl ? (
                        <Check className="h-3 w-3" />
                      ) : (
                        <Copy className="h-3 w-3" />
                      )}
                      <span>{copiedUrl ? "Link Kopyalandı" : "Bağlantıyı Kopyala"}</span>
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      onClick={() => void handleStep2OpenTarget()}
                      className="h-7 gap-1 px-2.5 text-[11px]"
                    >
                      <ExternalLink className="h-3 w-3" />
                      <span>Seçili Tarayıcıda Aç</span>
                    </Button>
                  </div>
                </div>
              ) : null}
            </div>
          ) : null}

          {/* 2-Step Guided Panel (Google) */}
          {purpose !== "verify_device" && purpose !== "codex_login" && mode === "two_step" ? (
            <div className="space-y-2.5 rounded-lg border border-warning/40 bg-warning/5 p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="space-y-0.5">
                  <p className="font-semibold text-foreground">
                    Adım 1: Seçilen profilde önce Gmail / Google girişi yapın
                  </p>
                  <p className="text-[10.5px] text-muted-foreground">
                    {purpose === "verify_account"
                      ? "Mail açılırken doğrulama adresi hazır tutulur."
                      : "Mail açılırken arka planda OAuth dinleyicisi hazır tutulur."}
                  </p>
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant={mailOpened ? "outline" : "default"}
                  onClick={() => void handleStep1OpenMailAndPrepare()}
                  className="h-7 gap-1.5 px-2.5 text-[11px]"
                >
                  <Mail className="h-3.5 w-3.5" />
                  <span>{mailOpened ? "Maili Tekrar Aç" : "1. Mail Girişini Aç"}</span>
                </Button>
              </div>

              <div className="border-t border-border/60 pt-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="space-y-0.5">
                    <p className="font-semibold text-foreground">
                      {purpose === "verify_account"
                        ? "Adım 2: Mail girişi bitince doğrulama sayfasını açın"
                        : "Adım 2: Mail girişi bitince OAuth onayını açın"}
                    </p>
                    <p className="text-[10.5px] text-muted-foreground">
                      {effectiveTargetUrl
                        ? "Link hazır! Aynı profilde açın veya kopyalayıp yapıştırın."
                        : twoStepStarted && running
                          ? "Link hazırlanıyor…"
                          : "Adım 1'e bastığınızda link burada aktifleşir."}
                    </p>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Button
                      type="button"
                      size="sm"
                      disabled={!effectiveTargetUrl}
                      onClick={() => void handleStep2OpenTarget()}
                      className="h-7 gap-1.5 px-2.5 text-[11px]"
                    >
                      {twoStepStarted && running && !effectiveTargetUrl ? (
                        <Loader2 className="h-3 w-3 animate-spin" />
                      ) : (
                        <ExternalLink className="h-3 w-3" />
                      )}
                      <span>
                        {purpose === "verify_account"
                          ? "2. Doğrulamayı Aç"
                          : "2. OAuth Onayını Aç"}
                      </span>
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={!effectiveTargetUrl}
                      onClick={() => void handleCopyTarget()}
                      className="h-7 gap-1 px-2 text-[11px]"
                    >
                      {copiedUrl ? (
                        <Check className="h-3 w-3 text-success" />
                      ) : (
                        <Copy className="h-3 w-3" />
                      )}
                      <span>{copiedUrl ? "Kopyalandı" : "Kopyala"}</span>
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          ) : null}

          {/* Optional advanced incognito checkbox */}
          <label className="flex cursor-pointer items-center gap-2 text-[11px] text-muted-foreground">
            <input
              type="checkbox"
              checked={incognito}
              onChange={(e) => setIncognito(e.target.checked)}
              className="h-3.5 w-3.5 rounded border-border accent-primary"
            />
            <span>
              Gelişmiş: Gizli/InPrivate pencerede aç (çerez taşımaz — yalnızca özel durumlarda)
            </span>
          </label>

          {actionError ? (
            <p className="rounded border border-destructive/40 bg-destructive/10 px-2.5 py-1.5 text-[11px] text-destructive">
              {actionError}
            </p>
          ) : null}
        </div>

        <DialogFooter className="mt-1 gap-2 sm:gap-2">
          {twoStepStarted && running ? (
            <Button
              type="button"
              variant="destructive"
              size="sm"
              onClick={() => {
                onStopJob();
                setTwoStepStarted(false);
              }}
            >
              Dinleyiciyi Durdur
            </Button>
          ) : null}
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => onOpenChange(false)}
          >
            Kapat
          </Button>
          {purpose === "verify_device" || mode === "direct" ? (
            <Button
              type="button"
              size="sm"
              disabled={running}
              onClick={handleDirectStart}
              className="gap-1.5"
            >
              <LogIn className="h-3.5 w-3.5" />
              <span>{directBtnLabel}</span>
            </Button>
          ) : null}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
