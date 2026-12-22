"use client";

import * as React from "react";

import { BookOpenIcon, FileUpIcon, PlusIcon, RefreshCwIcon, SearchIcon, Trash2Icon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import type { KnowledgeDoc, KnowledgeEmbedding, KnowledgeSearchResult } from "@/lib/types";

const MAX_DOC_BYTES = 2 * 1024 * 1024;

type FormState = { title: string; source: string; tags: string; content: string };
const emptyForm: FormState = { title: "", source: "", tags: "", content: "" };

function parseTags(s: string): string[] {
  return s
    .split(",")
    .map((t) => t.trim())
    .filter(Boolean);
}

function humanSize(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

export default function KnowledgePage() {
  const [docs, setDocs] = React.useState<KnowledgeDoc[]>([]);
  const [embedding, setEmbedding] = React.useState<KnowledgeEmbedding | undefined>();
  const [loaded, setLoaded] = React.useState(false);

  const [open, setOpen] = React.useState(false);
  const [editing, setEditing] = React.useState<KnowledgeDoc | null>(null);
  const [form, setForm] = React.useState<FormState>(emptyForm);
  const [contentLoaded, setContentLoaded] = React.useState("");
  const [saving, setSaving] = React.useState(false);
  const fileRef = React.useRef<HTMLInputElement>(null);

  const [embedForm, setEmbedForm] = React.useState({ base_url: "", model: "", key: "" });
  const [embedBusy, setEmbedBusy] = React.useState<string | null>(null);

  const [query, setQuery] = React.useState("");
  const [result, setResult] = React.useState<KnowledgeSearchResult | null>(null);
  const [searching, setSearching] = React.useState(false);

  const load = React.useCallback(() => {
    return api
      .knowledge()
      .then((r) => {
        setDocs(r.docs ?? []);
        setEmbedding(r.embedding);
        return r.embedding;
      })
      .catch((e) => {
        toast.error("Failed to load the knowledge base: " + (e as Error).message);
        return undefined;
      })
      .finally(() => setLoaded(true));
  }, []);

  React.useEffect(() => {
    load().then((emb) => {
      if (emb) setEmbedForm({ base_url: emb.base_url, model: emb.model, key: "" });
    });
  }, [load]);

  // Refresh the embedding progress while the background embedder runs.
  React.useEffect(() => {
    if (!embedding?.running) return;
    const t = setInterval(() => void load(), 3000);
    return () => clearInterval(t);
  }, [embedding?.running, load]);

  function setF(patch: Partial<FormState>) {
    setForm((f) => ({ ...f, ...patch }));
  }

  function openAdd() {
    setEditing(null);
    setForm(emptyForm);
    setContentLoaded("");
    setOpen(true);
  }

  function openEdit(d: KnowledgeDoc) {
    setEditing(d);
    setForm({ title: d.title, source: d.source, tags: d.tags.join(", "), content: "" });
    setContentLoaded("");
    setOpen(true);
    api
      .knowledgeDoc(d.id)
      .then((full) => {
        setForm((f) => ({ ...f, content: full.content ?? "" }));
        setContentLoaded(full.content ?? "");
      })
      .catch((e) => toast.error("Failed to load the document: " + (e as Error).message));
  }

  async function importFile(file: File) {
    if (file.size > MAX_DOC_BYTES) {
      toast.error(`${file.name} is larger than 2 MB`);
      return;
    }
    const text = await file.text();
    setForm((f) => ({
      ...f,
      content: text,
      title: f.title || file.name.replace(/\.(md|markdown|txt)$/i, ""),
      source: f.source || file.name,
    }));
  }

  async function save() {
    if (!form.title.trim()) {
      toast.error("Enter a title");
      return;
    }
    if (!form.content.trim()) {
      toast.error("Add some content");
      return;
    }
    if (new Blob([form.content]).size > MAX_DOC_BYTES) {
      toast.error("The document is larger than 2 MB; split it into several documents");
      return;
    }
    setSaving(true);
    try {
      const input = { title: form.title.trim(), source: form.source.trim(), tags: parseTags(form.tags) };
      if (editing) {
        // Send the content only when it changed, so unchanged documents keep their vectors.
        const changed = form.content !== contentLoaded;
        await api.updateKnowledgeDoc(editing.id, changed ? { ...input, content: form.content } : input);
        toast.success("Saved");
      } else {
        await api.createKnowledgeDoc({ ...input, content: form.content });
        toast.success("Document added");
      }
      setOpen(false);
      void load();
    } catch (e) {
      toast.error("Save failed: " + (e as Error).message);
    } finally {
      setSaving(false);
    }
  }

  async function toggle(d: KnowledgeDoc) {
    try {
      await api.updateKnowledgeDoc(d.id, { title: d.title, source: d.source, tags: d.tags, enabled: !d.enabled });
      void load();
    } catch (e) {
      toast.error("Operation failed: " + (e as Error).message);
    }
  }

  async function remove(d: KnowledgeDoc) {
    if (!window.confirm(`Delete "${d.title}"?`)) return;
    try {
      await api.deleteKnowledgeDoc(d.id);
      toast.success(`Deleted: ${d.title}`);
      setOpen(false);
      void load();
    } catch (e) {
      toast.error("Delete failed: " + (e as Error).message);
    }
  }

  async function search() {
    if (!query.trim()) return;
    setSearching(true);
    try {
      setResult(await api.searchKnowledge(query.trim(), undefined, 10));
    } catch (e) {
      toast.error("Search failed: " + (e as Error).message);
    } finally {
      setSearching(false);
    }
  }

  async function saveEmbedding(clear = false) {
    setEmbedBusy("save");
    try {
      const patch = clear
        ? { base_url: "", model: "", key: "" }
        : {
            base_url: embedForm.base_url.trim(),
            model: embedForm.model.trim(),
            ...(embedForm.key.trim() ? { key: embedForm.key.trim() } : {}),
          };
      const r = await api.setKnowledgeEmbedding(patch);
      setEmbedding(r);
      setEmbedForm({ base_url: r.base_url, model: r.model, key: "" });
      toast.success(clear ? "Semantic search switched off" : "Embedding model saved; documents are embedded in the background");
    } catch (e) {
      toast.error("Save failed: " + (e as Error).message);
    } finally {
      setEmbedBusy(null);
    }
  }

  async function testEmbedding() {
    setEmbedBusy("test");
    try {
      const r = await api.testKnowledgeEmbedding({
        base_url: embedForm.base_url.trim() || undefined,
        model: embedForm.model.trim() || undefined,
        key: embedForm.key.trim() || undefined,
      });
      if (r.ok) toast.success(`Embedding endpoint: ${r.detail ?? "ok"} (${r.elapsed_ms} ms)`);
      else toast.error(`Embedding endpoint: ${r.error ?? "test failed"}`);
    } catch (e) {
      toast.error("Test failed: " + (e as Error).message);
    } finally {
      setEmbedBusy(null);
    }
  }

  async function reembed() {
    if (!window.confirm("Drop all stored vectors and embed every document again?")) return;
    setEmbedBusy("reembed");
    try {
      setEmbedding(await api.reembedKnowledge());
      toast.success("Re-embedding started");
    } catch (e) {
      toast.error("Re-embedding failed: " + (e as Error).message);
    } finally {
      setEmbedBusy(null);
    }
  }

  return (
    <div className="flex flex-1 flex-col gap-4 md:gap-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">Knowledge</h1>
        <p className="text-muted-foreground text-sm">
          Your own methodology notes, checklists and playbooks, searchable by the agents through <b>knowledge_search</b> and{" "}
          <b>knowledge_read</b>
        </p>
      </div>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Semantic search (optional)</CardTitle>
            <CardDescription>
              Keyword search always works. With an OpenAI-compatible embeddings endpoint (OpenAI, Ollama, vLLM, LiteLLM, LM Studio) results
              also match by meaning. Document text is sent to this endpoint, so use a local model for confidential material. The endpoint is
              called directly, not through a proxy.
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-3">
            <div className="grid gap-2">
              <Label htmlFor="k-base">Base URL</Label>
              <Input
                id="k-base"
                className="font-mono"
                placeholder="http://ollama:11434/v1"
                value={embedForm.base_url}
                onChange={(e) => setEmbedForm((f) => ({ ...f, base_url: e.target.value }))}
              />
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div className="grid gap-2">
                <Label htmlFor="k-model">Model</Label>
                <Input
                  id="k-model"
                  className="font-mono"
                  placeholder="nomic-embed-text"
                  value={embedForm.model}
                  onChange={(e) => setEmbedForm((f) => ({ ...f, model: e.target.value }))}
                />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="k-key">API key</Label>
                <Input
                  id="k-key"
                  type="password"
                  autoComplete="off"
                  placeholder={embedding?.key_set ? "Configured (leave empty to keep)" : "optional"}
                  value={embedForm.key}
                  onChange={(e) => setEmbedForm((f) => ({ ...f, key: e.target.value }))}
                />
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" onClick={() => saveEmbedding()} disabled={embedBusy !== null}>
                Save
              </Button>
              <Button size="sm" variant="outline" onClick={testEmbedding} disabled={embedBusy !== null}>
                {embedBusy === "test" ? "Testing…" : "Test"}
              </Button>
              {embedding?.enabled && (
                <>
                  <Button size="sm" variant="outline" onClick={reembed} disabled={embedBusy !== null}>
                    <RefreshCwIcon /> Re-embed all
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => saveEmbedding(true)} disabled={embedBusy !== null}>
                    Switch off
                  </Button>
                </>
              )}
            </div>
            {embedding?.enabled ? (
              <p className="text-muted-foreground text-xs">
                {embedding.embedded ?? 0} of {embedding.chunks ?? 0} sections embedded
                {embedding.running && " · embedding…"}
                {embedding.last_error && <span className="text-destructive"> · last error: {embedding.last_error}</span>}
              </p>
            ) : (
              <p className="text-muted-foreground text-xs">Off: keyword search only.</p>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">Try a search</CardTitle>
            <CardDescription>Runs the same search the agents get.</CardDescription>
          </CardHeader>
          <CardContent className="grid gap-3">
            <form
              className="flex gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                void search();
              }}
            >
              <Input
                aria-label="Search the knowledge base"
                placeholder='e.g. "blind sql injection" oracle'
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              <Button type="submit" size="sm" variant="outline" disabled={searching || !query.trim()}>
                <SearchIcon /> {searching ? "Searching…" : "Search"}
              </Button>
            </form>
            {result && (
              <div className="flex max-h-80 flex-col gap-2 overflow-y-auto">
                <p className="text-muted-foreground text-xs">
                  {result.hits.length} hits · {result.mode} search{result.note && <> · {result.note}</>}
                </p>
                {result.hits.map((h) => (
                  <div key={h.chunk_id} className="rounded-md border p-2">
                    <div className="flex flex-wrap items-center gap-2 text-sm">
                      <span className="font-medium">{h.title}</span>
                      {h.heading && <span className="text-muted-foreground">› {h.heading}</span>}
                      <Badge variant="outline" className="ml-auto text-xs">
                        {h.match}
                      </Badge>
                    </div>
                    <p className="text-muted-foreground mt-1 line-clamp-3 text-xs whitespace-pre-wrap">{h.content}</p>
                  </div>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
        <button
          type="button"
          onClick={openAdd}
          className="text-foreground/70 border-foreground/70 hover:bg-muted/60 flex min-h-[116px] flex-col items-center justify-center gap-2 rounded-xl border border-dashed transition hover:shadow-sm"
        >
          <PlusIcon className="size-6" />
          <span className="text-sm">Add document</span>
        </button>
        {!loaded && <p className="text-muted-foreground text-sm">Loading…</p>}
        {docs.map((d) => (
          <Card
            key={d.id}
            onClick={() => openEdit(d)}
            className="hover:border-primary/60 cursor-pointer gap-3 transition hover:shadow-sm"
          >
            <CardHeader>
              <div className="flex items-center gap-2">
                <BookOpenIcon className="text-muted-foreground size-4 shrink-0" />
                <CardTitle className="truncate text-base">{d.title}</CardTitle>
                <div className="ml-auto flex items-center gap-2" onClick={(e) => e.stopPropagation()}>
                  <Switch checked={d.enabled} onCheckedChange={() => toggle(d)} aria-label={`Use ${d.title}`} />
                  <Button size="icon" variant="outline" aria-label={`Delete ${d.title}`} onClick={() => remove(d)}>
                    <Trash2Icon className="text-destructive" />
                  </Button>
                </div>
              </div>
            </CardHeader>
            <CardContent className="grid gap-2">
              {d.tags.length > 0 && (
                <div className="flex flex-wrap gap-1">
                  {d.tags.map((t) => (
                    <Badge key={t} variant="secondary" className="text-xs">
                      {t}
                    </Badge>
                  ))}
                </div>
              )}
              <p className="text-muted-foreground text-xs">
                {d.chunks} sections · {humanSize(d.bytes)}
                {embedding?.enabled && <> · {d.embedded === d.chunks ? "embedded" : `${d.embedded}/${d.chunks} embedded`}</>}
                {d.source && <> · {d.source}</>}
              </p>
            </CardContent>
          </Card>
        ))}
      </div>

      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="w-full! max-w-none! overflow-y-auto sm:w-[42rem]! sm:max-w-[42rem]!">
          <SheetHeader>
            <SheetTitle>{editing ? "Edit document" : "Add document"}</SheetTitle>
            <SheetDescription>
              Markdown or plain text, up to 2 MB. Headings split the document into sections, which are what a search returns.
            </SheetDescription>
          </SheetHeader>
          <div className="grid gap-4 px-4 pb-4">
            <div className="grid gap-2">
              <Label htmlFor="d-title">Title</Label>
              <Input id="d-title" value={form.title} onChange={(e) => setF({ title: e.target.value })} />
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div className="grid gap-2">
                <Label htmlFor="d-source">Source (optional)</Label>
                <Input
                  id="d-source"
                  placeholder="wiki page, file name, URL"
                  value={form.source}
                  onChange={(e) => setF({ source: e.target.value })}
                />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="d-tags">Tags (comma-separated)</Label>
                <Input
                  id="d-tags"
                  placeholder="web, sqli, client-x"
                  value={form.tags}
                  onChange={(e) => setF({ tags: e.target.value })}
                />
              </div>
            </div>
            <div className="grid gap-2">
              <div className="flex items-center justify-between">
                <Label htmlFor="d-content">Content</Label>
                <Button type="button" size="sm" variant="outline" onClick={() => fileRef.current?.click()}>
                  <FileUpIcon /> Import file
                </Button>
                <input
                  ref={fileRef}
                  type="file"
                  accept=".md,.markdown,.txt,text/markdown,text/plain"
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    if (f) void importFile(f);
                    e.target.value = "";
                  }}
                />
              </div>
              <Textarea
                id="d-content"
                className="min-h-80 font-mono text-xs"
                placeholder={"# Topic\n\nNotes…"}
                value={form.content}
                onChange={(e) => setF({ content: e.target.value })}
              />
            </div>
            <div className="flex gap-2">
              <Button onClick={save} disabled={saving}>
                {saving ? "Saving…" : "Save"}
              </Button>
              {editing && (
                <Button variant="outline" onClick={() => remove(editing)}>
                  <Trash2Icon className="text-destructive" /> Delete
                </Button>
              )}
            </div>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
