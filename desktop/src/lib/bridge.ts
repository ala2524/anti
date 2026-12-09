import { invoke } from "@tauri-apps/api/core";
import { listen, type UnlistenFn } from "@tauri-apps/api/event";
import { getCurrentWindow } from "@tauri-apps/api/window";
import type {
  AccountTier,
  AccountsResponse,
  AppControlAction,
  AppStatusResponse,
  CommandDetail,
  CommandsResponse,
  ConfigUpdateRequest,
  ConfigUpdateResponse,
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

export function isTauri(): boolean {
  return typeof window !== "undefined" && "__TAURI_INTERNALS__" in window;
}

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
  isTauri,

  getInfo(): Promise<InfoResponse> {
    if (isTauri()) {
      return invoke<InfoResponse>("get_info");
    }
    return fetchJSON<InfoResponse>("/api/info");
  },

  getCommands(refresh = false): Promise<CommandsResponse> {
    if (isTauri()) {
      return invoke<CommandsResponse>("get_commands", { refresh });
    }
    const qs = refresh ? "?refresh=1" : "";
    return fetchJSON<CommandsResponse>(`/api/commands${qs}`);
  },

  getCommandDetail(name: string): Promise<CommandDetail> {
    if (isTauri()) {
      return invoke<CommandDetail>("get_command_detail", { name });
    }
    return fetchJSON<CommandDetail>(
      `/api/commands/${encodeURIComponent(name)}`,
    );
  },

  getAccounts(live = false): Promise<AccountsResponse> {
    if (isTauri()) {
      return invoke<AccountsResponse>("get_accounts");
    }
    const qs = live ? "?live=1" : "";
    return fetchJSON<AccountsResponse>(`/api/accounts${qs}`);
  },

  setAccountTier(
    email: string,
    tier: AccountTier,
  ): Promise<SetAccountTierResponse> {
    if (isTauri()) {
      return invoke<RunResponse>("run_command", {
        command: "tier",
        args: [email, tier || "clear"],
      }).then(() => ({ ok: true, email, tier }));
    }
    return fetchJSON<SetAccountTierResponse>("/api/account-tier", {
      method: "POST",
      body: JSON.stringify({ email, tier }),
    });
  },

  registerAccounts(
    entries: RegisterAccountEntry[],
  ): Promise<RegisterAccountsResponse> {
    if (isTauri()) {
      return Promise.reject(
        new Error("Toplu hesap tanımlama anti-gui arka ucu gerektirir."),
      );
    }
    return fetchJSON<RegisterAccountsResponse>("/api/accounts/register", {
      method: "POST",
      body: JSON.stringify({ entries }),
    });
  },

  getDoctor(): Promise<DoctorResponse> {
    if (isTauri()) {
      return Promise.resolve({
        checks: [],
        raw: "",
        ok: true,
      });
    }
    return fetchJSON<DoctorResponse>("/api/doctor");
  },

  getAppStatus(): Promise<AppStatusResponse> {
    if (isTauri()) {
      return Promise.resolve({
        running: false,
        process_count: 0,
        exe_path: "",
        available: false,
      });
    }
    return fetchJSON<AppStatusResponse>("/api/app-status");
  },

  controlApp(action: AppControlAction): Promise<AppStatusResponse> {
    if (isTauri()) {
      return Promise.reject(
        new Error("Antigravity aç/kapa kontrolü anti-gui arka ucu gerektirir."),
      );
    }
    return fetchJSON<AppStatusResponse>("/api/app-control", {
      method: "POST",
      body: JSON.stringify({ action }),
    });
  },

  runCommand(req: RunRequest): Promise<RunResponse> {
    if (isTauri()) {
      return invoke<RunResponse>("run_command", {
        command: req.command,
        args: req.args,
        flags: req.flags,
        confirm: req.confirm,
      });
    }
    return fetchJSON<RunResponse>("/api/run", {
      method: "POST",
      body: JSON.stringify(req),
    });
  },

  stopJob(jobId: string): Promise<StopJobResponse> {
    if (isTauri()) {
      return invoke<StopJobResponse>("stop_job", { job_id: jobId });
    }
    return fetchJSON<StopJobResponse>(
      `/api/jobs/${encodeURIComponent(jobId)}/stop`,
      { method: "POST" },
    );
  },

  openFolder(target: OpenFolderTarget = "data"): Promise<OpenFolderResponse> {
    if (isTauri()) {
      return invoke<OpenFolderResponse>("open_folder", { target });
    }
    return fetchJSON<OpenFolderResponse>("/api/open-folder", {
      method: "POST",
      body: JSON.stringify({ target }),
    });
  },

  updateConfig(req: ConfigUpdateRequest): Promise<ConfigUpdateResponse> {
    if (isTauri()) {
      return invoke<ConfigUpdateResponse>("update_config", {
        portable: req.portable,
        data_dir: req.data_dir,
        create_marker: req.create_marker,
      });
    }
    return fetchJSON<ConfigUpdateResponse>("/api/config", {
      method: "POST",
      body: JSON.stringify(req),
    });
  },

  getPortableBackupZipUrl(): string {
    return "/api/backup/portable-zip";
  },

  installPath(): Promise<PathActionResponse> {
    if (isTauri()) {
      return invoke<PathActionResponse>("install_path");
    }
    return fetchJSON<PathActionResponse>("/api/install-path", {
      method: "POST",
    });
  },

  uninstallPath(): Promise<PathActionResponse> {
    if (isTauri()) {
      return invoke<PathActionResponse>("uninstall_path");
    }
    return fetchJSON<PathActionResponse>("/api/uninstall-path", {
      method: "POST",
    });
  },

  async shutdown(): Promise<ShutdownResponse> {
    if (isTauri()) {
      await getCurrentWindow().close();
      return { status: "shutting_down" };
    }
    return fetchJSON<ShutdownResponse>("/api/shutdown", { method: "POST" });
  },

  subscribeJobEvents(
    jobId: string,
    onEvent: (event: JobEvent) => void,
  ): () => void {
    if (isTauri()) {
      let disposed = false;
      let unlisten: UnlistenFn | null = null;

      void listen<JobEvent>("job-event", (msg) => {
        if (disposed) {
          return;
        }
        const payload = msg.payload;
        if (!payload.job_id || payload.job_id === jobId) {
          onEvent(payload);
        }
      }).then((fn) => {
        if (disposed) {
          fn();
        } else {
          unlisten = fn;
        }
      });

      return () => {
        disposed = true;
        if (unlisten) {
          unlisten();
          unlisten = null;
        }
      };
    }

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
    async minimize(): Promise<void> {
      if (isTauri()) {
        await getCurrentWindow().minimize();
      }
    },
    async toggleMaximize(): Promise<void> {
      if (isTauri()) {
        await getCurrentWindow().toggleMaximize();
      }
    },
    async isMaximized(): Promise<boolean> {
      if (isTauri()) {
        return getCurrentWindow().isMaximized();
      }
      return false;
    },
    async close(): Promise<void> {
      if (isTauri()) {
        await getCurrentWindow().close();
        return;
      }
      await bridge.shutdown();
    },
    async startDragging(): Promise<void> {
      if (isTauri()) {
        await getCurrentWindow().startDragging();
      }
    },
    onResized(callback: () => void): () => void {
      if (!isTauri()) {
        return () => {};
      }
      let disposed = false;
      let unlisten: UnlistenFn | null = null;
      void getCurrentWindow()
        .onResized(() => {
          if (!disposed) {
            callback();
          }
        })
        .then((fn) => {
          if (disposed) {
            fn();
          } else {
            unlisten = fn;
          }
        });
      return () => {
        disposed = true;
        if (unlisten) {
          unlisten();
          unlisten = null;
        }
      };
    },
  },
};
