import { useState, useEffect } from "react";
import { ArrowRight, ArrowLeft, Plus, Check, Key, Cpu, Trash2 } from "lucide-react";
import { useParticleAnimation } from "../hooks/useParticleAnimation";
import {
  fetchFCCProviders,
  updateProvider,
  createProvider,
  fetchMyVaultKeys,
  saveVaultKey,
  deleteVaultKey,
  type VaultEntry,
} from "../services/api";
import { PROVIDER_ICONS } from "../domain/providers";
import { useAuth } from "../hooks/useAuth";

// Checks if value looks like an API key (security: prevents key leakage)
function isLikelyAPIKey(value: string): boolean {
  if (!value) return false;
  const patterns = [
    /^sk-/,
    /^[A-Za-z0-9]{20,}$/,
    /\.01\./,
    /^ghp?_/,
    /^glpat-/,
    /^[A-Za-z0-9]{40,}$/,
  ];
  return patterns.some(p => p.test(value));
}

// Masks value if it looks like an API key
function maskIfAPIKey(value: string): string {
  if (isLikelyAPIKey(value)) {
    return '[API key saved]';
  }
  return value;
}


interface Props {
  requirementsInput?: string;
  onStartAnalysis?: (providerName: string) => void;
  onBack: () => void;
}


interface ProviderForm {
  apiKey: string;
  model: string;
  baseUrl: string;
}

export function ProviderSelectPage({ requirementsInput = "", onStartAnalysis = () => {}, onBack }: Props) {
  const p = useParticleAnimation(6, 4, 6);
  const { isAdmin } = useAuth();
  const [providers, setProviders] = useState<{ name: string; baseUrl: string; model: string; hasKey: boolean; enabled: boolean; builtIn: boolean }[]>([]);
  const [selected, setSelected] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [savingCards, setSavingCards] = useState<Record<string, boolean>>({});
  const [error, setError] = useState<string | null>(null);
  const [showCustom, setShowCustom] = useState(false);
  const [custom, setCustom] = useState({ name: "", baseUrl: "", model: "", apiKey: "" });
  const [forms, setForms] = useState<Record<string, ProviderForm>>({});
  // Per-user vault: encrypted keys (higher priority than global)
  const [myKeys, setMyKeys] = useState<VaultEntry[]>([]);
  const [personal, setPersonal] = useState<Record<string, { apiKey: string; model: string }>>({});
  const [savingPersonal, setSavingPersonal] = useState<Record<string, boolean>>({});

  useEffect(() => {
    loadProviders();
  }, []);

  const loadProviders = async () => {
    try {
      setLoading(true);
      const list = await fetchFCCProviders();
      setProviders(list);
      const initialForms: Record<string, ProviderForm> = {};
      for (const p of list) {
        initialForms[p.name] = {
          apiKey: "",
          model: p.model || "",
          baseUrl: p.baseUrl || "",
        };
      }
      setForms(initialForms);
      const hasKey = list.find(p => p.hasKey);
      if (hasKey) setSelected(hasKey.name);
      else if (list.length > 0) setSelected(list[0].name);
      try {
        const keys = await fetchMyVaultKeys();
        setMyKeys(keys);
        const initP: Record<string, { apiKey: string; model: string }> = {};
        for (const pr of list) initP[pr.name] = { apiKey: "", model: keys.find(k => k.provider === pr.name)?.model || "" };
        setPersonal(initP);
      } catch {
        setMyKeys([]); // viewer without rights or vault disabled - panel hidden
        console.log("Vault not available or user has no access");
      }
    } catch {
      setError("Failed to load providers");
    } finally {
      setLoading(false);
    }
  };

  const handleSave = async (providerName: string) => {
    const form = forms[providerName];
    setSavingCards(prev => ({ ...prev, [providerName]: true }));
    try {
      await updateProvider(providerName, { model: form.model, baseUrl: form.baseUrl, apiKey: form.apiKey || undefined });
      await loadProviders();
    } catch {
      setError(`Failed to save provider ${providerName}`);
    } finally {
      setSavingCards(prev => ({ ...prev, [providerName]: false }));
    }
  };

  const handleSavePersonal = async (providerName: string) => {
    const personalKey = personal[providerName];
    if (!personalKey) return;
    setSavingPersonal(prev => ({ ...prev, [providerName]: true }));
    try {
      await saveVaultKey(providerName, personalKey.apiKey, personalKey.model);
      const keys = await fetchMyVaultKeys();
      setMyKeys(keys);
      await loadProviders();
    } catch (err) {
      setError(`Failed to save personal key for "${providerName}"`);
    } finally {
      setSavingPersonal(prev => ({ ...prev, [providerName]: false }));
    }
  };

  const handleDeletePersonal = async (providerName: string) => {
    setSavingPersonal(prev => ({ ...prev, [providerName]: true }));
    try {
      await deleteVaultKey(providerName);
      const keys = await fetchMyVaultKeys();
      setMyKeys(keys);
      setPersonal(prev => ({ ...prev, [providerName]: { apiKey: "", model: "" } }));
      await loadProviders();
    } catch {
      setError(`Failed to delete personal key for "${providerName}"`);
    } finally {
      setSavingPersonal(prev => ({ ...prev, [providerName]: false }));
    }
  };

  const handleAddCustom = async () => {
    if (!custom.name || !custom.baseUrl || !custom.apiKey) return;
    setSaving(true);
    try {
      await createProvider({ name: custom.name, baseUrl: custom.baseUrl, model: custom.model, apiKey: custom.apiKey });
      setCustom({ name: "", baseUrl: "", model: "", apiKey: "" });
      setShowCustom(false);
      await loadProviders();
    } catch {
      setError("Error adding provider");
    } finally {
      setSaving(false);
    }
  };

  const handleProceed = async () => {
    if (!selected) return;
    setSaving(true);
    try {
      const form = forms[selected];
      if (form?.apiKey) {
        await updateProvider(selected, { model: form.model, baseUrl: form.baseUrl, apiKey: form.apiKey });
      }
      onStartAnalysis?.(selected);
    } catch {
      setError("Error saving provider configuration");
    } finally {
      setSaving(false);
    }
  };

  const Icon = ({ name }: { name: string }) => {
    const Comp = PROVIDER_ICONS[name.toLowerCase()] || Cpu;
    return <Comp className="w-5 h-5" />;
  };

  return (
    <div className="min-h-screen flex flex-col" style={{ background: p.bg, position: "relative", overflow: "hidden" }}>
      <div dangerouslySetInnerHTML={{ __html: p.canvas }} style={{ position: "absolute", top: 0, left: 0, width: "100%", height: "100%", pointerEvents: "none" }} />
      <div className="relative z-10 max-w-2xl mx-auto px-4 py-8 w-full">
        <div className="flex items-center gap-3 mb-6">
          <button onClick={onBack} className="p-2 hover:bg-white/10 rounded-lg transition-colors cursor-pointer">
            <ArrowLeft className="w-5 h-5 text-secondary" />
          </button>
          <h1 className="text-lg font-mono font-bold text-primary tracking-tight">
            Select <span className="text-cyan-400">AI Provider</span>
          </h1>
        </div>

        {error && (
          <div className="mb-4 p-3 bg-red-950/50 border border-red-800 rounded-lg text-red-300 text-xs font-mono">
            {error}
          </div>
        )}

        {loading ? (
          <div className="flex items-center justify-center py-16">
            <div className="animate-pulse text-secondary text-sm font-mono">Loading providers...</div>
          </div>
        ) : (
          <div className="space-y-4">
            <div className="text-sm text-secondary font-mono mb-2">
              Select provider for PRD analysis or add your own
            </div>

            {providers.map((provider) => {
              const isSelected = selected === provider.name;
              const isSaving = savingCards[provider.name];
              const form = forms[provider.name] || { apiKey: "", model: provider.model || "", baseUrl: provider.baseUrl || "" };
              const mk = myKeys.find(k => k.provider === provider.name);
              const hasPersonalKey = !!mk;

              return (
                <div
                  key={provider.name}
                  onClick={() => !hasPersonalKey && setSelected(provider.name)}
                  className={`
                    relative p-4 rounded-xl border-2 transition-all cursor-pointer
                    ${isSelected
                      ? "border-emerald-500/80 bg-emerald-950/20 shadow-lg shadow-emerald-500/10"
                      : "border-panel bg-card/40 hover:border-panel/80 hover:bg-card/60"
                    }
                    ${!provider.enabled && "opacity-50"}
                  `}
                >
                  {isSelected && (
                    <div className="absolute top-2 right-2">
                      <Check className="w-4 h-4 text-emerald-500" />
                    </div>
                  )}

                  <div className="flex items-start gap-3 mb-3">
                    <div className={`p-2 rounded-lg ${isSelected ? "bg-emerald-500/20 text-emerald-400" : "bg-panel text-secondary"}`}>
                      <Icon name={provider.name} />
                    </div>
                    <div className="flex-1 min-w-0">
                      <div className="font-mono font-semibold text-primary text-sm truncate">
                        {provider.name}
                      </div>
                      <div className="flex items-center gap-2 mt-0.5">
                        {provider.hasKey ? (
                          <span className="text-[11px] font-mono text-emerald-400">&#x2713; active</span>
                        ) : provider.builtIn ? (
                          <span className="text-[11px] font-mono text-amber-400">&#x26A0; no key</span>
                        ) : (
                          <span className="text-[11px] font-mono text-red-400">&#x2717; disabled</span>
                        )}
                      </div>
                    </div>
                  </div>

                  <div className="space-y-2">
                    <div>
                      <label className="text-[10px] font-mono text-muted uppercase tracking-wide mb-1 block">API Key</label>
                      <input
                        type="password"
                        value={form.apiKey}
                        onChange={(e) => setForms(f => ({ ...f, [provider.name]: { ...f[provider.name], apiKey: e.target.value } }))}
                        placeholder={provider.hasKey ? "\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022 (replace)" : "Enter API key"}
                        className="w-full bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                        onClick={(e) => e.stopPropagation()}
                      />
                    </div>
                    <div>
                      <label className="text-[10px] font-mono text-muted uppercase tracking-wide mb-1 block">Model</label>
                      <input
                        type="text"
                        value={form.model}
                        onChange={(e) => setForms(f => ({ ...f, [provider.name]: { ...f[provider.name], model: e.target.value } }))}
                        placeholder="Model..."
                        className="w-full bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                        onClick={(e) => e.stopPropagation()}
                      />
                    </div>
                  </div>

                  <button
                    onClick={(e) => { e.stopPropagation(); handleSave(provider.name); }}
                    disabled={isSaving || (!form.apiKey && !provider.hasKey)}
                    title={!form.apiKey && !provider.hasKey ? "Enter API Key first" : "Save key and enable"}
                    className="mt-3 w-full py-2 bg-cyan-600 hover:bg-cyan-500 disabled:opacity-40 text-white text-xs font-mono rounded-lg transition-colors cursor-pointer flex items-center justify-center gap-1.5"
                  >
                    {isSaving ? "Saving..." : (provider.hasKey ? "Update" : "Save & Enable")}
                  </button>

                  {provider.builtIn && (
                    <div className="mt-2 text-[10px] font-mono text-muted/60 italic">
                      Common keys set by admin - add your personal key below for priority
                    </div>
                  )}

                  {/* My keys (per-user vault): encrypted AES-256-GCM, priority above global; plaintext never returned */}
                  {(isAdmin || hasPersonalKey) && (
                    <div className="mt-4 pt-3 border-t border-panel/50">
                      <div className="flex items-center gap-2 mb-2">
                        <Key className="w-3 h-3 text-amber-400" />
                        <span className="text-[11px] font-mono font-semibold text-amber-400">My Keys - Secure Storage</span>
                      </div>
                      <div className="text-[10px] font-mono text-muted/80 mb-3 space-y-0.5">
                        <div>Personal key used in chat with priority over common. Keys encrypted with server master-key.</div>
                        <div>Only mask displayed externally: "\u2022\u2022\u2022\u2022XXXX".</div>
                      </div>

                      {hasPersonalKey ? (
                        <div className="space-y-2">
                          <div className="flex items-center gap-2">
                            <span className="text-[10.5px] font-mono text-emerald-400" title={`Model: ${maskIfAPIKey(mk.model)}`}>
                              \u2022\u2022\u2022\u2022{mk.last4}
                            </span>
                            <span className="text-[10px] font-mono text-muted">| {maskIfAPIKey(mk.model)}</span>
                          </div>
                          <div className="flex gap-2">
                            <input
                              type="password"
                              value={personal[provider.name]?.apiKey || ""}
                              onChange={(e) => setPersonal(p => ({ ...p, [provider.name]: { ...p[provider.name], apiKey: e.target.value } }))}
                              placeholder={mk ? "Replace personal key..." : "Personal API key..."}
                              className="flex-1 bg-input border border-panel/80 rounded px-2 py-1.5 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                              onClick={(e) => e.stopPropagation()}
                            />
                            <input
                              type="text"
                              value={personal[provider.name]?.model || ""}
                              onChange={(e) => setPersonal(p => ({ ...p, [provider.name]: { ...p[provider.name], model: e.target.value } }))}
                              placeholder={`Model (default: ${provider.model || "-"})`}
                              className="flex-1 bg-input border border-panel/80 rounded px-2 py-1.5 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                              onClick={(e) => e.stopPropagation()}
                            />
                          </div>
                          <div className="flex gap-2">
                            <button
                              onClick={(e) => { e.stopPropagation(); handleSavePersonal(provider.name); }}
                              disabled={savingPersonal[provider.name]}
                              className="flex-1 py-1.5 bg-emerald-600 hover:bg-emerald-500 disabled:opacity-50 text-white text-[11px] font-mono rounded transition-colors cursor-pointer"
                            >
                              {savingPersonal[provider.name] ? "..." : mk ? "Replace" : "Save"}
                            </button>
                            <button
                              onClick={(e) => { e.stopPropagation(); handleDeletePersonal(provider.name); }}
                              disabled={savingPersonal[provider.name]}
                              title="Delete my key and return to global"
                              className="px-3 py-1.5 text-red-400 hover:text-red-300 text-[11px] font-mono rounded border border-red-900/50 hover:border-red-700 transition-colors cursor-pointer"
                            >
                              <Trash2 className="w-3 h-3" />
                            </button>
                          </div>
                        </div>
                      ) : (
                        <div className="space-y-2">
                          <input
                            type="password"
                            value={personal[provider.name]?.apiKey || ""}
                            onChange={(e) => setPersonal(p => ({ ...p, [provider.name]: { ...p[provider.name], apiKey: e.target.value } }))}
                            placeholder="Personal API key..."
                            className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                            onClick={(e) => e.stopPropagation()}
                          />
                          <input
                            type="text"
                            value={personal[provider.name]?.model || ""}
                            onChange={(e) => setPersonal(p => ({ ...p, [provider.name]: { ...p[provider.name], model: e.target.value } }))}
                            placeholder={`Model (default: ${provider.model || "-"})`}
                            className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                            onClick={(e) => e.stopPropagation()}
                          />
                          <button
                            onClick={(e) => { e.stopPropagation(); handleSavePersonal(provider.name); }}
                            disabled={savingPersonal[provider.name] || !personal[provider.name]?.apiKey}
                            className="w-full py-1.5 bg-amber-600 hover:bg-amber-500 disabled:opacity-50 text-white text-[11px] font-mono rounded transition-colors cursor-pointer"
                          >
                            {savingPersonal[provider.name] ? "Saving..." : "Save Personal Key"}
                          </button>
                        </div>
                      )}
                    </div>
                  )}
                </div>
              );
            })}

            {/* Custom provider */}
            {showCustom ? (
                <div className="p-4 rounded-xl border-2 border-dashed border-panel bg-card/40 space-y-3">
                  <h3 className="text-xs font-mono font-semibold text-cyan-300 mb-3">New Provider</h3>
                  <input
                    type="text"
                    value={custom.name}
                    onChange={(e) => setCustom(c => ({ ...c, name: e.target.value }))}
                    placeholder="Name (e.g. my-llm)"
                    className="w-full bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                  />
                  <input
                    type="text"
                    value={custom.baseUrl}
                    onChange={(e) => setCustom(c => ({ ...c, baseUrl: e.target.value }))}
                    placeholder="Base URL (https://api.example.com/v1)"
                    className="w-full bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                  />
                  <input
                    type="text"
                    value={custom.model}
                    onChange={(e) => setCustom(c => ({ ...c, model: e.target.value }))}
                    placeholder="Model (gpt-4o)"
                    className="w-full bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                  />
                  <input
                    type="password"
                    value={custom.apiKey}
                    onChange={(e) => setCustom(c => ({ ...c, apiKey: e.target.value }))}
                    placeholder="API Key"
                    className="w-full bg-input border border-panel/80 rounded px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                  />
                  <div className="flex gap-2 mt-3">
                    <button
                      onClick={handleAddCustom}
                      disabled={saving || !custom.name || !custom.baseUrl || !custom.apiKey}
                      className="px-4 py-2 bg-cyan-600 hover:bg-cyan-500 disabled:opacity-50 text-white text-xs font-mono rounded-lg transition-colors cursor-pointer"
                    >
                      {saving ? "Saving..." : "Save"}
                    </button>
                    <button
                      onClick={() => setShowCustom(false)}
                      className="px-4 py-2 text-xs font-mono text-secondary hover:text-primary transition-colors cursor-pointer"
                    >
                      Cancel
                    </button>
                  </div>
                </div>
              ) : (
                <button
                  onClick={() => setShowCustom(true)}
                  className="p-4 rounded-xl border-2 border-dashed border-panel bg-card/40 hover:border-cyan-500/40 hover:bg-cyan-950/5 transition-all flex items-center justify-center gap-2 text-secondary hover:text-cyan-300 cursor-pointer"
                >
                  <Plus className="w-4 h-4" />
                  <span className="text-xs font-mono">Add Custom Provider</span>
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
            <ArrowLeft className="w-3.5 h-3.5" /> Back
          </button>
          <div className="flex items-center gap-2">
            <span className="text-[12.5px] font-mono text-muted">
              {requirementsInput.length > 100
                ? `PRD: ${requirementsInput.slice(0, 100)}...`
                : `PRD: ${requirementsInput || "-"}`}
            </span>
            <button
              onClick={handleProceed}
              disabled={!selected || saving || loading}
              className="px-5 py-2.5 bg-accent hover:opacity-80 disabled:opacity-40 dark:text-white text-heading rounded-lg text-xs font-bold tracking-wider uppercase shadow-lg transition-all flex items-center gap-1.5 group cursor-pointer border border-accent/30 whitespace-nowrap"
            >
              {saving ? "Saving..." : "Next"}
              <ArrowRight className="w-4 h-4 transition-transform group-hover:translate-x-1" />
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}