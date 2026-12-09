import * as React from "react";
import {
  ArchiveRestore,
  Bookmark,
  Download,
  FileArchive,
  Keyboard,
  Loader2,
  Plus,
  RefreshCw,
  ShieldAlert,
  Trash2,
  Upload,
} from "lucide-react";
import { RiskBadge } from "@/components/RiskBadge";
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
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useToast } from "@/components/ui/toast";
import {
  KEYBOARD_SHORTCUTS,
  stripAnsi,
  type ConfirmOptions,
  type RunCommandOptions,
} from "@/components/shared";
import { bridge } from "@/lib/bridge";
import type { AccountSummary } from "@/lib/types";
import { cn } from "@/lib/utils";

interface AliasEntry {
  name: string;
  email: string;
}

interface AliasesPageProps {
  accounts: AccountSummary[];
  runningCommand: boolean;
  onReloadAccounts: () => void;
  onRunCommand: (opts: RunCommandOptions) => Promise<void>;
  onConfirm: (opts: ConfirmOptions) => void;
}

const ALIAS_ACCOUNT_DATALIST = "aliases-account-datalist";

function parseAliasOutput(rawOutput: string): AliasEntry[] {
  const clean = stripAnsi(rawOutput);
  const lines = clean
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

  const entries: AliasEntry[] = [];
  for (const line of lines) {
    if (
      line.toLowerCase().startsWith("no aliases") ||
      (line.startsWith("ALIAS") && line.includes("EMAIL"))
    ) {
      continue;
    }
    const parts = line.split(/\s+/);
    if (parts.length >= 2 && parts[1].includes("@")) {
      entries.push({ name: parts[0], email: parts[1] });
    }
  }
  return entries;
}

export function AliasesPage({
  accounts,
  runningCommand,
  onReloadAccounts,
  onRunCommand,
  onConfirm,
}: AliasesPageProps) {
  const { toast } = useToast();

  const [aliases, setAliases] = React.useState<AliasEntry[]>([]);
  const [loadingAliases, setLoadingAliases] = React.useState(true);

  const [aliasName, setAliasName] = React.useState("");
  const [aliasEmail, setAliasEmail] = React.useState("");
  const [savingAlias, setSavingAlias] = React.useState(false);

  const [exportPath, setExportPath] = React.useState("accounts_backup.json");
  const [importPath, setImportPath] = React.useState("");

  const loadAliases = React.useCallback(async () => {
    setLoadingAliases(true);
    try {
      const { job_id } = await bridge.runCommand({ command: "alias" });
      await new Promise<void>((resolve) => {
        let buffer = "";
        const unsub = bridge.subscribeJobEvents(job_id, (evt) => {
          if (evt.kind === "output" && evt.text) {
            buffer += evt.text;
          } else if (evt.kind === "done") {
            unsub();
            if ((evt.exit_code ?? 0) === 0) {
              setAliases(parseAliasOutput(buffer));
            }
            resolve();
          }
        });
      });
    } catch (err) {
      toast({
        title: "Takma adlar yüklenemedi",
        description: err instanceof Error ? err.message : String(err),
        variant: "destructive",
      });
    } finally {
      setLoadingAliases(false);
    }
  }, [toast]);

  React.useEffect(() => {
    void loadAliases();
  }, [loadAliases]);

  const handleAddAlias = async (e: React.FormEvent) => {
    e.preventDefault();
    const name = aliasName.trim();
    const email = aliasEmail.trim();
    if (!name || !email) {
      toast({
        title: "Eksik bilgi",
        description: "Takma ad ve e-posta adresi alanları zorunludur.",
        variant: "warning",
      });
      return;
    }

    setSavingAlias(true);
    try {
      await onRunCommand({
        command: "alias",
        args: [name, email],
        showOutputDrawer: false,
        onDone: (code) => {
          if (code === 0) {
            setAliasName("");
            setAliasEmail("");
            void loadAliases();
          }
        },
      });
    } finally {
      setSavingAlias(false);
    }
  };

  const handleDeleteAlias = (entry: AliasEntry) => {
    onConfirm({
      title: "Takma Adı Kaldır",
      description: `'${entry.name}' (${entry.email}) takma adı silinecek.`,
      commandPreview: `anti unalias ${entry.name}`,
      confirmLabel: "Kaldır",
      variant: "destructive",
      onConfirm: () =>
        onRunCommand({
          command: "unalias",
          args: [entry.name],
          showOutputDrawer: false,
          onDone: (code) => {
            if (code === 0) {
              void loadAliases();
            }
          },
        }),
    });
  };

  const handleExport = (e: React.FormEvent) => {
    e.preventDefault();
    const target = exportPath.trim() || "accounts_backup.json";
    void onRunCommand({
      command: "export",
      args: [target],
      showOutputDrawer: true,
    });
  };

  const handleImportBackup = (e: React.FormEvent) => {
    e.preventDefault();
    const source = importPath.trim();
    if (!source) {
      toast({
        title: "Yedek dosyası gerekli",
        description: "İçe aktarılacak JSON yedek dosyasının yolunu girin.",
        variant: "warning",
      });
      return;
    }
    void onRunCommand({
      command: "import-backup",
      args: [source],
      showOutputDrawer: true,
      onDone: (code) => {
        if (code === 0) {
          onReloadAccounts();
        }
      },
    });
  };

  return (
    <div className="space-y-4">
      <datalist id={ALIAS_ACCOUNT_DATALIST}>
        {accounts.map((acc) => (
          <option key={acc.email} value={acc.email} />
        ))}
      </datalist>

      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            Kısayollar &amp; Yedek
          </h1>
          <p className="text-xs text-muted-foreground">
            Hesap takma adlarını (
            <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
              alias
            </code>
            ), şifreli yedeklemeyi ve uygulama klavye kısayollarını yönetin.
          </p>
        </div>

        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant="outline"
              size="sm"
              onClick={() => void loadAliases()}
              disabled={loadingAliases}
              className="gap-1.5"
            >
              <RefreshCw
                className={cn("h-3.5 w-3.5", loadingAliases && "animate-spin")}
              />
              <span>Takma Adları Yenile</span>
            </Button>
          </TooltipTrigger>
          <TooltipContent>
            <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
              anti alias
            </code>{" "}
            çıktısını yeniden yükler
          </TooltipContent>
        </Tooltip>
      </div>

      {/* Aliases Management Card */}
      <Card className="border-border bg-surface">
        <CardHeader className="pb-3">
          <div className="flex items-center gap-2">
            <Bookmark className="h-4 w-4 text-primary" />
            <CardTitle>
              Hesap Takma Adları (
              <code className="rounded bg-surface-sunken px-1 py-0.5 text-xs font-medium text-foreground">
                alias
              </code>{" "}
              /{" "}
              <code className="rounded bg-surface-sunken px-1 py-0.5 text-xs font-medium text-foreground">
                unalias
              </code>
              )
            </CardTitle>
          </div>
          <CardDescription>
            Uzun e-posta adresleri yerine{" "}
            <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
              work
            </code>
            ,{" "}
            <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
              personal
            </code>{" "}
            gibi kısa adlar tanımlayın.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {/* Add Form */}
          <form
            onSubmit={handleAddAlias}
            className="grid grid-cols-1 gap-2 sm:grid-cols-[160px_1fr_auto]"
          >
            <Input
              value={aliasName}
              onChange={(e) => setAliasName(e.target.value)}
              placeholder="Takma ad (ör. work)"
              className="h-8 font-mono text-xs"
            />
            <Input
              list={ALIAS_ACCOUNT_DATALIST}
              value={aliasEmail}
              onChange={(e) => setAliasEmail(e.target.value)}
              placeholder="Hesap e-posta adresi"
              className="h-8 font-mono text-xs"
            />
            <Button
              type="submit"
              size="sm"
              disabled={savingAlias || runningCommand}
              className="gap-1.5"
            >
              {savingAlias ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <Plus className="h-3.5 w-3.5" />
              )}
              <span>Ekle</span>
            </Button>
          </form>

          {/* Alias List */}
          {loadingAliases ? (
            <div className="space-y-2">
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
            </div>
          ) : aliases.length === 0 ? (
            <div className="rounded-lg border border-dashed border-border bg-surface-sunken/50 px-4 py-6 text-center">
              <p className="text-xs font-medium text-foreground">
                Henüz tanımlı takma ad yok
              </p>
              <p className="mt-1 text-[11px] text-muted-foreground">
                Yukarıdaki formu kullanarak bir hesaba kısa ad atayabilirsiniz.
              </p>
            </div>
          ) : (
            <div className="divide-y divide-border/70 rounded-md border border-border">
              {aliases.map((entry) => (
                <div
                  key={entry.name}
                  className="flex items-center justify-between gap-3 px-3 py-2 transition-colors hover:bg-surface-elevated/40"
                >
                  <div className="flex min-w-0 flex-wrap items-center gap-2">
                    <Badge variant="default" className="font-mono text-[11px]">
                      {entry.name}
                    </Badge>
                    <span className="text-xs text-muted-foreground">→</span>
                    <span className="selectable truncate font-mono text-xs text-foreground">
                      {entry.email}
                    </span>
                  </div>

                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon"
                        disabled={runningCommand}
                        onClick={() => handleDeleteAlias(entry)}
                        aria-label={`${entry.name} takma adını sil`}
                        className="h-7 w-7 shrink-0 text-muted-foreground hover:bg-destructive/15 hover:text-destructive"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>Kaldır (unalias {entry.name})</TooltipContent>
                  </Tooltip>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Encrypted Backup Card */}
      <Card className="border-border bg-surface">
        <CardHeader className="pb-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <ArchiveRestore className="h-4 w-4 text-primary" />
              <CardTitle>
                Şifreli Yedekleme (
                <code className="rounded bg-surface-sunken px-1 py-0.5 text-xs font-medium text-foreground">
                  export
                </code>{" "}
                /{" "}
                <code className="rounded bg-surface-sunken px-1 py-0.5 text-xs font-medium text-foreground">
                  import-backup
                </code>
                )
              </CardTitle>
            </div>
            <RiskBadge command="backup-zip" />
          </div>
          <CardDescription>
            Hesap veritabanını JSON dosyasına dışa aktarın, taşınabilir tam .zip paketi indirin veya mevcut bir yedekten geri yükleyin.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-destructive/35 bg-destructive/5 p-3">
            <div className="flex min-w-0 flex-1 items-start gap-2.5">
              <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-destructive" />
              <div className="space-y-0.5 text-xs">
                <p className="font-semibold text-foreground">
                  Taşınabilir Tam Yedek Paketi (.zip)
                </p>
                <p className="text-[11px] leading-snug text-muted-foreground">
                  <code className="font-mono text-foreground">cloud_accounts.db</code>,{" "}
                  <code className="font-mono text-foreground">.mk</code> şifreleme anahtarı ve{" "}
                  <code className="font-mono text-foreground">aliases.json</code> dosyalarını tek arşivde indirir. Başka bilgisayara taşımak için idealdir; kimseyle paylaşmayın.
                </p>
              </div>
            </div>
            {!bridge.isTauri() ? (
              <a
                href={bridge.getPortableBackupZipUrl()}
                download
                className="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-md border border-destructive/40 bg-surface px-3 text-xs font-medium text-foreground transition-colors hover:bg-destructive/10"
              >
                <FileArchive className="h-3.5 w-3.5 text-destructive" />
                <span>Tam Yedeği (.zip) İndir</span>
              </a>
            ) : (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => void bridge.openFolder("data")}
                className="gap-1.5"
              >
                <FileArchive className="h-3.5 w-3.5" />
                <span>Veri Klasörünü Aç</span>
              </Button>
            )}
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <form
            onSubmit={handleExport}
            className="space-y-2 rounded-md border border-border/80 bg-surface-sunken/50 p-3"
          >
            <div className="text-xs font-medium text-foreground">
              Dışa Aktar (
              <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
                export
              </code>
              )
            </div>
            <Input
              value={exportPath}
              onChange={(e) => setExportPath(e.target.value)}
              placeholder="accounts_backup.json"
              className="h-8 font-mono text-xs"
            />
            <Button
              type="submit"
              size="sm"
              variant="outline"
              disabled={runningCommand}
              className="w-full gap-1.5"
            >
              <Download className="h-3.5 w-3.5" />
              <span>Yedeği Dışa Aktar</span>
            </Button>
          </form>

          <form
            onSubmit={handleImportBackup}
            className="space-y-2 rounded-md border border-border/80 bg-surface-sunken/50 p-3"
          >
            <div className="text-xs font-medium text-foreground">
              Yedekten İçe Aktar (
              <code className="rounded bg-surface-sunken px-1 py-0.5 text-[11px] font-medium text-foreground">
                import-backup
              </code>
              )
            </div>
            <Input
              value={importPath}
              onChange={(e) => setImportPath(e.target.value)}
              placeholder="C:\...\accounts_backup.json"
              className="h-8 font-mono text-xs"
            />
            <Button
              type="submit"
              size="sm"
              variant="outline"
              disabled={runningCommand}
              className="w-full gap-1.5"
            >
              <Upload className="h-3.5 w-3.5" />
              <span>Yedekten İçe Aktar</span>
            </Button>
          </form>
          </div>
        </CardContent>
      </Card>

      {/* Keyboard Shortcuts Reference Card */}
      <Card className="border-border bg-surface">
        <CardHeader className="pb-3">
          <div className="flex items-center gap-2">
            <Keyboard className="h-4 w-4 text-primary" />
            <CardTitle>Klavye Kısayolları</CardTitle>
          </div>
          <CardDescription>
            Masaüstü uygulamasında hızlı gezinme ve kontrol için genel kısayollar
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {KEYBOARD_SHORTCUTS.map((sc) => (
              <div
                key={sc.label}
                className="flex items-center justify-between gap-3 rounded-md border border-border/80 bg-surface-sunken/50 px-3 py-2"
              >
                <div className="min-w-0">
                  <div className="text-xs font-medium text-foreground">
                    {sc.label}
                  </div>
                  <div className="truncate text-[11px] text-muted-foreground">
                    {sc.description}
                  </div>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                  {sc.keys.map((key) => (
                    <kbd
                      key={key}
                      className="rounded border border-border bg-surface px-1.5 py-0.5 font-mono text-[10px] font-medium text-foreground"
                    >
                      {key}
                    </kbd>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
