import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronDown, Download, FileDown, FileSpreadsheet, FileText, FileType, GitBranch, ListChecks, Upload, X } from "lucide-react";
import * as XLSX from "xlsx";
import jsPDF from "jspdf";
import "jspdf-autotable";
import * as wbsFlatApi from "../../services/wbsFlatApi";
import * as store from "./wbs-store";
import { Button } from "./ui/button";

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
  onMessage: (msg: { type: "error" | "success"; text: string } | null) => void;
}

export function WBSArcspaceActions({ projectId, projectName, onMessage }: Props) {
  const [generating, setGenerating] = useState(false);
  const [pushing, setPushing] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [gitlabOpen, setGitlabOpen] = useState(false);
  const [gitlabName, setGitlabName] = useState("");
  const [gitlabNamespace, setGitlabNamespace] = useState("");
  const [pushingGitlab, setPushingGitlab] = useState(false);
  const [gitlabError, setGitlabError] = useState<string | null>(null);
  const exportRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!exportOpen) return;
    const handler = (e: MouseEvent) => {
      if (exportRef.current && !exportRef.current.contains(e.target as Node)) setExportOpen(false);
    };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [exportOpen]);

  const buildExportRows = useCallback(() => {
    const data = store.getFlat(projectId);
    const rows: string[][] = [["Phase", "Epic", "Story", "Ref Code", "Task Name", "Роль", "Description", "Hours", "Vibecoding Hours", "Norm"]];
    const order = <T extends { orderIndex: number }>(a: T, b: T) => a.orderIndex - b.orderIndex;
    for (const phase of [...data.phases].sort(order)) {
      for (const epic of data.epics.filter(e => e.phaseId === phase.id).sort(order)) {
        for (const story of data.stories.filter(s => s.epicId === epic.id).sort(order)) {
          for (const t of data.tasks.filter(t => t.storyId === story.id).sort(order)) {
            rows.push([
              phase.name || "",
              epic.name || "",
              story.name || "",
              t.id,
              t.name || "",
              store.resolveRole(t).name,
              t.description || story.description || "",
              String(t.estimatedHours ?? 0),
              String(Math.round((t.estimatedHours ?? 0) * 0.4)),
              t.normId ? `NORM ${t.normId}` : "",
            ]);
          }
        }
      }
    }
    return rows;
  }, [projectId]);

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
      headStyles: { fillColor: [17, 24, 39] },
    });
    doc.save("wbs.pdf");
  };

  const generateTasks = async () => {
    setGenerating(true);
    onMessage(null);
    try {
      const d = await wbsFlatApi.generateTasks(projectId);
      store.replace(projectId, d);
      onMessage({ type: "success", text: `Сгенерировано ${d.tasks.length} задач` });
    } catch (e) {
      onMessage({ type: "error", text: e instanceof Error ? e.message : String(e) });
    } finally {
      setGenerating(false);
    }
  };

  const push = async () => {
    setPushing(true);
    onMessage(null);
    try {
      const r = await wbsFlatApi.pushWBSToEstimator(projectId, { estimatorProjectName: projectName });
      if (r.status === "pushed") onMessage({ type: "success", text: `Отправлено в Долю (ID: ${r.estimatorProjectId})` });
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

  return (
    <div className="flex items-center gap-2">
      <Button size="sm" variant="outline" onClick={generateTasks} disabled={generating}>
        <ListChecks className={`h-3.5 w-3.5 mr-1 ${generating ? "animate-pulse" : ""}`} />
        {generating ? "Генерация..." : "Перегенерировать задачи"}
      </Button>
      <div className="relative" ref={exportRef}>
        <Button size="sm" variant="outline" onClick={() => setExportOpen(!exportOpen)}>
          <Download className="h-3.5 w-3.5 mr-1" /> Экспорт <ChevronDown className="h-3 w-3 ml-1" />
        </Button>
        {exportOpen && (
          <div className="absolute top-full right-0 mt-1 w-44 bg-white border rounded-md shadow-md z-50 py-1 text-sm text-gray-700">
            <button onClick={exportCSV} className="w-full px-3 py-1.5 hover:bg-gray-50 text-left flex items-center gap-2"><FileSpreadsheet className="h-3.5 w-3.5 text-blue-600" /> CSV</button>
            <button onClick={exportExcel} className="w-full px-3 py-1.5 hover:bg-gray-50 text-left flex items-center gap-2"><FileType className="h-3.5 w-3.5 text-emerald-700" /> Excel (.xlsx)</button>
            <button onClick={exportTxt} className="w-full px-3 py-1.5 hover:bg-gray-50 text-left flex items-center gap-2"><FileText className="h-3.5 w-3.5 text-amber-700" /> TXT</button>
            <button onClick={exportPdf} className="w-full px-3 py-1.5 hover:bg-gray-50 text-left flex items-center gap-2"><FileDown className="h-3.5 w-3.5 text-red-600" /> PDF</button>
          </div>
        )}
      </div>
      <Button size="sm" variant="outline" onClick={push} disabled={pushing}>
        <Upload className={`h-3.5 w-3.5 mr-1 ${pushing ? "animate-bounce" : ""}`} /> {pushing ? "..." : "В Долю"}
      </Button>
      <Button size="sm" variant="outline" onClick={openGitLab}>
        <GitBranch className="h-3.5 w-3.5 mr-1" /> В GitLab
      </Button>

      {gitlabOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4">
          <div className="bg-white border rounded-lg shadow-lg w-[460px] p-6 text-gray-900">
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-lg font-semibold flex items-center gap-2">
                <GitBranch className="h-4 w-4" /> Экспорт архитектуры в GitLab
              </h3>
              <button onClick={() => setGitlabOpen(false)} className="opacity-70 hover:opacity-100"><X className="h-4 w-4" /></button>
            </div>
            <label className="block text-sm font-medium mb-1.5">Название проекта (путь)</label>
            <input value={gitlabName} onChange={e => setGitlabName(e.target.value)} placeholder="project-architecture"
              className="flex h-9 w-full rounded-md border border-slate-200 bg-transparent px-3 py-1 text-sm shadow-sm outline-none focus:ring-1 focus:ring-slate-950" />
            <label className="block text-sm font-medium mb-1.5 mt-3">Группа / namespace (необязательно)</label>
            <input value={gitlabNamespace} onChange={e => setGitlabNamespace(e.target.value)} placeholder="architects или пусто (личный неймспейс)"
              className="flex h-9 w-full rounded-md border border-slate-200 bg-transparent px-3 py-1 text-sm shadow-sm outline-none focus:ring-1 focus:ring-slate-950" />
            <p className="text-xs text-gray-500 mt-3 leading-relaxed">
              Будет создан новый проект GitLab (internal) с папкой architecture/: CI/CD, схемы C4 (puml + png),
              отчёт, нулевой ADR на основе расчёта WBS и PRD.
            </p>
            {gitlabError && (
              <div className="mt-3 rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-800 break-all">{gitlabError}</div>
            )}
            <div className="flex justify-end gap-2 mt-4">
              <Button variant="outline" onClick={() => setGitlabOpen(false)} disabled={pushingGitlab}>Отмена</Button>
              <Button onClick={pushGitlab} disabled={pushingGitlab}>{pushingGitlab ? "Создание..." : "Создать и экспортировать"}</Button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
