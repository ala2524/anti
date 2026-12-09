import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { bridge } from "@/lib/bridge";
import { useTheme } from "@/lib/theme";
import { Moon, Sun, Terminal } from "lucide-react";

export default function App() {
  const { theme, toggleTheme } = useTheme();
  const modeLabel = bridge.isTauri() ? "Tauri Desktop" : "Browser Dev";

  return (
    <main className="flex h-screen w-screen items-center justify-center bg-background p-6 text-foreground">
      <Card className="w-full max-w-md border-border bg-surface">
        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-3">
          <div className="flex items-center gap-2">
            <Terminal className="h-4 w-4 text-primary" />
            <CardTitle>anti desktop</CardTitle>
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="secondary">{modeLabel}</Badge>
            <Button
              variant="ghost"
              size="icon"
              onClick={toggleTheme}
              aria-label="Toggle theme"
            >
              {theme === "dark" ? (
                <Sun className="h-4 w-4" />
              ) : (
                <Moon className="h-4 w-4" />
              )}
            </Button>
          </div>
        </CardHeader>
        <CardContent className="text-xs text-muted-foreground">
          Scaffold ready. UI modules can now be mounted here.
        </CardContent>
      </Card>
    </main>
  );
}
