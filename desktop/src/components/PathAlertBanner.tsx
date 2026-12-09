import * as React from "react";
import { AnimatePresence, motion } from "framer-motion";
import { Loader2, TerminalSquare, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { InfoResponse } from "@/lib/types";

interface PathAlertBannerProps {
  info: InfoResponse | null;
  dismissed: boolean;
  onDismiss: () => void;
  onInstallPath: () => Promise<void>;
}

export function PathAlertBanner({
  info,
  dismissed,
  onDismiss,
  onInstallPath,
}: PathAlertBannerProps) {
  const [installing, setInstalling] = React.useState(false);

  const visible = Boolean(
    info && info.path_supported && !info.path_installed && !dismissed,
  );

  const handleInstall = async () => {
    if (installing) {
      return;
    }
    setInstalling(true);
    try {
      await onInstallPath();
    } finally {
      setInstalling(false);
    }
  };

  return (
    <AnimatePresence initial={false}>
      {visible ? (
        <motion.div
          key="path-alert-banner"
          initial={{ opacity: 0, height: 0 }}
          animate={{ opacity: 1, height: "auto" }}
          exit={{ opacity: 0, height: 0 }}
          transition={{ duration: 0.2, ease: "easeOut" }}
          className="overflow-hidden border-b border-warning/30 bg-warning/10"
        >
          <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5">
            <div className="flex min-w-0 items-center gap-2.5">
              <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-warning/20 text-warning">
                <TerminalSquare className="h-4 w-4" />
              </div>
              <div className="min-w-0">
                <p className="text-xs font-semibold text-foreground">
                  <code className="rounded bg-warning/20 px-1 py-0.5 text-foreground">
                    anti
                  </code>{" "}
                  henüz Windows kullanıcı PATH ortam değişkenine ekli değil
                </p>
                <p className="selectable truncate text-[11px] text-muted-foreground">
                  Herhangi bir terminalden doğrudan <code className="text-foreground">anti</code>{" "}
                  komutunu çalıştırmak için PATH&apos;e kurabilirsiniz
                  {info?.path_target_dir ? ` (${info.path_target_dir})` : ""}.
                </p>
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-2">
              <Button
                size="sm"
                onClick={handleInstall}
                disabled={installing}
                className="h-7 px-2.5 text-xs"
              >
                {installing ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : null}
                PATH&apos;e Kur
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={onDismiss}
                disabled={installing}
                className="h-7 px-2 text-xs text-muted-foreground hover:text-foreground"
              >
                Şimdi Değil
              </Button>
              <button
                type="button"
                onClick={onDismiss}
                disabled={installing}
                aria-label="Uyarıyı kapat"
                className="rounded-sm p-1 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        </motion.div>
      ) : null}
    </AnimatePresence>
  );
}
