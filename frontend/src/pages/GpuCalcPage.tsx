import { useState, useEffect } from "react";
import * as api from "../services/gpuCalcApi";
import type { LLMModel, GpuHardware, SizingResult, ModelInput, GpuInput } from "../types";

type CalcTab = "calc" | "models" | "gpus" | "hf";

export function GpuCalcPage() {
  const [tab, setTab] = useState<CalcTab>("calc");

  return (
    <div className="p-6 w-full">
      <h2 className="text-sm font-bold text-primary font-mono mb-4">GPU Калькулятор</h2>
      <div className="flex gap-2 mb-4 flex-wrap">
        {(["calc", "models", "gpus", "hf"] as CalcTab[]).map((t) => (
          <button
            key={t}
            onClick={() => setTab(t)}
            className={`px-3 py-1.5 text-xs font-mono rounded border transition-colors ${
              tab === t
                ? "bg-cyan-950/30 border-cyan-700/50 text-cyan-300"
                : "border-subtle text-secondary hover:text-primary"
            }`}
          >
            {t === "calc" ? "Расчёт" : t === "models" ? "Модели" : t === "gpus" ? "GPU" : "HF Import"}
          </button>
        ))}
      </div>
      {tab === "calc" && <CalculatorTab />}
      {tab === "models" && <ModelsTab />}
      {tab === "gpus" && <GPUsTab />}
      {tab === "hf" && <HFImportTab />}
    </div>
  );
}

function CalculatorTab() {
  const [models, setModels] = useState<LLMModel[]>([]);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [targetRps, setTargetRps] = useState(10);
  const [avgLatency, setAvgLatency] = useState(0.5);
  const [ctxLen, setCtxLen] = useState(8192);
  const [quant, setQuant] = useState(4);
  const [outputTokens, setOutputTokens] = useState(512);
  const [useModelDefaults, setUseModelDefaults] = useState(true);
  const [results, setResults] = useState<SizingResult[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    api.listModels().then(setModels).catch(() => {});
  }, []);

  const selectedModels = models.filter(m => selectedIds.includes(m.id));

  const applyDefaults = () => {
    if (selectedModels.length === 1) {
      const m = selectedModels[0];
      if (useModelDefaults) {
        setTargetRps(m.default_rps || 10);
        setAvgLatency(m.default_latency || 0.5);
        setCtxLen(m.default_context_len || 8192);
      }
    }
  };

  useEffect(() => { applyDefaults(); }, [selectedIds.join(","), useModelDefaults]);

  const handleCalc = async () => {
    setLoading(true);
    setError("");
    try {
      const res = await api.calculate({
        model_ids: selectedIds.length > 0 ? selectedIds : models.map((m) => m.id),
        target_rps: targetRps,
        avg_latency: avgLatency,
        context_length: ctxLen,
        quant: quant,
        output_tokens: outputTokens,
      });
      setResults(res);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  };

  const toggleModel = (id: string) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    );
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2 mb-2">
        {models.map((m) => (
          <label key={m.id} className="flex items-center gap-1.5 text-xs font-mono text-secondary cursor-pointer">
            <input
              type="checkbox"
              checked={selectedIds.includes(m.id)}
              onChange={() => toggleModel(m.id)}
              className="accent-cyan-500"
            />
            {m.name}
          </label>
        ))}
      </div>
      <div className="grid grid-cols-5 gap-3">
        <label className="flex flex-col gap-1 text-xs font-mono text-secondary">
          Target RPS
          <input type="number" value={targetRps} onChange={(e) => { setTargetRps(+e.target.value); setUseModelDefaults(false); }} className="bg-panel border border-subtle rounded px-2 py-1 text-primary" />
        </label>
        <label className="flex flex-col gap-1 text-xs font-mono text-secondary">
          Avg latency (s)
          <input type="number" step={0.1} value={avgLatency} onChange={(e) => { setAvgLatency(+e.target.value); setUseModelDefaults(false); }} className="bg-panel border border-subtle rounded px-2 py-1 text-primary" />
        </label>
        <label className="flex flex-col gap-1 text-xs font-mono text-secondary">
          Длина контекста
          <input type="number" value={ctxLen} onChange={(e) => { setCtxLen(+e.target.value); setUseModelDefaults(false); }} className="bg-panel border border-subtle rounded px-2 py-1 text-primary" />
        </label>
        <label className="flex flex-col gap-1 text-xs font-mono text-secondary">
          Quant (bits)
          <select value={quant} onChange={(e) => setQuant(+e.target.value)} className="bg-panel border border-subtle rounded px-2 py-1 text-primary">
            <option value={4}>INT4</option>
            <option value={8}>INT8</option>
            <option value={16}>FP16</option>
          </select>
        </label>
        <label className="flex flex-col gap-1 text-xs font-mono text-secondary">
          Токенов в ответе
          <input type="number" value={outputTokens} onChange={(e) => { setOutputTokens(+e.target.value); setUseModelDefaults(false); }} className="bg-panel border border-subtle rounded px-2 py-1 text-primary" title="Длина ответа в токенах — определяет требуемую decode-скорость GPU (RPS × токенов = токенов/сек)" />
        </label>
      </div>
      <div className="flex items-center gap-3">
        <button
          onClick={handleCalc}
          disabled={loading}
          className="px-4 py-2 text-xs font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30 transition-colors disabled:opacity-40"
        >
          {loading ? "Расчёт..." : "Рассчитать"}
        </button>
        {selectedModels.length === 1 && (
          <label className="flex items-center gap-1.5 text-[12.5px] font-mono text-muted cursor-pointer">
            <input type="checkbox" checked={useModelDefaults} onChange={() => setUseModelDefaults(s => !s)} className="accent-cyan-500" />
            Использовать дефолты модели
          </label>
        )}
      </div>
      {error && <p className="text-xs font-mono text-red-400">{error}</p>}
      {results && (
        <div>
          <p className="text-[11px] font-mono text-muted mb-2 max-w-4xl">
            Модель двухкритериальная. VRAM: веса/N + KV-кэш × батч/N + overhead — ограничивает батч реплики (max batch). Скорость: decode ток/с ≈ BW / (веса/(N·B) + KV/N) — ограничивает RPS. Latency при фиксированном RPS растит одновременные запросы (закон Литтла: L = RPS·latency), а не VRAM одной GPU — масштабирование идёт репликами.
          </p>
          <div className="overflow-x-auto">
          <table className="w-full text-xs font-mono border-collapse">
            <thead>
              <tr className="text-secondary border-b border-subtle">
                <th className="text-left py-1 pr-2">Модель</th>
                <th className="text-right px-2" title="VRAM одной GPU реплики: веса/N + KV×батч/N + overhead">VRAM</th>
                <th className="text-right px-2" title="KV-кэш одного запроса (ctx)">KV/запр</th>
                <th className="text-right px-2" title="Потолок батча по VRAM реплики">Батч макс</th>
                <th className="text-right px-2" title="Decode-скорость реплики (токенов/сек)">Ток/с</th>
                <th className="text-right px-2" title="RPS реплики при заданной длине ответа">RPS макс</th>
                <th className="text-right px-2" title="Число реплик: масштабирование по конкурентности и RPS">Реплик</th>
                <th className="text-right px-2" title="Батч на реплику">Батч/репл</th>
                <th className="text-right px-2">vCPU</th>
                <th className="text-right px-2">RAM</th>
                <th className="text-left px-2">GPU</th>
                <th className="text-right px-2">Lat (s)</th>
                <th className="text-right px-2">Quant</th>
              </tr>
            </thead>
            <tbody>
              {results.map((r, i) => (
                <tr key={i} className="border-b border-subtle/50">
                  <td className="py-1 pr-2 text-primary">{r.model_name}</td>
                  <td className="text-right px-2 text-muted">{r.vram_gb.toFixed(1)} GB</td>
                  <td className="text-right px-2 text-amber-400">{r.kv_per_seq_gb.toFixed(2)} GB</td>
                  <td className="text-right px-2 text-muted">{r.max_batch_by_vram}</td>
                  <td className="text-right px-2 text-muted">{r.tokens_per_sec_per_gpu.toFixed(0)}</td>
                  <td className={`text-right px-2 ${r.rps_capacity_per_gpu < targetRps ? "text-amber-400" : "text-emerald-400"}`}>{r.rps_capacity_per_gpu.toFixed(1)}</td>
                  <td className="text-right px-2 text-muted">{r.replicas}</td>
                  <td className="text-right px-2 text-muted">{r.batch_per_gpu}</td>
                  <td className="text-right px-2 text-muted">{r.vcpu}</td>
                  <td className="text-right px-2 text-muted">{r.ram_gb.toFixed(0)} GB</td>
                  <td className="px-2 text-cyan-300">{r.gpu}</td>
                  <td className="text-right px-2 text-muted">{r.avg_latency.toFixed(2)}</td>
                  <td className="text-right px-2 text-muted">INT{r.quant}</td>
                </tr>
              ))}
            </tbody>
          </table>
          </div>
        </div>
      )}
    </div>
  );
}

function HFImportTab() {
  const [url, setUrl] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [imported, setImported] = useState<ModelInput | null>(null);

  const handleFetch = async () => {
    setLoading(true);
    setError("");
    setImported(null);
    try {
      const result = await api.hfImport(url.trim());
      setImported(result);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  };

  const handleSave = async () => {
    if (!imported) return;
    try {
      await api.createModel(imported);
      setImported(null);
      setUrl("");
      alert("Модель сохранена");
    } catch (e: any) {
      alert(e.message);
    }
  };

  return (
    <div className="space-y-4 max-w-xl">
      <div className="flex gap-2 items-end">
        <div className="flex-1 flex flex-col gap-1">
          <label className="text-[12.5px] font-mono text-secondary">Ссылка на модель HuggingFace</label>
          <input
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="https://huggingface.co/Qwen/Qwen3.6-35B-A3B"
            className="w-full bg-panel border border-subtle rounded px-2 py-1.5 text-xs font-mono text-primary outline-none focus:border-cyan-700"
          />
        </div>
        <button
          onClick={handleFetch}
          disabled={loading || !url.trim()}
          className="px-3 py-1.5 text-xs font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30 transition-colors disabled:opacity-40"
        >
          {loading ? "Загрузка..." : "Загрузить с HF"}
        </button>
      </div>

      {error && <p className="text-xs font-mono text-red-400">{error}</p>}

      {imported && (
        <div className="border border-subtle rounded p-4 space-y-3">
          <p className="text-xs font-mono font-bold text-primary">Извлечённые параметры</p>
          <div className="grid grid-cols-2 gap-x-4 gap-y-2 text-xs font-mono">
            <span className="text-secondary">Название:</span><span className="text-primary">{imported.name}</span>
            <span className="text-secondary">Параметры:</span><span className="text-primary">{imported.params.toLocaleString()}</span>
            <span className="text-secondary">Слоёв:</span><span className="text-primary">{imported.layers}</span>
            <span className="text-secondary">KV heads:</span><span className="text-primary">{imported.kv_heads}</span>
            <span className="text-secondary">Head dim:</span><span className="text-primary">{imported.head_dim}</span>
            <span className="text-secondary">URL:</span><span className="text-primary truncate">{imported.url}</span>
          </div>
          <button
            onClick={handleSave}
            className="px-3 py-1.5 text-xs font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30 transition-colors"
          >
            Сохранить модель
          </button>
        </div>
      )}
    </div>
  );
}

function ModelsTab() {
  const [models, setModels] = useState<LLMModel[]>([]);
  const [edit, setEdit] = useState<ModelInput>({
    name: "", params: 0, layers: 0, kv_heads: 0, head_dim: 128, url: "",
    default_rps: 10, default_latency: 0.5, default_context_len: 8192,
  });
  const [editingId, setEditingId] = useState<string | null>(null);

  useEffect(() => { api.listModels().then(setModels); }, []);

  const refresh = () => api.listModels().then(setModels);

  const handleSave = async () => {
    try {
      if (editingId) {
        await api.updateModel(editingId, edit);
      } else {
        await api.createModel(edit);
      }
      setEdit({ name: "", params: 0, layers: 0, kv_heads: 0, head_dim: 128, url: "", default_rps: 10, default_latency: 0.5, default_context_len: 8192 });
      setEditingId(null);
      refresh();
    } catch (e: any) {
      alert(e.message);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await api.deleteModel(id);
      refresh();
    } catch (e: any) {
      alert(e.message);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2 items-end">
        <input placeholder="Name" value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-20" />
        <input type="number" placeholder="Params" value={edit.params || ""} onChange={(e) => setEdit({ ...edit, params: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-20" />
        <input type="number" placeholder="Layers" value={edit.layers || ""} onChange={(e) => setEdit({ ...edit, layers: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" />
        <input type="number" placeholder="KV" value={edit.kv_heads || ""} onChange={(e) => setEdit({ ...edit, kv_heads: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" />
        <input type="number" placeholder="Head" value={edit.head_dim || ""} onChange={(e) => setEdit({ ...edit, head_dim: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" />
        <input type="number" placeholder="RPS" value={edit.default_rps || ""} onChange={(e) => setEdit({ ...edit, default_rps: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" title="Default RPS" />
        <input type="number" step={0.1} placeholder="Lat" value={edit.default_latency || ""} onChange={(e) => setEdit({ ...edit, default_latency: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" title="Default latency (s)" />
        <input type="number" placeholder="Ctx" value={edit.default_context_len || ""} onChange={(e) => setEdit({ ...edit, default_context_len: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" title="Default context length" />
        <input placeholder="URL" value={edit.url} onChange={(e) => setEdit({ ...edit, url: e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-32" />
        <button onClick={handleSave} className="px-3 py-1.5 text-xs font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30">
          {editingId ? "Update" : "Create"}
        </button>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-xs font-mono border-collapse">
          <thead>
            <tr className="text-secondary border-b border-subtle">
              <th className="text-left py-1 pr-2">Name</th>
              <th className="text-right px-2">Params</th>
              <th className="text-right px-2">L</th>
              <th className="text-right px-2">KV</th>
              <th className="text-right px-2">Head</th>
              <th className="text-right px-2">RPS</th>
              <th className="text-right px-2">Lat</th>
              <th className="text-right px-2">Ctx</th>
              <th className="text-left px-2">URL</th>
              <th className="text-right pl-2">A</th>
            </tr>
          </thead>
          <tbody>
            {models.map((m) => (
              <tr key={m.id} className="border-b border-subtle/50">
                <td className="py-1 pr-2 text-primary">{m.name}</td>
                <td className="text-right px-2 text-muted">{m.params.toLocaleString()}</td>
                <td className="text-right px-2 text-muted">{m.layers}</td>
                <td className="text-right px-2 text-muted">{m.kv_heads}</td>
                <td className="text-right px-2 text-muted">{m.head_dim}</td>
                <td className="text-right px-2 text-muted">{m.default_rps}</td>
                <td className="text-right px-2 text-muted">{m.default_latency.toFixed(1)}</td>
                <td className="text-right px-2 text-muted">{m.default_context_len}</td>
                <td className="px-2 text-muted truncate max-w-[120px]">{m.url}</td>
                <td className="text-right pl-2">
                  <button onClick={() => { setEdit({ name: m.name, params: m.params, layers: m.layers, kv_heads: m.kv_heads, head_dim: m.head_dim, url: m.url, default_rps: m.default_rps, default_latency: m.default_latency, default_context_len: m.default_context_len }); setEditingId(m.id); }} className="text-cyan-400 hover:text-cyan-300 mr-2">E</button>
                  <button onClick={() => handleDelete(m.id)} className="text-red-400 hover:text-red-300">D</button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function GPUsTab() {
  const [gpus, setGpus] = useState<GpuHardware[]>([]);
  const [edit, setEdit] = useState<GpuInput>({ name: "", vram_gb: 24, bandwidth_gb_s: 1000 });
  const [editingId, setEditingId] = useState<string | null>(null);

  useEffect(() => { api.listGPUs().then(setGpus); }, []);

  const refresh = () => api.listGPUs().then(setGpus);

  const handleSave = async () => {
    try {
      if (editingId) {
        await api.updateGPU(editingId, edit);
      } else {
        await api.createGPU(edit);
      }
      setEdit({ name: "", vram_gb: 24, bandwidth_gb_s: 1000 });
      setEditingId(null);
      refresh();
    } catch (e: any) {
      alert(e.message);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await api.deleteGPU(id);
      refresh();
    } catch (e: any) {
      alert(e.message);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2 items-end">
        <input placeholder="Name" value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-48" />
        <input type="number" placeholder="VRAM GB" value={edit.vram_gb || ""} onChange={(e) => setEdit({ ...edit, vram_gb: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-20" />
        <input type="number" placeholder="BW GB/s" value={edit.bandwidth_gb_s || ""} onChange={(e) => setEdit({ ...edit, bandwidth_gb_s: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-24" title="Пропускная способность памяти (ГБ/с): RTX 3090/4090 ≈ 936/1008, A6000 ≈ 768, L40S ≈ 864, A100 80GB ≈ 2039, H100 ≈ 3350" />
        <button onClick={handleSave} className="px-3 py-1.5 text-xs font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30">
          {editingId ? "Update" : "Create"}
        </button>
      </div>
      <table className="w-full text-xs font-mono border-collapse">
        <thead>
          <tr className="text-secondary border-b border-subtle">
            <th className="text-left py-1 pr-2">Name</th>
            <th className="text-right px-2">VRAM GB</th>
            <th className="text-right px-2" title="Пропускная способность памяти — используется в throughput-расчёте калькулятора">BW GB/s</th>
            <th className="text-right pl-2">Actions</th>
          </tr>
        </thead>
        <tbody>
          {gpus.map((g) => (
            <tr key={g.id} className="border-b border-subtle/50">
              <td className="py-1 pr-2 text-primary">{g.name}</td>
              <td className="text-right px-2 text-muted">{g.vram_gb}</td>
              <td className="text-right px-2 text-muted">{g.bandwidth_gb_s}</td>
              <td className="text-right pl-2">
                <button onClick={() => { setEdit({ name: g.name, vram_gb: g.vram_gb, bandwidth_gb_s: g.bandwidth_gb_s }); setEditingId(g.id); }} className="text-cyan-400 hover:text-cyan-300 mr-2">E</button>
                <button onClick={() => handleDelete(g.id)} className="text-red-400 hover:text-red-300">D</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
