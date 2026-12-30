import { useState } from "react";
import { Layers } from "lucide-react";
import { gpuCalcApi as api } from "../../services/gpuCalcApi";

export function CompareModesTab() {
  const [modelName, setModelName] = useState("Llama 3 70B");
  const [totalGpus, setTotalGpus] = useState(4);
  const [replicas, setReplicas] = useState(2);
  const [requestsPerMonth, setRequestsPerMonth] = useState(43200000);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [comparison, setComparison] = useState<any>(null);

  const handleCompare = async () => {
    setLoading(true);
    setError("");
    try {
      const result = await api.compareModes({
        modelName,
        totalGpus,
        replicas,
        requestsPerMonth,
        offers: [],
      });
      setComparison(result);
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
          <Layers className="w-4 h-4 text-teal-400" />
          Сравнение режимов обработки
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
          onClick={handleCompare}
          disabled={loading}
          className="mt-4 w-full py-2.5 px-4 bg-teal-500 hover:bg-teal-400 disabled:bg-slate-700 text-slate-950 font-bold rounded-xl transition"
        >
          {loading ? "Сравнение..." : "Сравнить режимы"}
        </button>

        {error && (
          <div className="mt-4 bg-red-950/40 border border-red-500/50 rounded-lg p-3 text-red-200 text-xs">
            {error}
          </div>
        )}
      </div>

      {comparison && (
        <div className="space-y-4">
          <div className="bg-gradient-to-br from-slate-800 to-slate-900 border border-teal-500/40 rounded-2xl p-6 shadow-xl">
            <div className="text-xs font-bold text-teal-400 tracking-wider uppercase">
              Лучший режим: {comparison.bestMode}
            </div>
            <div className="text-2xl font-extrabold text-heading mt-1">
              Экономия {comparison.savingsPercent.toFixed(1)}%
            </div>
            <div className="text-sm text-muted mt-2">
              {comparison.savingsRub.toLocaleString("ru-RU")} ₽/мес относительно базового режима
            </div>
          </div>

          <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
            <h4 className="text-sm font-semibold text-primary mb-3">Все режимы</h4>
            <div className="overflow-x-auto">
              <table className="w-full text-xs">
                <thead>
                  <tr className="text-secondary border-b border-panel">
                    <th className="text-left py-2">Режим</th>
                    <th className="text-right py-2">Реплики</th>
                    <th className="text-right py-2">GPU</th>
                    <th className="text-right py-2">₽/мес</th>
                    <th className="text-right py-2">RPS</th>
                    <th className="text-right py-2">Эффективность</th>
                  </tr>
                </thead>
                <tbody>
                  {comparison.comparisonModes.map((mode: any, idx: number) => (
                    <tr key={idx} className="border-b border-panel/50">
                      <td className="py-2 text-primary">{mode.modeName}</td>
                      <td className="py-2 text-right text-secondary">{mode.replicas}</td>
                      <td className="py-2 text-right text-secondary">{mode.totalGpus}</td>
                      <td className="py-2 text-right text-primary">{mode.pricePerMonth.toLocaleString("ru-RU")}</td>
                      <td className="py-2 text-right text-secondary">{mode.throughputRps.toFixed(1)}</td>
                      <td className="py-2 text-right text-secondary">{(mode.efficiency * 100).toFixed(0)}%</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}