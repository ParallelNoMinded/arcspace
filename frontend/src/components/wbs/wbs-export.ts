import type { WBSFlatData } from "../../types";
import type { EstimateMode } from "@/domain/wbs/estimate";
import { TRACK_LABEL, taskTrack, tasksForMode } from "@/domain/wbs/tracks";
import { resolveRole } from "./wbs-store";

// Строки выгрузки WBS (CSV/Excel/TXT/PDF редактора и пакеты документов).
export function wbsExportRows(data: WBSFlatData, estimateMode: EstimateMode): string[][] {
  // Выгружается набор задач выбранной оценки (полная или AI-разработка).
  const tasks = tasksForMode(data.tasks, estimateMode);
  // Hours — полная разработка, AI Hours — через вайбкодинг (ADR-027); задачи без
  // норматива выгружаются с пометкой: в итоги они не входят до подтверждения риска.
  const rows: string[][] = [[
    "Phase", "Epic", "Story", "Ref Code", "Task Name", "Роль", "Description",
    "Hours", "AI Hours", "Norm", "Norm Scale", "Estimate Rationale",
    "Estimate Breakdown", "Estimate Drivers", "Estimate Assumptions", "AI Rationale", "Estimate Confidence", "Norm Risk", "Набор задач",
  ]];
  const order = <T extends { orderIndex: number }>(a: T, b: T) => a.orderIndex - b.orderIndex;
  for (const phase of [...data.phases].sort(order)) {
    for (const epic of data.epics.filter(e => e.phaseId === phase.id).sort(order)) {
      for (const story of data.stories.filter(s => s.epicId === epic.id).sort(order)) {
        for (const t of tasks.filter(t => t.storyId === story.id).sort(order)) {
          rows.push([
            phase.name || "",
            epic.name || "",
            story.name || "",
            t.id,
            t.name || "",
            resolveRole(t).name,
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
            TRACK_LABEL[taskTrack(t)],
          ]);
        }
      }
    }
  }
  return rows;
}
