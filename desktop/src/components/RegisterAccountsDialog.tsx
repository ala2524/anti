import * as React from "react";
import { Loader2, ShieldCheck, UserPlus, Users } from "lucide-react";
import { ACCOUNT_TIERS } from "@/components/shared";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { AccountTier, RegisterAccountEntry } from "@/lib/types";
import { cn } from "@/lib/utils";

interface RegisterAccountsDialogProps {
  open: boolean;
  onClose: () => void;
  onSubmit: (entries: RegisterAccountEntry[]) => Promise<void>;
  onSubmitAndLogin?: (entry: RegisterAccountEntry) => Promise<void>;
}

const VALID_TIERS = new Set<string>(["ultra", "pro", "student", "plus", "free"]);

function normalizeInlineTier(raw?: string): AccountTier | undefined {
  if (!raw) {
    return undefined;
  }
  const low = raw.trim().toLowerCase().replace(/^ai[-_\s]+/, "");
  if (VALID_TIERS.has(low)) {
    return low as AccountTier;
  }
  if (low === "ogrenci" || low === "öğrenci" || low === "edu") {
    return "student";
  }
  if (low === "standart" || low === "standard" || low === "basic") {
    return "free";
  }
  return undefined;
}

export function parseBulkEntries(
  rawText: string,
  defaultTier: AccountTier,
): RegisterAccountEntry[] {
  const seen = new Set<string>();
  const out: RegisterAccountEntry[] = [];
  const lines = rawText.split(/\r?\n/);

  for (const rawLine of lines) {
    const trimmed = rawLine.trim().replace(/^\d+\s*[).:\-]\s*/, "").replace(/^[-*•]\s+/, "");
    if (!trimmed || trimmed.startsWith("#")) {
      continue;
    }
    const parts = trimmed
      .split(/[,;\t\s]+/)
      .map((p) => p.trim())
      .filter(Boolean);
    if (parts.length === 0) {
      continue;
    }
    const email = parts[0];
    if (!email.includes("@")) {
      continue;
    }
    const key = email.toLowerCase();
    if (seen.has(key)) {
      continue;
    }
    seen.add(key);

    const parsedTier = parts.length > 1 ? normalizeInlineTier(parts.slice(1).join(" ")) : undefined;
    out.push({
      email,
      tier: parsedTier ?? defaultTier,
    });
  }
  return out;
}

export function RegisterAccountsDialog({
  open,
  onClose,
  onSubmit,
  onSubmitAndLogin,
}: RegisterAccountsDialogProps) {
  const [mode, setMode] = React.useState<"single" | "bulk">("single");
  const [singleEmail, setSingleEmail] = React.useState("");
  const [singleTier, setSingleTier] = React.useState<AccountTier>("pro");
  const [singleName, setSingleName] = React.useState("");
  const [bulkText, setBulkText] = React.useState("");
  const [bulkDefaultTier, setBulkDefaultTier] = React.useState<AccountTier>("plus");
  const [busy, setBusy] = React.useState(false);
  const [formError, setFormError] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (!open) {
      setBusy(false);
      setFormError(null);
    }
  }, [open]);

  const parsedBulk = React.useMemo(
    () => parseBulkEntries(bulkText, bulkDefaultTier),
    [bulkDefaultTier, bulkText],
  );

  const handleSubmit = async (e: React.FormEvent, loginNow = false) => {
    e.preventDefault();
    if (busy) {
      return;
    }
    setFormError(null);

    let entries: RegisterAccountEntry[] = [];
    if (mode === "single") {
      const cleaned = singleEmail.trim();
      if (!cleaned || !cleaned.includes("@") || /\s/.test(cleaned)) {
        setFormError("Lütfen geçerli bir Google e-posta adresi girin.");
        return;
      }
      entries = [
        {
          email: cleaned,
          tier: singleTier,
          name: singleName.trim() || undefined,
        },
      ];
    } else {
      if (parsedBulk.length === 0) {
        setFormError("En az bir geçerli e-posta satırı girin.");
        return;
      }
      entries = parsedBulk;
    }

    setBusy(true);
    try {
      if (loginNow && mode === "single" && onSubmitAndLogin) {
        await onSubmitAndLogin(entries[0]);
      } else {
        await onSubmit(entries);
      }
      setSingleEmail("");
      setSingleName("");
      setBulkText("");
      onClose();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(next) => !next && !busy && onClose()}>
      <DialogContent className="max-w-lg border-border bg-popover p-5">
        <DialogHeader className="space-y-1.5">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-primary/15 text-primary">
              <UserPlus className="h-4 w-4" />
            </div>
            <DialogTitle className="text-sm font-semibold">
              Hesap Havuzuna Ekle (Şifresiz Ön Tanımlama)
            </DialogTitle>
          </div>
          <DialogDescription className="text-xs leading-relaxed text-muted-foreground">
            Hesap e-postalarınızı ve planlarını tanımlayın. Girilmemiş hesaplar{" "}
            <strong className="text-foreground">Giriş Bekliyor</strong> olarak işaretlenir ve sırayla tek tıkla resmi Google OAuth girişi yapabilirsiniz.
          </DialogDescription>
        </DialogHeader>

        {/* Mode Tabs */}
        <div className="flex gap-1.5 rounded-md border border-border bg-surface-sunken p-1">
          <button
            type="button"
            onClick={() => {
              setMode("single");
              setFormError(null);
            }}
            className={cn(
              "flex flex-1 items-center justify-center gap-1.5 rounded py-1.5 text-xs font-medium transition-colors",
              mode === "single"
                ? "bg-surface-elevated text-foreground shadow-sm"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            <UserPlus className="h-3.5 w-3.5" />
            <span>Tek Hesap</span>
          </button>
          <button
            type="button"
            onClick={() => {
              setMode("bulk");
              setFormError(null);
            }}
            className={cn(
              "flex flex-1 items-center justify-center gap-1.5 rounded py-1.5 text-xs font-medium transition-colors",
              mode === "bulk"
                ? "bg-surface-elevated text-foreground shadow-sm"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Users className="h-3.5 w-3.5" />
            <span>Toplu Liste</span>
          </button>
        </div>

        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3">
          {mode === "single" ? (
            <div className="space-y-2.5">
              <div className="space-y-1">
                <label
                  htmlFor="register-single-email"
                  className="text-[11px] font-medium text-foreground"
                >
                  Google E-posta Adresi
                </label>
                <input
                  id="register-single-email"
                  type="email"
                  autoFocus
                  placeholder="ornek@gmail.com"
                  value={singleEmail}
                  onChange={(e) => setSingleEmail(e.target.value)}
                  className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 font-mono text-xs text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                />
              </div>

              <div className="grid grid-cols-2 gap-2.5">
                <div className="space-y-1">
                  <label
                    htmlFor="register-single-tier"
                    className="text-[11px] font-medium text-foreground"
                  >
                    Hesap Planı
                  </label>
                  <select
                    id="register-single-tier"
                    value={singleTier}
                    onChange={(e) => setSingleTier(e.target.value as AccountTier)}
                    className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2 text-xs font-medium text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                  >
                    {ACCOUNT_TIERS.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.label}
                      </option>
                    ))}
                    <option value="">Seçilmedi</option>
                  </select>
                </div>

                <div className="space-y-1">
                  <label
                    htmlFor="register-single-name"
                    className="text-[11px] font-medium text-foreground"
                  >
                    Etiket / Not (İsteğe bağlı)
                  </label>
                  <input
                    id="register-single-name"
                    type="text"
                    placeholder="Örn: Ana Hesap"
                    value={singleName}
                    onChange={(e) => setSingleName(e.target.value)}
                    className="h-8 w-full rounded-md border border-border bg-surface-sunken px-2.5 text-xs text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                  />
                </div>
              </div>
            </div>
          ) : (
            <div className="space-y-2.5">
              <div className="flex items-center justify-between gap-2">
                <label
                  htmlFor="register-bulk-text"
                  className="text-[11px] font-medium text-foreground"
                >
                  Her satıra bir e-posta (isteğe bağlı yanına plan: ultra, pro, student, plus)
                </label>
                <span className="font-mono text-[10.5px] text-primary">
                  {parsedBulk.length} geçerli hesap
                </span>
              </div>
              <textarea
                id="register-bulk-text"
                rows={5}
                autoFocus
                placeholder={
                  "hesap1@gmail.com, ultra\nhesap2@gmail.com, pro\nhesap3@gmail.com, student\nhesap4@gmail.com"
                }
                value={bulkText}
                onChange={(e) => setBulkText(e.target.value)}
                className="w-full rounded-md border border-border bg-surface-sunken p-2.5 font-mono text-xs text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              />
              <div className="flex items-center justify-between gap-2">
                <label
                  htmlFor="register-bulk-tier"
                  className="text-[11px] text-muted-foreground"
                >
                  Plan yazılmayan satırlar için varsayılan plan:
                </label>
                <select
                  id="register-bulk-tier"
                  value={bulkDefaultTier}
                  onChange={(e) => setBulkDefaultTier(e.target.value as AccountTier)}
                  className="h-7 rounded border border-border bg-surface-sunken px-2 text-xs font-medium text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                >
                  {ACCOUNT_TIERS.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.label}
                    </option>
                  ))}
                  <option value="">Seçilmedi</option>
                </select>
              </div>
            </div>
          )}

          <div className="flex items-start gap-2 rounded-md border border-border/80 bg-surface-sunken/70 px-3 py-2 text-[11px] leading-snug text-muted-foreground">
            <ShieldCheck className="mt-0.5 h-3.5 w-3.5 shrink-0 text-success" />
            <span>
              Gmail şifresi istenmez ve kaydedilmez. Her hesaba tarayıcıdan bir kez resmi Google OAuth ile giriş yaptığınızda şifreli{" "}
              <code className="font-mono text-foreground">refresh_token</code> yerel kasaya kaydedilir.
            </span>
          </div>

          {formError ? (
            <p className="rounded-md border border-destructive/40 bg-destructive/10 px-2.5 py-1.5 text-xs text-destructive">
              {formError}
            </p>
          ) : null}

          <DialogFooter className="gap-2 pt-1 sm:gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={onClose}
              disabled={busy}
            >
              İptal
            </Button>
            {mode === "single" && onSubmitAndLogin ? (
              <>
                <Button type="submit" variant="outline" size="sm" disabled={busy} className="gap-1.5">
                  {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <UserPlus className="h-3.5 w-3.5" />}
                  <span>Sadece Havuza Ekle</span>
                </Button>
                <Button
                  type="button"
                  size="sm"
                  disabled={busy}
                  onClick={(e) => void handleSubmit(e, true)}
                  className="gap-1.5"
                >
                  {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <UserPlus className="h-3.5 w-3.5" />}
                  <span>Kaydet ve Giriş Yap (anti login)</span>
                </Button>
              </>
            ) : (
              <Button type="submit" size="sm" disabled={busy} className="gap-1.5">
                {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <UserPlus className="h-3.5 w-3.5" />}
                <span>
                  {mode === "single"
                    ? "Havuzda Tanımla"
                    : `Toplu Tanımla (${parsedBulk.length})`}
                </span>
              </Button>
            )}
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
