import * as React from "react";
import { AlertTriangle, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { ConfirmOptions } from "@/components/shared";

interface ConfirmDialogProps {
  state: ConfirmOptions | null;
  onClose: () => void;
}

export function ConfirmDialog({ state, onClose }: ConfirmDialogProps) {
  const [busyAction, setBusyAction] = React.useState<"confirm" | "secondary" | null>(null);
  const busy = busyAction !== null;

  React.useEffect(() => {
    if (!state) {
      setBusyAction(null);
    }
  }, [state]);

  const handleConfirm = async () => {
    if (!state || busy) {
      return;
    }
    setBusyAction("confirm");
    try {
      await state.onConfirm();
      onClose();
    } finally {
      setBusyAction(null);
    }
  };

  const handleSecondary = async () => {
    if (!state?.onSecondary || busy) {
      return;
    }
    setBusyAction("secondary");
    try {
      await state.onSecondary();
      onClose();
    } finally {
      setBusyAction(null);
    }
  };

  const isDestructive = state?.variant !== "default";
  const hasSecondary = Boolean(state?.secondaryLabel && state?.onSecondary);

  return (
    <Dialog open={Boolean(state)} onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogContent
        className={
          hasSecondary
            ? "max-w-lg border-border bg-popover p-5"
            : "max-w-md border-border bg-popover p-5"
        }
      >
        <DialogHeader className="space-y-2">
          <div className="flex items-center gap-2.5">
            <div
              className={
                isDestructive
                  ? "flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-destructive/15 text-destructive"
                  : "flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-primary/15 text-primary"
              }
            >
              <AlertTriangle className="h-4 w-4" />
            </div>
            <DialogTitle className="text-sm font-semibold leading-snug">
              {state?.title}
            </DialogTitle>
          </div>
          <DialogDescription className="text-xs leading-relaxed text-muted-foreground">
            {state?.description}
          </DialogDescription>
        </DialogHeader>

        {state?.commandPreview ? (
          <div className="selectable rounded-md border border-border bg-surface-sunken px-3 py-2 font-mono text-xs text-foreground/90">
            {state.commandPreview}
          </div>
        ) : null}

        <DialogFooter className="mt-1 flex-wrap gap-2 sm:gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={onClose}
            disabled={busy}
          >
            {state?.cancelLabel ?? "İptal"}
          </Button>
          {hasSecondary ? (
            <Button
              variant="secondary"
              size="sm"
              onClick={handleSecondary}
              disabled={busy}
            >
              {busyAction === "secondary" ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : null}
              {state?.secondaryLabel}
            </Button>
          ) : null}
          <Button
            variant={isDestructive ? "destructive" : "default"}
            size="sm"
            onClick={handleConfirm}
            disabled={busy}
          >
            {busyAction === "confirm" ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : null}
            {state?.confirmLabel ?? "Onayla"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
