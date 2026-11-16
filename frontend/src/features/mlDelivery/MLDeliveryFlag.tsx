// Флаг «ML Delivery Pipeline не проверен DS» для проекта с DS-частью. Ничего не блокирует: это только подсказка
// рядом с «В Долю». Ошибки загрузки молча скрывают флаг.

import { useEffect, useState } from "react";
import { AlertTriangle } from "lucide-react";
import { mlDeliveryApi, type MLDeliveryState } from "./api";

export const mlFlagText = (badge: string | undefined) =>
  badge === "stale" ? "ML Delivery Pipeline: PRD изменился, нужна повторная проверка DS"
    : badge === "estimate" ? "Оценка DS-части не проверена"
    : badge === "unchecked" ? "ML Delivery Pipeline не проверен DS" : "";

/** Значок состояния DS-части: тот же порядок проверок, что у сводки проекта на сервере. */
export function mlBadge(state: MLDeliveryState): "stale" | "estimate" | "approved" | "unchecked" {
  if (state.stale) return "stale";
  if (state.docsStatus !== "approved") return "unchecked";
  return state.dsTasks?.appliedAt && !state.estimateReview ? "estimate" : "approved";
}

export function MLDeliveryFlag({ projectId }: { projectId: string }) {
  const [text, setText] = useState("");
  useEffect(() => {
    let alive = true;
    mlDeliveryApi.get(projectId).then(({ state }) => {
      if (!alive || !state.hasDS) return;
      setText(mlFlagText(mlBadge(state)));
    }).catch(() => undefined);
    return () => { alive = false; };
  }, [projectId]);
  if (!text) return null;
  return (
    <span className="inline-flex items-center gap-1 rounded bg-amber-950/40 px-1.5 py-0.5 text-[11px] text-amber-300" title="Перенос в Долю не блокируется">
      <AlertTriangle className="w-3 h-3" />{text}
    </span>
  );
}
