import { useCallback, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { CheckCircle2, Copy, ExternalLink, Loader2, PlayCircle, Plug, Unplug, User, X } from "lucide-react";
import {
  RUNTIME_LABEL,
  checkRuntime,
  connectDevRuntime,
  disconnectRuntime,
  finishClaudeLogin,
  getRuntimeStatus,
  pollCodexLogin,
  setRuntimeModel,
  startClaudeLogin,
  startCodexLogin,
  type RuntimeCheck,
  type RuntimeStatus,
} from "../services/hermesRuntimeApi";

// Личный кабинет (ADR-039): свой рантайм Hermes — подписка Claude или
// ChatGPT/Codex. Общего рантайма нет: без подключения генерация через Hermes
// недоступна.

export function AccountModal({ email, onClose }: { email?: string; onClose: () => void }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return createPortal(
    <div className="fixed inset-0 z-50 overflow-y-auto bg-overlay backdrop-blur-sm" onClick={onClose}>
      <div className="flex min-h-full justify-center p-4">
        <div role="dialog" aria-label="Личный кабинет" onClick={(e) => e.stopPropagation()}
          className="m-auto w-full max-w-2xl bg-panel border border-panel rounded-xl shadow-2xl">
          <div className="flex items-center justify-between gap-2 p-4 border-b border-panel">
            <h2 className="text-base font-bold text-primary flex items-center gap-2 min-w-0">
              <User className="w-4 h-4 text-cyan-400 shrink-0" /> Личный кабинет
              {email && <span className="text-[12px] font-mono font-normal text-muted truncate">{email}</span>}
            </h2>
            <button onClick={onClose} aria-label="Закрыть" title="Закрыть"
              className="w-9 h-9 flex items-center justify-center rounded-lg bg-elevated border border-panel text-primary hover:text-red-400 cursor-pointer">
              <X className="w-5 h-5" />
            </button>
          </div>
          <div className="p-4">
            <HermesRuntimePanel />
          </div>
        </div>
      </div>
    </div>,
    document.body,
  );
}

type Flow = { kind: "claude"; step: "open" | "code" } | { kind: "codex"; userCode: string; url: string; interval: number } | null;

const btn = "inline-flex items-center gap-1.5 h-8 px-3 rounded-md text-[12px] cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed";
const btnPrimary = `${btn} bg-[var(--accent)] text-[var(--accent-contrast)] font-medium`;
const btnGhost = `${btn} border border-[var(--border-color)] text-secondary hover:text-primary`;
const input = "w-full h-9 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2 text-[12.5px] text-primary";

export function HermesRuntimePanel() {
  const [status, setStatus] = useState<RuntimeStatus | null>(null);
  const [flow, setFlow] = useState<Flow>(null);
  const [model, setModel] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [check, setCheck] = useState<RuntimeCheck | null>(null);
  const pollRef = useRef<number | null>(null);

  const stopPolling = () => { if (pollRef.current) window.clearTimeout(pollRef.current); pollRef.current = null; };
  useEffect(() => () => stopPolling(), []);

  const load = useCallback(async () => {
    try { setStatus(await getRuntimeStatus()); } catch (e) { setError(e instanceof Error ? e.message : String(e)); }
  }, []);
  useEffect(() => { load(); }, [load]);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError(null);
    try { await fn(); } catch (e) { setError(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };

  const beginClaude = () => run(async () => {
    const { authorizeUrl } = await startClaudeLogin();
    window.open(authorizeUrl, "_blank", "noopener");
    setModel(status?.models.claude[0] ?? "");
    setCode("");
    setFlow({ kind: "claude", step: "code" });
    setClaudeUrl(authorizeUrl);
  });
  const [claudeUrl, setClaudeUrl] = useState("");
  const finishClaude = () => run(async () => {
    const st = await finishClaudeLogin(code.trim(), model);
    setStatus(st);
    setFlow(null);
  });

  const beginCodex = () => run(async () => {
    const m = status?.models.codex[0] ?? "";
    setModel(m);
    const r = await startCodexLogin();
    setFlow({ kind: "codex", userCode: r.userCode, url: r.verificationUrl, interval: r.interval });
    const tick = async () => {
      try {
        const res = await pollCodexLogin(m);
        if ("connected" in res && res.connected) { stopPolling(); setStatus(res); setFlow(null); return; }
      } catch (e) {
        stopPolling();
        setError(e instanceof Error ? e.message : String(e));
        setFlow(null);
        return;
      }
      pollRef.current = window.setTimeout(tick, Math.max(3, r.interval) * 1000);
    };
    pollRef.current = window.setTimeout(tick, Math.max(3, r.interval) * 1000);
  });

  if (!status) {
    return error ? <p role="alert" className="text-[12.5px] text-danger">{error}</p>
      : <p className="flex items-center gap-2 text-[12.5px] text-muted"><Loader2 className="w-4 h-4 animate-spin" /> Загружаю…</p>;
  }

  return (
    <section aria-label="Рантайм Hermes" data-testid="hermes-runtime" className="space-y-3">
      <div>
        <h3 className="text-[13.5px] font-semibold text-heading">Рантайм Hermes</h3>
        <p className="text-[12px] text-secondary leading-relaxed">
          Hermes генерирует WBS на вашей подписке Claude или ChatGPT. Общего рантайма нет: без подключения
          генерация через Hermes недоступна. Вход — на сайте Anthropic или OpenAI, токены хранятся в вашем
          личном профиле Hermes и продлеваются автоматически.
        </p>
      </div>
      {!status.available && <p role="alert" className="text-[12.5px] text-warning">{status.reason}</p>}
      {error && <p role="alert" className="text-[12.5px] text-danger">{error}</p>}

      {status.connected && status.runtime ? (
        <div className="rounded-lg border border-panel p-3 space-y-2" data-testid="runtime-connected">
          <p className="flex flex-wrap items-center gap-2 text-[12.5px]">
            <CheckCircle2 className="w-4 h-4 text-success" />
            <span className="text-primary font-medium">{RUNTIME_LABEL[status.runtime.kind]}</span>
            <span className="text-muted">подключено {new Date(status.runtime.connectedAt).toLocaleString("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })}</span>
          </p>
          <label className="block">
            <span className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Модель</span>
            {status.runtime.kind === "dev-proxy" ? (
              <input className={`${input} mt-1 font-mono`} defaultValue={status.runtime.model} aria-label="Модель Hermes"
                onBlur={(e) => e.target.value.trim() && e.target.value !== status.runtime?.model && run(async () => setStatus(await setRuntimeModel(e.target.value.trim())))} />
            ) : (
              <select className={`${input} mt-1 font-mono`} value={status.runtime.model} aria-label="Модель Hermes" disabled={busy}
                onChange={(e) => run(async () => setStatus(await setRuntimeModel(e.target.value)))}>
                {[...new Set([status.runtime.model, ...(status.models[status.runtime.kind as "claude" | "codex"] ?? [])])].map((m) => (
                  <option key={m} value={m}>{m}</option>
                ))}
              </select>
            )}
          </label>
          {check && (
            <p role="status" data-testid="runtime-check" className={`text-[12px] ${check.ok ? "text-success" : "text-danger"}`}>
              {check.ok ? `Hermes ответил за ${check.seconds} с: «${check.reply}»` : `Проверка не прошла: ${check.error}`}
            </p>
          )}
          <div className="flex flex-wrap gap-2">
            <button type="button" className={btnGhost} disabled={busy} onClick={() => run(async () => { setCheck(null); setCheck(await checkRuntime()); })}>
              {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <PlayCircle className="w-3.5 h-3.5" />} Проверить
            </button>
            <button type="button" className={btnGhost} disabled={busy}
              onClick={() => window.confirm("Отключить рантайм? Токены подписки будут удалены из вашего профиля Hermes.") && run(async () => { setCheck(null); setStatus(await disconnectRuntime()); })}>
              <Unplug className="w-3.5 h-3.5" /> Отключить
            </button>
          </div>
        </div>
      ) : flow?.kind === "claude" ? (
        <div className="rounded-lg border border-panel p-3 space-y-2" data-testid="claude-flow">
          <p className="text-[12.5px] text-primary">1. Войдите в Claude в открывшейся вкладке и разрешите доступ.
            {claudeUrl && <> Вкладка не открылась — <a href={claudeUrl} target="_blank" rel="noreferrer" className="text-[var(--accent)] underline">откройте ссылку</a>.</>}</p>
          <p className="text-[12.5px] text-primary">2. Anthropic покажет код — вставьте его сюда:</p>
          <input className={`${input} font-mono`} value={code} onChange={(e) => setCode(e.target.value)} placeholder="код#…" aria-label="Код Anthropic" />
          <ModelSelect models={status.models.claude} value={model} onChange={setModel} />
          <div className="flex gap-2">
            <button type="button" className={btnPrimary} disabled={busy || !code.trim()} onClick={finishClaude}>
              {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Plug className="w-3.5 h-3.5" />} Подключить
            </button>
            <button type="button" className={btnGhost} disabled={busy} onClick={() => setFlow(null)}>Отмена</button>
          </div>
        </div>
      ) : flow?.kind === "codex" ? (
        <div className="rounded-lg border border-panel p-3 space-y-2" data-testid="codex-flow">
          <p className="text-[12.5px] text-primary">
            Откройте <a href={flow.url} target="_blank" rel="noreferrer" className="text-[var(--accent)] underline inline-flex items-center gap-1">{flow.url.replace("https://", "")} <ExternalLink className="w-3 h-3" /></a>,
            войдите в ChatGPT и введите код:
          </p>
          <p className="flex items-center gap-2">
            <span className="font-mono text-[22px] tracking-widest text-heading" data-testid="codex-code">{flow.userCode}</span>
            <button type="button" className={btnGhost} onClick={() => navigator.clipboard?.writeText(flow.userCode)} aria-label="Скопировать код"><Copy className="w-3.5 h-3.5" /></button>
          </p>
          <p className="flex items-center gap-2 text-[12px] text-muted"><Loader2 className="w-3.5 h-3.5 animate-spin" /> Жду подтверждения входа… Модель: {model}</p>
          <button type="button" className={btnGhost} onClick={() => { stopPolling(); setFlow(null); }}>Отмена</button>
        </div>
      ) : (
        <div className="grid gap-2 sm:grid-cols-2">
          <ConnectCard title="Claude" subtitle="подписка Pro / Max" note={`Модель по умолчанию: ${status.models.claude[0]}`}
            action="Войти через Claude" disabled={!status.available || busy} onClick={beginClaude} />
          <ConnectCard title="ChatGPT / Codex" subtitle="подписка Plus / Pro" note={`Модель по умолчанию: ${status.models.codex[0]}`}
            action="Войти через ChatGPT" disabled={!status.available || busy} onClick={beginCodex} />
          {status.devProxy && (
            <button type="button" className={`${btnGhost} sm:col-span-2 justify-center`} disabled={busy}
              onClick={() => run(async () => setStatus(await connectDevRuntime()))}>
              Стенд: подключить тестовый рантайм (модель через прокси ArcSpace)
            </button>
          )}
        </div>
      )}
    </section>
  );
}

function ModelSelect({ models, value, onChange }: { models: string[]; value: string; onChange: (m: string) => void }) {
  return (
    <label className="block">
      <span className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Модель</span>
      <select className={`${input} mt-1 font-mono`} value={value} onChange={(e) => onChange(e.target.value)} aria-label="Модель при подключении">
        {models.map((m) => <option key={m} value={m}>{m}</option>)}
      </select>
    </label>
  );
}

function ConnectCard({ title, subtitle, note, action, disabled, onClick }: {
  title: string; subtitle: string; note: string; action: string; disabled: boolean; onClick: () => void;
}) {
  return (
    <div className="rounded-lg border border-panel p-3 flex flex-col gap-2">
      <div>
        <p className="text-[13px] font-semibold text-heading">{title}</p>
        <p className="text-[11.5px] text-muted">{subtitle}</p>
      </div>
      <p className="text-[11.5px] text-secondary font-mono">{note}</p>
      <button type="button" className={`${btnPrimary} justify-center`} disabled={disabled} onClick={onClick}>
        <Plug className="w-3.5 h-3.5" /> {action}
      </button>
    </div>
  );
}
