import { useCallback, useEffect, useMemo, useState } from "react";
import { ArrowLeft, CheckCircle2, Cpu, Loader2, PlayCircle, RotateCcw, Save, TriangleAlert } from "lucide-react";
import {
  getModelRouting,
  keyId,
  keyLabel,
  listKeyModels,
  resetModelRoute,
  setModelRoute,
  testModelRoute,
  type RouteTestResult,
  type RoutingGroup,
  type RoutingKey,
  type RoutingOverview,
} from "../services/modelRoutingApi";

// Администрирование → «Модели для задач» (ADR-036): группе задач назначаются
// ключ и модель из доступных этому ключу. Без назначения — «По умолчанию»
// (провайдер запроса или по умолчанию, как раньше).

interface Props {
  /** Нет — встроенный режим (блок в «Подборе модели»): без шапки с «Назад». */
  onBack?: () => void;
}

export function AdminModelRoutingPage({ onBack }: Props) {
  const [data, setData] = useState<RoutingOverview | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      setData(await getModelRouting());
      setError(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, []);
  useEffect(() => { load(); }, [load]);

  return (
    <div className="h-full flex flex-col bg-page" data-testid="admin-model-routing">
      {onBack && (
      <div className="h-12 border-b border-panel bg-panel/60 backdrop-blur-md flex items-center px-4 shrink-0 gap-3">
        <button onClick={onBack} className="flex items-center gap-1.5 px-2 py-1 text-[12.5px] font-mono text-muted hover:text-cyan-400 transition-colors cursor-pointer">
          <ArrowLeft className="w-3 h-3" /> Назад
        </button>
        <span className="text-[13.75px] font-mono text-primary font-semibold flex items-center gap-2">
          <Cpu className="w-3.5 h-3.5 text-cyan-400" /> Модели для задач
        </span>
      </div>
      )}
      <div className="flex-1 overflow-y-auto">
        <div className="max-w-4xl mx-auto px-4 sm:px-6 py-5 space-y-4">
          <p className="text-[12.5px] text-secondary leading-relaxed">
            Для каждого типа задач выберите ключ и модель. Список моделей подтягивается у провайдера выбранного ключа,
            модель можно вписать вручную. «По умолчанию» — как раньше: провайдер, выбранный при запуске, или провайдер по умолчанию.
            Назначение действует сразу, для всех пользователей, и важнее их личных ключей.
          </p>
          {error && <p role="alert" className="text-[12.5px] text-danger">{error}</p>}
          {!data ? (
            !error && <p className="flex items-center gap-2 text-[12.5px] text-muted"><Loader2 className="w-4 h-4 animate-spin" /> Загружаю…</p>
          ) : (
            data.groups.map((g) => <GroupCard key={g.id} group={g} keys={data.keys} onSaved={setData} />)
          )}
        </div>
      </div>
    </div>
  );
}

function GroupCard({ group, keys, onSaved }: { group: RoutingGroup; keys: RoutingKey[]; onSaved: (d: RoutingOverview) => void }) {
  const route = group.route;
  const [editing, setEditing] = useState(false);
  const [selKey, setSelKey] = useState(route ? keyId(route) : "");
  const [model, setModel] = useState(route?.model ?? "");
  const [models, setModels] = useState<string[]>([]);
  const [modelsNote, setModelsNote] = useState<string | null>(null);
  const [loadingModels, setLoadingModels] = useState(false);
  const [busy, setBusy] = useState(false);
  const [test, setTest] = useState<RouteTestResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const key = useMemo(() => keys.find((k) => keyId(k) === selKey), [keys, selKey]);
  const routeKey = useMemo(() => (route ? keys.find((k) => keyId(k) === keyId(route)) : undefined), [keys, route]);

  // Модели выбранного ключа — у его провайдера.
  useEffect(() => {
    if (!editing || !key || !key.available) { setModels([]); setModelsNote(null); return; }
    let alive = true;
    setLoadingModels(true);
    listKeyModels(key)
      .then((r) => { if (alive) { setModels(r.models); setModelsNote(r.error ?? (r.models.length ? null : "Провайдер не вернул список моделей — впишите модель вручную")); } })
      .catch((e) => { if (alive) { setModels([]); setModelsNote(e instanceof Error ? e.message : String(e)); } })
      .finally(() => { if (alive) setLoadingModels(false); });
    return () => { alive = false; };
  }, [editing, key]);

  const draft = key ? { owner: key.owner, provider: key.provider, keyModel: key.keyModel, model: model.trim() } : null;

  const startEdit = () => {
    setSelKey(route ? keyId(route) : "");
    setModel(route?.model ?? "");
    setTest(null);
    setError(null);
    setEditing(true);
  };
  const chooseKey = (id: string) => {
    setSelKey(id);
    setTest(null);
    const k = keys.find((x) => keyId(x) === id);
    if (k && !model.trim()) setModel(k.keyModel ?? "");
  };
  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError(null);
    try { await fn(); } catch (e) { setError(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const save = () => run(async () => {
    if (!draft) return;
    onSaved(await setModelRoute(group.id, draft));
    setEditing(false);
  });
  const reset = () => run(async () => {
    if (!window.confirm(`Вернуть «${group.title}» на «По умолчанию»?`)) return;
    onSaved(await resetModelRoute(group.id));
    setEditing(false);
  });
  const check = () => run(async () => { setTest(await testModelRoute(group.id, draft ?? undefined)); });

  return (
    <section className="rounded-lg border border-panel bg-panel p-4" aria-label={group.title} data-testid={`route-${group.id}`}>
      <div className="flex flex-wrap items-start gap-2">
        <div className="flex-1 min-w-[220px]">
          <h2 className="text-[13.5px] font-semibold text-heading">{group.title}</h2>
          <p className="text-[12px] text-muted">{group.description}</p>
        </div>
        {!editing && (
          <button type="button" onClick={startEdit}
            className="h-8 px-3 rounded-md border border-[var(--border-color)] text-[12px] font-mono text-secondary hover:text-primary cursor-pointer">
            Изменить
          </button>
        )}
      </div>

      {!editing && (
        <div className="mt-2 text-[12.5px]" data-testid="route-current">
          {!route ? (
            <span className="text-secondary">По умолчанию</span>
          ) : (
            <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <span className="font-mono text-primary">{route.model}</span>
              <span className="text-muted">· {routeKey ? keyLabel(routeKey) : `${route.provider}${group.keyHint ? ` ${group.keyHint}` : ""}`}</span>
              {group.ready
                ? <span className="badge badge-success inline-flex items-center gap-1"><CheckCircle2 className="w-3 h-3" /> работает</span>
                : <span className="badge badge-warning inline-flex items-center gap-1"><TriangleAlert className="w-3 h-3" /> {group.error}</span>}
              {route.updatedBy && <span className="text-[11px] text-muted">изменил {route.updatedBy}</span>}
            </span>
          )}
        </div>
      )}

      {editing && (
        <div className="mt-3 space-y-2">
          <label className="block">
            <span className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Ключ</span>
            <select value={selKey} onChange={(e) => chooseKey(e.target.value)} aria-label={`Ключ: ${group.title}`}
              className="mt-1 w-full h-9 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2 text-[12.5px] text-primary">
              <option value="">— выберите ключ —</option>
              {keys.map((k) => (
                <option key={keyId(k)} value={keyId(k)} disabled={!k.available}>
                  {keyLabel(k)}{k.available ? "" : " — провайдер не найден в настройках"}
                </option>
              ))}
            </select>
          </label>
          <label className="block">
            <span className="text-[10.5px] font-mono uppercase tracking-wider text-muted flex items-center gap-2">
              Модель {loadingModels && <Loader2 className="w-3 h-3 animate-spin" />}
              {models.length > 0 && <span className="normal-case tracking-normal">· доступно {models.length}</span>}
            </span>
            <input value={model} onChange={(e) => { setModel(e.target.value); setTest(null); }} list={`models-${group.id}`}
              placeholder={key?.keyModel || "например, anthropic/claude-sonnet-5.5"} aria-label={`Модель: ${group.title}`} disabled={!key}
              className="mt-1 w-full h-9 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2 text-[12.5px] font-mono text-primary disabled:opacity-50" />
            <datalist id={`models-${group.id}`}>
              {models.map((m) => <option key={m} value={m} />)}
            </datalist>
          </label>
          {modelsNote && <p className="text-[11.5px] text-muted">{modelsNote}</p>}

          {test && (
            <p role="status" className={`text-[12px] ${test.ok ? "text-success" : "text-danger"}`} data-testid="route-test">
              {test.ok
                ? `Модель ответила за ${((test.latencyMs ?? 0) / 1000).toLocaleString("ru-RU", { maximumFractionDigits: 1 })} с: «${test.reply ?? ""}»`
                : `Проверка не прошла: ${test.error}`}
            </p>
          )}
          {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}

          <div className="flex flex-wrap gap-2 pt-1">
            <button type="button" onClick={save} disabled={busy || !draft || !draft.model}
              className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md bg-[var(--accent)] text-[var(--accent-contrast)] text-[12px] font-medium cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed">
              {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Save className="w-3.5 h-3.5" />} Сохранить
            </button>
            <button type="button" onClick={check} disabled={busy || !draft || !draft.model}
              className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md border border-[var(--border-color)] text-[12px] text-secondary hover:text-primary cursor-pointer disabled:opacity-50">
              <PlayCircle className="w-3.5 h-3.5" /> Проверить
            </button>
            {route && (
              <button type="button" onClick={reset} disabled={busy}
                className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md border border-[var(--border-color)] text-[12px] text-secondary hover:text-primary cursor-pointer disabled:opacity-50">
                <RotateCcw className="w-3.5 h-3.5" /> По умолчанию
              </button>
            )}
            <button type="button" onClick={() => setEditing(false)} disabled={busy}
              className="h-8 px-3 text-[12px] text-muted hover:text-primary cursor-pointer">
              Отмена
            </button>
          </div>
        </div>
      )}
    </section>
  );
}
