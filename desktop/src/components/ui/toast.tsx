import * as React from "react";
import { AnimatePresence, motion } from "framer-motion";
import { AlertCircle, CheckCircle2, Info, X } from "lucide-react";
import { cn } from "@/lib/utils";

export type ToastVariant = "default" | "success" | "destructive" | "warning";

export interface ToastInput {
  title: string;
  description?: string;
  variant?: ToastVariant;
  durationMs?: number;
}

export interface ToastItem extends ToastInput {
  id: string;
}

interface ToastContextValue {
  toast: (input: ToastInput) => string;
  dismiss: (id: string) => void;
}

const ToastContext = React.createContext<ToastContextValue | null>(null);

const variantStyles: Record<ToastVariant, string> = {
  default: "border-border bg-popover text-popover-foreground",
  success: "border-success/35 bg-popover text-popover-foreground",
  destructive: "border-destructive/40 bg-popover text-popover-foreground",
  warning: "border-warning/40 bg-popover text-popover-foreground",
};

function ToastIcon({ variant }: { variant: ToastVariant }) {
  switch (variant) {
    case "success":
      return <CheckCircle2 className="h-4 w-4 shrink-0 text-success" />;
    case "destructive":
      return <AlertCircle className="h-4 w-4 shrink-0 text-destructive" />;
    case "warning":
      return <AlertCircle className="h-4 w-4 shrink-0 text-warning" />;
    default:
      return <Info className="h-4 w-4 shrink-0 text-primary" />;
  }
}

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [toasts, setToasts] = React.useState<ToastItem[]>([]);
  const toastsRef = React.useRef<ToastItem[]>([]);
  const timersRef = React.useRef<Map<string, number>>(new Map());

  const dismiss = React.useCallback((id: string) => {
    const timer = timersRef.current.get(id);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      timersRef.current.delete(id);
    }
    const next = toastsRef.current.filter((item) => item.id !== id);
    toastsRef.current = next;
    setToasts(next);
  }, []);

  const scheduleDismiss = React.useCallback(
    (id: string, durationMs: number) => {
      const prevTimer = timersRef.current.get(id);
      if (prevTimer !== undefined) {
        window.clearTimeout(prevTimer);
        timersRef.current.delete(id);
      }
      if (durationMs > 0) {
        const timer = window.setTimeout(() => {
          dismiss(id);
        }, durationMs);
        timersRef.current.set(id, timer);
      }
    },
    [dismiss],
  );

  const toast = React.useCallback(
    ({ durationMs = 3600, variant = "default", title, description }: ToastInput) => {
      const existing = toastsRef.current.find(
        (item) =>
          item.title === title &&
          (item.description ?? undefined) === (description ?? undefined) &&
          (item.variant ?? "default") === variant,
      );

      if (existing) {
        scheduleDismiss(existing.id, durationMs);
        return existing.id;
      }

      const id = `toast-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
      const nextItem: ToastItem = { id, title, description, variant, durationMs };
      const combined = [...toastsRef.current, nextItem];
      if (combined.length > 5) {
        for (const evicted of combined.slice(0, combined.length - 5)) {
          const evictedTimer = timersRef.current.get(evicted.id);
          if (evictedTimer !== undefined) {
            window.clearTimeout(evictedTimer);
            timersRef.current.delete(evicted.id);
          }
        }
      }
      const next = combined.slice(-5);
      toastsRef.current = next;
      setToasts(next);
      scheduleDismiss(id, durationMs);
      return id;
    },
    [scheduleDismiss],
  );

  React.useEffect(() => {
    const timers = timersRef.current;
    return () => {
      timers.forEach((t) => window.clearTimeout(t));
      timers.clear();
    };
  }, []);

  return (
    <ToastContext.Provider value={{ toast, dismiss }}>
      {children}
      <div
        aria-live="polite"
        className="pointer-events-none fixed bottom-4 right-4 z-[60] flex w-full max-w-sm flex-col gap-2 px-4 sm:px-0"
      >
        <AnimatePresence initial={false}>
          {toasts.map((item) => {
            const variant = item.variant ?? "default";
            return (
              <motion.div
                key={item.id}
                layout
                initial={{ opacity: 0, y: 12, scale: 0.96 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                exit={{ opacity: 0, y: 8, scale: 0.96 }}
                transition={{ duration: 0.16, ease: "easeOut" }}
                className={cn(
                  "pointer-events-auto flex items-start gap-2.5 rounded-lg border p-3 shadow-fluent",
                  variantStyles[variant],
                )}
              >
                <div className="mt-0.5">
                  <ToastIcon variant={variant} />
                </div>
                <div className="min-w-0 flex-1 space-y-0.5">
                  <p className="text-xs font-semibold leading-snug">
                    {item.title}
                  </p>
                  {item.description ? (
                    <p className="text-xs leading-snug text-muted-foreground">
                      {item.description}
                    </p>
                  ) : null}
                </div>
                <button
                  type="button"
                  onClick={() => dismiss(item.id)}
                  aria-label="Bildirimi kapat"
                  className="rounded-sm p-0.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              </motion.div>
            );
          })}
        </AnimatePresence>
      </div>
    </ToastContext.Provider>
  );
}

export function useToast() {
  const ctx = React.useContext(ToastContext);
  if (!ctx) {
    throw new Error("useToast must be used within a ToastProvider");
  }
  return ctx;
}
