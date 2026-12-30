import { useState } from "react";
import { Activity } from "lucide-react";
import { gpuCalcApi as api } from "../../services/gpuCalcApi";

export function SensitivityTab() {
  const [baseRps, setBaseRps] = useState(10);
  const [baseReplicas, setBaseReplicas] = useState(2);
  const [pricePerMonth, setPricePerMonth] = useState(1314900);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [analysis, setAnalysis] = useState<any>(null);

  const handleAnalyze = async () => {
    setLoading(true);
    setError("");
    try {
      const result = await api.sensitivity({
        baseRps,
        baseReplicas,
        pricePerMonth,
      });
      setAnalysis(result);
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
          <Activity className="w-4 h-4 text-teal-400" />
          Анализ чувствительности
        </h3>

        <div className="grid grid-cols-2 gap-4">
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">Базовый RPS</label>
            <input
              type="number"
              step="0.1"
              value={baseRps}
              onChange={(e) => setBaseRps(parseFloat(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
          <div>
            <label className="text-xs font-medium text-secondary mb-1 block">Базовые реплики</label>
            <input
              type="number"
              value={baseReplicas}
              onChange={(e) => setBaseReplicas(parseInt(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
          <div className="col-span-2">
            <label className="text-xs font-medium text-secondary mb-1 block">Стоимость ₽/мес</label>
            <input
              type="number"
              value={pricePerMonth}
              onChange={(e) => setPricePerMonth(parseInt(e.target.value) || 0)}
              className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
            />
          </div>
        </div>

        <button
          onClick={handleAnalyze}
          disabled={loading}
          className="mt-4 w-full py-2.5 px-4 bg-teal-500 hover:bg-teal-400 disabled:bg-slate-700 text-slate-950 font-bold rounded-xl transition"
        >
          {loading ? "Анализ..." : "Проанализировать чувствительность"}
        </button>

        {error && (
          <div className="mt-4 bg-red-950/40 border border-red-500/50 rounded-lg p-3 text-red-200 text-xs">
            {error}
          </div>
        )}
      </div>

      {analysis && (
        <div className="space-y-4">
          <div className="bg-gradient-to-br from-slate-800 to-slate-900 border border-teal-500/40 rounded-2xl p-6 shadow-xl">
            <div className="text-xs font-bold text-teal-400 tracking-wider uppercase">
              Максимальная нагрузка
            </div>
            <div className="text-2xl font-extrabold text-heading mt-1">
              {analysis.maxLoadRps.toFixed(1)} RPS
            </div>
            <div className="text-sm text-muted mt-2">
              Узкое место: {analysis.bottleneck}
            </div>
          </div>

          <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
            <h4 className="text-sm font-semibold text-primary mb-3">Сценарии</h4>
            <div className="overflow-x-auto">
              <table className="w-full text-xs">
                <thead>
                  <tr className="text-secondary border-b border-panel">
                    <th className="text-left py-2">Сценарий</th>
                    <th className="text-right py-2">Множитель</th>
                    <th className="text-right py-2">Требуемый RPS</th>
                    <th className="text-right py-2">Фактический RPS</th>
                    <th className="text-right py-2">Реплики</th>
                    <th className="text-right py-2">₽/мес</th>
                    <th className="text-right py-2">Выполнимо</th>
                  </tr>
                </thead>
                <tbody>
                  {analysis.scenarios.map((scenario: any, idx: number) => (
                    <tr key={idx} className="border-b border-panel/50">
                      <td className="py-2 text-primary">{scenario.name}</td>
                      <td className="py-2 text-right text-secondary">{scenario.multiplier.toFixed(2)}×</td>
                      <td className="py-2 text-right text-secondary">{scenario.requiredRps.toFixed(1)}</td>
                      <td className="py-2 text-right text-secondary">{scenario.actualRps.toFixed(1)}</td>
                      <td className="py-2 text-right text-secondary">{scenario.replicasNeeded}</td>
                      <td className="py-2 text-right text-primary">{scenario.pricePerMonth.toLocaleString("ru-RU")}</td>
                      <td className="py-2 text-right">
                        <span className={`px-2 py-1 rounded text-[10px] ${
                          scenario.feasible
                            ? "bg-emerald-950/40 text-emerald-300 border border-emerald-800/60"
                            : "bg-red-950/40 text-red-300 border border-red-800/60"
                        }`}>
                          {scenario.feasible ? "Да" : "Нет"}
                        </span>
                      </td>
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