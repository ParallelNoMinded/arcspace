import { useState } from "react";
import { Shield } from "lucide-react";
import { gpuCalcApi as api } from "../../services/gpuCalcApi";

export function ReserveN1Tab() {
  const [baseReplicas, setBaseReplicas] = useState(2);
  const [gpuPerReplica, setGpuPerReplica] = useState(2);
  const [pricePerGPUHour, setPricePerGPUHour] = useState(450);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [reserve, setReserve] = useState<any>(null);

  const handleCalculate = async () => {
    setLoading(true);
    setError("");
    try {
      const result = await api.reserveN1({
        baseReplicas,
        gpuPerReplica,
        pricePerGPUHour,
      });
      setReserve(result);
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
          <Shield className="w-4 h-4 text-teal-400" />
          Резерв N+1
        </h3>

        <div className="grid grid-cols-2 gap-4">
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">Базовые реплики</label>
            <input
              type="number"
              value={baseReplicas}
              onChange={(e) => setBaseReplicas(parseInt(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">GPU на реплику</label>
            <input
              type="number"
              value={gpuPerReplica}
              onChange={(e) => setGpuPerReplica(parseInt(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
          <div className="col-span-2">
            <label className="text-xs font-medium text-secondary mb-1 block">Цена за GPU-час (₽)</label>
            <input
              type="number"
              step="0.01"
              value={pricePerGPUHour}
              onChange={(e) => setPricePerGPUHour(parseFloat(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
        </div>

        <button
          onClick={handleCalculate}
          disabled={loading}
          className="mt-4 w-full py-2.5 px-4 bg-teal-500 hover:bg-teal-400 disabled:bg-slate-700 text-slate-950 font-bold rounded-xl transition"
        >
          {loading ? "Расчёт..." : "Рассчитать резерв"}
        </button>

        {error && (
          <div className="mt-4 bg-red-950/40 border border-red-500/50 rounded-lg p-3 text-red-200 text-xs">
            {error}
          </div>
        )}
      </div>

      {reserve && (
        <div className="bg-gradient-to-br from-slate-800 to-slate-900 border border-teal-500/40 rounded-2xl p-6 shadow-xl">
          <div className="text-xs font-bold text-teal-400 tracking-wider uppercase">
            Резерв N+1
          </div>
          <div className="text-2xl font-extrabold text-heading mt-1">
            {reserve.totalReplicas} реплик
          </div>
          <div className="text-sm text-muted mt-2">
            {reserve.verdict}
          </div>
          <div className="grid grid-cols-2 gap-3 mt-4 pt-4 border-t border-panel">
            <div>
              <div className="text-[11px] text-muted">Базовые реплики</div>
              <div className="text-sm text-primary">{reserve.baseReplicas}</div>
            </div>
            <div>
              <div className="text-[11px] text-muted">Резервные реплики</div>
              <div className="text-sm text-primary">{reserve.reserveReplicas}</div>
            </div>
            <div>
              <div className="text-[11px] text-muted">Дополнительные GPU</div>
              <div className="text-sm text-primary">{reserve.additionalGpus}</div>
            </div>
            <div>
              <div className="text-[11px] text-muted">Дополнительная стоимость</div>
              <div className="text-sm text-primary">{reserve.additionalCost.toLocaleString("ru-RU")} ₽/мес</div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}