import * as React from "react";
import { Activity, RefreshCw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import type { GatewayKeyRecord, GatewayUsageResponse } from "@/lib/types";
import { cn } from "@/lib/utils";

interface GatewayUsagePageProps {
  usage: GatewayUsageResponse | null;
  keys: GatewayKeyRecord[];
  loading: boolean;
  onRefresh: (hours: number, keyId?: string) => void;
}

export function GatewayUsagePage({
  usage,
  keys,
  loading,
  onRefresh,
}: GatewayUsagePageProps) {
  const [hours, setHours] = React.useState(24);
  const [keyFilter, setKeyFilter] = React.useState("");

  const sum = usage?.summary;
  const logs = usage?.logs ?? [];
  const keyNameById = React.useMemo(() => {
    const m = new Map<string, string>();
    for (const k of keys) m.set(k.id, k.name);
    return m;
  }, [keys]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-foreground">
            Gateway Kullanımı & Denetim Logları
          </h1>
          <p className="text-xs text-muted-foreground">
            Yalnızca istek sayısı, token ve durum kodu kaydedilir; prompt içerikleri ve gizli anahtarlar asla saklanmaz.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <select
            value={hours}
            onChange={(e) => {
              const h = Number(e.target.value);
              setHours(h);
              onRefresh(h, keyFilter || undefined);
            }}
            className="h-8 rounded-md border border-border bg-surface-sunken px-2 text-xs"
          >
            <option value={24}>Son 24 Saat</option>
            <option value={168}>Son 7 Gün</option>
            <option value={720}>Son 30 Gün</option>
          </select>

          <select
            value={keyFilter}
            onChange={(e) => {
              const k = e.target.value;
              setKeyFilter(k);
              onRefresh(hours, k || undefined);
            }}
            className="h-8 rounded-md border border-border bg-surface-sunken px-2 text-xs"
          >
            <option value="">Tüm API Anahtarları</option>
            {keys.map((k) => (
              <option key={k.id} value={k.id}>
                {k.name}
              </option>
            ))}
          </select>

          <Button
            size="sm"
            variant="outline"
            disabled={loading}
            onClick={() => onRefresh(hours, keyFilter || undefined)}
            className="h-8 gap-1 text-xs"
          >
            <RefreshCw className={cn("h-3.5 w-3.5", loading && "animate-spin")} />
            Yenile
          </Button>
        </div>
      </div>

      {/* Summary metrics */}
      <div className="grid gap-3 sm:grid-cols-4">
        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Toplam İstek</CardDescription>
            <CardTitle className="font-mono text-xl">
              {sum?.total_requests ?? 0}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[11px] text-muted-foreground">
            Başarılı: {sum?.success_requests ?? 0} · Hata: {sum?.error_requests ?? 0}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">429 / Limit Koruması</CardDescription>
            <CardTitle className="font-mono text-xl">
              {sum?.rate_limited_count ?? 0}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[11px] text-muted-foreground">
            RPM veya upstream 429 engelleri
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Toplam Token</CardDescription>
            <CardTitle className="font-mono text-xl">
              {(sum?.prompt_tokens ?? 0) + (sum?.completion_tokens ?? 0)}
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[11px] text-muted-foreground">
            {sum?.prompt_tokens ?? 0} girdi · {sum?.completion_tokens ?? 0} çıktı
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-1">
            <CardDescription className="text-[11px]">Ort. Gecikme</CardDescription>
            <CardTitle className="font-mono text-xl">
              {sum?.avg_latency_ms ?? 0} ms
            </CardTitle>
          </CardHeader>
          <CardContent className="text-[11px] text-muted-foreground">
            Yerel proxy uçtan uca süresi
          </CardContent>
        </Card>
      </div>

      {/* Recent Logs */}
      <Card>
        <CardHeader className="pb-2">
          <CardTitle className="flex items-center gap-1.5 text-sm">
            <Activity className="h-4 w-4 text-primary" />
            Son İstek Kayıtları ({logs.length})
          </CardTitle>
        </CardHeader>
        <CardContent className="overflow-x-auto text-xs">
          {logs.length === 0 ? (
            <p className="py-6 text-center text-muted-foreground">
              Henüz kayıtlı Gateway isteği yok.
            </p>
          ) : (
            <table className="w-full border-collapse text-left font-mono text-[11px]">
              <thead>
                <tr className="border-b border-border text-muted-foreground">
                  <th className="py-1.5 pr-3">Zaman</th>
                  <th className="py-1.5 pr-3">Anahtar</th>
                  <th className="py-1.5 pr-3">Sağlayıcı</th>
                  <th className="py-1.5 pr-3">Model</th>
                  <th className="py-1.5 pr-3">Durum</th>
                  <th className="py-1.5 pr-3">Token</th>
                  <th className="py-1.5">Süre</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((l) => (
                  <tr key={l.id} className="border-b border-border/50">
                    <td className="py-1.5 pr-3 text-muted-foreground">
                      {new Date(l.timestamp * 1000).toLocaleTimeString()}
                    </td>
                    <td className="py-1.5 pr-3">
                      {keyNameById.get(l.api_key_id) || l.api_key_id.slice(0, 8)}
                    </td>
                    <td className="py-1.5 pr-3">
                      <Badge variant="outline" className="text-[10px]">
                        {l.provider_id || "—"}
                      </Badge>
                    </td>
                    <td className="py-1.5 pr-3">{l.model || "—"}</td>
                    <td className="py-1.5 pr-3">
                      <Badge
                        variant={
                          l.status_code >= 200 && l.status_code < 300
                            ? "success"
                            : l.status_code === 429
                              ? "warning"
                              : "destructive"
                        }
                        className="text-[10px]"
                      >
                        {l.status_code}
                      </Badge>
                    </td>
                    <td className="py-1.5 pr-3">
                      {l.prompt_tokens + l.completion_tokens}
                    </td>
                    <td className="py-1.5 text-muted-foreground">{l.latency_ms} ms</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
