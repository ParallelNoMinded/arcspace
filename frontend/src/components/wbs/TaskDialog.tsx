import { useState, useEffect } from "react";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter, DialogDescription } from "./ui/dialog";
import { Button } from "./ui/button";
import { Input } from "./ui/input";
import { Label } from "./ui/label";
import { Textarea } from "./ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "./ui/select";
import { internalRoleRate, calculateTaskCost } from "@/domain/wbs/calculations";
import type { Task, Role } from "@/domain/wbs/types";
import { wbsFetch } from "./wbs-api";

// Внутренние (бюджетные) проекты Доли в arcspace не используются — всегда null.
function useInternalEstimate(): { rates: unknown; canViewFinancials: boolean } | null {
  return null;
}

interface TaskDialogProps {
  open: boolean;
  onClose: () => void;
  storyId: string;
  task?: Task & { role?: Role };
  onSaved: () => void;
  nextOrderIndex: number;
}

export function TaskDialog({ open, onClose, storyId, task, onSaved, nextOrderIndex }: TaskDialogProps) {
  const internal = useInternalEstimate();
  const [loading, setLoading] = useState(false);
  const [conflictMsg, setConflictMsg] = useState<string | null>(null);
  const [roles, setRoles] = useState<Role[]>([]);
  const [form, setForm] = useState({
    name: "",
    description: "",
    acceptanceCriteria: "",
    constraints: "",
    roleId: "",
    estimatedHours: "8",
    predecessorTaskId: "",
    startDate: "",
    endDate: "",
  });

  useEffect(() => {
    wbsFetch("/api/roles").then((r) => r.json()).then(rows => setRoles(rows.map((row: Role & { internalId?: string }) => ({ ...row, id: row.internalId ?? row.id }))));
  }, []);

  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => {
    setConflictMsg(null);
    if (task) {
      setForm({
        name: task.name,
        description: task.description ?? "",
        acceptanceCriteria: task.acceptanceCriteria ?? "",
        constraints: task.constraints ?? "",
        roleId: task.roleId,
        estimatedHours: String(task.estimatedHours),
        predecessorTaskId: task.predecessorTaskId ?? "",
        startDate: task.startDate ? new Date(task.startDate).toISOString().split("T")[0] : "",
        endDate: task.endDate ? new Date(task.endDate).toISOString().split("T")[0] : "",
      });
    } else {
      setForm({ name: "", description: "", acceptanceCriteria: "", constraints: "", roleId: roles[0]?.id ?? "", estimatedHours: "8", predecessorTaskId: "", startDate: "", endDate: "" });
    }
  }, [task, open]);

  const selectedRole = roles.find((r) => r.id === form.roleId);
  const effectiveRate = internal ? internalRoleRate(internal.rates, form.roleId) : selectedRole?.defaultRate ?? 0;
  const hours = parseFloat(form.estimatedHours) || 0;
  const previewCost = selectedRole ? calculateTaskCost({ estimatedHours: hours, customRate: effectiveRate, riskMultiplier: 1, role: selectedRole } as Task & { role: Role }).baseCost : 0;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setConflictMsg(null);
    try {
      const url = task ? `/api/tasks/${task.id}` : "/api/tasks";
      const method = task ? "PUT" : "POST";
      const body: Record<string, unknown> = {
        name: form.name,
        description: form.description || null,
        acceptanceCriteria: form.acceptanceCriteria || null,
        constraints: form.constraints || null,
        roleId: form.roleId,
        estimatedHours: parseFloat(form.estimatedHours),
        customRate: null,
        riskMultiplier: 1.0,
        predecessorTaskId: form.predecessorTaskId || null,
        startDate: form.startDate || null,
        endDate: form.endDate || null,
      };
      if (!task) {
        body.storyId = storyId;
        body.orderIndex = nextOrderIndex;
      } else {
        body.updatedAt = task.updatedAt;
      }

      const res = await wbsFetch(url, { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
      if (res.status === 409) {
        const data = await res.json();
        setConflictMsg(data.error ?? "Запись была изменена другим пользователем.");
        return;
      }
      onSaved();
      onClose();
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-lg max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{task ? "Редактировать задачу" : "Добавить задачу"}</DialogTitle>
          <DialogDescription>
            {internal ? "Бюджет = Часы × Предельная ставка роли." : "Стоимость = Часы × Ставка роли."} Риски задаются в разделе «Риски».
          </DialogDescription>
        </DialogHeader>
        {conflictMsg && (
          <div className="rounded-lg border border-[var(--danger-border)] bg-[var(--danger-bg)] px-3 py-2 text-[12.5px] text-[var(--danger)]">
            {conflictMsg}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <Label>Название задачи *</Label>
            <Input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="например, Реализовать OAuth2 авторизацию" required />
          </div>

          <div className="space-y-1.5">
            <Label>Описание</Label>
            <Textarea value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} rows={2} />
          </div>

          <div className="space-y-1.5">
            <Label>Критерии приёмки</Label>
            <Textarea value={form.acceptanceCriteria} onChange={(e) => setForm({ ...form, acceptanceCriteria: e.target.value })} rows={2} placeholder="Дано... Когда... Тогда..." />
          </div>

          <div className="space-y-1.5">
            <Label>Ограничения</Label>
            <Textarea value={form.constraints} onChange={(e) => setForm({ ...form, constraints: e.target.value })} rows={2} placeholder="Технические или бизнесовые ограничения..." />
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-1.5">
              <Label>Роль *</Label>
              <Select value={form.roleId} onValueChange={(v) => setForm({ ...form, roleId: v })}>
                <SelectTrigger>
                  <SelectValue placeholder="Выберите роль..." />
                </SelectTrigger>
                <SelectContent>
                  {roles.map((r) => (
                    <SelectItem key={r.id} value={r.id}>
                      {r.labelRu ?? r.name}{(!internal || internal.canViewFinancials) && <> — {(internal ? internalRoleRate(internal.rates, r.id) : r.defaultRate).toLocaleString("ru-RU")} ₽/ч</>}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-1.5">
              <Label>Часов *</Label>
              <Input
                type="number"
                min="0.5"
                step="0.5"
                value={form.estimatedHours}
                onChange={(e) => setForm({ ...form, estimatedHours: e.target.value })}
                onWheel={(e) => e.currentTarget.blur()}
                className="[appearance:textfield] [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none"
                required
              />
            </div>
          </div>

          {/* Cost preview */}
          {(!internal || internal.canViewFinancials) && <div className="rounded-lg border border-[var(--info-border)] bg-[var(--accent-bg)] px-4 py-3">
            <div className="flex justify-between items-baseline">
              <span className="text-[11.25px] font-mono uppercase tracking-wider text-secondary">{internal ? "Базовый бюджет" : "Базовая стоимость"}</span>
              <span className="font-mono font-bold text-heading">{previewCost.toLocaleString("ru-RU", { maximumFractionDigits: 0 })} ₽</span>
            </div>
            <p className="text-[11.25px] font-mono text-muted mt-1">{hours}ч × {effectiveRate.toLocaleString("ru-RU")} ₽/ч. Риски учитываются отдельно.</p>
          </div>}

          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-1.5">
              <Label>Дата начала</Label>
              <Input type="date" value={form.startDate} onChange={(e) => setForm({ ...form, startDate: e.target.value })} />
            </div>
            <div className="space-y-1.5">
              <Label>Дата завершения</Label>
              <Input type="date" value={form.endDate} onChange={(e) => setForm({ ...form, endDate: e.target.value })} />
            </div>
          </div>

          <div className="space-y-1.5">
            <Label>ID предшествующей задачи</Label>
            <Input
              value={form.predecessorTaskId}
              onChange={(e) => setForm({ ...form, predecessorTaskId: e.target.value })}
              placeholder="ID задачи (из URL или экспорта)"
              className="font-mono"
            />
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>Отмена</Button>
            <Button type="submit" disabled={loading || !form.roleId}>
              {loading ? "Сохранение..." : task ? "Сохранить задачу" : "Добавить задачу"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
