// Окно предложенной ревизии модели: база зафиксирована, поэтому перегенерация
// не меняет модель сразу — архитектор принимает изменения поштучно.
// Изменения элементов базы по умолчанию не отмечены.

import { useEffect, useMemo, useState } from "react";
import { Loader2, X } from "lucide-react";
import { proposalApi, type ModelChange, type ModelProposal } from "./api";

const KIND_LABEL: Record<string, string> = {
  container: "Контейнеры", table: "Таблицы", relation: "Связи", operation: "Операции API", actor: "Акторы",
  external: "Внешние системы", component: "Компоненты C3", scenario: "Сценарии", c3: "C3",
};
const OP_LABEL: Record<ModelChange["op"], string> = { added: "добавлено", removed: "убрано", changed: "изменено" };
const OP_BADGE: Record<ModelChange["op"], string> = { added: "badge badge-success", removed: "badge badge-danger", changed: "badge badge-warning" };

export function ProposalModal({ projectId, onClose, onApplied }: {
  projectId: string;
  onClose: () => void;
  onApplied: (applied: number) => void;
}) {
  const [proposal, setProposal] = useState<ModelProposal | null>(null);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    proposalApi.get(projectId).then((p) => {
      setProposal(p);
      setPicked(new Set(p.changes.filter((c) => !c.baseline).map((c) => c.id)));
    }).catch((e) => setError(e instanceof Error ? e.message : String(e)));
  }, [projectId]);

  const groups = useMemo(() => {
    const out = new Map<string, ModelChange[]>();
    for (const c of proposal?.changes ?? []) out.set(c.kind, [...(out.get(c.kind) ?? []), c]);
    return [...out.entries()];
  }, [proposal]);

  const toggle = (id: string) => setPicked((s) => {
    const n = new Set(s);
    if (n.has(id)) n.delete(id); else n.add(id);
    return n;
  });

  const act = async (fn: () => Promise<unknown>, after: () => void) => {
    setBusy(true); setError("");
    try {
      await fn();
      after();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" role="dialog" aria-modal="true" aria-label="Предложенные изменения модели">
      <div className="w-full max-w-2xl max-h-[85vh] flex flex-col rounded-lg border border-panel bg-panel">
        <div className="flex items-start justify-between gap-3 px-5 py-4 border-b border-[var(--border-subtle)]">
          <div>
            <h2 className="text-[16px] font-semibold text-heading">Изменения модели архитектуры</h2>
            <p className="text-[12.5px] text-secondary">
              База зафиксирована: перегенерация предлагает изменения, а не применяет их. {proposal?.summary}
            </p>
            {proposal?.feedback && <p className="text-[12px] text-muted mt-1">Фидбек: {proposal.feedback}</p>}
          </div>
          <button type="button" aria-label="Закрыть" onClick={onClose} className="text-secondary hover:text-primary cursor-pointer"><X className="w-4 h-4" /></button>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-3 space-y-4">
          {!proposal && !error && <p className="flex items-center gap-2 text-[12.5px] text-secondary"><Loader2 className="w-4 h-4 animate-spin" />Загрузка…</p>}
          {groups.map(([kind, changes]) => (
            <section key={kind}>
              <h3 className="text-[12px] uppercase tracking-wider text-muted mb-1">{KIND_LABEL[kind] ?? kind}</h3>
              <ul className="space-y-1">
                {changes.map((c) => (
                  <li key={c.id}>
                    <label className="flex items-start gap-2 text-[12.5px] cursor-pointer">
                      <input type="checkbox" className="mt-0.5" checked={picked.has(c.id)} onChange={() => toggle(c.id)} aria-label={`${OP_LABEL[c.op]}: ${c.label}`} />
                      <span className={OP_BADGE[c.op]}>{OP_LABEL[c.op]}</span>
                      <span className="text-primary">{c.label}</span>
                      {c.op === "changed" && c.before !== c.after && <span className="text-muted">— было «{c.before}»</span>}
                      {c.baseline && <span className="badge badge-info">в базе</span>}
                    </label>
                  </li>
                ))}
              </ul>
            </section>
          ))}
          {error && <p className="text-[12.5px] text-danger">{error}</p>}
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2 px-5 py-3 border-t border-[var(--border-subtle)]">
          <span className="mr-auto text-[12px] text-muted">Выбрано {picked.size} из {proposal?.changes.length ?? 0}</span>
          <button type="button" disabled={busy || !proposal} onClick={() => act(() => proposalApi.reject(projectId), onClose)}
            className="h-8 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-secondary hover:text-primary cursor-pointer disabled:opacity-50">Отклонить всё</button>
          <button type="button" disabled={busy || !proposal || picked.size === 0}
            onClick={() => act(async () => onApplied((await proposalApi.accept(projectId, [...picked])).applied), onClose)}
            className="inline-flex items-center gap-1 h-8 px-3 rounded-md bg-[var(--accent)] text-[var(--accent-contrast)] text-[12.5px] cursor-pointer disabled:opacity-50">
            {busy && <Loader2 className="w-3.5 h-3.5 animate-spin" />}Принять выбранные
          </button>
        </div>
      </div>
    </div>
  );
}
