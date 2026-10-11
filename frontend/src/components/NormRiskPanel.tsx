import { useCallback, useEffect, useMemo, useState } from "react";
import { AlertTriangle, Check, ChevronDown, ChevronRight, ClipboardCheck, Link2, Loader2, RotateCcw, X } from "lucide-react";
import type { NormItem, WBSTask } from "../types";
import * as store from "./wbs/wbs-store";
import { ConfidenceBadge, RationaleDetails, hasRationaleDetails } from "./wbs/EstimateRationale";
import { NormLinkDialog } from "./NormLinkDialog";
import { hasAiTrack, isAiTask } from "../domain/wbs/tracks";
import { getWBSConfig } from "../services/wbsConfig";

/**
 * Раздел «Работы без норматива» вкладки «Риски» (ADR-027).
 *
 * Задачи WBS, для которых ИИ не нашёл норматив, приходят с normRisk = "pending":
 * они видны в WBS, но не входят в итоги. Здесь их подтверждают (normRisk =
 * "confirmed" — задача считается как обычная), отклоняют (задача удаляется
 * из WBS) или привязывают к нормативу из каталога (часы пересчитываются по
 * нормативу, риск снимается). Данные — общее клиентское хранилище WBS (wbs-store), поэтому
 * редактор WBS видит изменения сразу, а автосохранение пишет их на сервер.
 */

function isRealProject(projectId: string | null | undefined): projectId is string {
  return !!projectId && projectId !== "saving...";
}

type Flat = ReturnType<typeof store.getFlat>;

/** Подписка на плоскую WBS проекта в хранилище (без загрузки). */
function useFlat(projectId: string | null | undefined): { flat: Flat | null; save: ReturnType<typeof store.getSaveState> | null } {
  const [, setTick] = useState(0);
  useEffect(() => {
    if (!isRealProject(projectId)) return;
    return store.subscribe(projectId, () => setTick((n) => n + 1));
  }, [projectId]);
  if (!isRealProject(projectId)) return { flat: null, save: null };
  return { flat: store.getFlat(projectId), save: store.getSaveState(projectId) };
}

/** Число работ без норматива, ждущих решения (для бейджа на вкладке «Риски»). */
export function usePendingNormRiskCount(projectId: string | null | undefined): number {
  useEffect(() => {
    if (isRealProject(projectId)) store.load(projectId).catch(() => {});
  }, [projectId]);
  const { flat } = useFlat(projectId);
  return flat ? flat.tasks.filter((t) => t.normRisk === "pending").length : 0;
}

const hoursFmt = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 2 });
function fmtHours(h: number | undefined): string {
  return h === undefined || h === null ? "—" : `${hoursFmt.format(h)} ч`;
}

interface Group {
  key: string;
  phase: string;
  epic: string;
  story: string;
  tasks: WBSTask[];
}

/** Задачи с нужным normRisk, сгруппированные по пути фаза → эпик → история в порядке WBS. */
function groupTasks(flat: Flat, kind: "pending" | "confirmed"): Group[] {
  const stories = new Map(flat.stories.map((s) => [s.id, s]));
  const epics = new Map(flat.epics.map((e) => [e.id, e]));
  const phases = new Map(flat.phases.map((p) => [p.id, p]));
  const groups = new Map<string, Group & { order: number[] }>();
  for (const t of flat.tasks) {
    if (t.normRisk !== kind) continue;
    const s = stories.get(t.storyId);
    const e = s ? epics.get(s.epicId) : undefined;
    const p = e ? phases.get(e.phaseId) : undefined;
    let g = groups.get(t.storyId);
    if (!g) {
      g = {
        key: t.storyId,
        phase: p?.name ?? "—",
        epic: e?.name ?? "—",
        story: s?.name ?? "Без истории",
        tasks: [],
        order: [p?.orderIndex ?? 1e9, e?.orderIndex ?? 1e9, s?.orderIndex ?? 1e9],
      };
      groups.set(t.storyId, g);
    }
    g.tasks.push(t);
  }
  const list = [...groups.values()];
  list.sort((a, b) => a.order[0] - b.order[0] || a.order[1] - b.order[1] || a.order[2] - b.order[2]);
  for (const g of list) g.tasks.sort((a, b) => a.orderIndex - b.orderIndex);
  return list;
}

const btnBase =
  "inline-flex items-center gap-1 px-2.5 py-1.5 rounded-md border text-[11.25px] font-mono font-bold uppercase tracking-wider transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed focus-ring";
const btnConfirm = `${btnBase} bg-[var(--success-bg)] border-[var(--success-border)] text-success hover:bg-[color-mix(in_srgb,var(--success)_22%,transparent)]`;
const btnReject = `${btnBase} bg-[var(--danger-bg)] border-[var(--danger-border)] text-danger hover:bg-[color-mix(in_srgb,var(--danger)_22%,transparent)]`;
const btnNeutral = `${btnBase} bg-elevated border-subtle text-secondary hover:text-primary`;
const btnLink = `${btnBase} bg-[var(--accent-bg)] border-[color-mix(in_srgb,var(--accent)_45%,transparent)] text-[var(--accent)] hover:bg-[color-mix(in_srgb,var(--accent)_22%,transparent)]`;

interface NormRiskPanelProps {
  projectId: string;
  /** Каталог нормативов — для привязки работы к нормативу. */
  norms?: NormItem[];
}

export function NormRiskPanel({ projectId, norms = [] }: NormRiskPanelProps) {
  const real = isRealProject(projectId);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState<Set<string>>(new Set());
  const [actionError, setActionError] = useState<string | null>(null);
  const [showConfirmed, setShowConfirmed] = useState(false);
  // Режим просмотра (ADR-030): WBS генерирует Hermes, решения по рискам — в Доле.
  const [readOnly, setReadOnly] = useState(false);
  useEffect(() => {
    let alive = true;
    getWBSConfig().then((c) => { if (alive) setReadOnly(c.readOnly); });
    return () => { alive = false; };
  }, []);
  const [linking, setLinking] = useState<{ task: WBSTask; story: string } | null>(null);
  const { flat, save } = useFlat(projectId);

  useEffect(() => {
    if (!real) return;
    let alive = true;
    setLoaded(false);
    setLoadError(null);
    store.load(projectId, true)
      .then(() => { if (alive) setLoaded(true); })
      .catch((e) => { if (alive) setLoadError(e instanceof Error ? e.message : String(e)); });
    return () => { alive = false; };
  }, [projectId, real]);

  const pending = useMemo(() => (flat ? groupTasks(flat, "pending") : []), [flat]);
  const confirmed = useMemo(() => (flat ? groupTasks(flat, "confirmed") : []), [flat]);
  const pendingTasks = pending.flatMap((g) => g.tasks);
  const confirmedCount = confirmed.reduce((n, g) => n + g.tasks.length, 0);
  // У полной и AI-разработки свои задачи (ADR-029): полная — по задачам полного
  // набора, AI — по задачам AI-набора, а пока его нет — по AI-оценке полных.
  const aiTrack = !!flat && hasAiTrack(flat.tasks);
  const pendingFull = pendingTasks.filter((t) => !isAiTask(t)).reduce((n, t) => n + (t.estimatedHours ?? 0), 0);
  const pendingAi = aiTrack
    ? pendingTasks.filter(isAiTask).reduce((n, t) => n + (t.estimatedHours ?? 0), 0)
    : pendingTasks.reduce((n, t) => n + (t.aiHours ?? 0), 0);

  // Правки — одной мутацией хранилища на набор задач: параллельные updateNode /
  // deleteNode читают один и тот же снимок и теряют изменения друг друга.
  const run = useCallback(async (ids: string[], op: () => Promise<void>) => {
    setActionError(null);
    setBusy((prev) => new Set([...prev, ...ids]));
    try {
      await op();
    } catch (e) {
      setActionError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy((prev) => {
        const next = new Set(prev);
        for (const id of ids) next.delete(id);
        return next;
      });
    }
  }, []);

  const setRisk = (ids: string[], normRisk: "pending" | "confirmed") =>
    run(ids, () => store.updateNodes(projectId, "task", ids, { normRisk }));
  const remove = (ids: string[]) => run(ids, () => store.deleteNodes(projectId, "task", ids));
  const linkButton = (t: WBSTask, story: string) => (
    <button type="button" className={btnLink} disabled={busy.has(t.id)} onClick={() => setLinking({ task: t, story })} title="Подобрать норматив и пересчитать часы">
      <Link2 className="w-3 h-3" /> К нормативу
    </button>
  );

  const onReject = (t: WBSTask) => {
    if (!window.confirm(`Отклонить работу «${t.name}»? Задача будет удалена из WBS.`)) return;
    remove([t.id]);
  };
  const onConfirmAll = () => {
    if (!window.confirm(`Подтвердить все работы без норматива (${pendingTasks.length})? Они войдут в итоги WBS.`)) return;
    setRisk(pendingTasks.map((t) => t.id), "confirmed");
  };
  const onRejectAll = () => {
    if (!window.confirm(`Отклонить все работы без норматива (${pendingTasks.length})? Задачи будут удалены из WBS.`)) return;
    remove(pendingTasks.map((t) => t.id));
  };

  const anyBusy = busy.size > 0;
  const status = save?.status ?? "idle";
  const error = actionError ?? (status === "error" ? save?.error : null) ?? loadError;

  return (
    <section className="border-b border-panel" aria-label="Работы без норматива">
      <div className="min-h-9 bg-panel border-b border-panel flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-1.5">
        <span className="text-[12.5px] uppercase tracking-wider text-secondary font-mono font-bold flex items-center gap-2">
          <ClipboardCheck className="w-4 h-4 text-warning" /> Работы без норматива
        </span>
        <span className={`badge font-mono ${pendingTasks.length ? "badge-warning" : "badge-neutral"}`} data-testid="norm-risk-count">
          {pendingTasks.length} ждут решения
        </span>
        {pendingTasks.length > 0 && (
          <span className="text-[11.25px] font-mono text-muted">
            вне итогов: {fmtHours(pendingFull)} полная · {fmtHours(pendingAi)} AI
          </span>
        )}
        <span className="ml-auto flex items-center gap-2">
          <SaveStatus status={status} />
          {pendingTasks.length > 1 && !readOnly && (
            <>
              <button type="button" className={btnConfirm} onClick={onConfirmAll} disabled={anyBusy}>
                <Check className="w-3 h-3" /> Подтвердить все
              </button>
              <button type="button" className={btnReject} onClick={onRejectAll} disabled={anyBusy}>
                <X className="w-3 h-3" /> Отклонить все
              </button>
            </>
          )}
        </span>
      </div>

      <div className="p-4 space-y-3">
        {error && (
          <div role="alert" className="text-[12.5px] font-mono rounded-lg border px-3 py-2 bg-[var(--danger-bg)] border-[var(--danger-border)] text-danger">
            Ошибка: {error}
          </div>
        )}

        {!real ? (
          <div className="text-[12.5px] text-muted font-mono">Проект ещё не сохранён — работы без норматива появятся после сохранения.</div>
        ) : !loaded && !flat?.tasks.length && !loadError ? (
          <div className="flex items-center gap-2 text-[12.5px] text-muted font-mono py-4">
            <Loader2 className="w-3.5 h-3.5 animate-spin" /> Загрузка WBS…
          </div>
        ) : pendingTasks.length === 0 ? (
          <div className="flex items-center gap-3 py-4 px-3 rounded-lg border border-panel bg-panel text-[12.5px] font-mono text-muted">
            <Check className="w-5 h-5 text-success shrink-0" />
            <span>Все работы WBS опираются на нормативы или уже подтверждены — решений не требуется.</span>
          </div>
        ) : (
          <>
            <p className="text-[12.5px] text-muted font-mono leading-relaxed">
              Для этих работ в каталоге нормирования не нашлось подходящего норматива — часы оценены ИИ экспертно.
              Пока решения нет, задачи видны в WBS, но <span className="text-warning">не входят в итоги</span>.{" "}
              {readOnly ? <>Решения по ним принимаются в «Доле»: подтвердить работу, удалить её или привязать к нормативу.</> : <>
              <span className="text-success">Подтвердить</span> — задача остаётся в WBS и считается как обычная;{" "}
              <span className="text-danger">Отклонить</span> — задача удаляется из WBS;{" "}
              <span className="text-[var(--accent)]">К нормативу</span> — подобрать норматив из каталога: часы пересчитаются как норматив × коэффициент, риск снимется.
              </>}
            </p>
            {pending.map((g) => (
              <div key={g.key} className="space-y-2">
                <GroupPath group={g} />
                {g.tasks.map((t) => (
                  <TaskCard key={t.id} task={t} kind="pending" busy={busy.has(t.id)}>
                    {!readOnly && <>
                    {linkButton(t, g.story)}
                    <button type="button" className={btnConfirm} disabled={busy.has(t.id)} onClick={() => setRisk([t.id], "confirmed")}>
                      <Check className="w-3 h-3" /> Подтвердить
                    </button>
                    <button type="button" className={btnReject} disabled={busy.has(t.id)} onClick={() => onReject(t)}>
                      <X className="w-3 h-3" /> Отклонить
                    </button>
                    </>}
                  </TaskCard>
                ))}
              </div>
            ))}
          </>
        )}

        {confirmedCount > 0 && (
          <div className="pt-1">
            <button
              type="button"
              onClick={() => setShowConfirmed((v) => !v)}
              className="flex items-center gap-1.5 text-[11.25px] font-mono uppercase tracking-wider text-secondary hover:text-primary cursor-pointer focus-ring rounded"
              aria-expanded={showConfirmed}
            >
              {showConfirmed ? <ChevronDown className="w-3.5 h-3.5" /> : <ChevronRight className="w-3.5 h-3.5" />}
              Подтверждённые риски
              <span className="badge badge-success font-mono normal-case tracking-normal">{confirmedCount}</span>
            </button>
            {showConfirmed && (
              <div className="mt-2 space-y-2">
                {confirmed.map((g) => (
                  <div key={g.key} className="space-y-2">
                    <GroupPath group={g} />
                    {g.tasks.map((t) => (
                      <TaskCard key={t.id} task={t} kind="confirmed" busy={busy.has(t.id)}>
                        {!readOnly && <>
                        {linkButton(t, g.story)}
                        <button type="button" className={btnNeutral} disabled={busy.has(t.id)} onClick={() => setRisk([t.id], "pending")}>
                          <RotateCcw className="w-3 h-3" /> Вернуть в риски
                        </button>
                        </>}
                      </TaskCard>
                    ))}
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </div>

      <NormLinkDialog
        open={!!linking}
        task={linking?.task ?? null}
        storyName={linking?.story}
        norms={norms}
        onClose={() => setLinking(null)}
        onLink={async (patch) => {
          const id = linking!.task.id;
          let failed = false;
          await run([id], async () => {
            try {
              await store.updateNodes(projectId, "task", [id], patch);
            } catch (e) {
              failed = true;
              throw e;
            }
          });
          if (!failed) setLinking(null);
        }}
      />
    </section>
  );
}

function SaveStatus({ status }: { status: store.SaveStatus }) {
  if (status === "saving") {
    return (
      <span className="text-[11.25px] font-mono text-muted flex items-center gap-1">
        <Loader2 className="w-3 h-3 animate-spin" /> Сохранение…
      </span>
    );
  }
  if (status === "saved") return <span className="text-[11.25px] font-mono text-success">Сохранено</span>;
  if (status === "error") return <span className="text-[11.25px] font-mono text-danger">Ошибка сохранения</span>;
  return null;
}

function GroupPath({ group }: { group: Group }) {
  return (
    <div className="text-[11.25px] font-mono text-muted uppercase tracking-wider flex flex-wrap items-center gap-1" title={`${group.phase} › ${group.epic} › ${group.story}`}>
      <span>{group.phase}</span>
      <ChevronRight className="w-3 h-3 opacity-60" />
      <span>{group.epic}</span>
      <ChevronRight className="w-3 h-3 opacity-60" />
      <span className="text-secondary">{group.story}</span>
    </div>
  );
}

function TaskCard({ task, kind, busy, children }: { task: WBSTask; kind: "pending" | "confirmed"; busy: boolean; children: React.ReactNode }) {
  const role = store.resolveRole(task);
  // Для решения по риску важна полная картина: разбивка, факторы, границы работ.
  const [showDetails, setShowDetails] = useState(kind === "pending");
  const details = task.estimateDetails;
  return (
    <div
      data-testid={`norm-risk-${task.id}`}
      className={`rounded-lg border p-3 transition-opacity ${busy ? "opacity-60" : ""} ${
        kind === "pending"
          ? "border-[var(--warning-border)] bg-[color-mix(in_srgb,var(--warning)_5%,var(--bg-panel))]"
          : "border-panel bg-panel"
      }`}
    >
      <div className="flex flex-wrap items-start gap-3">
        <div className="flex-1 min-w-[260px]">
          <div className="flex flex-wrap items-center gap-2">
            {kind === "pending"
              ? <AlertTriangle className="w-3.5 h-3.5 text-warning shrink-0" />
              : <Check className="w-3.5 h-3.5 text-success shrink-0" />}
            <span className="text-[13px] font-semibold text-primary">{task.name}</span>
            <span className="badge badge-neutral font-mono">{role.labelRu || role.name}</span>
            {isAiTask(task) && <span className="badge badge-info font-mono" title="Задача набора AI-разработки">AI-разработка</span>}
            <span className="text-[11.25px] font-mono text-muted">{task.id}</span>
            <ConfidenceBadge confidence={details?.confidence} />
          </div>
          {task.estimateRationale && (
            <p className="mt-1.5 text-[12.5px] text-secondary leading-relaxed">
              <span className="text-[11.25px] font-mono uppercase tracking-wider text-muted mr-1.5">Обоснование</span>
              {task.estimateRationale}
            </p>
          )}
          {hasRationaleDetails(details) && (
            <div className="mt-2">
              <button
                type="button"
                onClick={() => setShowDetails((v) => !v)}
                aria-expanded={showDetails}
                className="text-[11.25px] font-mono uppercase tracking-wider text-muted hover:text-[var(--text-primary)] flex items-center gap-1 cursor-pointer"
              >
                {showDetails ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
                Разбивка и допущения
              </button>
              {showDetails && (
                <div className="mt-2 max-w-3xl rounded-md border border-[var(--border-subtle)] bg-[var(--bg-panel)] p-2.5">
                  <RationaleDetails details={details} totalHours={task.estimatedHours} compact />
                </div>
              )}
            </div>
          )}
        </div>
        <div className="flex items-center gap-4 shrink-0">
          {/* У задачи набора AI-разработки одна оценка — AI. */}
          {!isAiTask(task) && (
            <div className="text-right">
              <div className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Полная</div>
              <div className="text-[13px] font-mono font-semibold text-primary tabular-nums">{fmtHours(task.estimatedHours)}</div>
            </div>
          )}
          <div className="text-right">
            <div className="text-[10.5px] font-mono uppercase tracking-wider text-muted">AI</div>
            <div className="text-[13px] font-mono font-semibold text-[var(--accent)] tabular-nums">{fmtHours(task.aiHours)}</div>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">{children}</div>
        </div>
      </div>
    </div>
  );
}
