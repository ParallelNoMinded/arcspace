import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronDown, Download, FileDown, FileSpreadsheet, FileText, FileType, GitBranch, ListChecks, Upload } from "lucide-react";
import * as XLSX from "xlsx";
import jsPDF from "jspdf";
import "jspdf-autotable";
import * as wbsFlatApi from "../../services/wbsFlatApi";
import * as store from "./wbs-store";
import { Button } from "./ui/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "./ui/dialog";
import { Input } from "./ui/input";
import { Label } from "./ui/label";
import type { EstimateMode } from "@/domain/wbs/estimate";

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
  onMessage: (msg: { type: "error" | "success"; text: string } | null) => void;
}

export function WBSArcspaceActions({ projectId, projectName, estimateMode = "full", onMessage }: Props) {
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
    // Hours — полная разработка, AI Hours — через вайбкодинг (ADR-027); задачи без
    // норматива выгружаются с пометкой: в итоги они не входят до подтверждения риска.
    const rows: string[][] = [[
      "Phase", "Epic", "Story", "Ref Code", "Task Name", "Роль", "Description",
      "Hours", "AI Hours", "Norm", "Norm Scale", "Estimate Rationale",
      "Estimate Breakdown", "Estimate Drivers", "Estimate Assumptions", "AI Rationale", "Estimate Confidence", "Norm Risk",
    ]];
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
              typeof t.aiHours === "number" ? String(t.aiHours) : "",
              t.normId ? `NORM ${t.normId}${t.normTitle ? ` ${t.normTitle}` : ""}` : "",
              typeof t.normScale === "number" ? String(t.normScale) : "",
              t.estimateRationale || "",
              (t.estimateDetails?.breakdown ?? []).map((it) => `${it.work} — ${it.hours} ч`).join("; "),
              (t.estimateDetails?.drivers ?? []).join("; "),
              t.estimateDetails?.assumptions || "",
              t.estimateDetails?.aiRationale || "",
              t.estimateDetails?.confidence || "",
              t.normRisk === "pending"
                ? "Нет норматива — ждёт решения, не в итогах"
                : t.normRisk === "confirmed" ? "Нет норматива — риск подтверждён" : "",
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
      columnStyles: { 6: { cellWidth: 40 }, 11: { cellWidth: 55 } },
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
      <Button size="sm" variant="outline" onClick={generateTasks} disabled={generating}>
        <ListChecks className={`h-3.5 w-3.5 ${generating ? "animate-pulse" : ""}`} />
        {generating ? "Генерация..." : "Перегенерировать задачи"}
      </Button>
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
      <Button
        size="sm"
        variant="outline"
        onClick={push}
        disabled={pushing}
        title={`Отправить в Долю: ${estimateMode === "ai" ? "AI-оценка" : "полная оценка"}, без задач без норматива`}
      >
        <Upload className={`h-3.5 w-3.5 ${pushing ? "animate-bounce" : ""}`} /> {pushing ? "..." : "В Долю"}
      </Button>
      <Button size="sm" variant="outline" onClick={openGitLab}>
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
    </div>
  );
}
