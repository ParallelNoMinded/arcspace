import { useState, useEffect, useMemo } from "react";
import { ArrowLeft, KeyRound, Plus, Trash2, X, ShieldCheck } from "lucide-react";
import {
  fetchAdminVault,
  fetchAdminUsers,
  fetchFCCProviders,
  adminSetVaultKey,
  adminDeleteVaultKey,
  adminSetVaultShared,
  type VaultEntry,
  type AdminUserInfo,
  type ProviderInfo,
} from "../services/api";
import { logger } from "../utils/logger";

interface Props {
  /** Нет — встроенный режим (блок в «Моих моделях»): без кнопки «Назад». */
  onBack?: () => void;
}

export function AdminVaultPage({ onBack }: Props) {
  const [entries, setEntries] = useState<VaultEntry[]>([]);
  const [users, setUsers] = useState<AdminUserInfo[]>([]);
  const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [showAdd, setShowAdd] = useState(false);
  const [owner, setOwner] = useState("");
  const [provider, setProvider] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [model, setModel] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    fetchAdminVault()
      .then((d) => setEntries(d.entries ?? []))
      .catch(() => logger.warn("Failed to fetch vault entries"));
    fetchAdminUsers().then(setUsers).catch(() => logger.warn("Failed to fetch users"));
    fetchFCCProviders().then(setProviders).catch(() => logger.warn("Failed to fetch providers"));
  }, []);

  const refreshEntries = () => {
    fetchAdminVault()
      .then((d) => setEntries(d.entries ?? []))
      .catch(() => logger.warn("Failed to fetch vault entries"));
  };

  const ownerMap = useMemo(() => {
    const m: Record<string, string> = {};
    for (const u of users) m[u.email] = u.role;
    return m;
  }, [users]);

  const handleAdd = async () => {
    if (!owner || !provider || !apiKey) return;
    setBusy(true);
    try {
      await adminSetVaultKey(owner, provider, apiKey, model || undefined);
      setShowAdd(false);
      setOwner(""); setProvider(""); setApiKey(""); setModel("");
      refreshEntries();
    } catch {
      logger.error("Failed to save key");
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (e: VaultEntry) => {
    const what = !e.owner
      ? `глобальный ключ ${e.provider} (пропадёт у всех)?`
      : `ключ ${e.provider} у ${e.owner}?`;
    if (!confirm(`Удалить ${what}`)) return;
    try {
      await adminDeleteVaultKey(e.owner || "", e.provider);
      setError(null);
      refreshEntries();
    } catch (er) {
      logger.error("Failed to delete key");
      setError(`Не удалось удалить ключ «${e.provider}»: ${er instanceof Error ? er.message : String(er)}`);
    }
  };

  const handleToggleShared = async (e: VaultEntry) => {
    if (!e.model) {
      setError("Укажите модель у записи, чтобы переключать shared");
      return;
    }
    const owner = e.owner || "";
    try {
      await adminSetVaultShared(owner, e.provider, e.model, !e.shared);
      refreshEntries();
    } catch {
      setError(`Не удалось изменить shared для «${e.provider}»`);
    }
  };

  return (
    <div className="h-full flex flex-col bg-page">
      <div className="h-12 border-b border-panel bg-panel/60 backdrop-blur-md flex items-center justify-between px-4 shrink-0">
        <div className="flex items-center gap-3">
          {onBack && (
          <button onClick={onBack} className="flex items-center gap-1.5 px-2 py-1 text-[12.5px] font-mono text-muted hover:text-cyan-400 transition-colors cursor-pointer">
            <ArrowLeft className="w-3 h-3" />
            Назад
          </button>
          )}
          <span className="text-[13.75px] font-mono text-primary font-semibold flex items-center gap-2">
            <ShieldCheck className="w-3.5 h-3.5 text-cyan-400" />
            Ключи пользователей
          </span>
        </div>
        <button
          onClick={() => { setOwner(users[0]?.email ?? ""); setProvider(providers[0]?.name ?? ""); setShowAdd(true); }}
          className="flex items-center gap-1 px-2 py-1 text-[12.5px] font-mono rounded border border-cyan-800/40 text-cyan-400 hover:text-white transition-colors cursor-pointer"
        >
          <Plus className="w-3 h-3" /> Выдать ключ
        </button>
      </div>

      <div className="flex-1 overflow-y-auto p-4">
        <div className="max-w-4xl mx-auto space-y-2">
          {error && (
            <div className="border border-red-800/40 bg-red-950/20 rounded-lg px-3 py-2 text-[12px] font-mono text-red-400">
              {error}
            </div>
          )}
          {entries.length === 0 && (
            <div className="text-[12.5px] font-mono text-muted text-center py-8">Записей vault нет</div>
          )}
          {entries.map((e, i) => {
            const isGlobal = !e.owner;
            return (
              <div
                key={e.owner + "/" + e.provider + "/" + i}
                className="flex items-center gap-3 border border-panel rounded-lg px-3 py-2 hover:bg-panel/40 transition-colors"
              >
                <KeyRound className={`w-3.5 h-3.5 shrink-0 ${isGlobal ? "text-amber-400" : "text-cyan-400"}`} />
                <div className="flex-1 min-w-0">
                  <div className="text-[13.75px] font-mono text-primary font-semibold">
                    {isGlobal ? "Глобальный (общий)" : e.owner}
                  </div>
                  <div className="text-[11.25px] font-mono text-muted truncate">
                    {e.provider}
                    {e.model ? ` · модель ${e.model}` : ""}
                    {e.updated_at ? ` · обновлён ${new Date(e.updated_at).toLocaleDateString("ru-RU")}` : ""}
                  </div>
                </div>
                <span className="text-[11.25px] font-mono text-muted">•••• {e.last4}</span>
                <button
                  onClick={() => handleToggleShared(e)}
                  title={e.shared ? "Скрыть модель от всех (снять shared)" : "Открыть модель всем (поставить shared)"}
                  className={`flex items-center gap-1 px-1.5 py-0.5 text-[10.5px] font-mono rounded border transition-colors cursor-pointer ${
                    e.shared
                      ? "border-amber-500/40 text-amber-400 hover:bg-amber-500/10"
                      : "border-panel/70 text-muted hover:text-cyan-300 hover:border-cyan-700/50"
                  }`}
                >
                  <ShieldCheck className={`w-2.5 h-2.5 ${e.shared ? "text-amber-400" : "text-muted"}`} />
                  {e.shared ? "shared" : "личный"}
                </button>
                <button
                  onClick={() => handleDelete(e)}
                  title={!e.owner ? "Удалить глобальный ключ (пропадёт у всех)" : "Отозвать ключ"}
                  className="flex items-center gap-1 px-1.5 py-0.5 text-[10.5px] font-mono rounded border border-panel/70 text-muted hover:text-red-400 hover:border-red-500/40 transition-colors cursor-pointer"
                >
                  <Trash2 className="w-2.5 h-2.5" />
                </button>
              </div>
            );
          })}
        </div>
      </div>

      {showAdd && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[520px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[13.75px] font-mono text-primary font-semibold">Выдать ключ пользователю</span>
              <button onClick={() => setShowAdd(false)} className="text-muted hover:text-primary"><X className="w-3.5 h-3.5" /></button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <div>
                <div className="text-[11.25px] font-mono text-muted mb-1">Пользователь</div>
                <select value={owner} onChange={(e) => setOwner(e.target.value)} className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary outline-none focus:border-cyan-800/60">
                  {users.map((u) => (
                    <option key={u.email} value={u.email}>
                      {u.email} — {u.role} {ownerMap[u.email]}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <div className="text-[11.25px] font-mono text-muted mb-1">Провайдер</div>
                <select value={provider} onChange={(e) => setProvider(e.target.value)} className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary outline-none focus:border-cyan-800/60">
                  {providers.map((p) => (
                    <option key={p.name} value={p.name}>{p.name}</option>
                  ))}
                </select>
              </div>
              <div>
                <div className="text-[11.25px] font-mono text-muted mb-1">Модель по умолчанию (необязательно)</div>
                <input value={model} onChange={(e) => setModel(e.target.value)} placeholder="например anthropic/claude-opus-5" className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
              </div>
              <div>
                <div className="text-[11.25px] font-mono text-muted mb-1">API-ключ</div>
                <input value={apiKey} onChange={(e) => setApiKey(e.target.value)} type="password" placeholder="sk-..." className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
              </div>
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button onClick={() => setShowAdd(false)} className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors">Отмена</button>
              <button onClick={handleAdd} disabled={!owner || !provider || !apiKey || busy} className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors disabled:opacity-40">
                {busy ? "Сохранение..." : "Выдать"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}