import * as React from "react";
import {
  AlertCircle,
  AlertTriangle,
  Check,
  CheckCircle2,
  Copy,
  FileCode2,
  FolderOpen,
  Globe,
  HardDrive,
  Loader2,
  RefreshCw,
  Save,
  ShieldCheck,
  Stethoscope,
  TerminalSquare,
  Trash2,
  XCircle,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useToast } from "@/components/ui/toast";
import {
  copyToClipboard,
  formatBytes,
  formatShortDate,
  type ConfirmOptions,
  type RunCommandOptions,
} from "@/components/shared";
import { bridge } from "@/lib/bridge";
import type {
  DoctorCheck,
  DoctorResponse,
  InfoResponse,
  OpenFolderTarget,
} from "@/lib/types";
import { cn } from "@/lib/utils";

interface PortablePageProps {
  info: InfoResponse | null;
  loadingInfo: boolean;
  runningCommand: boolean;
  onRefreshInfo: () => Promise<void>;
  onRefreshAccounts: () => void;
  onInstallPath: () => Promise<void>;
  onUninstallPath: () => Promise<void>;
  onVerifyDevice: (force?: boolean) => void;
  onRunCommand: (opts: RunCommandOptions) => Promise<void>;
  onConfirm: (opts: ConfirmOptions) => void;
}

const CHECK_LABELS: Record<string, string> = {
  MODE: "Çalışma Modu",
  DATA_DIR: "Veri Klasörü",
  DATABASE: "Hesap Veritabanı",
  MASTER_KEY: "Şifreleme Anahtarı (.mk)",
  IDE_DB: "Antigravity IDE Veritabanı",
  AGY_EXE: "Antigravity CLI (agy)",
  CLI_CREDS: "CLI Kimlik Deposu",
  DEVICE_VERIFY: "Antigravity Cihaz Doğrulaması",
  IDE_EXE: "Antigravity IDE Uygulaması",
  ACCOUNTS: "Kayıtlı Hesap Sayısı",
};

function DoctorStatusIcon({ status }: { status: DoctorCheck["status"] }) {
  if (status === "ok") {
    return <CheckCircle2 className="h-4 w-4 shrink-0 text-success" />;
  }
  if (status === "warn") {
    return <AlertTriangle className="h-4 w-4 shrink-0 text-warning" />;
  }
  return <XCircle className="h-4 w-4 shrink-0 text-destructive" />;
}

export function PortablePage({
  info,
  loadingInfo,
  runningCommand,
  onRefreshInfo,
  onRefreshAccounts,
  onInstallPath,
  onUninstallPath,
  onVerifyDevice,
  onRunCommand,
  onConfirm,
}: PortablePageProps) {
  const { toast } = useToast();

  const [portableEnabled, setPortableEnabled] = React.useState(false);
  const [dataDirInput, setDataDirInput] = React.useState("data");
  const [createMarker, setCreateMarker] = React.useState(false);
  const [savingConfig, setSavingConfig] = React.useState(false);
  const [migrateSrcDir, setMigrateSrcDir] = React.useState("");
  const [migrateBusy, setMigrateBusy] = React.useState(false);
  const [pathBusy, setPathBusy] = React.useState(false);
  const [copiedKey, setCopiedKey] = React.useState<string | null>(null);

  const [doctor, setDoctor] = React.useState<DoctorResponse | null>(null);
  const [loadingDoctor, setLoadingDoctor] = React.useState(true);
  const [doctorError, setDoctorError] = React.useState<string | null>(null);

  const loadDoctor = React.useCallback(async () => {
    setLoadingDoctor(true);
    try {
      const res = await bridge.getDoctor();
      setDoctor(res);
      setDoctorError(res.error && res.checks.length === 0 ? res.error : null);
    } catch (err) {
      setDoctorError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoadingDoctor(false);
    }
  }, []);

  React.useEffect(() => {
    void loadDoctor();
  }, [loadDoctor]);

  React.useEffect(() => {
    if (!info) {
      return;
    }
    setPortableEnabled(
      info.config?.portable !== undefined ? Boolean(info.config.portable) : info.portable,
    );
    setDataDirInput(info.config?.data_dir || "data");
    const markerFile = info.files.find((f) => f.name === "anti.portable");
    setCreateMarker(Boolean(markerFile?.exists));
  }, [info]);

  const handleCopy = async (key: string, value?: string) => {
    if (!value) {
      return;
    }
    const ok = await copyToClipboard(value);
    if (ok) {
      setCopiedKey(key);
      toast({ title: "Yol kopyalandı", variant: "success", durationMs: 1800 });
      window.setTimeout(() => setCopiedKey(null), 1600);
    }
  };

  const handleOpenFolder = async (target: OpenFolderTarget) => {
    try {
      const res = await bridge.openFolder(target);
      toast({
        title: "Klasör açıldı",
        description: res.opened,
        variant: "success",
      });
    } catch (err) {
      toast({
        title: "Klasör açılamadı",
        description: err instanceof Error ? err.message : String(err),
        variant: "destructive",
      });
    }
  };

  const handleSaveConfig = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingConfig(true);
    try {
      await bridge.updateConfig({
        portable: portableEnabled,
        data_dir: dataDirInput.trim() || "data",
        create_marker: createMarker,
      });
      await Promise.all([onRefreshInfo(), loadDoctor()]);
      onRefreshAccounts();
      toast({
        title: "Yapılandırma kaydedildi",
        description: "Taşınabilir klasör ayarları güncellendi.",
        variant: "success",
      });
    } catch (err) {
      toast({
        title: "Yapılandırma kaydedilemedi",
        description: err instanceof Error ? err.message : String(err),
        variant: "destructive",
      });
    } finally {
      setSavingConfig(false);
    }
  };

  const runPortableMigrate = async (src: string, overwrite: boolean) => {
    setMigrateBusy(true);
    try {
      const res = await bridge.portableMigrate(src, overwrite);
      await Promise.all([onRefreshInfo(), loadDoctor()]);
      onRefreshAccounts();
      toast({
        title: "Veri aktarımı tamamlandı",
        description: `Aktarılan: ${(res.copied ?? []).join(", ")}`,
        variant: "success",
      });
      setMigrateSrcDir("");
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      if (!overwrite && msg.includes("mevcut bir cloud_accounts.db zaten var")) {
        onConfirm({
          title: "Mevcut Veritabanının Üzerine Yaz",
          description:
            "Aktif veri klasöründe zaten bir cloud_accounts.db dosyası var. Önceki sürümden içe aktarıldığında mevcut hesap/gateway verisinin üzerine yazılacak. Devam edilsin mi?",
          confirmLabel: "Üzerine Yaz ve Aktar",
          variant: "destructive",
          onConfirm: () => runPortableMigrate(src, true),
        });
      } else {
        toast({
          title: "Veri aktarılamadı",
          description: msg,
          variant: "destructive",
        });
      }
    } finally {
      setMigrateBusy(false);
    }
  };

  const handleMigrateSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const src = migrateSrcDir.trim();
    if (!src) return;
    void runPortableMigrate(src, false);
  };

  const handleInstallPathClick = async () => {
    setPathBusy(true);
    try {
      await onInstallPath();
      await loadDoctor();
    } finally {
      setPathBusy(false);
    }
  };

  const handleUninstallPathClick = () => {
    onConfirm({
      title: "PATH Ortam Değişkeninden Kaldır",
      description:
        "Kullanıcı PATH kaydı kaldırıldığında, yeni açılan terminallerde doğrudan anti komutu çalışmayacaktır. Test veya temizlik için devam etmek istiyor musunuz?",
      commandPreview: info?.path_target_dir || undefined,
      confirmLabel: "PATH'ten Kaldır",
      variant: "destructive",
      onConfirm: async () => {
        setPathBusy(true);
        try {
          await onUninstallPath();
          await loadDoctor();
        } finally {
          setPathBusy(false);
        }
      },
    });
  };

  const handleInitStore = async () => {
    await onRunCommand({
      command: "init",
      showOutputDrawer: true,
      onDone: (code) => {
        if (code === 0) {
          void onRefreshInfo();
          void loadDoctor();
          onRefreshAccounts();
        }
      },
    });
  };

  const okCount = doctor?.checks.filter((c) => c.status === "ok").length ?? 0;
  const totalCount = doctor?.checks.length ?? 0;

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            1. Gereklilikler &amp; PATH
          </h1>
          <p className="text-xs text-muted-foreground">
            İlk kurulum önceliği: Windows PATH ortam değişkenini tanımlayın, sistem gerekliliklerini ve taşınabilir klasörü doğrulayın.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                size="sm"
                variant="outline"
                disabled={runningCommand}
                onClick={() => void handleInitStore()}
                className="gap-1.5"
              >
                <HardDrive className="h-3.5 w-3.5 text-primary" />
                <span>Depoyu Başlat</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Eksik veri klasörü, anahtar ve DB dosyalarını oluşturur (anti init)</TooltipContent>
          </Tooltip>

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                size="sm"
                variant="outline"
                disabled={loadingDoctor || runningCommand}
                onClick={() => {
                  void onRefreshInfo();
                  void loadDoctor();
                }}
                className="gap-1.5"
              >
                <RefreshCw
                  className={cn("h-3.5 w-3.5", loadingDoctor && "animate-spin")}
                />
                <span>Kontrolü Yenile</span>
              </Button>
            </TooltipTrigger>
            <TooltipContent>Sistem gerekliliklerini ve PATH durumunu yeniden tarar</TooltipContent>
          </Tooltip>
        </div>
      </div>

      {/* Priority 1 Hero Card: Windows PATH Setup */}
      <Card
        className={cn(
          "border bg-surface transition-colors",
          info?.path_supported && !info.path_installed
            ? "border-warning/60 bg-warning/5"
            : "border-border",
        )}
      >
        <CardHeader className="pb-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <div
                className={cn(
                  "flex h-8 w-8 items-center justify-center rounded-lg border",
                  info?.path_installed
                    ? "border-success/30 bg-success/10 text-success"
                    : "border-warning/30 bg-warning/10 text-warning",
                )}
              >
                <TerminalSquare className="h-4 w-4" />
              </div>
              <div>
                <CardTitle className="flex items-center gap-2">
                  <span>PATH Ortam Değişkeni (İlk Kurulum Önceliği)</span>
                </CardTitle>
                <CardDescription>
                  Herhangi bir klasörden veya .bat dosyasından yol vermeden doğrudan{" "}
                  <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
                    anti
                  </code>{" "}
                  komutunu çalıştırabilmek için kullanıcı PATH kaydı
                </CardDescription>
              </div>
            </div>

            {info ? (
              info.path_supported ? (
                <Badge
                  variant={info.path_installed ? "success" : "warning"}
                  className="whitespace-nowrap"
                >
                  {info.path_installed ? "Kurulu & Aktif" : "Kurulum Gerekli"}
                </Badge>
              ) : (
                <Badge variant="outline">Desteklenmiyor</Badge>
              )
            ) : null}
          </div>
        </CardHeader>

        <CardContent className="space-y-3">
          {loadingInfo && !info ? (
            <Skeleton className="h-20 w-full" />
          ) : !info ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/35 bg-destructive/10 px-3 py-2.5 text-xs">
              <div className="flex items-center gap-2 text-destructive">
                <AlertCircle className="h-4 w-4 shrink-0" />
                <span>Sistem bilgisi alınamadı. PATH durumu görüntülenemiyor.</span>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={() => void onRefreshInfo()}
                disabled={loadingInfo}
                className="h-7 gap-1.5 px-2.5 text-xs"
              >
                <RefreshCw className={cn("h-3 w-3", loadingInfo && "animate-spin")} />
                <span>Tekrar Dene</span>
              </Button>
            </div>
          ) : (
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div className="min-w-0 flex-1 space-y-1 rounded-md border border-border/80 bg-surface-sunken/70 p-2.5">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[11px] font-medium text-muted-foreground">
                    PATH Hedef Klasörü
                  </span>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon"
                        onClick={() =>
                          void handleCopy("path_target", info.path_target_dir)
                        }
                        aria-label="PATH klasörünü kopyala"
                        className="h-6 w-6"
                      >
                        {copiedKey === "path_target" ? (
                          <Check className="h-3 w-3 text-success" />
                        ) : (
                          <Copy className="h-3 w-3" />
                        )}
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>Yolu kopyala</TooltipContent>
                  </Tooltip>
                </div>
                <p className="selectable break-all font-mono text-[11px] text-foreground">
                  {info.path_target_dir || "—"}
                </p>
              </div>

              {info.path_supported ? (
                <div className="flex shrink-0 flex-wrap items-center gap-2">
                  {!info.path_installed ? (
                    <Button
                      size="sm"
                      disabled={pathBusy}
                      onClick={() => void handleInstallPathClick()}
                      className="gap-1.5"
                    >
                      {pathBusy ? (
                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                      ) : (
                        <TerminalSquare className="h-3.5 w-3.5" />
                      )}
                      <span>PATH&apos;e Kur (Önerilen)</span>
                    </Button>
                  ) : (
                    <>
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={pathBusy}
                        onClick={() => void handleInstallPathClick()}
                        className="gap-1.5"
                      >
                        <CheckCircle2 className="h-3.5 w-3.5 text-success" />
                        <span>Doğrula</span>
                      </Button>
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={pathBusy}
                        onClick={handleUninstallPathClick}
                        className="gap-1.5 text-destructive hover:text-destructive"
                      >
                        {pathBusy ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <Trash2 className="h-3.5 w-3.5" />
                        )}
                        <span>PATH&apos;ten Kaldır</span>
                      </Button>
                    </>
                  )}
                </div>
              ) : (
                <span className="text-xs text-muted-foreground">
                  Otomatik PATH kurulumu yalnızca Windows&apos;ta desteklenir.
                </span>
              )}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Priority 2 Card: Antigravity First-Time Device Verification */}
      <Card
        className={cn(
          "border bg-surface transition-colors",
          info?.device_verification?.needs_verification
            ? "border-destructive/45 bg-destructive/5"
            : "border-border",
        )}
      >
        <CardHeader className="pb-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <div
                className={cn(
                  "flex h-8 w-8 items-center justify-center rounded-lg border",
                  info?.device_verification?.verified
                    ? "border-success/30 bg-success/10 text-success"
                    : !info?.device_verification?.agy_installed
                      ? "border-destructive/30 bg-destructive/10 text-destructive"
                      : "border-warning/30 bg-warning/10 text-warning",
                )}
              >
                <Globe className="h-4 w-4" />
              </div>
              <div>
                <CardTitle>
                  Antigravity Cihaz Doğrulaması (İlk Giriş Onayı)
                </CardTitle>
                <CardDescription>
                  Bu bilgisayarda{" "}
                  <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
                    agy login
                  </code>{" "}
                  ile cihaz onayı tamamlanmadan CLI geçişleri çalışmaz
                </CardDescription>
              </div>
            </div>

            {info?.device_verification ? (
              <Badge
                variant={
                  info.device_verification.verified
                    ? "success"
                    : !info.device_verification.agy_installed
                      ? "destructive"
                      : "warning"
                }
                className="whitespace-nowrap"
              >
                {info.device_verification.verified
                  ? "Doğrulandı"
                  : !info.device_verification.agy_installed
                    ? "agy Kurulu Değil"
                    : "İlk Onay Gerekli"}
              </Badge>
            ) : null}
          </div>
        </CardHeader>

        <CardContent className="space-y-3">
          {loadingInfo && !info ? (
            <Skeleton className="h-16 w-full" />
          ) : info?.device_verification ? (
            <>
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                <div className="rounded-md border border-border/80 bg-surface-sunken/70 p-2 text-xs">
                  <span className="text-[10.5px] text-muted-foreground">
                    Antigravity CLI (agy)
                  </span>
                  <p className="mt-0.5 font-medium text-foreground">
                    {info.device_verification.agy_installed
                      ? "Kurulu"
                      : "Bulunamadı"}
                  </p>
                </div>
                <div className="rounded-md border border-border/80 bg-surface-sunken/70 p-2 text-xs">
                  <span className="text-[10.5px] text-muted-foreground">
                    CLI Oturumu (agy login)
                  </span>
                  <p className="mt-0.5 font-medium text-foreground">
                    {info.device_verification.cli_authenticated
                      ? "Doğrulandı"
                      : "Doğrulanmamış"}
                  </p>
                </div>
                <div className="rounded-md border border-border/80 bg-surface-sunken/70 p-2 text-xs">
                  <span className="text-[10.5px] text-muted-foreground">
                    Cihaz Durumu (~/.gemini/antigravity)
                  </span>
                  <p className="mt-0.5 font-medium text-foreground">
                    {info.device_verification.device_state_present ||
                    info.device_verification.machine_marker
                      ? "Hazır"
                      : "İlk Onay Bekliyor"}
                  </p>
                </div>
              </div>

              {info.device_verification.reason ? (
                <p className="text-xs text-destructive">
                  {info.device_verification.reason}
                </p>
              ) : null}

              <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="text-[11px] text-muted-foreground">
                  {info.device_verification.verified
                    ? "Cihazınız doğrulanmış durumda; CLI geçişleri doğrudan tarayıcı açmadan anında uygulanır."
                    : "Aşağıdaki buton önce resmi tarayıcı giriş & cihaz onayını başlatır; ardından CLI geçişi otomatik açılır."}
                </p>
                <div className="flex shrink-0 flex-wrap items-center gap-2">
                  {info.device_verification.needs_verification ? (
                    <Button
                      size="sm"
                      disabled={
                        runningCommand || !info.device_verification.agy_installed
                      }
                      onClick={() => onVerifyDevice(false)}
                      className="gap-1.5"
                    >
                      <Globe className="h-3.5 w-3.5" />
                      <span>Tarayıcıda Giriş &amp; Onay Başlat</span>
                    </Button>
                  ) : (
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={runningCommand}
                      onClick={() => onVerifyDevice(true)}
                      className="gap-1.5"
                    >
                      <Globe className="h-3.5 w-3.5" />
                      <span>Tekrar Doğrula (Tarayıcı)</span>
                    </Button>
                  )}
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={loadingInfo || loadingDoctor || runningCommand}
                    onClick={() => {
                      void onRefreshInfo();
                      void loadDoctor();
                    }}
                    className="gap-1.5"
                  >
                    <RefreshCw
                      className={cn("h-3.5 w-3.5", loadingInfo && "animate-spin")}
                    />
                    <span>Durumu Kontrol Et</span>
                  </Button>
                </div>
              </div>
            </>
          ) : (
            <p className="text-xs text-muted-foreground">
              Cihaz doğrulama bilgisi alınamadı.
            </p>
          )}
        </CardContent>
      </Card>

      {/* System Requirements Checklist (`anti doctor`) */}
      <Card className="border-border bg-surface">
        <CardHeader className="pb-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <ShieldCheck className="h-4 w-4 text-primary" />
              <CardTitle>Sistem Gereklilikleri Kontrol Listesi</CardTitle>
            </div>
            <div className="flex items-center gap-2">
              {totalCount > 0 ? (
                <Badge variant={doctor?.ok ? "success" : "warning"}>
                  {okCount}/{totalCount} Hazır
                </Badge>
              ) : null}
              <Button
                variant="outline"
                size="sm"
                disabled={runningCommand}
                onClick={() =>
                  void onRunCommand({
                    command: "doctor",
                    showOutputDrawer: true,
                  })
                }
                className="h-7 gap-1.5 px-2.5 text-xs"
              >
                <Stethoscope className="h-3 w-3" />
                <span>Canlı Çıktı (doctor)</span>
              </Button>
            </div>
          </div>
          <CardDescription>
            Yerel veritabanı, şifreleme anahtarı, Antigravity CLI ve IDE bağlantısı durumu
          </CardDescription>
        </CardHeader>

        <CardContent>
          {loadingDoctor && !doctor ? (
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {Array.from({ length: 6 }).map((_, idx) => (
                <Skeleton key={idx} className="h-14 w-full" />
              ))}
            </div>
          ) : doctorError && (!doctor || doctor.checks.length === 0) ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/35 bg-destructive/10 px-3 py-2.5 text-xs text-destructive">
              <span>Tanılama çalıştırılamadı: {doctorError}</span>
              <Button
                variant="outline"
                size="sm"
                onClick={() => void loadDoctor()}
                className="h-7 px-2.5 text-xs"
              >
                Tekrar Dene
              </Button>
            </div>
          ) : doctor && doctor.checks.length > 0 ? (
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {doctor.checks.map((chk) => (
                <div
                  key={chk.key}
                  className={cn(
                    "flex items-start gap-2.5 rounded-md border p-2.5 text-xs",
                    chk.status === "ok"
                      ? "border-border/80 bg-surface-sunken/50"
                      : chk.status === "warn"
                        ? "border-warning/35 bg-warning/5"
                        : "border-destructive/35 bg-destructive/5",
                  )}
                >
                  <DoctorStatusIcon status={chk.status} />
                  <div className="min-w-0 flex-1 space-y-0.5">
                    <div className="flex items-center justify-between gap-1.5">
                      <span className="truncate font-medium text-foreground">
                        {CHECK_LABELS[chk.key] ?? chk.key}
                      </span>
                      <code className="shrink-0 rounded bg-surface-sunken px-1 py-0.5 text-[9.5px] text-muted-foreground">
                        {chk.key}
                      </code>
                    </div>
                    <p
                      title={chk.detail}
                      className="selectable line-clamp-2 break-all font-mono text-[10.5px] text-muted-foreground"
                    >
                      {chk.detail}
                    </p>
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <p className="text-xs text-muted-foreground">
              Gereklilik detayı için &quot;Canlı Çıktı (doctor)&quot; butonunu kullanabilirsiniz.
            </p>
          )}
        </CardContent>
      </Card>

      {/* Directories + Portable Config Grid */}
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        {/* Directories Card */}
        <Card className="border-border bg-surface">
          <CardHeader className="pb-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <HardDrive className="h-4 w-4 text-primary" />
                <CardTitle>Çalışma Dizinleri</CardTitle>
              </div>
              {info ? (
                <Badge variant={info.portable ? "default" : "outline"}>
                  {info.portable ? "Taşınabilir Mod" : "Standart Mod"}
                </Badge>
              ) : null}
            </div>
            <CardDescription>
              Uygulama kökü ve şifreli hesap veritabanının tutulduğu aktif dizin
            </CardDescription>
          </CardHeader>

          <CardContent className="space-y-3">
            {loadingInfo && !info ? (
              <div className="space-y-2">
                <Skeleton className="h-14 w-full" />
                <Skeleton className="h-14 w-full" />
              </div>
            ) : (
              <>
                <div className="space-y-1.5 rounded-md border border-border/80 bg-surface-sunken/70 p-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[11px] font-medium text-muted-foreground">
                      Taşınabilir Kök Dizini
                    </span>
                    <div className="flex items-center gap-1">
                      <Tooltip>
                        <TooltipTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon"
                            onClick={() =>
                              void handleCopy("portable_root", info?.portable_root)
                            }
                            aria-label="Kök dizin yolunu kopyala"
                            className="h-6 w-6"
                          >
                            {copiedKey === "portable_root" ? (
                              <Check className="h-3 w-3 text-success" />
                            ) : (
                              <Copy className="h-3 w-3" />
                            )}
                          </Button>
                        </TooltipTrigger>
                        <TooltipContent>Yolu kopyala</TooltipContent>
                      </Tooltip>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => void handleOpenFolder("portable")}
                        className="h-6 gap-1 px-2 text-[11px]"
                      >
                        <FolderOpen className="h-3 w-3" />
                        <span>Klasörü Aç</span>
                      </Button>
                    </div>
                  </div>
                  <p className="selectable break-all font-mono text-[11px] text-foreground">
                    {info?.portable_root || "—"}
                  </p>
                </div>

                <div className="space-y-1.5 rounded-md border border-border/80 bg-surface-sunken/70 p-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[11px] font-medium text-muted-foreground">
                      Aktif Veri Dizini
                    </span>
                    <div className="flex items-center gap-1">
                      <Tooltip>
                        <TooltipTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon"
                            onClick={() => void handleCopy("data_dir", info?.data_dir)}
                            aria-label="Veri dizin yolunu kopyala"
                            className="h-6 w-6"
                          >
                            {copiedKey === "data_dir" ? (
                              <Check className="h-3 w-3 text-success" />
                            ) : (
                              <Copy className="h-3 w-3" />
                            )}
                          </Button>
                        </TooltipTrigger>
                        <TooltipContent>Yolu kopyala</TooltipContent>
                      </Tooltip>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => void handleOpenFolder("data")}
                        className="h-6 gap-1 px-2 text-[11px]"
                      >
                        <FolderOpen className="h-3 w-3" />
                        <span>Klasörü Aç</span>
                      </Button>
                    </div>
                  </div>
                  <p className="selectable break-all font-mono text-[11px] text-foreground">
                    {info?.data_dir || "—"}
                  </p>
                </div>
              </>
            )}
          </CardContent>
        </Card>

        {/* Portable Configuration Form */}
        <Card className="border-border bg-surface">
          <CardHeader className="pb-3">
            <CardTitle className="flex items-center gap-2">
              <FileCode2 className="h-4 w-4 text-primary" />
              <span>Taşınabilir Yapılandırma</span>
            </CardTitle>
            <CardDescription>
              <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] text-foreground">
                anti-config.json
              </code>{" "}
              ve{" "}
              <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] text-foreground">
                anti-config.json
              </code>{" "}
              dosyası varsa önceliklidir; yoksa{" "}
              <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] text-foreground">
                anti.portable
              </code>{" "}
              işaret dosyası taşınabilir modu etkinleştirir.
            </CardDescription>
          </CardHeader>

          <CardContent>
            <form onSubmit={handleSaveConfig} className="space-y-3">
              <div className="flex items-center justify-between gap-3 rounded-md border border-border/80 bg-surface-sunken/70 px-3 py-2">
                <div className="space-y-0.5">
                  <p className="text-xs font-medium text-foreground">
                    Taşınabilir Mod Etkin
                  </p>
                  <p className="text-[11px] text-muted-foreground">
                    Veriler kullanıcı profili yerine bu klasör içinde saklanır
                  </p>
                </div>
                <Switch
                  checked={portableEnabled}
                  onCheckedChange={setPortableEnabled}
                  aria-label="Taşınabilir modu aç veya kapat"
                />
              </div>

              <div className="flex items-center justify-between gap-3 rounded-md border border-border/80 bg-surface-sunken/70 px-3 py-2">
                <div className="space-y-0.5">
                  <p className="text-xs font-medium text-foreground">
                    <code className="rounded bg-surface px-1 py-0.5 text-[11px] text-foreground">
                      anti.portable
                    </code>{" "}
                    İşaretçisi
                  </p>
                  <p className="text-[11px] text-muted-foreground">
                    Otomatik taşınabilir algılama işaret dosyasını oluşturur
                  </p>
                </div>
                <Switch
                  checked={createMarker}
                  onCheckedChange={setCreateMarker}
                  aria-label="anti.portable işaret dosyasını yönet"
                />
              </div>

              <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
                <div className="flex-1 space-y-1">
                  <label
                    htmlFor="portable-data-dir-input"
                    className="text-[11px] font-medium text-muted-foreground"
                  >
                    Veri Klasörü (
                    <code className="rounded bg-surface-sunken px-1 py-0.5 text-[10.5px] text-foreground">
                      data_dir
                    </code>
                    )
                  </label>
                  <Input
                    id="portable-data-dir-input"
                    value={dataDirInput}
                    onChange={(e) => setDataDirInput(e.target.value)}
                    placeholder="data"
                    className="font-mono text-xs"
                  />
                </div>
                <Button
                  type="submit"
                  size="sm"
                  disabled={savingConfig || loadingInfo || !info}
                  className="gap-1.5"
                >
                  {savingConfig ? (
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  ) : (
                    <Save className="h-3.5 w-3.5" />
                  )}
                  <span>Kaydet</span>
                </Button>
              </div>
            </form>

            <form
              onSubmit={handleMigrateSubmit}
              className="mt-4 space-y-2 border-t border-border/70 pt-3"
            >
              <p className="text-xs font-medium text-foreground">
                Önceki Sürümden <code className="font-mono text-[11px]">data/</code> Aktar
              </p>
              <p className="text-[11px] text-muted-foreground">
                Eski taşınabilir kurulumdaki <code className="font-mono">data</code> klasörünün yolunu girin; hesaplar, şifreleme anahtarı (<code className="font-mono">.mk</code>) ve gateway ayarları güvenle aktarılır.
              </p>
              <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                <Input
                  value={migrateSrcDir}
                  onChange={(e) => setMigrateSrcDir(e.target.value)}
                  placeholder="Örn. ..\anti-v1.0.8\data"
                  className="flex-1 font-mono text-xs"
                />
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={migrateBusy || !migrateSrcDir.trim()}
                  className="gap-1.5"
                >
                  {migrateBusy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
                  <span>Veriyi Aktar</span>
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>
      </div>

      {/* Portable Status Files Table */}
      <Card className="border-border bg-surface">
        <CardHeader className="pb-3">
          <div className="flex items-center justify-between gap-2">
            <div>
              <CardTitle>Taşınabilir Durum Dosyaları</CardTitle>
              <CardDescription>
                Klasörde bulunan veritabanı, anahtar ve yapılandırma dosyaları
              </CardDescription>
            </div>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => void onRefreshInfo()}
              disabled={loadingInfo}
              className="gap-1.5 text-xs"
            >
              <RefreshCw
                className={cn("h-3.5 w-3.5", loadingInfo && "animate-spin")}
              />
              <span>Yenile</span>
            </Button>
          </div>
        </CardHeader>

        <CardContent>
          {loadingInfo && !info ? (
            <div className="space-y-2">
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
            </div>
          ) : !info ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/35 bg-destructive/10 px-3 py-2.5 text-xs">
              <div className="flex items-center gap-2 text-destructive">
                <AlertCircle className="h-4 w-4 shrink-0" />
                <span>Sistem bilgisi alınamadı. Dosya listesi yüklenemedi.</span>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={() => void onRefreshInfo()}
                disabled={loadingInfo}
                className="h-7 gap-1.5 px-2.5 text-xs"
              >
                <RefreshCw className={cn("h-3 w-3", loadingInfo && "animate-spin")} />
                <span>Tekrar Dene</span>
              </Button>
            </div>
          ) : (
            <div className="overflow-x-auto rounded-md border border-border">
              <table className="w-full border-collapse text-left text-xs">
                <thead>
                  <tr className="border-b border-border bg-surface-sunken/80 text-[11px] font-medium text-muted-foreground">
                    <th className="px-3 py-2">Dosya</th>
                    <th className="px-3 py-2">Durum</th>
                    <th className="px-3 py-2">Boyut</th>
                    <th className="px-3 py-2">Güncelleme</th>
                    <th className="px-3 py-2 text-right">Yol</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border/70">
                  {info.files.map((file) => (
                    <tr
                      key={file.name}
                      className="transition-colors hover:bg-accent/30"
                    >
                      <td className="px-3 py-2 font-mono text-[11.5px] font-medium text-foreground">
                        {file.name}
                      </td>
                      <td className="px-3 py-2">
                        <Badge
                          variant={file.exists ? "success" : "outline"}
                          className="h-5 px-1.5 text-[10px]"
                        >
                          {file.exists ? "Mevcut" : "Yok"}
                        </Badge>
                      </td>
                      <td className="px-3 py-2 font-mono text-[11px] text-muted-foreground">
                        {file.exists
                          ? file.is_dir
                            ? "Klasör"
                            : formatBytes(file.size)
                          : "—"}
                      </td>
                      <td className="px-3 py-2 text-[11px] text-muted-foreground">
                        {file.exists ? formatShortDate(file.modified) : "—"}
                      </td>
                      <td className="px-3 py-2 text-right">
                        <Tooltip>
                          <TooltipTrigger asChild>
                            <Button
                              variant="ghost"
                              size="icon"
                              onClick={() =>
                                void handleCopy(`file-${file.name}`, file.path)
                              }
                              aria-label={`${file.name} yolunu kopyala`}
                              className="h-6 w-6"
                            >
                              {copiedKey === `file-${file.name}` ? (
                                <Check className="h-3 w-3 text-success" />
                              ) : (
                                <Copy className="h-3 w-3" />
                              )}
                            </Button>
                          </TooltipTrigger>
                          <TooltipContent>{file.path}</TooltipContent>
                        </Tooltip>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
