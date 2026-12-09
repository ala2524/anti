import * as React from "react";
import {
  AlertCircle,
  Check,
  CheckCircle2,
  Copy,
  FileCode2,
  FolderOpen,
  HardDrive,
  Loader2,
  RefreshCw,
  Save,
  Stethoscope,
  TerminalSquare,
  Trash2,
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
import type { InfoResponse, OpenFolderTarget } from "@/lib/types";
import { cn } from "@/lib/utils";

interface PortablePageProps {
  info: InfoResponse | null;
  loadingInfo: boolean;
  runningCommand: boolean;
  onRefreshInfo: () => Promise<void>;
  onRefreshAccounts: () => void;
  onInstallPath: () => Promise<void>;
  onUninstallPath: () => Promise<void>;
  onRunCommand: (opts: RunCommandOptions) => Promise<void>;
  onConfirm: (opts: ConfirmOptions) => void;
}

export function PortablePage({
  info,
  loadingInfo,
  runningCommand,
  onRefreshInfo,
  onRefreshAccounts,
  onInstallPath,
  onUninstallPath,
  onRunCommand,
  onConfirm,
}: PortablePageProps) {
  const { toast } = useToast();

  const [portableEnabled, setPortableEnabled] = React.useState(false);
  const [dataDirInput, setDataDirInput] = React.useState("data");
  const [createMarker, setCreateMarker] = React.useState(false);
  const [savingConfig, setSavingConfig] = React.useState(false);
  const [pathBusy, setPathBusy] = React.useState(false);
  const [copiedKey, setCopiedKey] = React.useState<string | null>(null);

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
    if (savingConfig) {
      return;
    }
    setSavingConfig(true);
    try {
      await bridge.updateConfig({
        portable: portableEnabled,
        data_dir: dataDirInput.trim() || "data",
        create_marker: createMarker,
      });
      await onRefreshInfo();
      onRefreshAccounts();
      toast({
        title: "Taşınabilir ayarlar kaydedildi",
        description: "anti-config.json ve işaretçi durumu güncellendi.",
        variant: "success",
      });
    } catch (err) {
      toast({
        title: "Ayarlar kaydedilemedi",
        description: err instanceof Error ? err.message : String(err),
        variant: "destructive",
      });
    } finally {
      setSavingConfig(false);
    }
  };

  const handleInstallPathClick = async () => {
    if (pathBusy) {
      return;
    }
    setPathBusy(true);
    try {
      await onInstallPath();
    } finally {
      setPathBusy(false);
    }
  };

  const handleUninstallPathClick = () => {
    onConfirm({
      title: "PATH'ten Kaldır",
      description:
        "anti klasörü Windows kullanıcı PATH ortam değişkeninden kaldırılacak. Yeni açılan terminallerde doğrudan 'anti' komutu çalışmayacaktır.",
      commandPreview: info?.path_target_dir || undefined,
      confirmLabel: "PATH'ten Kaldır",
      variant: "destructive",
      onConfirm: async () => {
        setPathBusy(true);
        try {
          await onUninstallPath();
        } finally {
          setPathBusy(false);
        }
      },
    });
  };

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            Taşınabilir &amp; PATH
          </h1>
          <p className="text-xs text-muted-foreground">
            Taşınabilir çalışma dizinlerini, yapılandırma dosyalarını ve Windows PATH kurulumunu yönetin.
          </p>
        </div>

        <Button
          size="sm"
          variant="outline"
          disabled={runningCommand}
          onClick={() =>
            void onRunCommand({
              command: "doctor",
              showOutputDrawer: true,
            })
          }
          className="gap-1.5"
        >
          <Stethoscope className="h-3.5 w-3.5 text-primary" />
          <span>Tanılama Çalıştır (doctor)</span>
        </Button>
      </div>

      {/* Paths + Windows PATH Grid */}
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
                            onClick={() => handleCopy("data_dir", info?.data_dir)}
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

        {/* Windows PATH Card */}
        <Card className="border-border bg-surface">
          <CardHeader className="pb-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <TerminalSquare className="h-4 w-4 text-primary" />
                <CardTitle>Windows PATH Yönetimi</CardTitle>
              </div>
              {info ? (
                info.path_supported ? (
                  <Badge variant={info.path_installed ? "success" : "warning"}>
                    {info.path_installed ? "PATH'te Kurulu" : "PATH'te Değil"}
                  </Badge>
                ) : (
                  <Badge variant="outline">Desteklenmiyor</Badge>
                )
              ) : null}
            </div>
            <CardDescription>
              Her terminal penceresinden doğrudan{" "}
              <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
                anti
              </code>{" "}
              komutunu kullanmak için kullanıcı PATH kaydı
            </CardDescription>
          </CardHeader>

          <CardContent className="space-y-3">
            {loadingInfo && !info ? (
              <Skeleton className="h-24 w-full" />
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
              <>
                <div className="space-y-1 rounded-md border border-border/80 bg-surface-sunken/70 p-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[11px] font-medium text-muted-foreground">
                      Hedef PATH Klasörü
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
                  <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                    <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                      {info.path_installed ? (
                        <>
                          <CheckCircle2 className="h-3.5 w-3.5 text-success" />
                          <span>Kullanıcı PATH değişkeninde tanımlı.</span>
                        </>
                      ) : (
                        <span>Henüz kullanıcı PATH değişkenine eklenmemiş.</span>
                      )}
                    </div>

                    {info.path_installed ? (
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
                    ) : (
                      <Button
                        size="sm"
                        disabled={pathBusy}
                        onClick={handleInstallPathClick}
                        className="gap-1.5"
                      >
                        {pathBusy ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <TerminalSquare className="h-3.5 w-3.5" />
                        )}
                        <span>PATH&apos;e Kur</span>
                      </Button>
                    )}
                  </div>
                ) : (
                  <p className="text-xs text-muted-foreground">
                    Otomatik PATH yönetimi bu platformda desteklenmiyor.
                  </p>
                )}
              </>
            )}
          </CardContent>
        </Card>
      </div>

      {/* Config Form */}
      <Card className="border-border bg-surface">
        <CardHeader className="pb-3">
          <CardTitle>
            Taşınabilir Yapılandırma (
            <code className="rounded bg-surface-sunken px-1 py-0.5 text-xs font-medium text-foreground">
              anti-config.json
            </code>{" "}
            &amp;{" "}
            <code className="rounded bg-surface-sunken px-1 py-0.5 text-xs font-medium text-foreground">
              anti.portable
            </code>
            )
          </CardTitle>
          <CardDescription>
            Taşınabilir modu açıp kapatın, veri klasörünü belirleyin ve işaretçi dosyasını yönetin.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSaveConfig} className="space-y-3">
            <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
              <div className="flex items-center justify-between gap-3 rounded-md border border-border/80 bg-surface-sunken/60 px-3 py-2.5">
                <div>
                  <div className="text-xs font-medium text-foreground">
                    Taşınabilir Mod
                  </div>
                  <div className="text-[11px] text-muted-foreground">
                    Verileri uygulama yanında saklar
                  </div>
                </div>
                <Switch
                  checked={portableEnabled}
                  onCheckedChange={setPortableEnabled}
                />
              </div>

              <div className="flex items-center justify-between gap-3 rounded-md border border-border/80 bg-surface-sunken/60 px-3 py-2.5">
                <div>
                  <div className="text-xs font-medium text-foreground">
                    <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
                      anti.portable
                    </code>{" "}
                    İşaretçisi
                  </div>
                  <div className="text-[11px] text-muted-foreground">
                    Kök dizinde işaretçi dosyası tutar
                  </div>
                </div>
                <Switch
                  checked={createMarker}
                  onCheckedChange={setCreateMarker}
                />
              </div>

              <div className="space-y-1">
                <label className="text-xs font-medium text-foreground">
                  Veri Klasörü (
                  <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
                    data_dir
                  </code>
                  )
                </label>
                <Input
                  value={dataDirInput}
                  onChange={(e) => setDataDirInput(e.target.value)}
                  placeholder="data"
                  className="h-8 font-mono text-xs"
                />
              </div>
            </div>

            <div className="flex items-center justify-end">
              <Button
                type="submit"
                size="sm"
                disabled={savingConfig || !info}
                className="gap-1.5"
              >
                {savingConfig ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <Save className="h-3.5 w-3.5" />
                )}
                <span>Ayarları Kaydet</span>
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>

      {/* Portable Files Table */}
      <Card className="border-border bg-surface">
        <CardHeader className="pb-3">
          <div className="flex items-center gap-2">
            <FileCode2 className="h-4 w-4 text-primary" />
            <CardTitle>Taşınabilir Durum Dosyaları</CardTitle>
          </div>
          <CardDescription>
            Yapılandırma, veritabanı, anahtar ve takma ad dosyalarının anlık durumu
          </CardDescription>
        </CardHeader>
        <CardContent>
          {loadingInfo && !info ? (
            <div className="space-y-2">
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
            </div>
          ) : !info ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/35 bg-destructive/10 px-3 py-3 text-xs">
              <div className="flex items-center gap-2 text-destructive">
                <AlertCircle className="h-4 w-4 shrink-0" />
                <span>Sistem bilgisi alınamadı. Durum dosyaları görüntülenemiyor.</span>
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
                  <tr className="border-b border-border bg-surface-elevated/70 text-[11px] font-semibold text-muted-foreground">
                    <th className="px-3 py-2">Dosya</th>
                    <th className="px-3 py-2">Durum</th>
                    <th className="px-3 py-2">Boyut</th>
                    <th className="hidden px-3 py-2 sm:table-cell">Güncelleme</th>
                    <th className="px-3 py-2">Tam Yol</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border/70">
                  {info.files.length === 0 ? (
                    <tr>
                      <td
                        colSpan={5}
                        className="px-3 py-6 text-center text-xs text-muted-foreground"
                      >
                        Durum dosyası bulunamadı.
                      </td>
                    </tr>
                  ) : (
                    info.files.map((file) => (
                    <tr
                      key={file.name}
                      className="transition-colors hover:bg-surface-elevated/30"
                    >
                      <td className="whitespace-nowrap px-3 py-2 font-mono font-medium text-foreground">
                        {file.name}
                      </td>
                      <td className="whitespace-nowrap px-3 py-2">
                        <Badge
                          variant={file.exists ? "success" : "outline"}
                          className="h-5 px-1.5 text-[10px]"
                        >
                          {file.exists ? "Mevcut" : "Yok"}
                        </Badge>
                      </td>
                      <td className="whitespace-nowrap px-3 py-2 font-mono text-muted-foreground">
                        {file.exists ? formatBytes(file.size) : "—"}
                      </td>
                      <td className="hidden whitespace-nowrap px-3 py-2 text-muted-foreground sm:table-cell">
                        {file.exists ? formatShortDate(file.modified) : "—"}
                      </td>
                      <td className="max-w-[260px] px-3 py-2">
                        <div className="flex items-center gap-1.5">
                          <span
                            title={file.path}
                            className="selectable truncate font-mono text-[11px] text-muted-foreground"
                          >
                            {file.path}
                          </span>
                          <Tooltip>
                            <TooltipTrigger asChild>
                              <Button
                                variant="ghost"
                                size="icon"
                                onClick={() =>
                                  void handleCopy(`file-${file.name}`, file.path)
                                }
                                aria-label={`${file.name} yolunu kopyala`}
                                className="h-6 w-6 shrink-0"
                              >
                                {copiedKey === `file-${file.name}` ? (
                                  <Check className="h-3 w-3 text-success" />
                                ) : (
                                  <Copy className="h-3 w-3" />
                                )}
                              </Button>
                            </TooltipTrigger>
                            <TooltipContent>Tam yolu kopyala</TooltipContent>
                          </Tooltip>
                        </div>
                      </td>
                    </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
