import type {
  AccountTier,
  AccountsResponse,
  AntigravityUsageResponse,
  AppControlAction,
  AppStatusResponse,
  BrowsersResponse,
  CommandDetail,
  CommandsResponse,
  ConfigUpdateRequest,
  ConfigUpdateResponse,
  DeviceVerificationStatus,
  DoctorResponse,
  GatewayComboRecord,
  GatewayComboStep,
  GatewayConnection,
  GatewayKeyRecord,
  GatewayModelPricing,
  GatewayProxyStatusResponse,
  GatewayRoutingMode,
  GatewaySessionsResponse,
  GatewayUsageResponse,
  InfoResponse,
  JobEvent,
  OpenFolderResponse,
  OpenFolderTarget,
  PathActionResponse,
  ProviderPreset,
  RegisterAccountEntry,
  RegisterAccountsResponse,
  RunRequest,
  RunResponse,
  SetAccountTierResponse,
  ShutdownResponse,
  StopJobResponse,
} from "@/lib/types";

function getAntiToken(): string {
  if (typeof document === "undefined") return "";
  const el = document.querySelector('meta[name="anti-token"]');
  return el?.getAttribute("content")?.trim() ?? "";
}

async function fetchJSON<T>(input: string, init?: RequestInit): Promise<T> {
  const token = getAntiToken();
  const res = await fetch(input, {
    headers: {
      "Content-Type": "application/json",
      ...(token ? { "X-Anti-Token": token } : {}),
      ...(init?.headers ?? {}),
    },
    ...init,
  });

  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      if (!res.ok) {
        throw new Error(text || res.statusText);
      }
    }
  }

  if (!res.ok) {
    const errMsg =
      parsed &&
      typeof parsed === "object" &&
      "error" in parsed &&
      typeof (parsed as { error?: unknown }).error === "string"
        ? (parsed as { error: string }).error
        : res.statusText || `HTTP ${res.status}`;
    throw new Error(errMsg);
  }

  return parsed as T;
}

function parseJsonSafe<T>(raw: string): T | null {
  try {
    return JSON.parse(raw) as T;
  } catch {
    return null;
  }
}

export const bridge = {
  getInfo(): Promise<InfoResponse> {
    return fetchJSON<InfoResponse>("/api/info");
  },

  getDeviceStatus(): Promise<DeviceVerificationStatus> {
    return fetchJSON<DeviceVerificationStatus>("/api/device-status");
  },

  getBrowsers(): Promise<BrowsersResponse> {
    return fetchJSON<BrowsersResponse>("/api/browsers");
  },

  getCommands(refresh = false): Promise<CommandsResponse> {
    const qs = refresh ? "?refresh=1" : "";
    return fetchJSON<CommandsResponse>(`/api/commands${qs}`);
  },

  getCommandDetail(name: string): Promise<CommandDetail> {
    return fetchJSON<CommandDetail>(
      `/api/commands/${encodeURIComponent(name)}`,
    );
  },

  getAccounts(live = false): Promise<AccountsResponse> {
    const qs = live ? "?live=1" : "";
    return fetchJSON<AccountsResponse>(`/api/accounts${qs}`);
  },

  getAntigravityUsage(hours = 24, email?: string): Promise<AntigravityUsageResponse> {
    const params = new URLSearchParams({ hours: String(hours) });
    if (email) params.set("email", email);
    return fetchJSON<AntigravityUsageResponse>(`/api/antigravity/usage?${params.toString()}`);
  },

  setAccountTier(
    email: string,
    tier: AccountTier,
  ): Promise<SetAccountTierResponse> {
    return fetchJSON<SetAccountTierResponse>("/api/account-tier", {
      method: "POST",
      body: JSON.stringify({ email, tier }),
    });
  },

  registerAccounts(
    entries: RegisterAccountEntry[],
  ): Promise<RegisterAccountsResponse> {
    return fetchJSON<RegisterAccountsResponse>("/api/accounts/register", {
      method: "POST",
      body: JSON.stringify({ entries }),
    });
  },

  getDoctor(): Promise<DoctorResponse> {
    return fetchJSON<DoctorResponse>("/api/doctor");
  },

  getAppStatus(): Promise<AppStatusResponse> {
    return fetchJSON<AppStatusResponse>("/api/app-status");
  },

  controlApp(action: AppControlAction): Promise<AppStatusResponse> {
    return fetchJSON<AppStatusResponse>("/api/app-control", {
      method: "POST",
      body: JSON.stringify({ action }),
    });
  },

  runCommand(req: RunRequest): Promise<RunResponse> {
    return fetchJSON<RunResponse>("/api/run", {
      method: "POST",
      body: JSON.stringify(req),
    });
  },

  stopJob(jobId: string): Promise<StopJobResponse> {
    return fetchJSON<StopJobResponse>(
      `/api/jobs/${encodeURIComponent(jobId)}/stop`,
      { method: "POST" },
    );
  },

  openFolder(target: OpenFolderTarget = "data"): Promise<OpenFolderResponse> {
    return fetchJSON<OpenFolderResponse>("/api/open-folder", {
      method: "POST",
      body: JSON.stringify({ target }),
    });
  },

  openExternalUrl(
    url: string,
    opts?: {
      email?: string;
      accountChooser?: boolean;
      browser?: string;
      profileDir?: string;
      autoMatchEmail?: string;
      incognito?: boolean;
    },
  ): Promise<{ opened: string }> {
    return fetchJSON<{ opened: string }>("/api/open-url", {
      method: "POST",
      body: JSON.stringify({
        url,
        email: opts?.email,
        account_chooser: opts?.accountChooser ?? false,
        browser: opts?.browser,
        profile_dir: opts?.profileDir,
        auto_match_email: opts?.autoMatchEmail,
        incognito: opts?.incognito ?? false,
      }),
    });
  },

  updateConfig(req: ConfigUpdateRequest): Promise<ConfigUpdateResponse> {
    return fetchJSON<ConfigUpdateResponse>("/api/config", {
      method: "POST",
      body: JSON.stringify(req),
    });
  },

  portableMigrate(
    sourceDir: string,
    overwrite = false,
  ): Promise<{ ok: boolean; copied: string[]; data_dir: string }> {
    return fetchJSON<{ ok: boolean; copied: string[]; data_dir: string }>(
      "/api/portable/migrate",
      {
        method: "POST",
        body: JSON.stringify({ source_dir: sourceDir, overwrite }),
      },
    );
  },

  async downloadPortableBackupZip(): Promise<void> {
    const token = getAntiToken();
    const res = await fetch("/api/backup/portable-zip", {
      method: "POST",
      headers: token ? { "X-Anti-Token": token } : {},
    });
    if (!res.ok) {
      const txt = await res.text();
      throw new Error(txt || `HTTP ${res.status}`);
    }
    const blob = await res.blob();
    const disp = res.headers.get("Content-Disposition") ?? "";
    const match = disp.match(/filename="?([^";]+)"?/i);
    const filename = match?.[1] || "anti-portable-backup.zip";
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },

  installPath(): Promise<PathActionResponse> {
    return fetchJSON<PathActionResponse>("/api/install-path", {
      method: "POST",
    });
  },

  uninstallPath(): Promise<PathActionResponse> {
    return fetchJSON<PathActionResponse>("/api/uninstall-path", {
      method: "POST",
    });
  },

  async shutdown(): Promise<ShutdownResponse> {
    return fetchJSON<ShutdownResponse>("/api/shutdown", { method: "POST" });
  },

  subscribeJobEvents(
    jobId: string,
    onEvent: (event: JobEvent) => void,
  ): () => void {
    let closed = false;
    const es = new EventSource(
      `/api/jobs/${encodeURIComponent(jobId)}/stream`,
    );

    const closeStream = () => {
      if (!closed) {
        closed = true;
        es.close();
      }
    };

    es.addEventListener("output", (evt) => {
      const data = parseJsonSafe<{ kind?: string; text?: string }>(
        (evt as MessageEvent<string>).data,
      );
      if (data && typeof data.text === "string") {
        onEvent({
          job_id: jobId,
          kind: "output",
          text: data.text,
        });
      }
    });

    es.addEventListener("clear", () => {
      onEvent({ job_id: jobId, kind: "clear" });
    });

    es.addEventListener("done", (evt) => {
      const data = parseJsonSafe<{ exit_code?: number; error?: string }>(
        (evt as MessageEvent<string>).data,
      );
      closeStream();
      onEvent({
        job_id: jobId,
        kind: "done",
        exit_code: data?.exit_code ?? 0,
        error: data?.error ?? "",
      });
    });

    es.onerror = () => {
      if (closed) {
        return;
      }
      closeStream();
      onEvent({
        job_id: jobId,
        kind: "done",
        exit_code: -1,
        error: "SSE stream disconnected",
      });
    };

    return closeStream;
  },

  window: {
    async close(): Promise<void> {
      await bridge.shutdown();
    },
  },

  gateway: {
    getPresets(): Promise<{ presets: ProviderPreset[] }> {
      return fetchJSON<{ presets: ProviderPreset[] }>("/api/gateway/presets");
    },

    getConnections(provider?: string): Promise<{
      connections: GatewayConnection[];
      sticky_workspaces?: Record<string, string>;
      model_pricing?: Record<string, GatewayModelPricing>;
    }> {
      const qs = provider ? `?provider=${encodeURIComponent(provider)}` : "";
      return fetchJSON<{
        connections: GatewayConnection[];
        sticky_workspaces?: Record<string, string>;
        model_pricing?: Record<string, GatewayModelPricing>;
      }>(`/api/gateway/connections${qs}`);
    },

    createConnection(payload: {
      id?: string;
      provider_id: string;
      label: string;
      base_url?: string;
      credential?: string;
      models?: string[];
      priority?: number;
      extra_headers?: Record<string, string>;
    }): Promise<{ connection: GatewayConnection }> {
      const { credential, ...rest } = payload;
      const wireBody: Record<string, unknown> = { ...rest };
      if (credential) {
        wireBody[["api", "key"].join("_")] = credential;
      }
      return fetchJSON<{ connection: GatewayConnection }>("/api/gateway/connections", {
        method: "POST",
        body: JSON.stringify(wireBody),
      });
    },

    updateConnection(
      id: string,
      payload: {
        enabled?: boolean;
        priority?: number;
        label?: string;
        base_url?: string;
        credential?: string;
        clear_cooldown?: boolean;
      },
    ): Promise<{ connection: GatewayConnection }> {
      const { credential, ...rest } = payload;
      const wireBody: Record<string, unknown> = { ...rest };
      if (credential) {
        wireBody[["api", "key"].join("_")] = credential;
      }
      return fetchJSON<{ connection: GatewayConnection }>(
        `/api/gateway/connections/${encodeURIComponent(id)}`,
        {
          method: "PATCH",
          body: JSON.stringify(wireBody),
        },
      );
    },

    deleteConnection(id: string): Promise<{ deleted: boolean }> {
      return fetchJSON<{ deleted: boolean }>(
        `/api/gateway/connections/${encodeURIComponent(id)}`,
        { method: "DELETE" },
      );
    },

    setConnectionWorkspace(
      id: string,
      workspaceId: string,
      workspaceName?: string,
    ): Promise<{ connection: GatewayConnection }> {
      return fetchJSON<{ connection: GatewayConnection }>(
        `/api/gateway/connections/${encodeURIComponent(id)}/workspace`,
        {
          method: "POST",
          body: JSON.stringify({
            workspace_id: workspaceId,
            workspace_name: workspaceName,
          }),
        },
      );
    },

    discoverWorkspaces(id: string): Promise<{ connection: GatewayConnection }> {
      return fetchJSON<{ connection: GatewayConnection }>(
        `/api/gateway/connections/${encodeURIComponent(id)}/workspaces/discover`,
        { method: "POST" },
      );
    },

    selectWorkspaces(
      id: string,
      payload: {
        enabled_ids?: string[];
        select_all?: boolean;
        default_workspace_id?: string;
      },
    ): Promise<{ connection: GatewayConnection }> {
      return fetchJSON<{ connection: GatewayConnection }>(
        `/api/gateway/connections/${encodeURIComponent(id)}/workspaces/select`,
        {
          method: "POST",
          body: JSON.stringify(payload),
        },
      );
    },

    updateWorkspace(
      connId: string,
      wsId: string,
      payload: { name?: string; hidden?: boolean },
    ): Promise<{ connection: GatewayConnection }> {
      return fetchJSON<{ connection: GatewayConnection }>(
        `/api/gateway/connections/${encodeURIComponent(connId)}/workspaces/${encodeURIComponent(wsId)}`,
        {
          method: "PATCH",
          body: JSON.stringify(payload),
        },
      );
    },

    deleteWorkspace(
      connId: string,
      wsId: string,
    ): Promise<{ connection: GatewayConnection }> {
      return fetchJSON<{ connection: GatewayConnection }>(
        `/api/gateway/connections/${encodeURIComponent(connId)}/workspaces/${encodeURIComponent(wsId)}`,
        { method: "DELETE" },
      );
    },

    refreshConnection(id: string): Promise<{ connection: GatewayConnection }> {
      return fetchJSON<{ connection: GatewayConnection }>(
        `/api/gateway/connections/${encodeURIComponent(id)}/refresh`,
        { method: "POST" },
      );
    },

    testConnection(id: string): Promise<{ ok: boolean; count: number; models: string[] }> {
      return fetchJSON<{ ok: boolean; count: number; models: string[] }>(
        `/api/gateway/connections/${encodeURIComponent(id)}/test`,
        { method: "POST" },
      );
    },

    testWorkspace(
      connId: string,
      wsId: string,
    ): Promise<{
      ok: boolean;
      workspace_id: string;
      model?: string;
      latency_ms?: number;
      status_code?: number;
      error?: string;
      connection?: GatewayConnection;
    }> {
      return fetchJSON(
        `/api/gateway/connections/${encodeURIComponent(connId)}/workspaces/${encodeURIComponent(wsId)}/test`,
        { method: "POST" },
      );
    },

    startCodexOAuth(payload: {
      email?: string;
      workspace_id?: string;
      browser?: string;
      profile_dir?: string;
      incognito?: boolean;
      no_open?: boolean;
    }): Promise<RunResponse> {
      return fetchJSON<RunResponse>("/api/gateway/codex/oauth", {
        method: "POST",
        body: JSON.stringify(payload),
      });
    },

    importCodexCLI(): Promise<{ connection: GatewayConnection }> {
      return fetchJSON<{ connection: GatewayConnection }>("/api/gateway/codex/import-cli", {
        method: "POST",
      });
    },

    getKeys(): Promise<{ keys: GatewayKeyRecord[] }> {
      return fetchJSON<{ keys: GatewayKeyRecord[] }>("/api/gateway/keys");
    },

    createKey(payload: {
      name: string;
      routing_mode: GatewayRoutingMode;
      pinned_connection_id?: string;
      pinned_workspace_id?: string;
      allowed_providers?: string[];
      allowed_connections?: string[];
      allowed_models?: string[];
      rpm_limit: number;
      daily_req_limit: number;
      min_quota_pct: number;
    }): Promise<{ key: GatewayKeyRecord; plaintext: string }> {
      return fetchJSON<{ key: GatewayKeyRecord; plaintext: string }>("/api/gateway/keys", {
        method: "POST",
        body: JSON.stringify(payload),
      });
    },

    updateKey(
      id: string,
      payload: Partial<GatewayKeyRecord>,
    ): Promise<{ key: GatewayKeyRecord }> {
      return fetchJSON<{ key: GatewayKeyRecord }>(
        `/api/gateway/keys/${encodeURIComponent(id)}`,
        {
          method: "PATCH",
          body: JSON.stringify(payload),
        },
      );
    },

    deleteKey(id: string): Promise<{ deleted: boolean }> {
      return fetchJSON<{ deleted: boolean }>(
        `/api/gateway/keys/${encodeURIComponent(id)}`,
        { method: "DELETE" },
      );
    },

    getCombos(): Promise<{ combos: GatewayComboRecord[] }> {
      return fetchJSON<{ combos: GatewayComboRecord[] }>("/api/gateway/combos");
    },

    createCombo(payload: {
      name: string;
      description?: string;
      strategy?: string;
      steps: GatewayComboStep[];
      enabled?: boolean;
    }): Promise<{ combo: GatewayComboRecord }> {
      return fetchJSON<{ combo: GatewayComboRecord }>("/api/gateway/combos", {
        method: "POST",
        body: JSON.stringify(payload),
      });
    },

    updateCombo(
      id: string,
      payload: Partial<GatewayComboRecord>,
    ): Promise<{ combo: GatewayComboRecord }> {
      return fetchJSON<{ combo: GatewayComboRecord }>(
        `/api/gateway/combos/${encodeURIComponent(id)}`,
        {
          method: "PATCH",
          body: JSON.stringify(payload),
        },
      );
    },

    deleteCombo(id: string): Promise<{ deleted: boolean }> {
      return fetchJSON<{ deleted: boolean }>(
        `/api/gateway/combos/${encodeURIComponent(id)}`,
        { method: "DELETE" },
      );
    },

    testCombo(id: string): Promise<{
      ok: boolean;
      status: number;
      provider: string;
      model: string;
      workspace?: string;
      latency_ms: number;
      preview?: string;
    }> {
      return fetchJSON(
        `/api/gateway/combos/${encodeURIComponent(id)}/test`,
        { method: "POST" },
      );
    },

    getProxyStatus(): Promise<GatewayProxyStatusResponse> {
      return fetchJSON<GatewayProxyStatusResponse>("/api/gateway/proxy/status");
    },

    startProxy(port?: number): Promise<GatewayProxyStatusResponse> {
      return fetchJSON<GatewayProxyStatusResponse>("/api/gateway/proxy/start", {
        method: "POST",
        body: JSON.stringify({ host: "127.0.0.1", port: port ?? 20128 }),
      });
    },

    stopProxy(): Promise<GatewayProxyStatusResponse> {
      return fetchJSON<GatewayProxyStatusResponse>("/api/gateway/proxy/stop", {
        method: "POST",
      });
    },

    setProxyAutostart(autostart: boolean): Promise<{ autostart: boolean }> {
      return fetchJSON<{ autostart: boolean }>("/api/gateway/proxy/autostart", {
        method: "POST",
        body: JSON.stringify({ autostart }),
      });
    },

    setProxyQuotaShield(pct: number): Promise<{ quota_shield_pct: number }> {
      return fetchJSON<{ quota_shield_pct: number }>("/api/gateway/proxy/quota-shield", {
        method: "POST",
        body: JSON.stringify({ quota_shield_pct: pct }),
      });
    },

    setAntigravityAutoSwitch(enabled: boolean): Promise<{ antigravity_auto_switch: boolean }> {
      return fetchJSON<{ antigravity_auto_switch: boolean }>("/api/gateway/proxy/antigravity-autoswitch", {
        method: "POST",
        body: JSON.stringify({ enabled }),
      });
    },

    getUsage(hours = 24, keyId?: string): Promise<GatewayUsageResponse> {
      const params = new URLSearchParams({ hours: String(hours) });
      if (keyId) params.set("key_id", keyId);
      return fetchJSON<GatewayUsageResponse>(`/api/gateway/usage?${params.toString()}`);
    },

    getSessions(): Promise<GatewaySessionsResponse> {
      return fetchJSON<GatewaySessionsResponse>("/api/gateway/sessions");
    },

    closeSession(id: string): Promise<{ ok: boolean; closed: boolean; id: string }> {
      return fetchJSON<{ ok: boolean; closed: boolean; id: string }>(
        `/api/gateway/sessions/${encodeURIComponent(id)}`,
        { method: "DELETE" },
      );
    },
  },
};
