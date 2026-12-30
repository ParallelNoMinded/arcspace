// Панель LLD: детализация контейнера из модели архитектуры (F4).
// Показывает контроллеры (операции API), сервисы, репозитории, события и
// зависимости. Всё считается на сервере из модели, без LLM.

import { useCallback, useEffect, useState } from "react";
import { Loader2, X } from "lucide-react";

interface LldController {
  id: string;
  method: string;
  path: string;
  summary?: string;
  service?: string;
  tables?: string[];
}

interface LldService {
  id: string;
  name: string;
  controllers?: string[];
  repositories?: string[];
}

interface LldRepository {
  id: string;
  table: string;
  name: string;
  fields: number;
}

interface LldEvent {
  id: string;
  name: string;
  kind: string;
}

interface LldDependency {
  id: string;
  name: string;
  kind: string;
  label?: string;
}

interface Lld {
  containerId: string;
  containerName: string;
  tech?: string;
  kind?: string;
  controllers?: LldController[];
  services?: LldService[];
  repositories?: LldRepository[];
  events?: LldEvent[];
  dependencies?: LldDependency[];
  altText?: string;
}

export function LldPanel({ projectId, containerId, onClose }: {
  projectId: string;
  containerId: string;
  onClose: () => void;
}) {
  const [lld, setLld] = useState<Lld | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    if (!projectId || !containerId) return;
    setLoading(true);
    setError(null);
    try {
      const res = await fetch(`/api/projects/${projectId}/lld/${containerId}`);
      if (!res.ok) {
        setError(res.status === 404 ? "Контейнер не найден в модели" : `Ошибка ${res.status}`);
        setLld(null);
        return;
      }
      setLld(await res.json());
    } catch {
      setError("Не удалось загрузить детализацию");
      setLld(null);
    } finally {
      setLoading(false);
    }
  }, [projectId, containerId]);

  useEffect(() => { void load(); }, [load]);

  return (
    <div className="border border-panel rounded-lg bg-panel/60 p-3 text-[12.5px] font-mono">
      <div className="flex items-center justify-between mb-2">
        <span className="text-cyan-400 font-bold">
          LLD: {lld?.containerName || containerId}
          {lld?.tech ? ` — ${lld.tech}` : ""}
        </span>
        <button type="button" onClick={onClose} aria-label="Закрыть LLD" className="text-muted hover:text-primary">
          <X className="w-3.5 h-3.5" />
        </button>
      </div>

      {loading && (
        <div className="flex items-center gap-2 text-secondary">
          <Loader2 className="w-3 h-3 animate-spin" /> Загрузка…
        </div>
      )}
      {error && <p className="text-red-400">{error}</p>}

      {lld && !loading && (
        <div className="space-y-3">
          {lld.altText && <p className="text-secondary">{lld.altText}</p>}

          {(lld.controllers?.length ?? 0) > 0 && (
            <section>
              <h4 className="text-secondary mb-1">Контроллеры ({lld.controllers!.length})</h4>
              <ul className="space-y-0.5">
                {lld.controllers!.map((c) => (
                  <li key={c.id} className="text-primary">
                    <span className="text-cyan-300">{c.method}</span> {c.path}
                    {c.summary ? <span className="text-muted"> — {c.summary}</span> : null}
                  </li>
                ))}
              </ul>
            </section>
          )}

          {(lld.services?.length ?? 0) > 0 && (
            <section>
              <h4 className="text-secondary mb-1">Сервисы ({lld.services!.length})</h4>
              <ul className="space-y-0.5">
                {lld.services!.map((s) => (
                  <li key={s.id} className="text-primary">
                    {s.name}
                    {s.repositories?.length ? <span className="text-muted"> → {s.repositories.join(", ")}</span> : null}
                  </li>
                ))}
              </ul>
            </section>
          )}

          {(lld.repositories?.length ?? 0) > 0 && (
            <section>
              <h4 className="text-secondary mb-1">Репозитории ({lld.repositories!.length})</h4>
              <ul className="space-y-0.5">
                {lld.repositories!.map((r) => (
                  <li key={r.id} className="text-primary">
                    {r.name} <span className="text-muted">({r.fields} полей)</span>
                  </li>
                ))}
              </ul>
            </section>
          )}

          {(lld.events?.length ?? 0) > 0 && (
            <section>
              <h4 className="text-secondary mb-1">События ({lld.events!.length})</h4>
              <ul className="space-y-0.5">
                {lld.events!.map((e) => (
                  <li key={e.id} className="text-primary">{e.name} <span className="text-muted">({e.kind})</span></li>
                ))}
              </ul>
            </section>
          )}

          {(lld.dependencies?.length ?? 0) > 0 && (
            <section>
              <h4 className="text-secondary mb-1">Зависимости ({lld.dependencies!.length})</h4>
              <ul className="space-y-0.5">
                {lld.dependencies!.map((d) => (
                  <li key={d.id} className="text-primary">
                    {d.name} <span className="text-muted">({d.kind})</span>
                    {d.label ? <span className="text-muted"> — {d.label}</span> : null}
                  </li>
                ))}
              </ul>
            </section>
          )}

          {!lld.controllers?.length && !lld.services?.length && !lld.repositories?.length && (
            <p className="text-muted">Слои пусты: у контейнера нет операций API и связанных таблиц.</p>
          )}
        </div>
      )}
    </div>
  );
}
