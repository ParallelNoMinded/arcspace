import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronDown, Download, FileDown, FileSpreadsheet, FileText, FileType, GitBranch, Hammer, ListChecks, Sparkles, Upload } from "lucide-react";
import { openAccount } from "../../services/hermesRuntimeApi";
import * as XLSX from "xlsx";
import jsPDF from "jspdf";
import "jspdf-autotable";
import * as wbsFlatApi from "../../services/wbsFlatApi";
import * as store from "./wbs-store";
import { wbsExportRows } from "./wbs-export";
import { Button } from "./ui/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "./ui/dialog";
import { Input } from "./ui/input";
import { Label } from "./ui/label";
import { plural, type EstimateMode } from "@/domain/wbs/estimate";
import { TRACK_LABEL, taskTrack, type TaskTrack } from "@/domain/wbs/tracks";
import type { GenerateTrack } from "../../services/wbsFlatApi";
import { scopeImpact, scopeOf, useWBSSelection } from "./selection";
import { ModelPickerModal } from "../ModelPickerModal";
import type { ModelChoice } from "../../domain/modelPick";
import { DSTasksAction } from "../../features/mlDelivery/DSTasksAction";

// Действия, которых нет в Доле, но есть в arcspace: генерация задач AI,
// экспорт (CSV/Excel/TXT/PDF), push в Долю и экспорт архитектуры в GitLab.

const TRANSLIT: Record<string, string> = {
  а: "a", б: "b", в: "v", г: "g", д: "d", е: "e", ё: "e", ж: "zh", з: "z", и: "i", й: "y",
  к: "k", л: "l", м: "m", н: "n", о: "o", п: "p", р: "r", с: "s", т: "t", у: "u", ф: "f",
  х: "h", ц: "ts", ч: "ch", ш: "sh", щ: "shch", ъ: "", ы: "y", ь: "", э: "e", ю: "yu", я: "ya",
};

function slugify(s: string): string {
  return s
    .toLowerCase()
    .split("")
    .map(ch => TRANSLIT[ch] ?? (/[a-z0-9]/.test(ch) ? ch : "-"))
    .join("")
    .replace(/-+/g, "-")
    .replace(/^-|-$/g, "")
    .slice(0, 63);
}

function download(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  URL.revokeObjectURL(url);
}

interface Props {
  projectId: string;
  projectName?: string;
  /** Какая оценка уходит в Долю (ADR-027). */
  estimateMode?: EstimateMode;
  onMessage: (msg: { type: "error" | "success" | "info"; text: string } | null) => void;
  /** Hermes настроен на сервере — рядом с обычными действиями кнопка генерации WBS агентом (экспериментально). */
  hermesAvailable?: boolean;
}

export function WBSArcspaceActions({ projectId, projectName, estimateMode = "full", onMessage, hermesAvailable = false }: Props) {
  const [generating, setGenerating] = useState(false);
  const [pushing, setPushing] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [genOpen, setGenOpen] = useState(false);
  const genRef = useRef<HTMLDivElement>(null);
  const [gitlabOpen, setGitlabOpen] = useState(false);
  const [gitlabName, setGitlabName] = useState("");
  const [gitlabNamespace, setGitlabNamespace] = useState("");
  const [pushingGitlab, setPushingGitlab] = useState(false);
  const [gitlabError, setGitlabError] = useState<string | null>(null);
  const exportRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!genOpen) return;
    const handler = (e: MouseEvent) => {
      if (genRef.current && !genRef.current.contains(e.target as Node)) setGenOpen(false);
    };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [genOpen]);

  useEffect(() => {
    if (!exportOpen) return;
    const handler = (e: MouseEvent) => {
      if (exportRef.current && !exportRef.current.contains(e.target as Node)) setExportOpen(false);
    };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [exportOpen]);

  const buildExportRows = useCallback(
    () => wbsExportRows(store.getFlat(projectId), estimateMode),
    [projectId, estimateMode],
  );

  const exportCSV = () => {
    setExportOpen(false);
    const csv = "﻿" + buildExportRows().map(r => r.map(c => `"${c.replace(/"/g, '""')}"`).join(";")).join("\n");
    download(new Blob([csv], { type: "text/csv;charset=utf-8;" }), "wbs.csv");
  };

  const exportExcel = () => {
    setExportOpen(false);
    const wb = XLSX.utils.book_new();
    XLSX.utils.book_append_sheet(wb, XLSX.utils.aoa_to_sheet(buildExportRows()), "WBS");
    XLSX.writeFile(wb, "wbs.xlsx");
  };

  const exportTxt = () => {
    setExportOpen(false);
    const txt = buildExportRows().map(r => r.join("\t")).join("\n");
    download(new Blob([txt], { type: "text/plain;charset=utf-8;" }), "wbs.txt");
  };

  const exportPdf = () => {
    setExportOpen(false);
    const rows = buildExportRows();
    const doc = new jsPDF({ orientation: "landscape", unit: "mm", format: "a4" });
    (doc as unknown as { autoTable: (o: unknown) => void }).autoTable({
      head: [rows[0]],
      body: rows.slice(1),
      styles: { fontSize: 6, cellPadding: 1 },
      columnStyles: { 6: { cellWidth: 40 }, 11: { cellWidth: 55 } },
      headStyles: { fillColor: [17, 24, 39] },
    });
    doc.save("wbs.pdf");
  };

  // Генерация задач — сначала окно выбора модели (трек ждёт выбора).
  const [pickTrack, setPickTrack] = useState<GenerateTrack | null>(null);
  // Точечная перегенерация: выбранные в дереве эпики, истории и задачи (задача = задачи её истории).
  const selection = useWBSSelection();
  const [scoped, setScoped] = useState(false);
  const selectedCount = selection?.selected.size ?? 0;
  const regenerateSelected = () => {
    if (!selection || selectedCount === 0) return;
    const track: GenerateTrack = estimateMode === "ai" ? "ai" : "full";
    const impact = scopeImpact(selection.selected, store.getFlat(projectId), track);
    // Единица перегенерации — история: выбранная задача заменяет все задачи своей истории.
    if (!window.confirm(`Будут заменены все задачи набора «${TRACK_LABEL[track]}» в ${impact.stories} ${plural(impact.stories, ["истории", "историях", "историях"])}: ${impact.tasks} ${plural(impact.tasks, ["задача", "задачи", "задач"])}. Ручные правки в них пропадут, остальные истории не тронем. Продолжить?`)) return;
    setScoped(true);
    setPickTrack(track);
  };

  // Перегенерация задач трека (ADR-029): задачи другого трека не меняются.
  const generateTasks = (track: GenerateTrack) => {
    setGenOpen(false);
    const existing = store.getFlat(projectId).tasks;
    const affected = track === "both" ? existing.length : existing.filter((t) => taskTrack(t) === track).length;
    if (affected > 0) {
      const what = track === "both" ? "Задачи обоих наборов" : `Задачи набора «${TRACK_LABEL[track]}»`;
      if (!window.confirm(`${what} (${affected}) будут заменены новыми — ручные правки этих задач пропадут. Продолжить?`)) return;
    }
    setPickTrack(track);
  };

  const runGenerateTasks = async (track: GenerateTrack, choice: ModelChoice, scope?: ReturnType<typeof scopeOf>) => {
    setGenerating(true);
    onMessage(null);
    try {
      const d = await wbsFlatApi.generateTasks(projectId, track, choice, scope);
      store.replace(projectId, d);
      if (scope) selection?.clear();
      const count = (tr: TaskTrack) => d.tasks.filter((t) => taskTrack(t) === tr).length;
      const parts = (track === "both" ? (["full", "ai"] as TaskTrack[]) : [track as TaskTrack])
        .filter((tr) => count(tr) > 0)
        .map((tr) => `${TRACK_LABEL[tr].toLowerCase()} — ${count(tr)} ${plural(count(tr), ["задача", "задачи", "задач"])}`);
      const hint = track !== "full" && estimateMode === "full" ? " Чтобы увидеть AI-задачи, переключите оценку на «AI»." : "";
      const warn = d.warnings?.length ? ` Не удалось: ${d.warnings.join("; ")}` : "";
      onMessage({ type: d.warnings?.length ? "error" : "success", text: `Сгенерировано: ${parts.join(", ")}.${hint}${warn}` });
    } catch (e) {
      onMessage({ type: "error", text: e instanceof Error ? e.message : String(e) });
    } finally {
      setGenerating(false);
    }
  };

  // Генерация WBS агентом Hermes (ADR-030, экспериментально) — только по кнопке.
  // Если генерация уже идёт (запущена раньше, вкладку переоткрыли) — подключаемся к ней.
  const [hermesRunning, setHermesRunning] = useState(false);
  useEffect(() => {
    if (!hermesAvailable || !projectId || projectId === "saving...") return;
    let alive = true;
    (async () => {
      let jobId: string | null = null;
      try { jobId = await wbsFlatApi.getActiveHermesJob(projectId); } catch { /* нет идущей генерации */ }
      if (!alive || !jobId) return;
      setHermesRunning(true);
      onMessage({ type: "info", text: "Hermes генерирует WBS…" });
      try {
        const d = await wbsFlatApi.followHermesJob(jobId, (m) => { if (alive) onMessage({ type: "info", text: `Hermes: ${m}` }); });
        if (!alive) return;
        store.replace(projectId, d);
        onMessage({ type: "success", text: `Hermes сгенерировал WBS: ${d.stories.length} ${plural(d.stories.length, ["история", "истории", "историй"])}.` });
      } catch (e) {
        if (alive) onMessage({ type: "error", text: `Hermes: ${e instanceof Error ? e.message : String(e)}` });
      } finally {
        if (alive) setHermesRunning(false);
      }
    })();
    return () => { alive = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- подключаемся один раз на проект
  }, [hermesAvailable, projectId]);

  const generateHermes = async () => {
    const existing = store.getFlat(projectId).tasks.length;
    if (existing > 0 && !window.confirm(`WBS проекта (${existing} задач) будет заменена новой, которую сгенерирует Hermes. Продолжить?`)) return;
    setHermesRunning(true);
    onMessage({ type: "info", text: "Hermes: задание поставлено в очередь…" });
    try {
      const d = await wbsFlatApi.generateWithHermes(projectId, (m) => onMessage({ type: "info", text: `Hermes: ${m}` }));
      store.replace(projectId, d);
      const full = d.tasks.filter((t) => taskTrack(t) === "full").length;
      const ai = d.tasks.filter((t) => taskTrack(t) === "ai").length;
      onMessage({ type: "success", text: `Hermes сгенерировал WBS: ${d.stories.length} ${plural(d.stories.length, ["история", "истории", "историй"])}, задач — полная разработка ${full}, AI-разработка ${ai}.` });
    } catch (e) {
      if ((e as { code?: string }).code === "hermes_runtime_required") {
        onMessage({ type: "info", text: "Hermes работает на вашей подписке: подключите Claude или ChatGPT в личном кабинете." });
        openAccount();
        return;
      }
      onMessage({ type: "error", text: `Hermes: ${e instanceof Error ? e.message : String(e)}` });
    } finally {
      setHermesRunning(false);
    }
  };

  const push = async () => {
    setPushing(true);
    onMessage(null);
    try {
      const r = await wbsFlatApi.pushWBSToEstimator(projectId, { estimatorProjectName: projectName, estimateMode });
      const modeText = estimateMode === "ai" ? "AI-оценка" : "полная оценка";
      if (r.status === "pushed") onMessage({ type: "success", text: `Отправлено в Долю, ${modeText} (ID: ${r.estimatorProjectId})` });
      else if (r.status === "partial") onMessage({ type: "error", text: `Частично: ${r.error} (ID: ${r.estimatorProjectId})` });
      else onMessage({ type: "error", text: `Ошибка Доли: ${r.error || "неизвестно"}` });
    } catch (e) {
      onMessage({ type: "error", text: e instanceof Error ? e.message : String(e) });
    } finally {
      setPushing(false);
    }
  };

  const openGitLab = () => {
    setGitlabName(slugify(projectName || "project") + "-architecture");
    setGitlabNamespace("");
    setGitlabError(null);
    setGitlabOpen(true);
  };

  const pushGitlab = async () => {
    setPushingGitlab(true);
    setGitlabError(null);
    onMessage(null);
    try {
      const r = await wbsFlatApi.exportToGitLab(projectId, {
        projectName: gitlabName.trim() || slugify(projectName || "project") + "-architecture",
        displayName: projectName || gitlabName.trim(),
        namespace: gitlabNamespace.trim() || undefined,
      });
      if (r.status === "pushed") {
        setGitlabOpen(false);
        onMessage({ type: "success", text: `Экспортировано в GitLab: ${r.gitlabProjectUrl}` });
      } else {
        setGitlabError(r.error || "неизвестная ошибка GitLab");
      }
    } catch (e) {
      setGitlabError(e instanceof Error ? e.message : String(e));
    } finally {
      setPushingGitlab(false);
    }
  };

  const menuItem = "w-full px-3 py-1.5 rounded-md text-left flex items-center gap-2 text-[var(--text-primary)] hover:bg-[var(--accent-bg)] hover:text-[var(--accent)] cursor-pointer";

  return (
    <div className="flex items-center gap-2 shrink-0">
      <div className="relative" ref={genRef}>
        <Button size="sm" variant="outline" onClick={() => setGenOpen(!genOpen)} disabled={generating || hermesRunning} aria-haspopup="menu" aria-expanded={genOpen}>
          <ListChecks className={`h-3.5 w-3.5 ${generating ? "animate-pulse" : ""}`} />
          {generating ? "Генерация..." : "Перегенерировать задачи"} <ChevronDown className="h-3 w-3 opacity-70" />
        </Button>
        {genOpen && (
          <div role="menu" className="absolute left-0 top-full mt-1 w-64 rounded-lg border border-panel bg-elevated shadow-card z-50 p-1 text-[13px]">
            <button role="menuitem" onClick={() => generateTasks("full")} className={menuItem}>
              <Hammer className="h-3.5 w-3.5 text-info" /> Полная разработка
            </button>
            <button role="menuitem" onClick={() => generateTasks("ai")} className={menuItem}>
              <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" /> AI-разработка
            </button>
            <button role="menuitem" onClick={() => generateTasks("both")} className={menuItem}>
              <ListChecks className="h-3.5 w-3.5 text-success" /> Оба набора
            </button>
            <p className="px-3 pt-1.5 pb-1 text-[11px] text-muted leading-snug border-t border-[var(--border-subtle)] mt-1">
              Наборы задач независимы: перегенерация одного не меняет другой.
            </p>
          </div>
        )}
      </div>
      <DSTasksAction projectId={projectId} />
      {hermesAvailable && (
        <Button size="sm" variant="outline" onClick={generateHermes} disabled={generating || hermesRunning}
          title="Экспериментально: WBS целиком (обе оценки) генерирует агент Hermes — заменит текущую WBS">
          <Sparkles className={`h-3.5 w-3.5 ${hermesRunning ? "animate-pulse" : ""}`} />
          {hermesRunning ? "Hermes работает…" : "Сгенерировать через Hermes"}
        </Button>
      )}
      <div className="relative" ref={exportRef}>
        <Button size="sm" variant="outline" onClick={() => setExportOpen(!exportOpen)}>
          <Download className="h-3.5 w-3.5" /> Экспорт <ChevronDown className="h-3 w-3 opacity-70" />
        </Button>
        {exportOpen && (
          <div className="absolute top-full right-0 mt-1 w-44 rounded-lg border border-panel bg-elevated shadow-card z-50 p-1 text-[13px]">
            <button onClick={exportCSV} className={menuItem}><FileSpreadsheet className="h-3.5 w-3.5 text-info" /> CSV</button>
            <button onClick={exportExcel} className={menuItem}><FileType className="h-3.5 w-3.5 text-success" /> Excel (.xlsx)</button>
            <button onClick={exportTxt} className={menuItem}><FileText className="h-3.5 w-3.5 text-warning" /> TXT</button>
            <button onClick={exportPdf} className={menuItem}><FileDown className="h-3.5 w-3.5 text-danger" /> PDF</button>
          </div>
        )}
      </div>
      {selectedCount > 0 && (
        <Button size="sm" variant="outline" onClick={regenerateSelected} disabled={generating}
          title="Пересоздать задачи только выбранных эпиков, историй и задач (задача = задачи её истории)">
          <Hammer className="h-3.5 w-3.5" /> Пересоздать выбранное ({selectedCount})
        </Button>
      )}
      <Button
        data-tour="wbs-export-dolya"
        size="sm"
        variant="outline"
        onClick={push}
        disabled={pushing}
        title={`Отправить в Долю: ${estimateMode === "ai" ? "AI-оценка" : "полная оценка"}, без задач без норматива`}
      >
        <Upload className={`h-3.5 w-3.5 ${pushing ? "animate-bounce" : ""}`} /> {pushing ? "..." : "В Долю"}
      </Button>
      <Button size="sm" variant="outline" onClick={openGitLab} data-tour="wbs-export-gitlab">
        <GitBranch className="h-3.5 w-3.5" /> В GitLab
      </Button>

      <Dialog open={gitlabOpen} onOpenChange={(o) => { if (!o && !pushingGitlab) setGitlabOpen(false); }}>
        <DialogContent className="max-w-[460px]">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <GitBranch className="h-4 w-4 text-[var(--accent)]" /> Экспорт архитектуры в GitLab
            </DialogTitle>
          </DialogHeader>
          <div className="space-y-3">
            <div className="space-y-1.5">
              <Label htmlFor="gitlab-name">Название проекта (путь)</Label>
              <Input id="gitlab-name" value={gitlabName} onChange={e => setGitlabName(e.target.value)} placeholder="project-architecture" className="font-mono" />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="gitlab-ns">Группа / namespace (необязательно)</Label>
              <Input id="gitlab-ns" value={gitlabNamespace} onChange={e => setGitlabNamespace(e.target.value)} placeholder="architects или пусто (личный неймспейс)" className="font-mono" />
            </div>
            <p className="text-[12.5px] text-muted leading-relaxed">
              Будет создан новый проект GitLab (internal) с папкой <span className="font-mono text-secondary">architecture/</span>: CI/CD, схемы C4 (puml + png),
              отчёт, нулевой ADR на основе расчёта WBS и PRD.
            </p>
            {gitlabError && (
              <div className="rounded-lg border border-[var(--danger-border)] bg-[var(--danger-bg)] px-3 py-2 text-[12.5px] text-[var(--danger)] break-all">{gitlabError}</div>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setGitlabOpen(false)} disabled={pushingGitlab}>Отмена</Button>
            <Button onClick={pushGitlab} disabled={pushingGitlab}>{pushingGitlab ? "Создание..." : "Создать и экспортировать"}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      {pickTrack && (
        <ModelPickerModal
          title="Генерация задач WBS"
          description={`Набор задач: ${pickTrack === "both" ? "оба набора" : TRACK_LABEL[pickTrack]}. Выберите модель для генерации.`}
          onClose={() => { setPickTrack(null); setScoped(false); }}
          onConfirm={(choice) => {
            const track = pickTrack;
            const scope = scoped && selection ? scopeOf(selection.selected) : undefined;
            setPickTrack(null);
            setScoped(false);
            void runGenerateTasks(track, choice, scope);
          }}
        />
      )}
    </div>
  );
}
