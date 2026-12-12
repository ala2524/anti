import * as React from "react";
import { AnimatePresence, motion } from "framer-motion";
import {
  BrowserLoginDialog,
  type BrowserDialogPurpose,
  type BrowserLoginLaunchOptions,
} from "@/components/BrowserLoginDialog";
import { CommandPalette } from "@/components/CommandPalette";
import { ConfirmDialog } from "@/components/ConfirmDialog";
import { DeviceVerifyBanner } from "@/components/DeviceVerifyBanner";
import { LiveTerminal } from "@/components/LiveTerminal";
import { PathAlertBanner } from "@/components/PathAlertBanner";
import { Sidebar } from "@/components/Sidebar";
import { Titlebar } from "@/components/Titlebar";
import {
  INITIAL_TERMINAL_STATE,
  NAV_ITEMS,
  buildGoogleServiceURL,
  findActiveTargetAccounts,
  getAccountAuthState,
  getAccountResetBreakdown,
  isAccountFirstUseUnverified,
  sortAccounts,
  stripAnsi,
  type ConfirmOptions,
  type NavTabId,
  type ProjectQuickAction,
  type RunCommandOptions,
  type TerminalJobState,
} from "@/components/shared";
import { useToast } from "@/components/ui/toast";
import { bridge } from "@/lib/bridge";
import { useTheme } from "@/lib/theme";
import { isWarmupCommandLine, parseWarmupProgress } from "@/lib/warmupProgress";
import type {
  AccountSortMode,
  AccountSummary,
  AccountTier,
  AntigravityUsageResponse,
  AppControlAction,
  AppStatusResponse,
  BrowserInfo,
  CommandSpec,
  GatewayComboRecord,
  GatewayComboStep,
  GatewayConnection,
  GatewayKeyRecord,
  GatewayModelPricing,
  GatewayProxyStatus,
  GatewayRoutingMode,
  GatewayTabId,
  GatewayUsageResponse,
  InfoResponse,
  ProviderPreset,
  RegisterAccountEntry,
  TopWorkspaceMode,
} from "@/lib/types";
import { GatewaySidebar } from "@/components/GatewaySidebar";
import { AccountsPage } from "@/pages/AccountsPage";

const AliasesPage = React.lazy(() =>
  import("@/pages/AliasesPage").then((m) => ({ default: m.AliasesPage })),
);
const AntigravityUsagePage = React.lazy(() =>
  import("@/pages/AntigravityUsagePage").then((m) => ({
    default: m.AntigravityUsagePage,
  })),
);
const CommandsPage = React.lazy(() =>
  import("@/pages/CommandsPage").then((m) => ({ default: m.CommandsPage })),
);
const GatewayConnectionsPage = React.lazy(() =>
  import("@/pages/GatewayConnectionsPage").then((m) => ({
    default: m.GatewayConnectionsPage,
  })),
);
const GatewayKeysPage = React.lazy(() =>
  import("@/pages/GatewayKeysPage").then((m) => ({ default: m.GatewayKeysPage })),
);
const GatewayUsagePage = React.lazy(() =>
  import("@/pages/GatewayUsagePage").then((m) => ({ default: m.GatewayUsagePage })),
);
const PortablePage = React.lazy(() =>
  import("@/pages/PortablePage").then((m) => ({ default: m.PortablePage })),
);

export default function App() {
  const { toggleTheme } = useTheme();
  const { toast } = useToast();

  const [topMode, setTopMode] = React.useState<TopWorkspaceMode>("antigravity");
  const [gatewayTab, setGatewayTab] = React.useState<GatewayTabId>("connections");
  const [gwPresets, setGwPresets] = React.useState<ProviderPreset[]>([]);
  const [gwConnections, setGwConnections] = React.useState<GatewayConnection[]>([]);
  const [gwStickyWorkspaces, setGwStickyWorkspaces] = React.useState<Record<string, string>>({});
  const [gwModelPricing, setGwModelPricing] = React.useState<Record<string, GatewayModelPricing>>({});
  const [selectedGwConnId, setSelectedGwConnId] = React.useState<string | null>(null);
  const [gwKeys, setGwKeys] = React.useState<GatewayKeyRecord[]>([]);
  const [gwCombos, setGwCombos] = React.useState<GatewayComboRecord[]>([]);
  const [proxyStatus, setProxyStatus] = React.useState<GatewayProxyStatus | null>(null);
  const [proxyAutostart, setProxyAutostart] = React.useState(false);
  const [quotaShieldPct, setQuotaShieldPct] = React.useState(5);
  const [antigravityAutoSwitch, setAntigravityAutoSwitch] = React.useState(false);
  const [proxyBusy, setProxyBusy] = React.useState(false);
  const [gwBusy, setGwBusy] = React.useState(false);
  const [gwLoading, setGwLoading] = React.useState(false);
  const [gwUsage, setGwUsage] = React.useState<GatewayUsageResponse | null>(null);
  const [gwAddCompatOpen, setGwAddCompatOpen] = React.useState(false);

  const [activeTab, setActiveTab] = React.useState<NavTabId>("accounts");
  const initialTabResolvedRef = React.useRef(false);
  const [info, setInfo] = React.useState<InfoResponse | null>(null);
  const [loadingInfo, setLoadingInfo] = React.useState(true);

  const [accounts, setAccounts] = React.useState<AccountSummary[]>([]);
  const [loadingAccounts, setLoadingAccounts] = React.useState(true);
  const [accountsError, setAccountsError] = React.useState<string | null>(null);
  const [agUsage, setAgUsage] = React.useState<AntigravityUsageResponse | null>(null);
  const [loadingAgUsage, setLoadingAgUsage] = React.useState(false);
  const [selectedEmail, setSelectedEmail] = React.useState<string | null>(null);
  const [sortMode, setSortMode] = React.useState<AccountSortMode>("recommended");
  const [browsers, setBrowsers] = React.useState<BrowserInfo[]>([]);
  const [loadingBrowsers, setLoadingBrowsers] = React.useState(false);
  const [loginDialog, setLoginDialog] = React.useState<{
    open: boolean;
    purpose: BrowserDialogPurpose;
    email: string;
    validationUrl?: string;
    forceDevice?: boolean;
  }>({ open: false, purpose: "login", email: "" });

  const [appStatus, setAppStatus] = React.useState<AppStatusResponse | null>(null);
  const [appBusy, setAppBusy] = React.useState(false);
  const appBusyRef = React.useRef(false);
  React.useEffect(() => {
    appBusyRef.current = appBusy;
  }, [appBusy]);

  const [commands, setCommands] = React.useState<CommandSpec[]>([]);
  const [loadingCommands, setLoadingCommands] = React.useState(true);
  const [commandsError, setCommandsError] = React.useState<string | null>(null);
  const [selectedCommandName, setSelectedCommandName] = React.useState<
    string | null
  >(null);

  const [pathBannerDismissed, setPathBannerDismissed] = React.useState(false);
  const [deviceBannerDismissed, setDeviceBannerDismissed] = React.useState(false);
  const [paletteOpen, setPaletteOpen] = React.useState(false);
  const [confirmState, setConfirmState] =
    React.useState<ConfirmOptions | null>(null);

  const [terminal, setTerminal] = React.useState<TerminalJobState>(
    INITIAL_TERMINAL_STATE,
  );
  const [drawerOpen, setDrawerOpen] = React.useState(false);
  const activeJobUnsubRef = React.useRef<(() => void) | null>(null);
  const [sequentialLogin, setSequentialLogin] = React.useState<{
    active: boolean;
    currentEmail: string | null;
    doneCount: number;
    totalCount: number;
  }>({
    active: false,
    currentEmail: null,
    doneCount: 0,
    totalCount: 0,
  });
  const sequentialCancelledRef = React.useRef(false);

  const loadInfo = React.useCallback(async () => {
    setLoadingInfo(true);
    try {
      const res = await bridge.getInfo();
      setInfo(res);
      if (!initialTabResolvedRef.current) {
        initialTabResolvedRef.current = true;
        if (res.path_supported && !res.path_installed) {
          setActiveTab("setup");
        }
      }
    } catch (err) {
      toast({
        title: "Sistem bilgisi alınamadı",
        description: err instanceof Error ? err.message : String(err),
        variant: "destructive",
      });
    } finally {
      setLoadingInfo(false);
    }
  }, [toast]);

  const loadAccounts = React.useCallback(async (live = false) => {
    setLoadingAccounts(true);
    try {
      const res = await bridge.getAccounts(live);
      const list = res.accounts ?? [];
      setAccounts(list);
      setAccountsError(res.error ? res.error : null);
      setSelectedEmail((prev) => {
        if (prev && list.some((a) => a.email === prev)) {
          return prev;
        }
        const { cli } = findActiveTargetAccounts(list);
        return cli?.email ?? list[0]?.email ?? null;
      });
      return res;
    } catch (err) {
      setAccountsError(err instanceof Error ? err.message : String(err));
      return null;
    } finally {
      setLoadingAccounts(false);
    }
  }, []);

  const loadAppStatus = React.useCallback(async () => {
    try {
      const st = await bridge.getAppStatus();
      setAppStatus((prev) => {
        if (
          prev &&
          prev.running === st.running &&
          prev.process_count === st.process_count &&
          prev.available === st.available &&
          prev.exe_path === st.exe_path
        ) {
          return prev;
        }
        return st;
      });
    } catch {
      // ignore if unsupported
    }
  }, []);

  const loadCommands = React.useCallback(
    async (force = false) => {
      setLoadingCommands(true);
      try {
        const res = await bridge.getCommands(force);
        setCommands(res.commands ?? []);
        setCommandsError(null);
      } catch (err) {
        const message = err instanceof Error ? err.message : String(err);
        setCommandsError(message);
        toast({
          title: "Komut listesi yüklenemedi",
          description: message,
          variant: "destructive",
        });
      } finally {
        setLoadingCommands(false);
      }
    },
    [toast],
  );

  const loadBrowsers = React.useCallback(async () => {
    setLoadingBrowsers(true);
    try {
      const res = await bridge.getBrowsers();
      setBrowsers(res.browsers ?? []);
    } catch {
      // ignore if unsupported
    } finally {
      setLoadingBrowsers(false);
    }
  }, []);

  const loadGatewayUsage = React.useCallback(
    async (hours = 24, keyId?: string) => {
      try {
        const res = await bridge.gateway.getUsage(hours, keyId);
        setGwUsage(res);
      } catch {
        // ignore transient usage load error
      }
    },
    [],
  );

  const loadAntigravityUsage = React.useCallback(
    async (hours = 24, email?: string, liveAccounts = false) => {
      setLoadingAgUsage(true);
      try {
        if (liveAccounts) {
          await loadAccounts(true);
        }
        const res = await bridge.getAntigravityUsage(hours, email);
        setAgUsage(res);
      } catch {
        // ignore transient usage load error
      } finally {
        setLoadingAgUsage(false);
      }
    },
    [loadAccounts],
  );

  React.useEffect(() => {
    if (topMode === "antigravity" && activeTab === "usage") {
      void loadAntigravityUsage(24);
    }
  }, [topMode, activeTab, loadAntigravityUsage]);

  React.useEffect(() => {
    if (topMode === "gateway" && gatewayTab === "usage") {
      void loadGatewayUsage(24);
    }
  }, [topMode, gatewayTab, loadGatewayUsage]);

  const loadGatewayAll = React.useCallback(async () => {
    setGwLoading(true);
    try {
      const [presetsRes, connsRes, keysRes, combosRes, proxyRes, usageRes] =
        await Promise.allSettled([
          bridge.gateway.getPresets(),
          bridge.gateway.getConnections(),
          bridge.gateway.getKeys(),
          bridge.gateway.getCombos(),
          bridge.gateway.getProxyStatus(),
          bridge.gateway.getUsage(24),
        ]);
      const failed: string[] = [];
      if (presetsRes.status === "fulfilled") {
        setGwPresets(presetsRes.value.presets ?? []);
      }
      if (connsRes.status === "fulfilled") {
        const conns = connsRes.value.connections ?? [];
        setGwConnections(conns);
        setGwStickyWorkspaces(connsRes.value.sticky_workspaces ?? {});
        setGwModelPricing(connsRes.value.model_pricing ?? {});
        setSelectedGwConnId((prev) =>
          prev && conns.some((c) => c.id === prev) ? prev : (conns[0]?.id ?? null),
        );
      } else {
        failed.push("bağlantılar");
      }
      if (keysRes.status === "fulfilled") {
        setGwKeys(keysRes.value.keys ?? []);
      } else {
        failed.push("anahtarlar");
      }
      if (combosRes.status === "fulfilled") {
        setGwCombos(combosRes.value.combos ?? []);
      } else {
        failed.push("combo'lar");
      }
      if (proxyRes.status === "fulfilled") {
        setProxyStatus(proxyRes.value.status);
        setProxyAutostart(Boolean(proxyRes.value.autostart));
        if (typeof proxyRes.value.quota_shield_pct === "number") {
          setQuotaShieldPct(proxyRes.value.quota_shield_pct);
        }
        if (typeof proxyRes.value.antigravity_auto_switch === "boolean") {
          setAntigravityAutoSwitch(proxyRes.value.antigravity_auto_switch);
        }
      } else {
        failed.push("proxy durumu");
      }
      if (usageRes.status === "fulfilled") {
        setGwUsage(usageRes.value);
      }
      if (failed.length > 0 && failed.length < 4) {
        toast({
          title: "Gateway verisi kısmen yüklenemedi",
          description: `Alınamayan bölümler: ${failed.join(", ")}`,
          variant: "warning",
        });
      }
    } finally {
      setGwLoading(false);
    }
  }, [toast]);

  const refreshGatewayKeys = React.useCallback(async () => {
    const res = await bridge.gateway.getKeys();
    setGwKeys(res.keys ?? []);
  }, []);

  const refreshGatewayCombos = React.useCallback(async () => {
    const res = await bridge.gateway.getCombos();
    setGwCombos(res.combos ?? []);
  }, []);

  const handleOpenCodexLoginDialog = React.useCallback((email = "") => {
    setTopMode("gateway");
    setGatewayTab("connections");
    setLoginDialog({ open: true, purpose: "codex_login", email });
  }, []);

  const handleImportCodexCLI = React.useCallback(async () => {
    setGwBusy(true);
    try {
      const res = await bridge.gateway.importCodexCLI();
      await loadGatewayAll();
      setSelectedGwConnId(res.connection.id);
      toast({
        title: "Codex CLI oturumu içe aktarıldı",
        description: res.connection.label,
        variant: "success",
      });
    } catch (err) {
      toast({
        title: "Codex CLI içe aktarılamadı",
        description: err instanceof Error ? err.message : String(err),
        variant: "destructive",
      });
    } finally {
      setGwBusy(false);
    }
  }, [loadGatewayAll, toast]);

  const handleCreateCompatConnection = React.useCallback(
    async (payload: {
      provider_id: string;
      label: string;
      base_url?: string;
      credential?: string;
      models?: string[];
      priority?: number;
    }) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.createConnection(payload);
        await loadGatewayAll();
        setSelectedGwConnId(res.connection.id);
        toast({
          title: "Sağlayıcı eklendi",
          description: `${res.connection.label} (${res.connection.provider_id})`,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Sağlayıcı eklenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [loadGatewayAll, toast],
  );

  const handleSelectGatewayWorkspace = React.useCallback(
    async (connId: string, workspaceId: string) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.setConnectionWorkspace(connId, workspaceId);
        setGwConnections((prev) =>
          prev.map((c) => (c.id === connId ? res.connection : c)),
        );
        toast({
          title: "Varsayılan çalışma alanı güncellendi",
          description: res.connection.workspace_name || res.connection.workspace_id,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Çalışma alanı değiştirilemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [toast],
  );

  const handleDiscoverGatewayWorkspaces = React.useCallback(
    async (connId: string) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.discoverWorkspaces(connId);
        setGwConnections((prev) =>
          prev.map((c) => (c.id === connId ? res.connection : c)),
        );
        toast({
          title: "Çalışma alanları keşfedildi",
          description: `${(res.connection.workspaces ?? []).length} çalışma alanı bulundu (ek giriş kodu gerekmedi).`,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Çalışma alanları keşfedilemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [toast],
  );

  const handleSelectGatewayWorkspaces = React.useCallback(
    async (
      connId: string,
      payload: { enabled_ids?: string[]; select_all?: boolean; default_workspace_id?: string },
    ) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.selectWorkspaces(connId, payload);
        setGwConnections((prev) =>
          prev.map((c) => (c.id === connId ? res.connection : c)),
        );
      } catch (err) {
        toast({
          title: "Çalışma alanı seçimi güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [toast],
  );

  const handleRefreshGatewayConnection = React.useCallback(
    async (connId: string) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.refreshConnection(connId);
        setGwConnections((prev) =>
          prev.map((c) => (c.id === connId ? res.connection : c)),
        );
        toast({
          title: "Bağlantı kotası yenilendi",
          description: res.connection.label,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Yenileme başarısız",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [toast],
  );

  const handleRefreshAllGatewayConnections = React.useCallback(async () => {
    setGwBusy(true);
    try {
      for (const c of gwConnections) {
        try {
          await bridge.gateway.refreshConnection(c.id);
        } catch {
          // continue refreshing remaining connections
        }
      }
      await loadGatewayAll();
      toast({ title: "Gateway bağlantıları yenilendi", variant: "success" });
    } finally {
      setGwBusy(false);
    }
  }, [gwConnections, loadGatewayAll, toast]);

  const handleConnectAntigravityACP = React.useCallback(async () => {
    await handleCreateCompatConnection({
      provider_id: "antigravity",
      label: "Google Antigravity (agy acp)",
      base_url: "stdio://agy-acp",
    });
  }, [handleCreateCompatConnection]);

  const handleTestGatewayConnection = React.useCallback(
    async (connId: string) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.testConnection(connId);
        await loadGatewayAll();
        toast({
          title: "Bağlantı başarılı",
          description: `${res.count} model doğrulandı`,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Bağlantı testi başarısız",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [loadGatewayAll, toast],
  );

  const handleTestGatewayWorkspace = React.useCallback(
    async (connId: string, wsId: string) => {
      const res = await bridge.gateway.testWorkspace(connId, wsId);
      if (res.connection) {
        setGwConnections((prev) =>
          prev.map((c) => (c.id === connId ? res.connection! : c)),
        );
      } else {
        await loadGatewayAll();
      }
      if (res.ok) {
        toast({
          title: "Çalışma alanı aktif ve çalışıyor",
          description: `${res.model || "model"} · ${res.latency_ms ?? 0} ms`,
          variant: "success",
        });
      } else {
        toast({
          title: "Çalışma alanı yanıt vermedi",
          description: res.error || "Test başarısız",
          variant: "destructive",
        });
      }
      return res;
    },
    [loadGatewayAll, toast],
  );

  const handleToggleGatewayConnection = React.useCallback(
    async (conn: GatewayConnection) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.updateConnection(conn.id, {
          enabled: !conn.enabled,
        });
        setGwConnections((prev) =>
          prev.map((c) => (c.id === conn.id ? res.connection : c)),
        );
      } catch (err) {
        toast({
          title: "Durum güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [toast],
  );

  const handleClearGatewayCooldown = React.useCallback(
    async (connId: string) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.updateConnection(connId, {
          clear_cooldown: true,
        });
        setGwConnections((prev) =>
          prev.map((c) => (c.id === connId ? res.connection : c)),
        );
      } finally {
        setGwBusy(false);
      }
    },
    [],
  );

  const handleUpdateGatewayPriority = React.useCallback(
    async (connId: string, priority: number) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.updateConnection(connId, { priority });
        await loadGatewayAll();
        setSelectedGwConnId(res.connection.id);
        toast({ title: "Öncelik güncellendi", variant: "success" });
      } finally {
        setGwBusy(false);
      }
    },
    [loadGatewayAll, toast],
  );

  const handleRenameGatewayConnection = React.useCallback(
    async (connId: string, label: string) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.updateConnection(connId, { label });
        setGwConnections((prev) =>
          prev.map((c) => (c.id === connId ? res.connection : c)),
        );
        toast({
          title: "Bağlantı adı güncellendi",
          description: res.connection.label,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Ad güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [toast],
  );

  const handleUpdateGatewayWorkspace = React.useCallback(
    async (
      connId: string,
      wsId: string,
      payload: { name?: string; hidden?: boolean },
    ) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.updateWorkspace(connId, wsId, payload);
        setGwConnections((prev) =>
          prev.map((c) => (c.id === connId ? res.connection : c)),
        );
        toast({
          title: payload.hidden !== undefined
            ? payload.hidden
              ? "Çalışma alanı gizlendi"
              : "Çalışma alanı tekrar gösterildi"
            : "Çalışma alanı adı güncellendi",
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Çalışma alanı güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [toast],
  );

  const handleDeleteGatewayWorkspace = React.useCallback(
    async (connId: string, wsId: string) => {
      setConfirmState({
        title: "Çalışma Alanını Sil",
        description: `${wsId} çalışma alanı bağlantı havuzundan kalıcı olarak kaldırılacak.`,
        confirmLabel: "Sil",
        variant: "destructive",
        onConfirm: () => {
          void (async () => {
            setGwBusy(true);
            try {
              const res = await bridge.gateway.deleteWorkspace(connId, wsId);
              setGwConnections((prev) =>
                prev.map((c) => (c.id === connId ? res.connection : c)),
              );
              toast({
                title: "Çalışma alanı silindi",
                variant: "success",
              });
            } catch (err) {
              toast({
                title: "Çalışma alanı silinemedi",
                description: err instanceof Error ? err.message : String(err),
                variant: "destructive",
              });
            } finally {
              setGwBusy(false);
            }
          })();
        },
      });
    },
    [toast],
  );

  const handleDeleteGatewayConnection = React.useCallback(
    (conn: GatewayConnection) => {
      setConfirmState({
        title: "Sağlayıcı Bağlantısını Sil",
        description: `${conn.label} (${conn.provider_id}) yerel kasadan kalıcı olarak kaldırılacak.`,
        commandPreview: `anti provider remove ${conn.id} -y`,
        confirmLabel: "Sil",
        variant: "destructive",
        onConfirm: () => {
          void (async () => {
            setGwBusy(true);
            try {
              await bridge.gateway.deleteConnection(conn.id);
              await loadGatewayAll();
              toast({ title: "Bağlantı silindi", variant: "success" });
            } finally {
              setGwBusy(false);
            }
          })();
        },
      });
    },
    [loadGatewayAll, toast],
  );

  const handleStartProxy = React.useCallback(
    async (port = 20128) => {
      setProxyBusy(true);
      try {
        const res = await bridge.gateway.startProxy(port);
        setProxyStatus(res.status);
        setProxyAutostart(res.autostart);
        toast({
          title: "API Gateway başlatıldı",
          description: res.status.base_url,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "API Gateway başlatılamadı",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setProxyBusy(false);
      }
    },
    [toast],
  );

  const handleStopProxy = React.useCallback(async () => {
    setProxyBusy(true);
    try {
      const res = await bridge.gateway.stopProxy();
      setProxyStatus(res.status);
      toast({ title: "API Gateway durduruldu", variant: "warning" });
    } finally {
      setProxyBusy(false);
    }
  }, [toast]);

  const handleToggleProxy = React.useCallback(async () => {
    if (proxyStatus?.running) {
      await handleStopProxy();
    } else {
      await handleStartProxy(proxyStatus?.port || 20128);
    }
  }, [handleStartProxy, handleStopProxy, proxyStatus]);

  const handleToggleProxyAutostart = React.useCallback(
    async (next: boolean) => {
      const res = await bridge.gateway.setProxyAutostart(next);
      setProxyAutostart(Boolean(res.autostart));
    },
    [],
  );

  const handleSaveQuotaShield = React.useCallback(
    async (pct: number) => {
      const res = await bridge.gateway.setProxyQuotaShield(pct);
      setQuotaShieldPct(res.quota_shield_pct);
      toast({
        title: "Kota Kalkanı güncellendi",
        description:
          res.quota_shield_pct > 0
            ? `Resmi hesaplarda kalan kota %${res.quota_shield_pct} altına düşmeden yedeğe geçilir.`
            : "Küresel ön-tüketim kalkanı kapatıldı (yalnızca anahtar bazlı eşik uygulanır).",
        variant: "success",
      });
    },
    [toast],
  );

  const handleToggleAntigravityAutoSwitch = React.useCallback(
    async (enabled: boolean) => {
      try {
        const res = await bridge.gateway.setAntigravityAutoSwitch(enabled);
        setAntigravityAutoSwitch(Boolean(res.antigravity_auto_switch));
        toast({
          title: res.antigravity_auto_switch
            ? "Antigravity otomatik geçiş açıldı"
            : "Antigravity otomatik geçiş kapatıldı",
          description: res.antigravity_auto_switch
            ? "429 veya düşük kotada saatte en fazla 3 kez en dolu yedek hesaba geçilir."
            : "Aktif Antigravity CLI hesabı sabit kalır.",
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Otomatik geçiş güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      }
    },
    [toast],
  );

  const handleCreateGatewayKey = React.useCallback(
    async (payload: {
      name: string;
      routing_mode: GatewayRoutingMode;
      pinned_connection_id?: string;
      pinned_workspace_id?: string;
      allowed_providers?: string[];
      allowed_models?: string[];
      rpm_limit: number;
      daily_req_limit: number;
      min_quota_pct: number;
    }): Promise<string | null> => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.createKey(payload);
        await loadGatewayAll();
        toast({
          title: "Yerel API anahtarı oluşturuldu",
          description: `${res.key.name} (${res.key.key_prefix}...)`,
          variant: "success",
        });
        return res.plaintext;
      } catch (err) {
        toast({
          title: "API anahtarı oluşturulamadı",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
        return null;
      } finally {
        setGwBusy(false);
      }
    },
    [loadGatewayAll, toast],
  );

  const handleToggleGatewayKey = React.useCallback(
    async (rec: GatewayKeyRecord) => {
      setGwBusy(true);
      try {
        await bridge.gateway.updateKey(rec.id, { enabled: !rec.enabled });
        await refreshGatewayKeys();
      } catch (err) {
        toast({
          title: "Anahtar durumu güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [refreshGatewayKeys, toast],
  );

  const handleUpdateGatewayKey = React.useCallback(
    async (id: string, payload: Partial<GatewayKeyRecord>) => {
      setGwBusy(true);
      try {
        await bridge.gateway.updateKey(id, payload);
        await refreshGatewayKeys();
        toast({ title: "API anahtarı güncellendi", variant: "success" });
      } catch (err) {
        toast({
          title: "API anahtarı güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [refreshGatewayKeys, toast],
  );

  const handleCreateGatewayCombo = React.useCallback(
    async (payload: {
      name: string;
      description?: string;
      strategy?: string;
      steps: GatewayComboStep[];
    }) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.createCombo(payload);
        await loadGatewayAll();
        toast({
          title: "Combo kaydedildi",
          description: `combo/${res.combo.name}`,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Combo oluşturulamadı",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [loadGatewayAll, toast],
  );

  const handleToggleGatewayCombo = React.useCallback(
    async (rec: GatewayComboRecord) => {
      setGwBusy(true);
      try {
        await bridge.gateway.updateCombo(rec.id, { enabled: !rec.enabled });
        await refreshGatewayCombos();
      } catch (err) {
        toast({
          title: "Combo durumu güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [refreshGatewayCombos, toast],
  );

  const handleUpdateGatewayCombo = React.useCallback(
    async (id: string, payload: Partial<GatewayComboRecord>) => {
      setGwBusy(true);
      try {
        const res = await bridge.gateway.updateCombo(id, payload);
        await refreshGatewayCombos();
        toast({
          title: "Combo güncellendi",
          description: `combo/${res.combo.name}`,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Combo güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setGwBusy(false);
      }
    },
    [refreshGatewayCombos, toast],
  );

  const handleTestGatewayCombo = React.useCallback(
    async (rec: GatewayComboRecord) => {
      try {
        const res = await bridge.gateway.testCombo(rec.id);
        toast({
          title: `Combo testi başarılı: combo/${rec.name}`,
          description: `${res.provider}/${res.model}${res.workspace ? ` (${res.workspace})` : ""} · ${res.latency_ms} ms${res.preview ? ` · ${res.preview.slice(0, 60)}` : ""}`,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: `Combo testi başarısız: combo/${rec.name}`,
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      }
    },
    [toast],
  );

  const handleDeleteGatewayCombo = React.useCallback(
    async (rec: GatewayComboRecord) => {
      setConfirmState({
        title: "Combo'yu Sil",
        description: `combo/${rec.name} kalıcı olarak silinecek ve bu sanal modeli kullanan istemciler istek atamayacak.`,
        commandPreview: `anti combo remove ${rec.name}`,
        confirmLabel: "Sil",
        variant: "destructive",
        onConfirm: () => {
          void (async () => {
            setGwBusy(true);
            try {
              await bridge.gateway.deleteCombo(rec.id);
              await loadGatewayAll();
              toast({
                title: "Combo silindi",
                description: `combo/${rec.name}`,
                variant: "success",
              });
            } catch (err) {
              toast({
                title: "Combo silinemedi",
                description: err instanceof Error ? err.message : String(err),
                variant: "destructive",
              });
            } finally {
              setGwBusy(false);
            }
          })();
        },
      });
    },
    [loadGatewayAll, toast],
  );

  const handleDeleteGatewayKey = React.useCallback(
    (rec: GatewayKeyRecord) => {
      setConfirmState({
        title: "API Anahtarını İptal Et",
        description: `${rec.name} (${rec.key_prefix}...) kalıcı olarak silinecek ve artık istek atamayacak.`,
        commandPreview: `anti key revoke ${rec.name}`,
        confirmLabel: "İptal Et",
        variant: "destructive",
        onConfirm: () => {
          void (async () => {
            setGwBusy(true);
            try {
              await bridge.gateway.deleteKey(rec.id);
              await loadGatewayAll();
              toast({ title: "API anahtarı iptal edildi", variant: "success" });
            } finally {
              setGwBusy(false);
            }
          })();
        },
      });
    },
    [loadGatewayAll, toast],
  );

  React.useEffect(() => {
    void loadInfo();
    void loadAccounts(false).then((res) => {
      if (res?.cached) {
        window.setTimeout(() => {
          void loadAccounts(false);
        }, 2500);
      }
    });
    void loadAppStatus();
    void loadBrowsers();
    void loadGatewayAll();
  }, [loadAccounts, loadAppStatus, loadBrowsers, loadGatewayAll, loadInfo]);

  React.useEffect(() => {
    if ((activeTab === "commands" || paletteOpen) && commands.length === 0) {
      void loadCommands(false);
    }
  }, [activeTab, paletteOpen, commands.length, loadCommands]);

  // Keep a lightweight SSE lifecycle connection open so closing the OS window
  // automatically stops the background `anti-gui.exe` server after a short reload grace period.
  React.useEffect(() => {
    const es = new EventSource("/api/lifecycle");
    const onPageHide = () => {
      es.close();
      try {
        navigator.sendBeacon?.("/api/client-bye");
      } catch {
        // ignore if unsupported
      }
    };
    window.addEventListener("pagehide", onPageHide);
    return () => {
      window.removeEventListener("pagehide", onPageHide);
      es.close();
    };
  }, []);

  const seenResetKeysRef = React.useRef<Set<string>>(new Set());
  React.useEffect(() => {
    if (accounts.length === 0) {
      return;
    }
    const now = Date.now();
    // Seed any already-expired reset times on first sight so startup isn't noisy.
    for (const acc of accounts) {
      for (const g of acc.usage_groups ?? []) {
        for (const b of g.buckets) {
          if (!b.reset_time) continue;
          const ms = Date.parse(b.reset_time);
          const key = `${acc.email}|${b.id || b.name}|${b.reset_time}`;
          if (!Number.isNaN(ms) && ms <= now) {
            seenResetKeysRef.current.add(key);
          }
        }
      }
    }

    const timer = window.setInterval(() => {
      const checkNow = Date.now();
      for (const acc of accounts) {
        for (const g of acc.usage_groups ?? []) {
          for (const b of g.buckets) {
            if (!b.reset_time) continue;
            const ms = Date.parse(b.reset_time);
            const key = `${acc.email}|${b.id || b.name}|${b.reset_time}`;
            if (
              !Number.isNaN(ms) &&
              ms <= checkNow &&
              checkNow - ms < 10 * 60 * 1000 &&
              !seenResetKeysRef.current.has(key)
            ) {
              seenResetKeysRef.current.add(key);
              const winLabel =
                b.window === "weekly" ? "Haftalık limit" : "5 saatlik limit";
              toast({
                title: `${acc.email} — ${winLabel} yenilenmiş olabilir`,
                description:
                  "Sıfırlama saati doldu. Canlı kotayı görmek için 'Tüm Kotaları Yenile' veya listeyi yenileyebilirsiniz.",
                variant: "success",
                durationMs: 6000,
              });
            }
          }
        }
      }
    }, 30000);

    return () => window.clearInterval(timer);
  }, [accounts, toast]);

  React.useEffect(() => {
    const syncIfVisible = () => {
      if (document.visibilityState === "visible" && !appBusyRef.current) {
        void loadAppStatus();
      }
    };
    const pollMs = topMode === "gateway" ? 20000 : 8000;
    const timer = window.setInterval(syncIfVisible, pollMs);
    window.addEventListener("focus", syncIfVisible);
    document.addEventListener("visibilitychange", syncIfVisible);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener("focus", syncIfVisible);
      document.removeEventListener("visibilitychange", syncIfVisible);
    };
  }, [loadAppStatus, topMode]);

  const sortedAccounts = React.useMemo(
    () => sortAccounts(accounts, sortMode),
    [accounts, sortMode],
  );

  const executeControlApp = React.useCallback(
    async (action: AppControlAction) => {
      setAppBusy(true);
      try {
        const res = await bridge.controlApp(action);
        setAppStatus(res);
        toast({
          title: res.message || "Antigravity durumu güncellendi",
          variant: "success",
        });
        window.setTimeout(() => {
          void loadAppStatus();
        }, 1200);
      } catch (err) {
        toast({
          title: "Antigravity işlemi başarısız",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      } finally {
        setAppBusy(false);
      }
    },
    [loadAppStatus, toast],
  );

  const handleSetAccountTier = React.useCallback(
    async (email: string, tier: AccountTier) => {
      try {
        const res = await bridge.setAccountTier(email, tier);
        setAccounts((prev) =>
          prev.map((a) => (a.email === email ? { ...a, tier: res.tier } : a)),
        );
        void loadAccounts();
        toast({
          title: res.tier
            ? `${email} → ${res.tier.toUpperCase()} olarak işaretlendi`
            : `${email} plan etiketi temizlendi`,
          variant: "success",
        });
      } catch (err) {
        toast({
          title: "Plan güncellenemedi",
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      }
    },
    [loadAccounts, toast],
  );

  const handleControlApp = React.useCallback(
    (action: AppControlAction) => {
      if (action === "start") {
        void executeControlApp("start");
        return;
      }
      setConfirmState({
        title:
          action === "restart"
            ? "Antigravity IDE Yeniden Başlatılsın mı?"
            : "Antigravity IDE Kapatılsın mı?",
        description:
          action === "restart"
            ? "Açık olan Antigravity IDE penceresi kapatılıp tekrar başlatılacaktır."
            : "Açık olan Antigravity IDE süreçleri güvenli şekilde kapatılacaktır.",
        confirmLabel: action === "restart" ? "Yeniden Başlat" : "Kapat",
        variant: "destructive",
        onConfirm: () => executeControlApp(action),
      });
    },
    [executeControlApp],
  );

  React.useEffect(() => {
    return () => {
      if (activeJobUnsubRef.current) {
        activeJobUnsubRef.current();
        activeJobUnsubRef.current = null;
      }
    };
  }, []);

  const runCliCommand = React.useCallback(
    async (opts: RunCommandOptions) => {
      if (activeJobUnsubRef.current) {
        activeJobUnsubRef.current();
        activeJobUnsubRef.current = null;
      }

      try {
        const res = await bridge.runCommand({
          command: opts.command,
          args: opts.args,
          flags: opts.flags,
          confirm: opts.confirm,
        });

        if (
          opts.showOutputDrawer &&
          activeTab !== "commands" &&
          activeTab !== "accounts"
        ) {
          setDrawerOpen(true);
        }

        let collected = "";
        setTerminal((prev) => ({
          jobId: res.job_id,
          commandLine: res.command_line,
          output: opts.clearBeforeRun === false ? prev.output : "",
          status: "running",
          exitCode: null,
          error: null,
        }));

        const unsub = bridge.subscribeJobEvents(res.job_id, (evt) => {
          if (evt.kind === "clear") {
            collected = "";
            setTerminal((prev) => ({ ...prev, output: "" }));
            return;
          }
          if (evt.kind === "output" && evt.text) {
            const clean = stripAnsi(evt.text);
            collected += clean;
            setTerminal((prev) => ({
              ...prev,
              output: prev.output + clean,
            }));
            return;
          }
          if (evt.kind === "done") {
            if (activeJobUnsubRef.current === unsub) {
              activeJobUnsubRef.current = null;
            }
            unsub();
            const exitCode = evt.exit_code ?? 0;
            const stopped = evt.error === "stopped";
            const status = stopped
              ? "stopped"
              : exitCode === 0
                ? "success"
                : "error";

            setTerminal((prev) => ({
              ...prev,
              jobId: null,
              status,
              exitCode,
              error: evt.error ?? null,
            }));

            if (isWarmupCommandLine(res.command_line)) {
              const parsed = parseWarmupProgress({
                jobId: null,
                commandLine: res.command_line,
                output: collected,
                status,
                exitCode,
                error: evt.error ?? null,
              });
              if (stopped) {
                toast({
                  title: "Haftalık Sayaç Başlatıcı Durduruldu",
                  description: res.command_line,
                  variant: "warning",
                  durationMs: 6000,
                });
              } else if (exitCode === 0) {
                if (parsed?.isDryRun) {
                  toast({
                    title: "Haftalık Sayaç Önizlemesi Tamamlandı",
                    description:
                      parsed.totalTargets > 0
                        ? `${parsed.totalTargets} hesap başlatılmaya aday (istek gönderilmedi).`
                        : "Başlatılmayı bekleyen uygun hesap bulunamadı.",
                    variant: "success",
                    durationMs: 6500,
                  });
                } else if (parsed?.noneEligible) {
                  toast({
                    title: "Haftalık Sayaç: Tümü Zaten Başlamış",
                    description:
                      "Uygun tüm hesapların haftalık sayacı aktif durumda; ek istek atılmadı.",
                    variant: "success",
                    durationMs: 6500,
                  });
                } else {
                  const started = parsed?.startedCount ?? 0;
                  const already = parsed?.alreadyActiveCount ?? 0;
                  const restored = parsed?.restoredEmail
                    ? ` Aktif CLI (${parsed.restoredEmail}) geri yüklendi.`
                    : "";
                  toast({
                    title: "Haftalık Sayaç İşlemi Tamamlandı",
                    description: `${started} hesap başlatıldı${
                      already > 0 ? `, ${already} zaten aktifti` : ""
                    }.${restored}`,
                    variant: "success",
                    durationMs: 8500,
                  });
                }
                opts.onSuccess?.(collected);
              } else {
                if (activeTab !== "commands" && activeTab !== "accounts") {
                  setDrawerOpen(true);
                }
                toast({
                  title: "Haftalık Sayaç Başlatma Kesildi",
                  description:
                    parsed?.failureMessage || evt.error || `Çıkış kodu: ${exitCode}`,
                  variant: "destructive",
                  durationMs: 8500,
                });
              }
            } else if (stopped) {
              toast({
                title: "Komut durduruldu",
                description: res.command_line,
                variant: "warning",
              });
            } else if (exitCode === 0) {
              toast({
                title: "Komut tamamlandı",
                description: res.command_line,
                variant: "success",
                durationMs: 2600,
              });
              opts.onSuccess?.(collected);
            } else {
              if (activeTab !== "commands" && activeTab !== "accounts") {
                setDrawerOpen(true);
              }
              toast({
                title: "Komut başarısız oldu",
                description: evt.error || `Çıkış kodu: ${exitCode}`,
                variant: "destructive",
              });
            }

            void loadAppStatus();
            opts.onDone?.(exitCode, collected);
          }
        });

        activeJobUnsubRef.current = unsub;
      } catch (err) {
        const message = err instanceof Error ? err.message : String(err);
        setTerminal((prev) => ({
          ...prev,
          jobId: null,
          status: "error",
          exitCode: -1,
          error: message,
        }));
        toast({
          title: "Komut başlatılamadı",
          description: message,
          variant: "destructive",
        });
      }
    },
    [activeTab, loadAppStatus, toast],
  );

  const handleStopJob = React.useCallback(() => {
    if (!terminal.jobId) {
      return;
    }
    void bridge.stopJob(terminal.jobId).catch((err) => {
      toast({
        title: "İşlem durdurulamadı",
        description: err instanceof Error ? err.message : String(err),
        variant: "destructive",
      });
    });
  }, [terminal.jobId, toast]);

  const handleVerifyAccount = React.useCallback((acc: AccountSummary) => {
    setSelectedEmail(acc.email);
    setActiveTab("accounts");
    setLoginDialog({
      open: true,
      purpose: "verify_account",
      email: acc.email,
      validationUrl: acc.validation_url || "",
    });
  }, []);

  const handleOpenGoogleService = React.useCallback(
    async (email: string, service: "one" | "gemini") => {
      const targetUrl = buildGoogleServiceURL(email, service);
      const label = service === "one" ? "Google One" : "Gemini";
      try {
        await bridge.openExternalUrl(targetUrl, {
          autoMatchEmail: email,
        });
        toast({
          title: `${label} tarayıcıda açıldı`,
          description: `${email} için eşleşen tarayıcı profili ile açıldı.`,
          variant: "success",
          durationMs: 3200,
        });
      } catch (err) {
        toast({
          title: `${label} açılamadı`,
          description: err instanceof Error ? err.message : String(err),
          variant: "destructive",
        });
      }
    },
    [toast],
  );

  const handleFastSwitchCLI = React.useCallback(
    (email: string) => {
      const needsDeviceVerify = Boolean(
        info?.device_verification?.needs_verification,
      );
      const ideRunning = Boolean(appStatus?.running);
      const targetAcc = accounts.find(
        (a) => a.email.toLowerCase() === email.toLowerCase(),
      );
      const needsAccountValidation = Boolean(
        targetAcc && getAccountAuthState(targetAcc) === "validation_required",
      );
      const isFirstUseAccount = Boolean(
        targetAcc && isAccountFirstUseUnverified(targetAcc),
      );

      const executeFastSwitch = (restartIDE: boolean) => {
        setSelectedEmail(email);
        setActiveTab("accounts");
        const flags: Record<string, unknown> = {
          target: "cli",
          "no-sync": true,
        };
        if (restartIDE) {
          flags["restart-ide"] = true;
        }
        void runCliCommand({
          command: "switch",
          args: [email],
          flags,
          showOutputDrawer: needsDeviceVerify,
          onDone: (code) => {
            if (needsDeviceVerify) {
              void loadInfo();
            }
            if (code === 0) {
              void loadAccounts(false);
              window.setTimeout(() => {
                void loadAccounts(true);
              }, 900);
            }
          },
        });
      };

      if (needsAccountValidation && targetAcc) {
        const ideNote = ideRunning
          ? " Ayrıca Antigravity şu an açık; devam ederseniz çakışma olmaması için pencere kapatılıp yeniden açılacaktır."
          : "";
        setConfirmState({
          title: "Bu Hesap İçin Tarayıcı Doğrulaması Gerekli",
          description: `${email} hesabı Antigravity sunucusu tarafından "Onay Gerekli" olarak işaretlenmiş (${targetAcc.status_reason || "ilk kullanım / hesap doğrulaması"}). Geçişten önce doğru Google hesabıyla tarayıcı doğrulamasını tamamlamanız önerilir.${ideNote}`,
          commandPreview: `anti verify-account ${email}`,
          confirmLabel: "Tarayıcıda Doğrula",
          secondaryLabel: ideRunning
            ? "Yine de IDE Kapat & CLI Geç"
            : "Yine de CLI'a Geç",
          variant: "default",
          onConfirm: () => handleVerifyAccount(targetAcc),
          onSecondary: () => executeFastSwitch(ideRunning),
        });
        return;
      }

      if (targetAcc && getAccountAuthState(targetAcc) === "blocked") {
        setConfirmState({
          title: "Bu Hesap Askıda / Bloke Edilmiş",
          description: `${email} hesabı Antigravity tarafından askıya alınmış veya erişimi durdurulmuş görünüyor (${targetAcc.status_reason || "403 / erişim engeli"}). Yine de geçiş yapmak veya blok işaretini kaldırmak ister misiniz?`,
          commandPreview: `anti unblock ${email}`,
          confirmLabel: "Bloku Kaldır (Aktif Et)",
          secondaryLabel: ideRunning
            ? "Yine de IDE Kapat & CLI Geç"
            : "Yine de CLI'a Geç",
          variant: "destructive",
          onConfirm: () => {
            void runCliCommand({
              command: "unblock",
              args: [email],
              showOutputDrawer: false,
              onDone: (code) => {
                if (code === 0) void loadAccounts(false);
              },
            });
          },
          onSecondary: () => executeFastSwitch(ideRunning),
        });
        return;
      }

      if (ideRunning) {
        const verifyNote = needsDeviceVerify
          ? ` Ayrıca bu cihazda ilk CLI cihaz onayı henüz yapılmadığı için önce tarayıcıda onay penceresi açılacaktır.`
          : "";
        const firstUseNote = isFirstUseAccount
          ? ` Not: ${email} bu cihazda Antigravity ile ilk kez kullanılacak; açıldığında hesap/cihaz doğrulaması istenebilir (tamamladıktan sonra Yenile'ye basın).`
          : "";
        setConfirmState({
          title: isFirstUseAccount
            ? "İlk Kullanım & Güvenli CLI Geçişi"
            : "Antigravity Açık — Güvenli CLI Geçişi",
          description: `Antigravity şu an çalışıyor ve CLI ile aynı kimlik deposunu paylaşıyor. Açıkken geçiş yapmak token çakışmasına veya oturum karışmasına yol açabilir. Önerilen yöntem: Antigravity'yi kapatıp ${email} hesabına geçmek ve yeniden açmaktır.${verifyNote}${firstUseNote}`,
          commandPreview: `anti switch ${email} --target cli --restart-ide --no-sync`,
          confirmLabel: "Kapat, Geç ve Yeniden Aç",
          secondaryLabel: "Açık Bırak, Sadece CLI",
          variant: "default",
          onConfirm: () => executeFastSwitch(true),
          onSecondary: () => executeFastSwitch(false),
        });
        return;
      }

      if (needsDeviceVerify) {
        setConfirmState({
          title: "Önce Cihaz Doğrulaması Gerekli",
          description: `Bu bilgisayarda Antigravity CLI ilk giriş & cihaz onayı henüz yapılmamış (${info?.device_verification?.reason || "agy login gerekli"}). Önce tarayıcıda resmi onay penceresi açılacak, ardından otomatik olarak ${email} hesabına geçilecektir.`,
          commandPreview: `anti switch ${email} --target cli --no-sync`,
          confirmLabel: "Tarayıcıda Doğrula ve Geçiş Yap",
          variant: "default",
          onConfirm: () => executeFastSwitch(false),
        });
        return;
      }

      if (isFirstUseAccount) {
        setConfirmState({
          title: "İlk Kullanım — Antigravity Doğrulaması Gerekebilir",
          description: `${email} hesabı bu cihazda Antigravity ile daha önce hiç doğrulanmamış görünüyor (canlı kullanım verisi yok). Geçiş yaptıktan sonra Antigravity açıldığında ilk hesap/cihaz onayı istenebilir; onayı tamamlayıp 'Yenile' butonuna bastığınızda bu uyarı kalkacaktır.`,
          commandPreview: `anti switch ${email} --target cli --no-sync`,
          confirmLabel: "Anladım, CLI'a Geç",
          variant: "default",
          onConfirm: () => executeFastSwitch(false),
        });
        return;
      }

      executeFastSwitch(false);
    },
    [
      accounts,
      appStatus?.running,
      handleVerifyAccount,
      info?.device_verification?.needs_verification,
      info?.device_verification?.reason,
      loadAccounts,
      loadInfo,
      runCliCommand,
    ],
  );

  const handleVerifyDevice = React.useCallback(
    (force = false) => {
      setLoginDialog({
        open: true,
        purpose: "verify_device",
        email: selectedEmail || "",
        forceDevice: force,
      });
    },
    [selectedEmail],
  );

  const handleOpenLoginDialog = React.useCallback((email = "") => {
    if (email) {
      setSelectedEmail(email);
    }
    setActiveTab("accounts");
    setLoginDialog({ open: true, purpose: "login", email });
  }, []);

  const handleStartBrowserLogin = React.useCallback(
    async (opts: BrowserLoginLaunchOptions) => {
      if (opts.email) {
        setSelectedEmail(opts.email);
      }
      setActiveTab("accounts");

      if (opts.purpose === "codex_login") {
        setTopMode("gateway");
        setGatewayTab("connections");
        if (activeJobUnsubRef.current) {
          activeJobUnsubRef.current();
          activeJobUnsubRef.current = null;
        }
        try {
          const res = await bridge.gateway.startCodexOAuth({
            email: opts.email || undefined,
            browser: opts.browser === "auto" ? undefined : opts.browser,
            profile_dir: opts.profileDir || undefined,
            incognito: opts.incognito,
            no_open: opts.noOpen,
          });
          setTerminal({
            jobId: res.job_id,
            commandLine: res.command_line,
            output: "",
            status: "running",
            exitCode: null,
            error: null,
          });
          const unsub = bridge.subscribeJobEvents(res.job_id, (evt) => {
            if (evt.kind === "clear") {
              setTerminal((prev) => ({ ...prev, output: "" }));
              return;
            }
            if (evt.kind === "output" && evt.text) {
              const clean = stripAnsi(evt.text);
              setTerminal((prev) => ({ ...prev, output: prev.output + clean }));
              return;
            }
            if (evt.kind === "done") {
              if (activeJobUnsubRef.current === unsub) {
                activeJobUnsubRef.current = null;
              }
              unsub();
              const exitCode = evt.exit_code ?? 0;
              const stopped = evt.error === "stopped";
              setTerminal((prev) => ({
                ...prev,
                jobId: null,
                status: stopped ? "stopped" : exitCode === 0 ? "success" : "error",
                exitCode,
                error: evt.error ?? null,
              }));
              if (exitCode === 0) {
                void bridge.gateway.getConnections().then((r) => {
                  const list = r.connections ?? [];
                  setGwConnections(list);
                  if (list.length > 0) {
                    setSelectedGwConnId(list[0].id);
                  }
                });
                toast({
                  title: "Codex OAuth hesabı bağlandı",
                  variant: "success",
                });
              } else if (!stopped) {
                toast({
                  title: "Codex OAuth tamamlanamadı",
                  description: evt.error || "Oturum açılamadı",
                  variant: "destructive",
                });
              }
            }
          });
          activeJobUnsubRef.current = unsub;
        } catch (err) {
          toast({
            title: "Codex OAuth başlatılamadı",
            description: err instanceof Error ? err.message : String(err),
            variant: "destructive",
          });
        }
        return;
      }

      if (opts.purpose === "verify_account") {
        if (!opts.noOpen && opts.validationUrl) {
          try {
            await bridge.openExternalUrl(opts.validationUrl, {
              email: opts.email,
              accountChooser: true,
              browser: opts.browser === "auto" ? undefined : opts.browser,
              profileDir: opts.profileDir || undefined,
              autoMatchEmail: opts.email || undefined,
              incognito: opts.incognito,
            });
            toast({
              title: "Hesap doğrulaması tarayıcıda açıldı",
              description: `${opts.email} için onayı tamamladıktan sonra 'Kontrol Et' butonuna tıklayın.`,
              variant: "success",
              durationMs: 4500,
            });
            return;
          } catch (err) {
            toast({
              title: "Doğrudan link açılamadı, CLI ile deneniyor",
              description: err instanceof Error ? err.message : String(err),
              variant: "warning",
            });
          }
        }
        const flags: Record<string, unknown> = {};
        if (opts.browser && opts.browser !== "auto") {
          flags.browser = opts.browser;
        }
        if (opts.profileDir) {
          flags.profile = opts.profileDir;
        }
        if (opts.noOpen) {
          flags["no-open"] = true;
        }
        if (opts.incognito) {
          flags.incognito = true;
        }
        void runCliCommand({
          command: "verify-account",
          args: opts.email ? [opts.email] : undefined,
          flags: Object.keys(flags).length > 0 ? flags : undefined,
          showOutputDrawer: false,
          onDone: (code) => {
            if (code === 0) {
              void loadAccounts(false);
            }
          },
        });
        return;
      }

      if (opts.purpose === "verify_device") {
        const flags: Record<string, unknown> = {};
        if (opts.forceDevice) {
          flags.force = true;
        }
        if (opts.restartIDE) {
          flags["restart-ide"] = true;
        }
        if (opts.browser && opts.browser !== "auto") {
          flags.browser = opts.browser;
        }
        if (opts.profileDir) {
          flags.profile = opts.profileDir;
        }
        if (opts.email) {
          flags.email = opts.email;
        }
        if (opts.incognito) {
          flags.incognito = true;
        }
        void runCliCommand({
          command: "verify-device",
          flags: Object.keys(flags).length > 0 ? flags : undefined,
          showOutputDrawer: true,
          onDone: (code) => {
            void loadInfo();
            if (code === 0) {
              void loadAccounts(false);
            }
          },
        });
        return;
      }

      const flags: Record<string, unknown> = {};
      if (opts.browser && opts.browser !== "auto") {
        flags.browser = opts.browser;
      }
      if (opts.profileDir) {
        flags.profile = opts.profileDir;
      }
      if (opts.noOpen) {
        flags["no-open"] = true;
      }
      if (opts.incognito) {
        flags.incognito = true;
      }
      void runCliCommand({
        command: "login",
        args: opts.email ? [opts.email] : undefined,
        flags: Object.keys(flags).length > 0 ? flags : undefined,
        showOutputDrawer: false,
        onDone: (code) => {
          if (code === 0) {
            void loadAccounts();
          }
        },
      });
    },
    [loadAccounts, loadInfo, runCliCommand, toast],
  );

  const handleQuickLoginEmail = React.useCallback(
    (email: string) => {
      handleOpenLoginDialog(email);
    },
    [handleOpenLoginDialog],
  );

  const handleRegisterAccounts = React.useCallback(
    async (entries: RegisterAccountEntry[]) => {
      const res = await bridge.registerAccounts(entries);
      await loadAccounts();
      if (res.errors && res.errors.length > 0) {
        toast({
          title: `${res.added}/${res.total} hesap havuza eklendi`,
          description: res.errors.slice(0, 2).join("; "),
          variant: "warning",
        });
      } else {
        toast({
          title: `${res.added} hesap havuza eklendi`,
          description: "Giriş yapılmayanlar 'Giriş Bekliyor' olarak işaretlendi.",
          variant: "success",
        });
      }
    },
    [loadAccounts, toast],
  );

  const handleCancelSequentialLogin = React.useCallback(() => {
    sequentialCancelledRef.current = true;
    setSequentialLogin({
      active: false,
      currentEmail: null,
      doneCount: 0,
      totalCount: 0,
    });
    if (terminal.jobId) {
      void bridge.stopJob(terminal.jobId).catch(() => {});
    }
  }, [terminal.jobId]);

  const handleStartSequentialLogin = React.useCallback(
    (emails: string[]) => {
      const queue = emails.filter((e) => e.trim() !== "");
      if (queue.length === 0) {
        return;
      }
      sequentialCancelledRef.current = false;
      setActiveTab("accounts");

      const runNext = (idx: number) => {
        if (sequentialCancelledRef.current || idx >= queue.length) {
          setSequentialLogin({
            active: false,
            currentEmail: null,
            doneCount: idx,
            totalCount: queue.length,
          });
          void loadAccounts();
          if (!sequentialCancelledRef.current && idx >= queue.length) {
            toast({
              title: "Sıralı OAuth girişi tamamlandı",
              description: `${queue.length} hesap işlendi.`,
              variant: "success",
            });
          }
          return;
        }
        const email = queue[idx];
        setSelectedEmail(email);
        setSequentialLogin({
          active: true,
          currentEmail: email,
          doneCount: idx,
          totalCount: queue.length,
        });
        void runCliCommand({
          command: "login",
          args: [email],
          showOutputDrawer: true,
          onDone: (code) => {
            if (code === 0) {
              void loadAccounts();
            }
            if (sequentialCancelledRef.current) {
              return;
            }
            setTimeout(() => runNext(idx + 1), 300);
          },
        });
      };

      runNext(0);
    },
    [loadAccounts, runCliCommand, toast],
  );

  const handleClearTerminal = React.useCallback(() => {
    setTerminal((prev) => ({
      ...prev,
      output: "",
      ...(prev.status !== "running"
        ? { commandLine: "", status: "idle", exitCode: null, error: null }
        : {}),
    }));
  }, []);

  const handleRunProjectAction = React.useCallback(
    (action: ProjectQuickAction) => {
      setActiveTab("accounts");
      if (action.command === "warmup") {
        const unstarted = accounts.filter((acc) => {
          if (getAccountAuthState(acc) !== "logged_in") {
            return false;
          }
          if (acc.cooldown_until) {
            const ms = Date.parse(acc.cooldown_until);
            if (!Number.isNaN(ms) && ms > Date.now()) {
              return false;
            }
          }
          const rb = getAccountResetBreakdown(acc);
          return !rb.hasLiveUsage || !rb.geminiWeeklyIso;
        });

        const runWarmup = (dryRun: boolean) => {
          const flags: Record<string, unknown> = {
            group: "gemini",
            delay: 60,
            max: 50,
          };
          if (dryRun) {
            flags["dry-run"] = true;
          } else {
            flags.yes = true;
          }
          void runCliCommand({
            command: "warmup",
            flags,
            confirm: !dryRun,
            showOutputDrawer: false,
            onDone: (code) => {
              void loadInfo();
              if (!dryRun && code === 0) {
                void loadAccounts(true);
              } else {
                void loadAccounts(false);
              }
            },
          });
        };

        const count = unstarted.length;
        const preview =
          count === 0
            ? "Kayıtlı sağlıklı hesapların haftalık sayacı aktif görünüyor (yine de canlı kontrol edilebilir)"
            : count <= 5
              ? `${count} hesap: ${unstarted.map((a) => a.email).join(", ")}`
              : `${count} hesap: ${unstarted
                  .slice(0, 4)
                  .map((a) => a.email)
                  .join(", ")} ve ${count - 4} hesap daha`;
        const waitNote =
          count > 1 ? ` Hesaplar arası 60sn bekleme (yaklaşık ${count - 1} dk) uygulanır.` : "";
        const ideNote = appStatus?.running
          ? " Uyarı: Antigravity şu an açık; sayaç başlatırken CLI kimlik deposu hesaplar arası geçici olarak değişeceğinden Antigravity'yi kapatıp başlatmanız önerilir."
          : "";

        setConfirmState({
          title: "Tüm Hesaplar İçin Haftalık Sayaç Başlat (Gemini)",
          description: `${preview}. Her başlatılmamış hesaba resmi agy CLI üzerinden tek hafif istek gönderilerek 7 günlük yenileme süresi başlatılır, 429 gelirse anında durur ve bitişte aktif CLI hesabınız geri yüklenir.${waitNote}${ideNote}`,
          commandPreview: "anti warmup --group gemini --delay 60 --max 50 --yes",
          confirmLabel:
            count > 0 ? `Başlat (${count} Hesap)` : "Canlı Kontrol & Başlat",
          secondaryLabel: "Önizleme (Dry Run)",
          variant: "destructive",
          onConfirm: () => runWarmup(false),
          onSecondary: () => runWarmup(true),
        });
        return;
      }

      const execute = () => {
        void runCliCommand({
          command: action.command,
          args: action.args,
          flags: action.flags,
          confirm: Boolean(action.confirm || action.dangerous),
          showOutputDrawer: false,
          onDone: (code) => {
            void loadAccounts(false);
            void loadInfo();
            if (code === 0 && action.command === "auto-switch") {
              window.setTimeout(() => void loadAccounts(true), 900);
            }
          },
        });
      };

      if (action.dangerous || action.confirm) {
        const flagParts = action.flags
          ? Object.entries(action.flags)
              .filter(([, v]) => v !== undefined && v !== false)
              .map(([k, v]) => (v === true ? `--${k}` : `--${k} ${String(v)}`))
          : [];
        const cmdPreview = [
          "anti",
          action.command,
          ...(action.args ?? []),
          ...flagParts,
          "--yes",
        ].join(" ");
        setConfirmState({
          title: action.label,
          description: action.description,
          commandPreview: cmdPreview,
          confirmLabel: "Çalıştır",
          variant: action.dangerous ? "destructive" : "default",
          onConfirm: execute,
        });
        return;
      }

      execute();
    },
    [accounts, appStatus?.running, loadAccounts, loadInfo, runCliCommand],
  );

  const handleInstallPath = React.useCallback(async () => {
    try {
      const res = await bridge.installPath();
      await loadInfo();
      toast({
        title: res.changed ? "PATH'e kuruldu" : "PATH zaten güncel",
        description: res.message,
        variant: "success",
      });
    } catch (err) {
      toast({
        title: "PATH kurulumu başarısız",
        description: err instanceof Error ? err.message : String(err),
        variant: "destructive",
      });
    }
  }, [loadInfo, toast]);

  const handleUninstallPath = React.useCallback(async () => {
    try {
      const res = await bridge.uninstallPath();
      await loadInfo();
      toast({
        title: res.changed ? "PATH'ten kaldırıldı" : "PATH zaten temiz",
        description: res.message,
        variant: "success",
      });
    } catch (err) {
      toast({
        title: "PATH kaldırma başarısız",
        description: err instanceof Error ? err.message : String(err),
        variant: "destructive",
      });
    }
  }, [loadInfo, toast]);

  const handleSelectCliCommandFromPalette = React.useCallback(
    (cmd: CommandSpec) => {
      if (cmd.name === "login") {
        setActiveTab("accounts");
        void runCliCommand({
          command: "login",
          showOutputDrawer: true,
          onDone: (code) => {
            if (code === 0) {
              void loadAccounts();
            }
          },
        });
        return;
      }
      if (cmd.needs_args) {
        setSelectedCommandName(cmd.name);
        setActiveTab("commands");
        return;
      }
      if (cmd.dangerous) {
        setConfirmState({
          title: `Tehlikeli Komutu Çalıştır: anti ${cmd.name}`,
          description:
            "Bu komut yerel yapılandırmayı veya aktif hesap durumunu değiştirebilir. Devam etmek istiyor musunuz?",
          commandPreview: `anti ${cmd.name} --yes`,
          confirmLabel: "Çalıştır",
          variant: "destructive",
          onConfirm: () =>
            runCliCommand({
              command: cmd.name,
              confirm: true,
              showOutputDrawer: activeTab !== "commands",
              onDone: (code) => {
                if (code === 0) {
                  void loadAccounts();
                }
              },
            }),
        });
        return;
      }
      void runCliCommand({
        command: cmd.name,
        showOutputDrawer: activeTab !== "commands",
        onDone: (code) => {
          if (code === 0) {
            void loadAccounts();
          }
        },
      });
    },
    [activeTab, loadAccounts, runCliCommand],
  );

  // Global Keyboard Shortcuts
  React.useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const key = e.key.toLowerCase();

      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && key === "k") {
        e.preventDefault();
        setPaletteOpen((prev) => !prev);
        return;
      }

      if ((e.ctrlKey || e.metaKey) && e.shiftKey && !e.altKey && key === "l") {
        e.preventDefault();
        toggleTheme();
        return;
      }

      if (e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
        const idx = Number(e.key) - 1;
        if (topMode === "gateway") {
          const gwTabs: GatewayTabId[] = ["connections", "keys", "usage"];
          if (idx >= 0 && idx < gwTabs.length) {
            e.preventDefault();
            setGatewayTab(gwTabs[idx]);
            return;
          }
        } else if (idx >= 0 && idx < NAV_ITEMS.length) {
          e.preventDefault();
          setActiveTab(NAV_ITEMS[idx].id);
          return;
        }
      }

      if (e.key === "Escape") {
        if (paletteOpen) {
          setPaletteOpen(false);
        } else if (confirmState) {
          setConfirmState(null);
        }
      }
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [confirmState, paletteOpen, toggleTheme, topMode]);

  // Disable browser context menu outside selectable / input areas for native feel
  const handleContextMenu = (e: React.MouseEvent<HTMLDivElement>) => {
    const target = e.target as HTMLElement | null;
    if (!target) {
      e.preventDefault();
      return;
    }
    if (
      target.closest(
        ".selectable, input, textarea, [contenteditable='true']",
      )
    ) {
      return;
    }
    e.preventDefault();
  };

  return (
    <div
      onContextMenu={handleContextMenu}
      className="flex h-screen w-screen flex-col overflow-hidden bg-background text-foreground"
    >
      <Titlebar
        topMode={topMode}
        onChangeTopMode={setTopMode}
        info={info}
        appStatus={appStatus}
        appBusy={appBusy}
        onControlApp={handleControlApp}
        proxyStatus={proxyStatus}
        proxyBusy={proxyBusy}
        onToggleProxy={() => void handleToggleProxy()}
        gatewayConnectionCount={gwConnections.length}
        onOpenCommandPalette={() => setPaletteOpen(true)}
        onRequestClose={() => {
          if (proxyStatus?.running) {
            setConfirmState({
              title: "API Proxy Çalışıyor — Yine de Kapatılsın mı?",
              description: `Yerel API Gateway (127.0.0.1:${proxyStatus.port || 20128}) şu an açık. anti-gui kapatılırsa bağlı Claude/Codex/IDE istemcilerinin bağlantısı kesilir.`,
              confirmLabel: "Evet, Kapat",
              variant: "destructive",
              onConfirm: () => bridge.window.close(),
            });
          } else {
            void bridge.window.close();
          }
        }}
      />

      {topMode === "antigravity" ? (
        <>
          <PathAlertBanner
            info={info}
            dismissed={pathBannerDismissed}
            onDismiss={() => setPathBannerDismissed(true)}
            onInstallPath={handleInstallPath}
          />

          <DeviceVerifyBanner
            status={info?.device_verification}
            dismissed={deviceBannerDismissed}
            runningCommand={terminal.status === "running"}
            onDismiss={() => setDeviceBannerDismissed(true)}
            onVerify={() => handleVerifyDevice(false)}
            onRefresh={() => void loadInfo()}
          />
        </>
      ) : null}

      <div className="flex min-h-0 flex-1 overflow-hidden">
        {topMode === "gateway" ? (
          <>
            <GatewaySidebar
              activeTab={gatewayTab}
              onSelectTab={setGatewayTab}
              connections={gwConnections}
              selectedConnId={selectedGwConnId}
              onSelectConn={setSelectedGwConnId}
              proxyStatus={proxyStatus}
              keyCount={gwKeys.length}
              busy={gwBusy}
              onOpenCodexLogin={() => handleOpenCodexLoginDialog("")}
              onConnectAntigravity={() => void handleConnectAntigravityACP()}
              onImportCodexCLI={() => void handleImportCodexCLI()}
              onOpenNewCompat={() => {
                setGatewayTab("connections");
                setGwAddCompatOpen(true);
              }}
              onRefreshAll={() => void handleRefreshAllGatewayConnections()}
              onToggleProxy={() => void handleToggleProxy()}
            />

            <main className="flex min-w-0 flex-1 flex-col overflow-hidden bg-background">
              <div className="min-h-0 flex-1 overflow-y-auto p-4 lg:p-5">
                <React.Suspense
                  fallback={
                    <div className="py-12 text-center text-xs text-muted-foreground">
                      Yükleniyor…
                    </div>
                  }
                >
                {gatewayTab === "connections" ? (
                  <GatewayConnectionsPage
                    presets={gwPresets}
                    connections={gwConnections}
                    selectedConn={
                      gwConnections.find((c) => c.id === selectedGwConnId) ??
                      gwConnections[0] ??
                      null
                    }
                    stickyWorkspaceId={
                      gwStickyWorkspaces[
                        (
                          gwConnections.find((c) => c.id === selectedGwConnId) ??
                          gwConnections[0]
                        )?.id ?? ""
                      ]
                    }
                    loading={gwLoading}
                    busy={gwBusy}
                    addCompatOpen={gwAddCompatOpen}
                    onSetAddCompatOpen={setGwAddCompatOpen}
                    onOpenCodexOAuth={handleOpenCodexLoginDialog}
                    onConnectAntigravity={handleConnectAntigravityACP}
                    onImportCodexCLI={() => void handleImportCodexCLI()}
                    onCreateCompatConnection={handleCreateCompatConnection}
                    onSelectWorkspace={handleSelectGatewayWorkspace}
                    onDiscoverWorkspaces={handleDiscoverGatewayWorkspaces}
                    onSelectWorkspaces={handleSelectGatewayWorkspaces}
                    onRefreshConnection={handleRefreshGatewayConnection}
                    onTestConnection={handleTestGatewayConnection}
                    onTestWorkspace={handleTestGatewayWorkspace}
                    onToggleConnection={handleToggleGatewayConnection}
                    onClearCooldown={handleClearGatewayCooldown}
                    onUpdatePriority={handleUpdateGatewayPriority}
                    onRenameConnection={handleRenameGatewayConnection}
                    onUpdateWorkspace={handleUpdateGatewayWorkspace}
                    onDeleteWorkspace={handleDeleteGatewayWorkspace}
                    onDeleteConnection={handleDeleteGatewayConnection}
                    onGoToKeys={() => setGatewayTab("keys")}
                    antigravityAutoSwitch={antigravityAutoSwitch}
                    onToggleAntigravityAutoSwitch={handleToggleAntigravityAutoSwitch}
                    onGoToAntigravityAccounts={() => {
                      setTopMode("antigravity");
                      setActiveTab("accounts");
                    }}
                  />
                ) : null}

                {gatewayTab === "keys" ? (
                  <GatewayKeysPage
                    proxyStatus={proxyStatus}
                    autostart={proxyAutostart}
                    quotaShieldPct={quotaShieldPct}
                    proxyBusy={proxyBusy}
                    presets={gwPresets}
                    connections={gwConnections}
                    modelPricing={gwModelPricing}
                    keys={gwKeys}
                    combos={gwCombos}
                    busy={gwBusy}
                    onStartProxy={handleStartProxy}
                    onStopProxy={handleStopProxy}
                    onToggleAutostart={handleToggleProxyAutostart}
                    onSaveQuotaShield={handleSaveQuotaShield}
                    onRefreshModels={handleRefreshAllGatewayConnections}
                    onCreateKey={handleCreateGatewayKey}
                    onToggleKey={handleToggleGatewayKey}
                    onUpdateKey={handleUpdateGatewayKey}
                    onDeleteKey={handleDeleteGatewayKey}
                    onCreateCombo={handleCreateGatewayCombo}
                    onUpdateCombo={handleUpdateGatewayCombo}
                    onTestCombo={handleTestGatewayCombo}
                    onToggleCombo={handleToggleGatewayCombo}
                    onDeleteCombo={handleDeleteGatewayCombo}
                  />
                ) : null}

                {gatewayTab === "usage" ? (
                  <GatewayUsagePage
                    usage={gwUsage}
                    keys={gwKeys}
                    loading={gwLoading}
                    onRefresh={(h, kid) => void loadGatewayUsage(h, kid)}
                  />
                ) : null}
                </React.Suspense>
              </div>

              <AnimatePresence initial={false}>
                {drawerOpen ? (
                  <motion.div
                    key="gw-live-output-drawer"
                    initial={{ opacity: 0, height: 0 }}
                    animate={{ opacity: 1, height: 210 }}
                    exit={{ opacity: 0, height: 0 }}
                    transition={{ duration: 0.18, ease: "easeOut" }}
                    className="shrink-0 overflow-hidden border-t border-border bg-surface/60 px-4 py-2.5"
                  >
                    <LiveTerminal
                      terminal={terminal}
                      onStop={handleStopJob}
                      onClear={handleClearTerminal}
                      onClose={() => setDrawerOpen(false)}
                      title="OAuth / İşlem Çıktısı"
                      className="h-full"
                      bodyClassName="min-h-0"
                    />
                  </motion.div>
                ) : null}
              </AnimatePresence>
            </main>
          </>
        ) : (
          <>
            <Sidebar
              activeTab={activeTab}
              onSelectTab={setActiveTab}
              accounts={sortedAccounts}
              selectedEmail={selectedEmail}
              onSelectAccount={(email) => {
                setSelectedEmail(email);
                setActiveTab("accounts");
              }}
              onQuickSwitchCLI={handleFastSwitchCLI}
              onQuickLoginEmail={handleQuickLoginEmail}
              onRunProjectAction={handleRunProjectAction}
              sortMode={sortMode}
              onSortModeChange={setSortMode}
              info={info}
              appStatus={appStatus}
              appBusy={appBusy}
              onControlApp={handleControlApp}
              runningCommand={terminal.status === "running"}
              warmupRunning={
                terminal.status === "running" &&
                isWarmupCommandLine(terminal.commandLine)
              }
            />

            <main className="flex min-w-0 flex-1 flex-col overflow-hidden bg-background">
              <div className="min-h-0 flex-1 overflow-y-auto p-4 lg:p-5">
                <React.Suspense
                  fallback={
                    <div className="py-12 text-center text-xs text-muted-foreground">
                      Yükleniyor…
                    </div>
                  }
                >
                {activeTab === "setup" ? (
                  <PortablePage
                    info={info}
                    loadingInfo={loadingInfo}
                    runningCommand={terminal.status === "running"}
                    onRefreshInfo={loadInfo}
                    onRefreshAccounts={() => {
                      void loadAccounts();
                      void loadGatewayAll();
                    }}
                    onInstallPath={handleInstallPath}
                    onUninstallPath={handleUninstallPath}
                    onVerifyDevice={handleVerifyDevice}
                    onRunCommand={runCliCommand}
                    onConfirm={setConfirmState}
                  />
                ) : null}

                {activeTab === "accounts" ? (
                  <AccountsPage
                    accounts={sortedAccounts}
                    selectedEmail={selectedEmail}
                    onSelectEmail={setSelectedEmail}
                    sortMode={sortMode}
                    onSortModeChange={setSortMode}
                    appStatus={appStatus}
                    deviceVerification={info?.device_verification}
                    appBusy={appBusy}
                    onControlApp={handleControlApp}
                    loading={loadingAccounts}
                    error={accountsError}
                    terminal={terminal}
                    onReloadAccounts={(live = false) => {
                      void loadAccounts(live);
                      void loadAppStatus();
                    }}
                    onRefreshInfo={() => void loadInfo()}
                    onSetTier={handleSetAccountTier}
                    onRegisterAccounts={handleRegisterAccounts}
                    onQuickLoginEmail={handleQuickLoginEmail}
                    onOpenLoginDialog={handleOpenLoginDialog}
                    onVerifyAccount={handleVerifyAccount}
                    onOpenGoogleService={handleOpenGoogleService}
                    sequentialLogin={sequentialLogin}
                    onStartSequentialLogin={handleStartSequentialLogin}
                    onCancelSequentialLogin={handleCancelSequentialLogin}
                    onRunCommand={runCliCommand}
                    onStopJob={handleStopJob}
                    onClearTerminal={handleClearTerminal}
                    onConfirm={setConfirmState}
                  />
                ) : null}

                {activeTab === "usage" ? (
                  <AntigravityUsagePage
                    accounts={accounts}
                    usage={agUsage}
                    loading={loadingAgUsage || loadingAccounts}
                    onRefresh={(h, em, live) => void loadAntigravityUsage(h, em, live)}
                  />
                ) : null}

                {activeTab === "commands" ? (
                  <CommandsPage
                    commands={commands}
                    loadingCommands={loadingCommands}
                    commandsError={commandsError}
                    accounts={accounts}
                    selectedCommandName={selectedCommandName}
                    onClearSelectedCommand={() => setSelectedCommandName(null)}
                    onRefreshCommands={loadCommands}
                    terminal={terminal}
                    onRunCommand={runCliCommand}
                    onStopJob={handleStopJob}
                    onClearTerminal={handleClearTerminal}
                    onConfirm={setConfirmState}
                  />
                ) : null}

                {activeTab === "aliases" ? (
                  <AliasesPage
                    accounts={accounts}
                    runningCommand={terminal.status === "running"}
                    onReloadAccounts={() => void loadAccounts()}
                    onRunCommand={runCliCommand}
                    onConfirm={setConfirmState}
                  />
                ) : null}
                </React.Suspense>
              </div>

              {/* Collapsible Live Output Drawer for non-Commands/non-Accounts pages */}
              <AnimatePresence initial={false}>
                {activeTab !== "commands" && activeTab !== "accounts" && drawerOpen ? (
                  <motion.div
                    key="live-output-drawer"
                    initial={{ opacity: 0, height: 0 }}
                    animate={{ opacity: 1, height: 210 }}
                    exit={{ opacity: 0, height: 0 }}
                    transition={{ duration: 0.18, ease: "easeOut" }}
                    className="shrink-0 overflow-hidden border-t border-border bg-surface/60 px-4 py-2.5"
                  >
                    <LiveTerminal
                      terminal={terminal}
                      onStop={handleStopJob}
                      onClear={handleClearTerminal}
                      onClose={() => setDrawerOpen(false)}
                      title="İşlem Çıktısı"
                      className="h-full"
                      bodyClassName="min-h-0"
                    />
                  </motion.div>
                ) : null}
              </AnimatePresence>
            </main>
          </>
        )}
      </div>

      <CommandPalette
        open={paletteOpen}
        onOpenChange={setPaletteOpen}
        commands={commands}
        accounts={sortedAccounts}
        info={info}
        onNavigate={(tab) => {
          setTopMode("antigravity");
          setActiveTab(tab);
        }}
        onSwitchTopMode={(mode) => setTopMode(mode)}
        onOpenCodexLogin={() => handleOpenCodexLoginDialog("")}
        onSelectCliCommand={handleSelectCliCommandFromPalette}
        onQuickSwitchCLI={handleFastSwitchCLI}
        onQuickLoginEmail={handleQuickLoginEmail}
        onRefreshAccounts={() => void loadAccounts(true)}
        onInstallPath={() => void handleInstallPath()}
        onQuickLogin={() => handleOpenLoginDialog("")}
        onOpenFolder={() => {
          void bridge.openFolder("data").catch((err) => {
            toast({
              title: "Klasör açılamadı",
              description: err instanceof Error ? err.message : String(err),
              variant: "destructive",
            });
          });
        }}
      />

      <BrowserLoginDialog
        open={loginDialog.open}
        purpose={loginDialog.purpose}
        initialEmail={loginDialog.email}
        validationUrl={loginDialog.validationUrl}
        forceDevice={loginDialog.forceDevice}
        ideRunning={Boolean(appStatus?.running)}
        browsers={browsers}
        loadingBrowsers={loadingBrowsers}
        terminal={terminal}
        onRefreshBrowsers={() => void loadBrowsers()}
        onOpenChange={(open) => setLoginDialog((prev) => ({ ...prev, open }))}
        onStartLogin={(opts) => void handleStartBrowserLogin(opts)}
        onStopJob={handleStopJob}
      />

      <ConfirmDialog
        state={confirmState}
        onClose={() => setConfirmState(null)}
      />
    </div>
  );
}
