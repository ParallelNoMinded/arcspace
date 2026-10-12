import { useCallback, useEffect, useState } from "react";
import { Check, Download, LoaderCircle, Package, X } from "lucide-react";
import type { C4Diagram, C4Tab, WBSFlatData } from "../types";
import { packageStatus, packageForPreset, DOC_PACKAGES, type DocPackage } from "../domain/docPackages";
import type { ModelChoice } from "../domain/modelPick";
import { getProject } from "../services/api";
import { generateTasks, getWBSFlat } from "../services/wbsFlatApi";
import { buildDocPackage, packageFileName } from "../services/docPackage";
import { ModelPickerModal } from "./ModelPickerModal";

const TAB_TITLE: Record<C4Tab, string> = {
  c1: "C1 — System Context", c2: "C2 — Containers", c3: "C3 — Components", deploy: "Deployment",
  sequence: "Sequence", er: "ER — Data Model", api: "API — OpenAPI (api.yaml)",
};

const SERVER_KEYS: Record<C4Tab, string> = {
  c1: "c1Context", c2: "c2Containers", c3: "_c3", deploy: "_deploy", sequence: "_sequence", er: "_er", api: "_api",
};

const hasContent = (d?: C4Diagram) => !!(d?.pumlCode?.trim() || d?.openapiSpec?.trim());

interface PackageDialogProps {
  pkg: DocPackage;
  projectId: string;
  projectName: string;
  /** Схемы в редакторе (свежее сохранённых: правки и только что сгенерированные). */
  diagrams: Partial<Record<C4Tab, C4Diagram>>;
  generatingTabs: Set<string>;
  onGenerateTabs?: (tabs: C4Tab[], choice: ModelChoice) => Promise<void>;
  onClose: () => void;
}

export function PackageDialog({ pkg, projectId, projectName, diagrams, generatingTabs, onGenerateTabs, onClose }: PackageDialogProps) {
  const [server, setServer] = useState<{ diagrams: Partial<Record<C4Tab, C4Diagram>>; preset?: string; architect?: string } | null>(null);
  const [wbs, setWbs] = useState<WBSFlatData | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<"generate" | "download" | null>(null);
  const [picking, setPicking] = useState(false);

  const load = useCallback(async () => {
    setError(null);
    try {
      const [project, flat] = await Promise.all([getProject(projectId), getWBSFlat(projectId).catch(() => null)]);
      const r = (project.result ?? {}) as unknown as Record<string, unknown>;
      const d: Partial<Record<C4Tab, C4Diagram>> = {};
      for (const tab of Object.keys(SERVER_KEYS) as C4Tab[]) {
        const v = r[SERVER_KEYS[tab]] as C4Diagram | undefined;
        if (v) d[tab] = v;
      }
      setServer({ diagrams: d, preset: r.preset as string | undefined, architect: project.architect });
      setWbs(flat);
    } catch (e) {
      setError(`Не удалось загрузить проект: ${e instanceof Error ? e.message : String(e)}`);
    }
  }, [projectId]);

  useEffect(() => { void load(); }, [load]);

  // Схема из редактора важнее сохранённой (если в редакторе она есть).
  const merged: Partial<Record<C4Tab, C4Diagram>> = { ...(server?.diagrams ?? {}) };
  for (const [tab, d] of Object.entries(diagrams) as [C4Tab, C4Diagram][]) if (hasContent(d)) merged[tab] = d;
  const ready = Object.fromEntries((Object.keys(TAB_TITLE) as C4Tab[]).map((t) => [t, hasContent(merged[t])])) as Record<C4Tab, boolean>;
  const hasWbs = (wbs?.tasks?.length ?? 0) > 0;
  const status = packageStatus(pkg, { ready, hasWbs, preset: server?.preset });
  const presetPkg = packageForPreset(server?.preset);
  const loading = !server && !error;

  const download = async () => {
    if (!wbs) return;
    setBusy("download");
    setError(null);
    try {
      const blob = await buildDocPackage(pkg, { projectId, projectName, architect: server?.architect, preset: server?.preset, diagrams: merged, wbs });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = packageFileName(projectName, pkg);
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      setError(`Не удалось собрать пакет: ${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setBusy(null);
    }
  };

  const generateMissing = async (choice: ModelChoice) => {
    setBusy("generate");
    setError(null);
    try {
      if (status.missingTabs.length && onGenerateTabs) await onGenerateTabs(status.missingTabs, choice);
      if (status.missingWbs) await generateTasks(projectId, "full", choice);
      await load();
    } catch (e) {
      setError(`Догенерация не завершилась: ${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setBusy(null);
    }
  };

  const items: { key: string; title: string; ok: boolean; generating?: boolean }[] = [
    ...(pkg.api ? [...pkg.tabs, "api" as C4Tab] : pkg.tabs).map((t) => ({ key: t, title: TAB_TITLE[t], ok: ready[t], generating: generatingTabs.has(t) })),
    { key: "wbs", title: "WBS (wbs.xlsx)", ok: hasWbs },
    ...(pkg.reports ? [
      { key: "consistency", title: "Отчёт консистентности", ok: true },
      { key: "stability", title: "Отчёт стабильности", ok: true },
    ] : []),
  ];
  const presetTitle = presetPkg ? DOC_PACKAGES.find((p) => p.id === presetPkg)?.title.replace("Пакет документов для ", "") : null;

  return (
    <>
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-overlay backdrop-blur-sm" onClick={onClose}>
      <div role="dialog" aria-label={pkg.title} className="bg-panel border border-panel rounded-lg shadow-xl w-full max-w-lg mx-4" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
          <span className="text-xs font-mono font-bold text-cyan-400 uppercase tracking-wider flex items-center gap-2">
            <Package className="w-3.5 h-3.5" /> {pkg.title}
          </span>
          <button onClick={onClose} className="text-muted hover:text-primary transition-colors" aria-label="Закрыть">
            <X className="w-4 h-4" />
          </button>
        </div>
        <div className="p-4 flex flex-col gap-3 text-[12.5px] font-mono">
          <div className="text-secondary">
            ZIP: схемы (.puml + .svg){pkg.api ? ", api.yaml" : ""}, WBS (.xlsx){pkg.reports ? ", отчёты (.md)" : ""} и README.
          </div>
          {loading ? (
            <div className="flex items-center gap-2 text-muted"><LoaderCircle className="w-3.5 h-3.5 animate-spin" /> Проверка артефактов проекта…</div>
          ) : (
            <ul className="flex flex-col gap-1" aria-label="Состав пакета">
              {items.map((it) => (
                <li key={it.key} className="flex items-center gap-2">
                  {it.generating ? (
                    <LoaderCircle className="w-3.5 h-3.5 animate-spin text-warning" />
                  ) : it.ok ? (
                    <Check className="w-3.5 h-3.5 text-success" />
                  ) : (
                    <X className="w-3.5 h-3.5 text-danger" />
                  )}
                  <span className={it.ok ? "text-primary" : "text-muted"}>{it.title}</span>
                  {!it.ok && !it.generating && <span className="text-muted">— нет</span>}
                </li>
              ))}
            </ul>
          )}
          {!loading && !status.complete && (
            <div className="rounded border border-panel bg-elevated/40 px-3 py-2 text-secondary">
              {status.allowedByPreset
                ? "Не хватает артефактов — их можно догенерировать сейчас (окно выбора модели), затем скачать пакет."
                : `Пакет доступен для проектов, запущенных с плашкой этого уровня${presetTitle ? ` (проект запущен как ${presetTitle})` : ""}, или когда в проекте есть все артефакты пакета. Недостающие схемы генерируются кликом по вкладке в «Схемах».`}
            </div>
          )}
          {error && <div className="rounded border border-danger-border bg-danger-bg px-3 py-2 text-danger break-words">{error}</div>}
        </div>
        <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
          <button onClick={onClose} className="px-3 py-1.5 text-[12.5px] font-mono text-secondary hover:text-primary border border-panel rounded transition-colors">
            Закрыть
          </button>
          {!loading && !status.complete && status.allowedByPreset && (
            <button
              onClick={() => setPicking(true)}
              disabled={busy !== null}
              className="px-3 py-1.5 text-[12.5px] font-mono rounded border border-cyan-800 text-cyan-300 hover:bg-cyan-950/40 transition-colors disabled:opacity-50 disabled:cursor-wait flex items-center gap-1.5"
            >
              {busy === "generate" && <LoaderCircle className="w-3 h-3 animate-spin" />}
              Догенерировать недостающее
            </button>
          )}
          <button
            onClick={download}
            disabled={!status.complete || busy !== null || loading}
            title={status.complete ? "Скачать ZIP" : "В пакете не хватает артефактов"}
            className="px-3 py-1.5 text-[12.5px] font-mono rounded bg-cyan-800 text-cyan-200 hover:bg-cyan-700 hover:text-white transition-colors disabled:bg-elevated disabled:text-muted disabled:cursor-not-allowed flex items-center gap-1.5"
          >
            {busy === "download" ? <LoaderCircle className="w-3 h-3 animate-spin" /> : <Download className="w-3 h-3" />}
            Скачать ZIP
          </button>
        </div>
      </div>
    </div>
      {picking && (
        <ModelPickerModal
          title="Догенерация пакета"
          description={`Будет сгенерировано: ${[...status.missingTabs.map((t) => TAB_TITLE[t]), ...(status.missingWbs ? ["задачи WBS"] : [])].join(", ")}.`}
          onClose={() => setPicking(false)}
          onConfirm={(choice) => { setPicking(false); void generateMissing(choice); }}
        />
      )}
    </>
  );
}
