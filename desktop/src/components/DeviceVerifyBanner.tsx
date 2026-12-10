import { AnimatePresence, motion } from "framer-motion";
import { Globe, Loader2, RefreshCw, ShieldAlert, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { DeviceVerificationStatus } from "@/lib/types";

interface DeviceVerifyBannerProps {
  status?: DeviceVerificationStatus;
  dismissed: boolean;
  runningCommand: boolean;
  onDismiss: () => void;
  onVerify: () => void;
  onRefresh: () => void;
}

export function DeviceVerifyBanner({
  status,
  dismissed,
  runningCommand,
  onDismiss,
  onVerify,
  onRefresh,
}: DeviceVerifyBannerProps) {
  const visible = Boolean(status && status.needs_verification && !dismissed);

  return (
    <AnimatePresence initial={false}>
      {visible && status ? (
        <motion.div
          key="device-verify-banner"
          initial={{ opacity: 0, height: 0 }}
          animate={{ opacity: 1, height: "auto" }}
          exit={{ opacity: 0, height: 0 }}
          transition={{ duration: 0.2, ease: "easeOut" }}
          className="overflow-hidden border-b border-destructive/35 bg-destructive/10"
        >
          <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5">
            <div className="flex min-w-0 items-center gap-2.5">
              <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-destructive/20 text-destructive">
                <ShieldAlert className="h-4 w-4" />
              </div>
              <div className="min-w-0">
                <p className="text-xs font-semibold text-foreground">
                  Bu cihazda Antigravity ilk giriş &amp; cihaz onayı gerekli
                </p>
                <p className="selectable truncate text-[11px] text-muted-foreground">
                  {status.reason ||
                    "CLI geçişlerinin çalışması için önce tarayıcıdan agy login onayı tamamlanmalıdır."}
                </p>
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-2">
              <Button
                size="sm"
                onClick={onVerify}
                disabled={runningCommand || !status.agy_installed}
                className="h-7 gap-1.5 px-2.5 text-xs"
              >
                {runningCommand ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <Globe className="h-3.5 w-3.5" />
                )}
                <span>Tarayıcıda Doğrula (agy login)</span>
              </Button>
              <Button
                variant="outline"
                size="icon"
                onClick={onRefresh}
                disabled={runningCommand}
                aria-label="Cihaz doğrulama durumunu yenile"
                className="h-7 w-7"
              >
                <RefreshCw className="h-3.5 w-3.5" />
              </Button>
              <button
                type="button"
                onClick={onDismiss}
                disabled={runningCommand}
                aria-label="Cihaz doğrulama uyarısını kapat"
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
