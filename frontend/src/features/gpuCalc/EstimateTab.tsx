import { useState } from "react";
import { Calculator } from "lucide-react";
import { gpuCalcApi as api } from "../../services/gpuCalcApi";

export function EstimateTab() {
  const [modelName, setModelName] = useState("Llama 3 70B");
  const [totalGpus, setTotalGpus] = useState(4);
  const [replicas, setReplicas] = useState(2);
  const [provider, setProvider] = useState("Cloud.ru");
  const [platform, setPlatform] = useState("CI2");
  const [pricePerHour, setPricePerHour] = useState(450);
  const [requestsPerMonth, setRequestsPerMonth] = useState(43200000);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [estimate, setEstimate] = useState<any>(null);

  const handleEstimate = async () => {
    setLoading(true);
    setError("");
    try {
      const result = await api.estimate({
        modelName,
        totalGpus,
        replicas,
        provider,
        platform,
        pricePerHour,
        requestsPerMonth,
      });
      setEstimate(result);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="space-y-6">
      <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
        <h3 className="text-sm font-semibold text-primary flex items-center gap-2 mb-4">
          <Calculator className="w-4 h-4 text-teal-400" />
          Расчёт сметы
        </h3>

        <div className="grid grid-cols-2 gap-4">
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">Модель</label>
            <input
              type="text"
              value={modelName}
              onChange={(e) => setModelName(e.target.value)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">Всего GPU</label>
            <input
              type="number"
              value={totalGpus}
              onChange={(e) => setTotalGpus(parseInt(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">Реплики</label>
            <input
              type="number"
              value={replicas}
              onChange={(e) => setReplicas(parseInt(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">Провайдер</label>
            <select
              value={provider}
              onChange={(e) => setProvider(e.target.value)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            >
              <option value="Cloud.ru">Cloud.ru</option>
              <option value="Yandex Cloud">Yandex Cloud</option>
              <option value="on-prem">On-prem</option>
            </select>
          </div>
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">Платформа</label>
            <input
              type="text"
              value={platform}
              onChange={(e) => setPlatform(e.target.value)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">Цена за час (₽)</label>
            <input
              type="number"
              step="0.01"
              value={pricePerHour}
              onChange={(e) => setPricePerHour(parseFloat(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
          <div className="col-span-2">
            <label className="text-xs font-medium text-secondary mb-1 block">Запросов в месяц</label>
            <input
              type="number"
              value={requestsPerMonth}
              onChange={(e) => setRequestsPerMonth(parseInt(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
        </div>

        <button
          onClick={handleEstimate}
          disabled={loading}
          className="mt-4 w-full py-2.5 px-4 bg-teal-500 hover:bg-teal-400 disabled:bg-slate-700 text-slate-950 font-bold rounded-xl transition"
        >
          {loading ? "Расчёт..." : "Рассчитать смету"}
        </button>

        {error && (
          <div className="mt-4 bg-red-950/40 border border-red-500/50 rounded-lg p-3 text-red-200 text-xs">
            {error}
          </div>
        )}
      </div>

      {estimate && (
        <div className="bg-gradient-to-br from-slate-800 to-slate-900 border border-teal-500/40 rounded-2xl p-6 shadow-xl">
          <div className="text-xs font-bold text-teal-400 tracking-wider uppercase">
            Смета
          </div>
          <div className="text-2xl font-extrabold text-heading mt-1">
            {estimate.pricePerMonth.toLocaleString("ru-RU")} ₽/мес
          </div>
          <div className="text-sm text-muted mt-2">
            {estimate.pricePer1000Reqs.toFixed(2)} ₽ за 1000 запросов
          </div>
          <div className="grid grid-cols-2 gap-3 mt-4 pt-4 border-t border-panel">
            <div>
              <div className="text-[11px] text-muted">Конфигурация</div>
              <div className="text-sm text-primary">{estimate.configuration}</div>
            </div>
            <div>
              <div className="text-[11px] text-muted">Провайдер</div>
              <div className="text-sm text-primary">{estimate.provider} {estimate.platform}</div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}