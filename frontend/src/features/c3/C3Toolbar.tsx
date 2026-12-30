// Панель C3: какой сервис раскрыть и пересборка его компонентов. Сервисы —
// из модели архитектуры проекта (C3 рисуется только из неё).

import { useEffect, useState } from "react";
import { Loader2, RefreshCw, Layers } from "lucide-react";
import { getProject } from "../../services/api";
import { LldPanel } from "./LldPanel";

interface Service { id: string; name: string; kind: string }

interface StoredModel {
  containers?: Service[];
  components?: { containerId: string }[];
  c3Container?: string;
}

export function C3Toolbar({ projectId, version, onGenerate }: {
  projectId: string;
  /** Меняется после генерации — список перечитывается. */
  version?: unknown;
  onGenerate: (opts: { container?: string; rebuildComponents?: boolean }) => Promise<void> | void;
}) {
  const [services, setServices] = useState<Service[]>([]);
  const [current, setCurrent] = useState("");
  const [withComponents, setWithComponents] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [lldOpen, setLldOpen] = useState(false);

  useEffect(() => {
    let alive = true;
    getProject(projectId).then((p) => {
      if (!alive) return;
      const m = (p?.result as { archModel?: StoredModel } | undefined)?.archModel;
      const svc = (m?.containers ?? []).filter((c) => c.kind === "service" || c.kind === "ui");
      setServices(svc);
      setWithComponents(new Set((m?.components ?? []).map((c) => c.containerId)));
      setCurrent(m?.c3Container || "");
    }).catch(() => undefined);
    return () => { alive = false; };
  }, [projectId, version]);

  if (services.length === 0) return null;
  const run = async (opts: { container?: string; rebuildComponents?: boolean }) => {
    setBusy(true);
    try { await onGenerate(opts); } finally { setBusy(false); }
  };
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2 text-[12.5px] font-mono">
        <label className="inline-flex items-center gap-1.5 text-secondary">
          Сервис C3:
          <select aria-label="Сервис для C3" value={current} disabled={busy}
            onChange={(e) => { setCurrent(e.target.value); void run({ container: e.target.value }); }}
            className="h-7 px-2 rounded border border-[var(--border-color)] bg-transparent text-primary">
            {!current && <option value="">по связям (авто)</option>}
            {services.map((s) => (
              <option key={s.id} value={s.id}>{s.name}{withComponents.has(s.id) ? "" : " · компонентов нет"}</option>
            ))}
          </select>
        </label>
        <button type="button" disabled={busy} onClick={() => run({ container: current || undefined, rebuildComponents: true })}
          title="Собрать компоненты выбранного сервиса заново: по его операциям API и историям"
          className="inline-flex items-center gap-1 h-7 px-2 rounded border border-[var(--border-color)] text-secondary hover:text-primary cursor-pointer disabled:opacity-50">
          {busy ? <Loader2 className="w-3 h-3 animate-spin" /> : <RefreshCw className="w-3 h-3" />}Перестроить компоненты
        </button>
        <button type="button" onClick={() => setLldOpen((v) => !v)}
          title="Детализация контейнера: контроллеры, сервисы, репозитории, события"
          className="inline-flex items-center gap-1 h-7 px-2 rounded border border-[var(--border-color)] text-secondary hover:text-primary cursor-pointer">
          <Layers className="w-3 h-3" />LLD
        </button>
      </div>
      {lldOpen && current && (
        <LldPanel projectId={projectId} containerId={current} onClose={() => setLldOpen(false)} />
      )}
    </div>
  );
}
