import { useState, useEffect } from "react";
import { ArrowRight, ArrowLeft, Plus, Check, Key, Cpu, Trash2, Link2, LayoutGrid, ChevronDown } from "lucide-react";
import { useParticleAnimation } from "../hooks/useParticleAnimation";
import {
  fetchFCCProviders,
  updateProvider,
  createProvider,
  fetchMyVaultKeys,
  fetchVaultShared,
  saveVaultKey,
  deleteVaultKey,
  testProvider,
  deleteProvider,
  fetchAdminVault,
  adminSetVaultShared,
  type ProviderInfo,
  type VaultEntry,
  type ProviderTestResult,
} from "../services/api";
import { PROVIDER_ICONS } from "../domain/providers";
import { useAuth } from "../hooks/useAuth";
import type { ModelPick } from "../domain/modelPick";
import {
  PRESET_SLOTS,
  fetchAnalysisPresets,
  saveAnalysisPreset,
  deleteAnalysisPreset,
  type AnalysisPreset,
  type PresetSlot,
} from "../services/analysisPresetsApi";
import { PickMark } from "../components/PickMark";
import { AdminVaultPage } from "./AdminVaultPage";

// «Мои модели»: карточки провайдеров, личные и общие ключи. Выбор синхронен
// с «Подбором модели» (общий ModelPick в App).

interface Props {
  /** analysis — запуск анализа; chat — модель для чата (из меню «Мои модели»). */
  mode?: "analysis" | "chat";
  /** Текущий выбор (плашка или карточка) — галочка при открытии. */
  pick?: ModelPick | null;
  onPick?: (pick: ModelPick) => void;
  /** PRD загружен — «Анализировать» активна (только mode=analysis). */
  canAnalyze?: boolean;
  onStartAnalysis?: (providerName: string, model: string) => void;
  /** Сразу развернуть блок «Ключи всех пользователей» (админ). */
  showAllKeys?: boolean;
  onBack: () => void;
}


interface ProviderForm {
  apiKey: string;
  model: string;
  baseUrl: string;
  apiKind: string;
}

const API_KINDS = [
  { value: "chat", label: "chat — /chat/completions" },
  { value: "responses", label: "responses — /responses" },
  { value: "messages", label: "messages — /messages" },
] as const;

export function ProviderSelectPage({ mode = "analysis", pick = null, onPick, canAnalyze = true, onStartAnalysis = () => {}, showAllKeys = false, onBack }: Props) {
  const p = useParticleAnimation(6, 4, 6);
  const { auth, isAdmin } = useAuth();
  // Личные ключи (vault) доступны только admin/developer.
	// Vault доступен каждому авторизованному (viewer+): «Мои ключи» — защищённое
	// хранилище — ЕДИНСТВЕННАЯ точка ввода своего ключа (владелец из контекста).
	// Чужие ключи админ видит в блоке «Ключи всех пользователей» ниже.
	const canVault = !!auth?.role;
  const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [selected, setSelected] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [savingCards, setSavingCards] = useState<Record<string, boolean>>({});
  const [testingCards, setTestingCards] = useState<Record<string, boolean>>({});
  const [testResults, setTestResults] = useState<Record<string, ProviderTestResult>>({});
  const [error, setError] = useState<string | null>(null);
  const [showCustom, setShowCustom] = useState(false);
  const [custom, setCustom] = useState({ name: "", baseUrl: "", model: "", apiKey: "", apiKind: "chat" });
  // Формат имени — как в vault (бэкенд отвечает 400 и ничего не создаёт).
  const CUSTOM_NAME_RE = /^[a-zA-Z0-9][a-zA-Z0-9_.:@-]{0,79}$/;
  const customNameOk = CUSTOM_NAME_RE.test(custom.name.trim());
  const CUSTOM_NAME_HINT = "Только латиница, цифры и символы _ . : @ - без пробелов (так требует хранилище ключей)";
  const [forms, setForms] = useState<Record<string, ProviderForm>>({});
  // Per-user vault: мои зашифрованные ключи (приоритет выше глобальных)
  const [myKeys, setMyKeys] = useState<VaultEntry[]>([]);
  const [personal, setPersonal] = useState<Record<string, { apiKey: string; model: string }>>({});
  const [savingPersonal, setSavingPersonal] = useState<Record<string, boolean>>({});
  const [showMyKeys, setShowMyKeys] = useState(false);
  const [vaultAvailable, setVaultAvailable] = useState(true);
  const [sharedKeys, setSharedKeys] = useState<VaultEntry[]>([]);
  // Админ: глобальные записи vault по провайдеру — флаг shared на карточке.
  const [globalKeys, setGlobalKeys] = useState<VaultEntry[]>([]);
  const [sharingCards, setSharingCards] = useState<Record<string, boolean>>({});
  // Плашки RnD/MVP/Prod: карточка, назначенная на слот, — общая (shared) модель.
  const [presets, setPresets] = useState<AnalysisPreset[]>([]);
  const [showAllKeysPanel, setShowAllKeysPanel] = useState(showAllKeys);

  // Выбор карточки — общий с «Подбором модели»: модель пусто = модель карточки.
  const choose = (name: string) => {
    setSelected(name);
    if (pick?.provider.toLowerCase() !== name.toLowerCase() || pick?.slot) {
      onPick?.({ provider: name, model: "", slot: null });
    }
  };

  useEffect(() => {
    loadProviders();
  }, []);

  // Роль приходит асинхронно — глобальные ключи грузим, когда известно, что админ.
  const loadAdminState = () => {
    fetchAdminVault()
      .then(r => setGlobalKeys((r.entries ?? []).filter(e => !e.owner)))
      .catch(() => setGlobalKeys([]));
    fetchAnalysisPresets().then(setPresets).catch(() => setPresets([]));
  };

  useEffect(() => {
    if (isAdmin) loadAdminState();
  }, [isAdmin]);

  // Имя записи стора по имени из vault (регистронезависимо): запись
  // "Razum-X" и ключ "razum-x" — одно и то же для выбора и анализа.
  // Бэкенд резолвит ключи тоже регистронезависимо.
  const resolveRecordName = (nm: string) =>
    providers.find(p => p.name.toLowerCase() === nm.toLowerCase())?.name ?? nm;

  const loadProviders = async () => {
    try {
      setLoading(true);
      const list = await fetchFCCProviders();
      setProviders(list);
      const initialForms: Record<string, ProviderForm> = {};
      for (const p of list) {
        initialForms[p.name] = {
          apiKey: "",
          model: p.effectiveModel || p.model || "",
          baseUrl: p.baseUrl || "",
          apiKind: p.apiKind || "chat",
        };
      }
      setForms(initialForms);
      const picked = pick ? list.find(p => p.name.toLowerCase() === pick.provider.toLowerCase()) : undefined;
      const hasKey = picked ?? list.find(p => p.hasKey);
      if (hasKey) setSelected(hasKey.name);
      else if (list.length > 0) setSelected(list[0].name);
      try {
        const keys = await fetchMyVaultKeys();
        setMyKeys(keys);
        // Свои модели владелец должен видеть сразу — разворачиваем блок,
        // а не прячем за «показать».
        if (keys.length > 0) setShowMyKeys(true);
        const shared = await fetchVaultShared();
        setSharedKeys(shared);
        if (!hasKey) {
          const cand = keys.map(k => k.provider).concat(shared.map(s => s.provider))
            .map(nm => list.find(p => p.name.toLowerCase() === nm.toLowerCase())?.name)
            .find(Boolean);
          if (cand) setSelected(cand);
        }
        const initP: Record<string, { apiKey: string; model: string }> = {};
        for (const pr of list) initP[pr.name] = { apiKey: "", model: keys.find(k => k.provider === pr.name)?.model || "" };
        setPersonal(initP);
      } catch (e) {
        setMyKeys([]);
        // 403 — нет прав (viewer), 503 — vault отключён на сервере: прячем панель.
        const st = (e as { status?: number })?.status;
        if (st === 403 || st === 503) setVaultAvailable(false);
      }
    } catch (err) {
      setError("Не удалось загрузить провайдеров");
    } finally {
      setLoading(false);
    }
  };

  const savePersonal = async (name: string) => {
    const f = personal[name];
    if (!f?.apiKey) return;
    setSavingPersonal(s => ({ ...s, [name]: true }));
    try {
      await saveVaultKey(name, f.apiKey.trim(), f.model.trim());
      const keys = await fetchMyVaultKeys();
      setMyKeys(keys);
      setPersonal(s => ({ ...s, [name]: { apiKey: "", model: s[name]?.model ?? "" } }));
      setError(null);
    } catch (e) {
      const st = (e as { status?: number })?.status;
      if (st === 401) setError("Сессия не авторизована — войдите заново через SSO");
      else if (st === 403) setError("Недостаточно прав для личных ключей");
      else if (st === 503) setError("Vault не настроен на сервере (нужен VAULT_MASTER_KEY)");
      else setError(`Не удалось сохранить личный ключ «${name}»: ${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setSavingPersonal(s => ({ ...s, [name]: false }));
    }
  };

  const removePersonal = async (name: string) => {
    try {
      await deleteVaultKey(name);
      setMyKeys(await fetchMyVaultKeys());
    } catch {
      setError(`Не удалось удалить личный ключ «${name}»`);
    }
  };

  const handleProceed = async () => {
    if (!selected) return;
    setSaving(true);
    setError(null);
    try {
      const form = forms[selected];
      if (form) {
        const prov = providers.find(p => p.name === selected);
        const defaultModel = prov?.effectiveModel || prov?.model || "";
        const patchData: Record<string, unknown> = {};
        if (form.apiKey) patchData.apiKey = form.apiKey;
        if (form.model && form.model !== defaultModel) {
          patchData.model = form.model;
        }
        if (form.baseUrl && form.baseUrl !== prov?.baseUrl) {
          patchData.baseUrl = form.baseUrl;
        }
        if (form.apiKind && form.apiKind !== (prov?.apiKind || "chat")) {
          patchData.apiKind = form.apiKind;
        }
        if (Object.keys(patchData).length > 0) {
          patchData.enabled = true;
          await updateProvider(selected, patchData);
        }
      }
      const prov = providers.find(p => p.name === selected);
      // Выбрана плашка с этой карточкой — её модель (пусто — модель карточки).
      const fromSlot = !!pick?.slot && pick.provider.toLowerCase() === selected.toLowerCase();
      const model = fromSlot && pick ? pick.model : forms[selected]?.model || prov?.effectiveModel || prov?.model || "";
      onStartAnalysis(selected, model);
      setSaving(false);
    } catch (err) {
      setError("Ошибка при сохранении провайдера");
      setSaving(false);
    }
  };

  const saveCard = async (name: string) => {
    const f = forms[name];
    if (!f) return;
    setSavingCards(s => ({ ...s, [name]: true }));
    setError(null);
    try {
      const cur = providers.find(p => p.name === name);
      const patch: Record<string, unknown> = { enabled: true };
      if (f.apiKey) patch.apiKey = f.apiKey;
      if (f.model && (!cur || f.model !== cur.model)) patch.model = f.model;
      if (f.baseUrl && (!cur || f.baseUrl !== cur.baseUrl)) patch.baseUrl = f.baseUrl;
      if (f.apiKind && (!cur || f.apiKind !== (cur.apiKind || "chat"))) patch.apiKind = f.apiKind;
      await updateProvider(name, patch);
      await loadProviders();
      choose(name);
    } catch {
      setError(`Не удалось сохранить ключ для ${name}`);
    } finally {
      setSavingCards(s => ({ ...s, [name]: false }));
    }
  };

  const handleTest = async (name: string) => {
    setTestingCards(s => ({ ...s, [name]: true }));
    try {
      const res = await testProvider(name);
      setTestResults(s => ({ ...s, [name]: res }));
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      setTestResults(s => ({ ...s, [name]: { ok: false, error: msg } }));
    } finally {
      setTestingCards(s => ({ ...s, [name]: false }));
    }
  };

  const handleDeleteProvider = async (name: string) => {
    if (!confirm(`Удалить провайдера ${name}? Запись пропадёт у всех.`)) return;
    try {
      await deleteProvider(name);
      if (selected === name) setSelected(null);
      await loadProviders();
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      setError(`Не удалось удалить провайдера «${name}»: ${msg}`);
    }
  };

  const globalEntry = (name: string) => globalKeys.find(e => e.provider.toLowerCase() === name.toLowerCase());

  const sameName = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
  const slotOf = (name: string): PresetSlot | "" => presets.find(p => sameName(p.provider, name))?.slot ?? "";

  // shared общего ключа карточки — только вместе с плашкой.
  const setShared = async (name: string, on: boolean) => {
    const e = globalEntry(name);
    if (!e?.model || !!e.shared === on) return;
    await adminSetVaultShared("", e.provider, e.model, on);
  };

  // Назначить карточку на плашку (или снять): модель плашки — модель карточки,
  // ключ карточки становится shared; карточка, вытесненная со слота, — личной.
  const assignSlot = async (provider: ProviderInfo, slot: PresetSlot | "") => {
    setSharingCards(s => ({ ...s, [provider.name]: true }));
    setError(null);
    try {
      for (const p of presets.filter(p => sameName(p.provider, provider.name) && p.slot !== slot)) {
        await deleteAnalysisPreset(p.slot);
      }
      if (slot) {
        const prev = presets.find(p => p.slot === slot);
        if (!prev || !sameName(prev.provider, provider.name) || prev.model) {
          await saveAnalysisPreset(slot, provider.name, "");
        }
        await setShared(provider.name, true);
        if (prev && !sameName(prev.provider, provider.name) && !presets.some(p => p.slot !== slot && sameName(p.provider, prev.provider))) {
          await setShared(prev.provider, false);
        }
      } else {
        await setShared(provider.name, false);
      }
    } catch (err) {
      setError(`Не удалось назначить плашку для «${provider.name}»: ${err instanceof Error ? err.message : String(err)}`);
    } finally {
      loadAdminState();
      setSharingCards(s => ({ ...s, [provider.name]: false }));
    }
  };

  const handleAddCustom = async () => {
    const name = custom.name.trim();
    if (!name || !custom.baseUrl || !custom.apiKey) return;
    if (!CUSTOM_NAME_RE.test(name)) {
      setError(`Недопустимое название провайдера. ${CUSTOM_NAME_HINT}`);
      return;
    }
    setSaving(true);
    try {
      await createProvider({
        name,
        baseUrl: custom.baseUrl,
        model: custom.model || "gpt-4o",
        apiKey: custom.apiKey,
        enabled: true,
        apiKind: custom.apiKind || "chat",
      });
      setShowCustom(false);
      setCustom({ name: "", baseUrl: "", model: "", apiKey: "", apiKind: "chat" });
      await loadProviders();
      choose(name);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      setError(`Ошибка при добавлении провайдера: ${msg}`);
    } finally {
      setSaving(false);
    }
  };

  const containerSpin = 72 / p.speedMultiplier;
  const containerReverse = 54 / p.speedMultiplier;

  // Выбранная модель пригодна для анализа, только если к ней есть ключ:
  // глобальный (hasKey), личный или общий. Иначе ДАЛЕЕ ведёт в тупик.
  const selLower = selected?.toLowerCase();
  const selectedUsable =
    !selected ||
    providers.some(p => p.name.toLowerCase() === selLower && p.hasKey) ||
    myKeys.some(k => k.provider.toLowerCase() === selLower) ||
    sharedKeys.some(s => s.provider.toLowerCase() === selLower);

  return (
    <div className="h-dvh flex flex-col items-center justify-center px-6 relative overflow-hidden">
      {p.rings.map((ring) => (
        <div
          key={ring.id}
          className="fixed top-1/2 left-1/2 w-[260px] h-[260px] rounded-full border-[2px] pointer-events-none z-50"
          style={{
            animation: `ring-wave ${ring.duration}ms ease-out forwards`,
            animationDelay: `${ring.delay}ms`,
            opacity: 0,
            borderColor: 'rgba(6, 182, 212, 0.6)',
            boxShadow: '0 0 20px rgba(6, 182, 212, 0.3), 0 0 40px rgba(59, 130, 246, 0.15), inset 0 0 20px rgba(6, 182, 212, 0.1)',
          }}
        />
      ))}
      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[580px] h-[580px] animate-glow-ring rounded-full pointer-events-none">
        <div className="absolute inset-0 bg-gradient-radial from-blue-600/8 via-cyan-900/3 to-transparent blur-[120px] rounded-full"></div>
      </div>
      {p.phase === "starry" && (
        <div className="absolute inset-0 pointer-events-none">
          {p.stars.map((s) => (
            <div
              key={s.id}
              className="absolute rounded-full animate-twinkle animate-star-drift"
              style={{
                left: `${s.x}%`,
                top: `${s.y}%`,
                width: `${s.size}px`,
                height: `${s.size}px`,
                background: s.color,
                boxShadow: `0 0 ${s.size * 2}px ${s.color}, 0 0 ${s.size * 4}px ${s.color}`,
                "--twinkle-duration": `${s.twinkleDuration}s`,
                animationDelay: `${s.twinkleDelay}s`,
              } as React.CSSProperties}
            />
          ))}
        </div>
      )}
      {p.phase !== "starry" && (
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[520px] h-[520px] pointer-events-none">
          <div className="absolute inset-0 animate-spin-forward" style={{ animationDuration: `${containerSpin}s` } as React.CSSProperties}>
            {Array.from({ length: p.forwardCount }).map((_, i) => {
              const dur = 72 * (1 + (i / p.forwardCount - 0.5) * 0.25) / p.speedMultiplier;
              return (
                <div key={`fw-${i}`} className="absolute top-1/2 left-1/2 w-[3px] h-[3px] -mt-[1.5px] -ml-[1.5px] animate-orbit-dot"
                  style={{ animationDelay: `${(i / p.forwardCount) * 12}s`, animationDuration: `${dur}s`, "--orbit-r": "260px" } as React.CSSProperties}>
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-fw)' }}></div>
                </div>
              );
            })}
          </div>
          <div className="absolute inset-0 animate-reverse-spin" style={{ animationDuration: `${containerReverse}s` } as React.CSSProperties}>
            {Array.from({ length: p.reverseCount }).map((_, i) => {
              const dur = 60 * (1 + (i / p.reverseCount - 0.5) * 0.3) / p.speedMultiplier;
              return (
                <div key={`rv-${i}`} className="absolute top-1/2 left-1/2 w-[4px] h-[4px] -mt-[2px] -ml-[2px] animate-orbit-dot-reverse"
                  style={{ animationDelay: `${(i / p.reverseCount) * 10}s`, animationDuration: `${dur}s`, "--orbit-r": "170px" } as React.CSSProperties}>
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-rv)' }}></div>
                </div>
              );
            })}
          </div>
          <div className="absolute inset-0 animate-spin-forward" style={{ animationDuration: `${containerReverse * 0.55}s` } as React.CSSProperties}>
            {Array.from({ length: p.innerCount }).map((_, i) => {
              const dur = 35 * (1 + (i / p.innerCount - 0.5) * 0.2) / p.speedMultiplier;
              return (
                <div key={`in-${i}`} className="absolute top-1/2 left-1/2 w-[2px] h-[2px] -mt-[1px] -ml-[1px] animate-orbit-dot"
                  style={{ animationDelay: `${(i / p.innerCount) * 7}s`, animationDuration: `${dur}s`, "--orbit-r": "90px" } as React.CSSProperties}>
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-in)' }}></div>
                </div>
              );
            })}
          </div>
          <svg className="absolute inset-8 w-[calc(100%-64px)] h-[calc(100%-64px)]" viewBox="0 0 100 100" fill="none">
            <circle cx="50" cy="50" r="46" stroke="url(#ringGrad2)" strokeWidth="0.4" strokeDasharray="8 8" opacity="0.25"
              className="animate-reverse-spin" style={{ transformOrigin: "center", animationDuration: `${containerReverse}s` }} />
            <circle cx="50" cy="50" r="46" stroke="url(#ringGrad2)" strokeWidth="0.15" opacity="0.12" />
            <defs>
              <linearGradient id="ringGrad2" x1="0" y1="0" x2="1" y2="1">
                <stop offset="0%" stopColor="#06b6d4" stopOpacity="0.6" />
                <stop offset="50%" stopColor="#06b6d4" stopOpacity="0.1" />
                <stop offset="100%" stopColor="#06b6d4" stopOpacity="0.6" />
              </linearGradient>
            </defs>
          </svg>
        </div>
      )}

      <div className="w-full max-w-5xl z-10 flex flex-col gap-5 animate-fade-in" style={{ maxHeight: '85vh' }}>
        <div className="flex flex-col items-center gap-2">
          <h1 className="text-2xl font-bold tracking-tight text-heading font-sans">
            Мои <span className="text-cyan-400">модели</span>
          </h1>
          <div className="h-px w-24 bg-gradient-to-r from-transparent via-cyan-500/50 to-transparent"></div>
        </div>

        {error && (
          <div className="px-4 py-2 bg-red-950/30 border border-red-800/30 rounded-lg text-[11px] font-mono text-red-300 text-center">
            {error}
          </div>
        )}

        {!loading && !error && providers.length === 0 && (
          <div className="px-4 py-3 bg-amber-950/20 border border-amber-800/40 rounded-lg text-[11px] font-mono text-amber-300 text-center">
            Бэкенд не отдал ни одного провайдера — анализ не запустить. Проверьте, что сервер поднят и отвечает /api/fcc/providers, затем обновите страницу.
          </div>
        )}

        <div className="flex-1 overflow-y-auto min-h-0 scroll-smooth">
          {loading ? (
            <div className="flex items-center justify-center py-20">
              <div className="w-6 h-6 border-2 border-cyan-400 border-t-transparent rounded-full animate-spin"></div>
              <span className="ml-3 text-xs font-mono text-secondary">Загрузка провайдеров...</span>
            </div>
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3 px-1">
              {isAdmin && providers.map((provider) => {
                const Icon = PROVIDER_ICONS[provider.name] || Cpu;
                const isSelected = selected === provider.name;
                const form = forms[provider.name] || { apiKey: "", model: provider.model || "", baseUrl: provider.baseUrl || "", apiKind: provider.apiKind || "chat" };
                return (
                  <div
                    key={provider.name}
                    onClick={() => choose(provider.name)}
                    className={`relative p-4 rounded-xl border-2 cursor-pointer transition-all duration-200 ${
                      isSelected
                        ? "border-cyan-400 bg-cyan-950/15 shadow-[0_0_20px_rgba(6,182,212,0.12)]"
                        : "border-panel bg-card/80 hover:border-cyan-500/40 hover:shadow-[0_0_15px_rgba(6,182,212,0.06)]"
                    }`}
                  >
                    <div className="flex items-center gap-2 mb-3 min-w-0">
                      <Icon className={`w-4 h-4 shrink-0 ${isSelected ? "text-cyan-400" : "text-secondary"}`} />
                      <span className="text-sm font-mono font-semibold text-primary capitalize truncate" title={provider.name}>{provider.name.replace(/_/g, " ")}</span>
                      {provider.apiKind && provider.apiKind !== "chat" && (
                        <span className="shrink-0 text-[9px] font-mono px-1.5 py-0.5 rounded-full border text-violet-300 border-violet-800/30 bg-violet-950/20" title="Протокол API этого провайдера">
                          {provider.apiKind}
                        </span>
                      )}
                      <span className={`ml-auto shrink-0 whitespace-nowrap text-[9px] font-mono px-1.5 py-0.5 rounded-full border ${
                        provider.hasKey
                          ? "text-emerald-300 border-emerald-800/30 bg-emerald-950/20"
                          : provider.hasPersonal
                            ? "text-cyan-300 border-cyan-800/30 bg-cyan-950/20"
                            : "text-amber-300 border-amber-800/30 bg-amber-950/20"
                      }`} title={provider.hasKey ? undefined : provider.hasPersonal ? "Общего ключа нет, но у разработчиков есть личные ключи" : undefined}>
                        {provider.hasKey ? "✅ ключ есть" : provider.hasPersonal ? "👤 ключ у разработчиков" : "⚠️ нет ключа"}
                      </span>
                      {isSelected && <PickMark />}
                    </div>
                    <div className="space-y-2" onClick={(e) => e.stopPropagation()}>
                      <div>
                        <label className="text-[9px] font-mono text-muted uppercase tracking-wider flex items-center gap-1 mb-0.5">
                          <Key className="w-2.5 h-2.5" /> API Key
                        </label>
                        <input
                          type="password"
                          value={form.apiKey}
                          onChange={(e) => setForms(f => ({ ...f, [provider.name]: { ...f[provider.name], apiKey: e.target.value } }))}
                          placeholder={provider.hasKey ? "•••••••• (заменить)" : "Введите API ключ..."}
                          className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[11px] font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                        />
                      </div>
                      <div>
                        <label className="text-[9px] font-mono text-muted uppercase tracking-wider flex items-center gap-1 mb-0.5">
                          <Cpu className="w-2.5 h-2.5" /> Model
                        </label>
                        <input
                          type="text"
                          value={form.model}
                          onChange={(e) => setForms(f => ({ ...f, [provider.name]: { ...f[provider.name], model: e.target.value } }))}
                          placeholder="Модель..."
                          className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[11px] font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                        />
                      </div>
                      <div>
                        <label className="text-[9px] font-mono text-muted uppercase tracking-wider flex items-center gap-1 mb-0.5">
                          <Link2 className="w-2.5 h-2.5" /> Base URL
                        </label>
                        <input
                          type="text"
                          value={form.baseUrl}
                          onChange={(e) => setForms(f => ({ ...f, [provider.name]: { ...f[provider.name], baseUrl: e.target.value } }))}
                          placeholder="https://api.example.com/v1"
                          className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[11px] font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                        />
                      </div>
                      <div>
                        <label className="text-[9px] font-mono text-muted uppercase tracking-wider flex items-center gap-1 mb-0.5">
                          <Cpu className="w-2.5 h-2.5" /> API протокол
                        </label>
                        <select
                          value={form.apiKind || "chat"}
                          onChange={(e) => setForms(f => ({ ...f, [provider.name]: { ...f[provider.name], apiKind: e.target.value } }))}
                          className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[11px] font-mono text-primary focus:outline-none focus:border-cyan-500"
                        >
                          {API_KINDS.map(k => (
                            <option key={k.value} value={k.value}>{k.label}</option>
                          ))}
                        </select>
                      </div>
                      <div className="flex gap-2">
                        <button
                          onClick={() => saveCard(provider.name)}
                          disabled={savingCards[provider.name] || (!form.apiKey && !provider.hasKey)}
                          title={!form.apiKey && !provider.hasKey ? "Сначала введите API ключ" : undefined}
                          className="flex-1 px-3 py-1.5 bg-cyan-600 hover:bg-cyan-500 disabled:opacity-40 disabled:cursor-not-allowed text-white text-[11.25px] font-mono rounded-lg transition-colors cursor-pointer flex items-center justify-center gap-1.5"
                        >
                          <Check className="w-3 h-3" />
                          {savingCards[provider.name]
                            ? "Сохранение..."
                            : provider.hasKey
                              ? "Сохранить"
                              : "Сохранить ключ и включить"}
                        </button>
                        <button
                          onClick={() => handleTest(provider.name)}
                          disabled={testingCards[provider.name] || !provider.hasKey}
                          title={!provider.hasKey ? "Сначала сохраните ключ" : "Живой пинг провайдера"}
                          className="px-3 py-1.5 border border-panel/70 hover:border-cyan-500/50 hover:text-cyan-300 disabled:opacity-40 disabled:cursor-not-allowed text-secondary text-[11.25px] font-mono rounded-lg transition-colors cursor-pointer"
                        >
                          {testingCards[provider.name] ? "..." : "Проверить"}
                        </button>
                        {!provider.builtIn && (
                          <button
                            onClick={() => handleDeleteProvider(provider.name)}
                            title="Удалить провайдера"
                            className="px-2 py-1.5 border border-red-500/40 hover:bg-red-500/10 text-red-400 rounded-lg cursor-pointer"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        )}
                      </div>
                      {testResults[provider.name] && (
                        <div className={`text-[10.5px] font-mono text-center ${testResults[provider.name].ok ? "truncate text-emerald-400" : "text-red-400 break-all whitespace-normal text-left"}`} title={testResults[provider.name].ok ? undefined : testResults[provider.name].error}>
                          {testResults[provider.name].ok
                            ? `✓ отвечает${testResults[provider.name].model ? ` · ${testResults[provider.name].model}` : ""}${testResults[provider.name].latencyMs != null ? ` · ${testResults[provider.name].latencyMs}мс` : ""}`
                            : `✗ ${testResults[provider.name].error ?? "нет ответа"}`}
                        </div>
                      )}
                      {(() => {
                        const ge = globalEntry(provider.name);
                        const slot = slotOf(provider.name);
                        return (
                          <label
                            className={`flex items-center gap-2 px-2 py-1 rounded-lg border text-[10.5px] font-mono ${
                              slot ? "border-amber-500/40 text-amber-300 bg-amber-950/20" : "border-panel/70 text-muted"
                            }`}
                            title={
                              !ge
                                ? "Сначала сохраните общий ключ карточки"
                                : "Shared: модель доступна всем через плашку в «Подборе модели»"
                            }
                          >
                            <LayoutGrid className="w-3 h-3 shrink-0" />
                            <span className="whitespace-nowrap">{slot ? "shared в плашку" : "личная"}</span>
                            <select
                              value={slot}
                              disabled={!ge || sharingCards[provider.name]}
                              onChange={(e) => assignSlot(provider, e.target.value as PresetSlot | "")}
                              aria-label={`Плашка для ${provider.name}`}
                              className="ml-auto min-w-0 bg-input border border-panel/80 rounded px-1.5 py-0.5 text-[10.5px] font-mono text-primary focus:outline-none focus:border-cyan-500 disabled:opacity-40"
                            >
                              <option value="">—</option>
                              {PRESET_SLOTS.map(ps => (
                                <option key={ps.id} value={ps.id}>{ps.title.replace(/^Для /, "")}</option>
                              ))}
                            </select>
                          </label>
                        );
                      })()}
                    </div>
                  </div>
                );
              })}

              {/* Мои ключи (per-user vault): приоритет выше глобальных;
                  привязаны к аккаунту; свёрнуто по умолчанию. */}
              {/* Админ ведёт общие модели карточками и плашками — блок только разработчику. */}
              {vaultAvailable && canVault && !isAdmin && (
              <div className="col-span-1 md:col-span-2 lg:col-span-3 rounded-xl border border-cyan-500/30 bg-cyan-950/10 p-4">
                <button
                  onClick={() => setShowMyKeys(s => !s)}
                  className="w-full flex items-center justify-between text-left cursor-pointer mb-1"
                >
                  <h3 className="text-xs font-mono font-semibold text-cyan-300 flex items-center gap-1.5">
                    <Key className="w-3 h-3" /> Мои ключи — защищённое хранилище
                  </h3>
                  <span className="text-[10px] font-mono text-muted">{showMyKeys ? "скрыть ▲" : "показать ▼"}</span>
                </button>
                {showMyKeys && (
                <>
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  {providers.filter(pr => pr.builtIn && myKeys.some(k => k.provider === pr.name)).map(provider => {
                    const mk = myKeys.find(k => k.provider === provider.name);
                    const pf = personal[provider.name] ?? { apiKey: "", model: "" };
                    return (
                      <div
                        key={`pv-${provider.name}`}
                        onClick={() => choose(provider.name)}
                        className={`relative rounded-lg border p-3 space-y-2 cursor-pointer transition-colors ${selected === provider.name ? "border-cyan-400/70 bg-cyan-950/10" : "border-panel/60"}`}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-mono text-[12.5px] text-primary">{provider.name}</span>
                          {mk ? (
                            <span className="text-[10.5px] font-mono text-emerald-400" title={`Мой ключ активен (сохранён ${mk.updated_at ?? ""})`}>
                              ••••{mk.last4}
                            </span>
                          ) : provider.hasKey ? (
                            <span className="text-[10.5px] font-mono text-muted" title="Действует общий ключ администратора; ваш личный перекроет его только для вас">
                              общий (админ)
                            </span>
                          ) : (
                            <span className="text-[10.5px] font-mono text-amber-300/80" title="Общего ключа нет — добавьте личный ниже">
                              нет ключа
                            </span>
                          )}
                          {selected === provider.name && <PickMark />}
                        </div>
                        <input
                          type="password"
                          value={pf.apiKey}
                          onChange={(e) => setPersonal(s => ({ ...s, [provider.name]: { apiKey: e.target.value, model: s[provider.name]?.model ?? "" } }))}
                          placeholder={mk ? "Заменить личный ключ..." : "Личный API ключ..."}
                          autoComplete="off"
                          className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[12.5px] font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                        />
                        <input
                          type="text"
                          value={pf.model}
                          onChange={(e) => setPersonal(s => ({ ...s, [provider.name]: { apiKey: s[provider.name]?.apiKey ?? "", model: e.target.value } }))}
                          placeholder={`Модель (по умолчанию: ${provider.effectiveModel || provider.model || "—"})`}
                          className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[12.5px] font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                        />
                        <div className="flex gap-2">
                          <button
                            onClick={() => savePersonal(provider.name)}
                            disabled={savingPersonal[provider.name] || !pf.apiKey.trim()}
                            className="flex-1 px-2 py-1.5 bg-cyan-600 hover:bg-cyan-500 disabled:opacity-40 disabled:cursor-not-allowed text-white text-[11px] font-mono rounded-lg transition-colors cursor-pointer flex items-center justify-center gap-1"
                          >
                            <Check className="w-3 h-3" />
                            {savingPersonal[provider.name] ? "..." : mk ? "Заменить" : "Сохранить"}
                          </button>
                          <button
                            onClick={() => handleTest(provider.name)}
                            disabled={testingCards[provider.name] || !mk}
                            title={!mk ? "Сначала сохраните личный ключ" : "Проверить мой ключ живым пингом"}
                            className="px-2 py-1.5 border border-panel/70 hover:border-cyan-500/50 hover:text-cyan-300 disabled:opacity-40 disabled:cursor-not-allowed text-secondary text-[11px] font-mono rounded-lg transition-colors cursor-pointer"
                          >
                            {testingCards[provider.name] ? "..." : "Проверить"}
                          </button>
                          {mk && (
                            <button
                              onClick={() => removePersonal(provider.name)}
                              title="Удалить мой ключ и вернуться к глобальному"
                              className="px-2 py-1.5 border border-red-500/40 hover:bg-red-500/10 text-red-400 rounded-lg cursor-pointer"
                            >
                              <Trash2 className="w-3.5 h-3.5" />
                            </button>
                          )}
                        </div>
                        {testResults[provider.name] && (
                          <div className={`text-[10.5px] font-mono ${testResults[provider.name].ok ? "truncate text-emerald-400" : "text-red-400 break-all whitespace-normal text-left"}`} title={testResults[provider.name].ok ? undefined : testResults[provider.name].error}>
                            {testResults[provider.name].ok ? "✓ отвечает" : `✗ ${testResults[provider.name].error ?? "нет ответа"}`}
                          </div>
                        )}
                      </div>
                    );
                  })}
                  {myKeys.filter(k => { const p = providers.find(p => p.name === k.provider); return !p || !p.builtIn; }).map(k => (
                    <div
                      key={`my-${k.provider}`}
                      onClick={() => choose(resolveRecordName(k.provider))}
                      className={`relative rounded-lg border p-3 space-y-2 cursor-pointer transition-colors ${resolveRecordName(k.provider) === selected ? "border-cyan-400/70 bg-cyan-950/10" : "border-panel/60"}`}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-mono text-[12.5px] text-primary truncate">{k.provider}</span>
                        <span className="ml-auto text-[10.5px] font-mono text-emerald-400" title="Мой ключ активен">
                          ••••{k.last4}
                        </span>
                        {resolveRecordName(k.provider) === selected && <PickMark />}
                      </div>
                      {k.model && (
                        <div className="text-[11px] font-mono text-muted">{k.model}</div>
                      )}
                      <div className="flex gap-2">
                        <button
                          onClick={(e) => { e.stopPropagation(); handleTest(k.provider); }}
                          disabled={testingCards[k.provider]}
                          title="Проверить мой ключ живым пингом"
                          className="px-2 py-1.5 border border-panel/70 hover:border-cyan-500/50 hover:text-cyan-300 disabled:opacity-40 disabled:cursor-not-allowed text-secondary text-[11px] font-mono rounded-lg transition-colors cursor-pointer"
                        >
                          {testingCards[k.provider] ? "..." : "Проверить"}
                        </button>
                        <button
                          onClick={(e) => { e.stopPropagation(); removePersonal(k.provider); }}
                          title="Удалить мой ключ"
                          className="px-2 py-1.5 border border-red-500/40 hover:bg-red-500/10 text-red-400 rounded-lg cursor-pointer flex items-center gap-1 text-[11px] font-mono"
                        >
                          <Trash2 className="w-3.5 h-3.5" /> Удалить
                        </button>
                      </div>
                      {testResults[k.provider] && (
                        <div className={`text-[10.5px] font-mono ${testResults[k.provider].ok ? "truncate text-emerald-400" : "text-red-400 break-all whitespace-normal text-left"}`} title={testResults[k.provider].ok ? undefined : testResults[k.provider].error}>
                          {testResults[k.provider].ok ? "✓ отвечает" : `✗ ${testResults[k.provider].error ?? "нет ответа"}`}
                        </div>
                      )}
                    </div>
                  ))}
                  </div>
                  </>
                  )}
                </div>
                )}

                {isAdmin && (
                  <div className="col-span-1 md:col-span-2 lg:col-span-3 rounded-xl border border-amber-500/30 bg-amber-950/5">
                    <button
                      onClick={() => setShowAllKeysPanel(s => !s)}
                      className="w-full flex items-center gap-2 px-4 py-3 text-left text-xs font-mono font-semibold text-amber-300 cursor-pointer"
                      aria-expanded={showAllKeysPanel}
                    >
                      <ChevronDown className={`w-3.5 h-3.5 transition-transform ${showAllKeysPanel ? "rotate-180" : ""}`} />
                      Ключи всех пользователей
                      <span className="font-normal text-muted">— выдать, отозвать, shared</span>
                    </button>
                    {showAllKeysPanel && (
                      <div className="h-[60vh] border-t border-panel">
                        <AdminVaultPage />
                      </div>
                    )}
                  </div>
                )}

                {showCustom ? (
                <div className="p-4 rounded-xl border-2 border-cyan-400/50 bg-cyan-950/10 col-span-1 md:col-span-2 lg:col-span-3">
                  <h3 className="text-xs font-mono font-semibold text-cyan-300 mb-3">Новый провайдер</h3>
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                    <input
                      value={custom.name}
                      onChange={(e) => setCustom(c => ({ ...c, name: e.target.value }))}
                      placeholder="Название (например: my-llm)"
                      className="bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                    />
                    {custom.name && !customNameOk && (
                      <div className="text-[11px] font-mono text-amber-300/90 mt-1 col-span-1 md:col-span-2">
                        {CUSTOM_NAME_HINT}
                      </div>
                    )}
                    <input
                      value={custom.baseUrl}
                      onChange={(e) => setCustom(c => ({ ...c, baseUrl: e.target.value }))}
                      placeholder="Base URL (https://api.example.com/v1)"
                      className="bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                    />
                    <input
                      value={custom.model}
                      onChange={(e) => setCustom(c => ({ ...c, model: e.target.value }))}
                      placeholder="Модель (gpt-4o)"
                      className="bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                    />
                    <input
                      type="password"
                      value={custom.apiKey}
                      onChange={(e) => setCustom(c => ({ ...c, apiKey: e.target.value }))}
                      placeholder="API Key"
                      className="bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                    />
                    <select
                      value={custom.apiKind}
                      onChange={(e) => setCustom(c => ({ ...c, apiKind: e.target.value }))}
                      title="Протокол API: chat — /chat/completions, responses — /responses, messages — /messages"
                      className="bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary focus:outline-none focus:border-cyan-500"
                    >
                      {API_KINDS.map(k => (
                        <option key={k.value} value={k.value}>{k.label}</option>
                      ))}
                    </select>
                  </div>
                  <div className="flex gap-2 mt-3">
                    <button
                      onClick={handleAddCustom}
                      disabled={saving || !custom.name || !custom.baseUrl || !custom.apiKey || !customNameOk}
                      className="px-4 py-2 bg-cyan-600 hover:bg-cyan-500 disabled:opacity-50 text-white text-xs font-mono rounded-lg transition-colors"
                    >
                      {saving ? "Сохранение..." : "Сохранить"}
                    </button>
                    <button
                      onClick={() => setShowCustom(false)}
                      className="px-4 py-2 text-xs font-mono text-secondary hover:text-primary transition-colors"
                    >
                      Отмена
                    </button>
                  </div>
                </div>
              ) : (
                <button
                  onClick={() => setShowCustom(true)}
                  className="p-4 rounded-xl border-2 border-dashed border-panel bg-card/40 hover:border-cyan-500/40 hover:bg-cyan-950/5 transition-all flex items-center justify-center gap-2 text-secondary hover:text-cyan-300"
                >
                  <Plus className="w-4 h-4" />
                  <span className="text-xs font-mono">Добавить своего провайдера</span>
                </button>
              )}
            </div>
          )}
        </div>

        <div className="flex items-center justify-between gap-4 pt-2 border-t border-panel/50">
          <button
            onClick={onBack}
            className="px-5 py-2.5 bg-elevated border-2 border-panel hover:border-cyan-500/60 rounded-lg text-xs font-mono text-primary transition-colors flex items-center gap-1.5 cursor-pointer"
          >
            <ArrowLeft className="w-3.5 h-3.5" /> Назад
          </button>
          <div className="flex items-center gap-2">
            <div className="flex flex-col items-end gap-1">
              {selected && !selectedUsable && (
                <span className="text-[10.5px] font-mono text-amber-300/90">
                  У «{selected}» нет ключа — анализ может не запуститься; добавьте ключ выше или выберите другую модель
                </span>
              )}
              {mode === "analysis" && !canAnalyze && (
                <span className="text-[10.5px] font-mono text-muted">Сначала загрузите PRD на стартовой странице</span>
              )}
              <button
                onClick={handleProceed}
                disabled={!selected || saving || loading || (mode === "analysis" && !canAnalyze)}
                title={!selected ? "Выберите провайдера" : !selectedUsable ? "Ключ не найден — пробуем всё равно, ошибку покажет экран анализа" : undefined}
                className="px-5 py-2.5 bg-accent hover:opacity-80 disabled:opacity-40 dark:text-white text-heading rounded-lg text-xs font-bold tracking-wider uppercase shadow-lg transition-all flex items-center gap-1.5 group cursor-pointer border border-accent/30 whitespace-nowrap"
              >
                {saving ? "Сохранение..." : mode === "chat" ? "Применить к чату" : "Анализировать"}
                <ArrowRight className="w-4 h-4 transition-transform group-hover:translate-x-1" />
              </button>
          </div>
        </div>
      </div>
    </div>
    </div>
  );
}
