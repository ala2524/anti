import type {
  AccountTier,
  AccountsResponse,
  AppControlAction,
  AppStatusResponse,
  BrowsersResponse,
  CommandDetail,
  CommandsResponse,
  ConfigUpdateRequest,
  ConfigUpdateResponse,
  DeviceVerificationStatus,
  DoctorResponse,
  InfoResponse,
  JobEvent,
  OpenFolderResponse,
  OpenFolderTarget,
  PathActionResponse,
  RegisterAccountEntry,
  RegisterAccountsResponse,
  RunRequest,
  RunResponse,
  SetAccountTierResponse,
  ShutdownResponse,
  StopJobResponse,
} from "@/lib/types";

async function fetchJSON<T>(input: string, init?: RequestInit): Promise<T> {
  const res = await fetch(input, {
    headers: {
      "Content-Type": "application/json",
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

  getPortableBackupZipUrl(): string {
    return "/api/backup/portable-zip";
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
};
