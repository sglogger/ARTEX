"use client";

import * as React from "react";

import { ExternalLinkIcon, RadarIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { api } from "@/lib/api";
import type { ReconCache, ReconSource } from "@/lib/types";

function humanSize(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

/** Per-source switches, API keys and the FlareSolverr URL for recon_subdomains / recon_host / flaresolverr_fetch. */
export function ReconCard() {
  const [sources, setSources] = React.useState<ReconSource[]>([]);
  const [cache, setCache] = React.useState<ReconCache | undefined>();
  const [loaded, setLoaded] = React.useState(false);
  const [keyInput, setKeyInput] = React.useState<Record<string, string>>({});
  const [busy, setBusy] = React.useState<string | null>(null);

  React.useEffect(() => {
    api
      .recon()
      .then((r) => {
        setSources(r.sources ?? []);
        setCache(r.cache);
      })
      .catch((e) => toast.error("Failed to load recon sources: " + (e as Error).message))
      .finally(() => setLoaded(true));
  }, []);

  const toggle = (id: string, on: boolean) => {
    setBusy(id);
    api
      .setRecon({ enabled: { [id]: on } })
      .then((r) => setSources(r.sources ?? []))
      .catch((e) => toast.error("Save failed: " + (e as Error).message))
      .finally(() => setBusy(null));
  };

  const saveKey = (src: ReconSource, value: string) => {
    setBusy(src.id);
    const what = src.key === "url" ? "Service URL" : src.key_label || "API key";
    api
      .setRecon({ keys: { [src.id]: value } })
      .then((r) => {
        setSources(r.sources ?? []);
        setKeyInput((k) => ({ ...k, [src.id]: "" }));
        toast.success(value ? `${what} saved` : `${what} removed`);
      })
      .catch((e) => toast.error("Save failed: " + (e as Error).message))
      .finally(() => setBusy(null));
  };

  const clearCache = () => {
    setBusy("__cache__");
    api
      .clearReconCache()
      .then((r) => {
        setCache(r.cache);
        toast.success("Cache cleared; the next lookups query the sources again");
      })
      .catch((e) => toast.error("Clearing the cache failed: " + (e as Error).message))
      .finally(() => setBusy(null));
  };

  const test = (src: ReconSource) => {
    setBusy(src.id);
    // crt.sh is often slow (tens of seconds) and retries on overload.
    const pending = src.id === "crtsh" ? toast.loading("Querying crt.sh…") : undefined;
    api
      .testRecon(src.id, keyInput[src.id]?.trim() || undefined)
      .then((r) => {
        if (r.ok) toast.success(`${src.name}: ${r.detail ?? "ok"}`, { id: pending });
        else toast.error(`${src.name}: ${r.error ?? "test failed"}`, { id: pending });
      })
      .catch((e) => toast.error(`${src.name}: ${(e as Error).message}`, { id: pending }))
      .finally(() => setBusy(null));
  };

  return (
    <Card className="mb-4 break-inside-avoid md:mb-6">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <RadarIcon className="size-4" />
          Recon sources
        </CardTitle>
        <CardDescription>
          Sources behind the <b>recon_subdomains</b> and <b>recon_host</b> tools (passive: the target is never contacted) and the FlareSolverr
          service behind <b>flaresolverr_fetch</b>. Lookups use the web search egress proxy and are cached on disk for 24 hours, with the cached
          answer as a stale fallback. FlareSolverr fetches only in-scope URLs, through the global egress proxy; start it with{" "}
          <code>docker compose --profile flaresolverr up -d</code>.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col divide-y">
        {!loaded && <p className="text-muted-foreground text-sm">Loading…</p>}
        {sources.map((src) => {
          const isURL = src.key === "url";
          const needsKey = (src.key === "required" || isURL) && !src.key_set;
          const disabled = !loaded || busy === src.id;
          const label = src.key_label || (isURL ? "Service URL" : "API key");
          return (
            <div key={src.id} className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0">
              <div className="flex items-start justify-between gap-4">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-medium">{src.name}</span>
                    {src.key === "required" && (
                      <Badge variant="outline" className="text-xs">
                        {label} required
                      </Badge>
                    )}
                    {isURL && (
                      <Badge variant="outline" className="text-xs">
                        Self-hosted
                      </Badge>
                    )}
                    {src.key_set && !isURL && <span className="text-xs text-emerald-500">{label} configured</span>}
                    {isURL && src.value && <span className="text-xs text-emerald-500">{src.value}</span>}
                    {src.enabled && needsKey && (
                      <span className="text-xs text-amber-500">Skipped until {isURL ? "a URL" : "a key"} is saved</span>
                    )}
                  </div>
                  <p className="text-muted-foreground mt-1 text-xs">
                    {src.description}{" "}
                    <a href={src.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-0.5 underline">
                      {src.key === "required" ? "Get a key" : "Website"}
                      <ExternalLinkIcon className="size-3" />
                    </a>
                  </p>
                </div>
                <Switch
                  checked={src.enabled}
                  disabled={disabled}
                  onCheckedChange={(on) => toggle(src.id, on)}
                  aria-label={`Use ${src.name}`}
                />
              </div>
              <div className="flex items-center gap-2">
                {src.key !== "none" && (
                  <>
                    <Input
                      type={isURL ? "url" : "password"}
                      autoComplete="off"
                      className="h-8 text-sm"
                      aria-label={`${src.name} ${label}`}
                      placeholder={src.key_set && !isURL ? "Configured (leave empty to keep)" : src.key_hint || label}
                      value={keyInput[src.id] ?? ""}
                      disabled={disabled}
                      onChange={(e) => setKeyInput((k) => ({ ...k, [src.id]: e.target.value }))}
                    />
                    <Button
                      size="sm"
                      onClick={() => saveKey(src, (keyInput[src.id] ?? "").trim())}
                      disabled={disabled || (keyInput[src.id] ?? "").trim() === ""}
                    >
                      Save
                    </Button>
                    {src.key_set && (
                      <Button size="sm" variant="ghost" onClick={() => saveKey(src, "")} disabled={disabled}>
                        Remove
                      </Button>
                    )}
                  </>
                )}
                <Button
                  size="sm"
                  variant="outline"
                  className={src.key === "none" ? "ml-auto" : "shrink-0"}
                  onClick={() => test(src)}
                  disabled={disabled || (needsKey && !(keyInput[src.id] ?? "").trim())}
                >
                  {busy === src.id ? "Working…" : "Test"}
                </Button>
              </div>
            </div>
          );
        })}
        {cache && (
          <div className="flex items-center justify-between gap-4 pt-3">
            <p className="text-muted-foreground text-xs">
              Local cache: {cache.lookup_entries} lookup answers, {humanSize(cache.bytes)}
              {cache.newest && <>, last update {new Date(cache.newest).toLocaleString()}</>}.
            </p>
            <Button
              size="sm"
              variant="outline"
              className="shrink-0"
              onClick={clearCache}
              disabled={busy !== null || cache.files === 0}
            >
              {busy === "__cache__" ? "Clearing…" : "Clear cache"}
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
