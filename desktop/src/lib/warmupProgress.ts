import type { TerminalJobState } from "@/components/shared";

export type WarmupTargetStatus =
  | "queued"
  | "checking"
  | "sending"
  | "started"
  | "already_active"
  | "stopped"
  | "error";

export interface WarmupTargetItem {
  email: string;
  tier: string;
  status: WarmupTargetStatus;
  model?: string;
}

export type WarmupPhase =
  | "preparing"
  | "checking"
  | "sending"
  | "waiting"
  | "completed"
  | "dry_run_completed"
  | "none_eligible"
  | "stopped"
  | "error";

export interface WarmupProgressState {
  isWarmup: boolean;
  isDryRun: boolean;
  group: string;
  delaySec: number;
  status: TerminalJobState["status"];
  phase: WarmupPhase;
  targets: WarmupTargetItem[];
  totalTargets: number;
  currentIndex: number;
  currentEmail: string | null;
  currentModel: string | null;
  waitTotalSec: number;
  waitOccurrence: number;
  startedCount: number;
  alreadyActiveCount: number;
  noneEligible: boolean;
  restoredEmail: string | null;
  failureMessage: string | null;
  progressPct: number;
}

export function isWarmupCommandLine(commandLine?: string | null): boolean {
  if (!commandLine) {
    return false;
  }
  return /(?:^|\s)warmup(?:\s|$)/i.test(commandLine.trim());
}

export function parseWarmupProgress(
  terminal: TerminalJobState,
  waitElapsedSec = 0,
): WarmupProgressState | null {
  if (terminal.status === "idle" || !isWarmupCommandLine(terminal.commandLine)) {
    return null;
  }

  const cmd = terminal.commandLine;
  const isDryRun = /(?:^|\s)--dry-run(?:\s|$)/i.test(cmd);
  const groupMatch = cmd.match(/--group(?:=|\s+)([a-zA-Z0-9_-]+)/i);
  const group = groupMatch?.[1]?.toLowerCase() || "gemini";
  const delayMatch = cmd.match(/--delay(?:=|\s+)(\d+)/i);
  let delaySec = delayMatch ? Number(delayMatch[1]) : 60;
  if (!Number.isFinite(delaySec) || delaySec <= 0) {
    delaySec = 60;
  }

  const targetsMap = new Map<string, WarmupTargetItem>();
  const targetOrder: string[] = [];

  const ensureTarget = (emailRaw: string, tier = ""): WarmupTargetItem => {
    const email = emailRaw.trim();
    const key = email.toLowerCase();
    let item = targetsMap.get(key);
    if (!item) {
      item = { email, tier, status: "queued" };
      targetsMap.set(key, item);
      targetOrder.push(key);
    } else if (tier && !item.tier) {
      item.tier = tier;
    }
    return item;
  };

  let declaredTotal = 0;
  let currentIndex = 0;
  let currentEmail: string | null = null;
  let currentModel: string | null = null;
  let activePhase: "preparing" | "checking" | "sending" | "waiting" = "preparing";
  let waitTotalSec = 0;
  let waitOccurrence = 0;
  let noneEligible = false;
  let restoredEmail: string | null = null;
  let summaryStarted: number | null = null;
  let summaryAlreadyActive: number | null = null;
  let lastErrorLine: string | null = null;

  const lines = (terminal.output || "").replace(/\r\n/g, "\n").split("\n");
  for (const rawLine of lines) {
    const line = rawLine.trim();
    if (!line) {
      continue;
    }

    if (line.includes("No eligible accounts with unstarted weekly quota cycle")) {
      noneEligible = true;
      continue;
    }

    const headerMatch = line.match(
      /^Weekly cycle warmup\s*\([^)]*targets\s*\((\d+)\):/i,
    );
    if (headerMatch) {
      declaredTotal = Number(headerMatch[1]) || 0;
      continue;
    }

    const bulletMatch = line.match(/^[•*-]\s+(\S+@\S+)\s+\[tier:([^\]]+)\]/);
    if (bulletMatch) {
      const tierRaw = bulletMatch[2].trim();
      ensureTarget(bulletMatch[1], tierRaw === "-" ? "" : tierRaw);
      continue;
    }

    const stepMatch = line.match(/^\[(\d+)\/(\d+)\]\s+Checking\s+(\S+)\.\.\./);
    if (stepMatch) {
      currentIndex = Number(stepMatch[1]) || currentIndex;
      const stepTotal = Number(stepMatch[2]) || 0;
      if (stepTotal > declaredTotal) {
        declaredTotal = stepTotal;
      }
      currentEmail = stepMatch[3].trim();
      currentModel = null;
      waitTotalSec = 0;
      activePhase = "checking";
      const item = ensureTarget(currentEmail);
      if (item.status === "queued") {
        item.status = "checking";
      }
      continue;
    }

    const alreadyMatch = line.match(
      /Weekly timer already active for\s+(\S+?)(?:[.;]|$)/i,
    );
    if (alreadyMatch) {
      const item = ensureTarget(alreadyMatch[1]);
      item.status = "already_active";
      continue;
    }

    const startPromptMatch = line.match(
      /Starting\s+\S+\s+weekly timer via\s+(\S+)\.\.\./i,
    );
    if (startPromptMatch) {
      currentModel = startPromptMatch[1].trim();
      activePhase = "sending";
      if (currentEmail) {
        const item = ensureTarget(currentEmail);
        item.status = "sending";
        item.model = currentModel;
      }
      continue;
    }

    const sentMatch = line.match(
      /(?:Weekly timer initialized and synced|Warmup prompt sent)\s+for\s+(\S+?)\.?$/i,
    );
    if (sentMatch) {
      const item = ensureTarget(sentMatch[1]);
      item.status = "started";
      continue;
    }

    const waitMatch = line.match(/Waiting\s+(\d+)s\s+before next account/i);
    if (waitMatch) {
      waitTotalSec = Number(waitMatch[1]) || delaySec;
      waitOccurrence += 1;
      activePhase = "waiting";
      continue;
    }

    const restoredMatch = line.match(/^Restored active CLI account:\s+(\S+)/i);
    if (restoredMatch) {
      restoredEmail = restoredMatch[1].trim();
      continue;
    }

    const finishedMatch = line.match(
      /^Warmup finished:\s+(\d+)\s+started,\s+(\d+)\s+already active/i,
    );
    if (finishedMatch) {
      summaryStarted = Number(finishedMatch[1]);
      summaryAlreadyActive = Number(finishedMatch[2]);
      continue;
    }

    if (
      /fail-fast|rate limit|error:|missing|failed/i.test(line) &&
      !line.startsWith("[")
    ) {
      lastErrorLine = line;
    }
  }

  const targets = targetOrder.map((k) => targetsMap.get(k)!);
  const totalTargets = Math.max(declaredTotal, targets.length);

  let startedCount = 0;
  let alreadyActiveCount = 0;
  for (const t of targets) {
    if (t.status === "started") {
      startedCount += 1;
    } else if (t.status === "already_active") {
      alreadyActiveCount += 1;
    } else if (
      terminal.status === "error" &&
      (t.status === "checking" || t.status === "sending")
    ) {
      t.status = "error";
    } else if (
      terminal.status === "stopped" &&
      (t.status === "checking" || t.status === "sending")
    ) {
      t.status = "stopped";
    }
  }
  if (summaryStarted !== null) {
    startedCount = summaryStarted;
  }
  if (summaryAlreadyActive !== null) {
    alreadyActiveCount = summaryAlreadyActive;
  }

  let phase: WarmupPhase = activePhase;
  let failureMessage: string | null = null;
  if (terminal.status === "stopped") {
    phase = "stopped";
    failureMessage = "İşlem kullanıcı tarafından durduruldu.";
  } else if (terminal.status === "error") {
    phase = "error";
    failureMessage = terminal.error || lastErrorLine || "İşlem hata ile sonlandı.";
  } else if (terminal.status === "success") {
    if (noneEligible) {
      phase = "none_eligible";
    } else if (isDryRun) {
      phase = "dry_run_completed";
    } else {
      phase = "completed";
    }
  }

  let progressPct = 0;
  if (terminal.status === "success") {
    progressPct = 100;
  } else if (totalTargets > 0) {
    if (currentIndex <= 0) {
      progressPct = 6;
    } else {
      const doneSteps = Math.max(0, currentIndex - 1);
      let subStep = 0.2;
      if (activePhase === "sending") {
        subStep = 0.42;
      } else if (activePhase === "waiting" && waitTotalSec > 0) {
        const ratio = Math.max(0, Math.min(1, waitElapsedSec / waitTotalSec));
        subStep = 0.52 + ratio * 0.44;
      }
      const rawPct = ((doneSteps + subStep) / totalTargets) * 100;
      progressPct = Math.max(6, Math.min(97, Math.round(rawPct)));
    }
  } else if (terminal.status === "running") {
    progressPct = 12;
  }

  return {
    isWarmup: true,
    isDryRun,
    group,
    delaySec,
    status: terminal.status,
    phase,
    targets,
    totalTargets,
    currentIndex,
    currentEmail,
    currentModel,
    waitTotalSec,
    waitOccurrence,
    startedCount,
    alreadyActiveCount,
    noneEligible,
    restoredEmail,
    failureMessage,
    progressPct,
  };
}

export function formatWarmupDuration(seconds: number): string {
  const s = Math.max(0, Math.ceil(seconds));
  const mins = Math.floor(s / 60);
  const rem = s % 60;
  if (mins > 0) {
    return rem > 0 ? `${mins}dk ${rem}sn` : `${mins}dk`;
  }
  return `${s}sn`;
}
