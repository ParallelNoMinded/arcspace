import { useState, useEffect } from "react";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from "./ui/dialog";
import { Button } from "./ui/button";
import { Input } from "./ui/input";
import { Label } from "./ui/label";
import { Textarea } from "./ui/textarea";
import type { Phase } from "@/domain/wbs/types";
import { wbsFetch } from "./wbs-api";

interface PhaseDialogProps {
  open: boolean;
  onClose: () => void;
  projectId: string;
  phase?: Phase;
  onSaved: () => void;
  nextOrderIndex: number;
}

export function PhaseDialog({ open, onClose, projectId, phase, onSaved, nextOrderIndex }: PhaseDialogProps) {
  const [loading, setLoading] = useState(false);
  const [conflictMsg, setConflictMsg] = useState<string | null>(null);
  const [form, setForm] = useState({ name: "", description: "", startDate: "", endDate: "" });

  useEffect(() => {
    setConflictMsg(null);
    if (phase) {
      setForm({
        name: phase.name,
        description: phase.description ?? "",
        startDate: phase.startDate ? new Date(phase.startDate).toISOString().split("T")[0] : "",
        endDate: phase.endDate ? new Date(phase.endDate).toISOString().split("T")[0] : "",
      });
    } else {
      setForm({ name: "", description: "", startDate: "", endDate: "" });
    }
  }, [phase, open]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setConflictMsg(null);
    try {
      const url = phase ? `/api/phases/${phase.id}` : "/api/phases";
      const method = phase ? "PUT" : "POST";
      const body = phase
        ? { name: form.name, description: form.description || null, startDate: form.startDate || null, endDate: form.endDate || null, updatedAt: phase.updatedAt }
        : { projectId, name: form.name, description: form.description || undefined, startDate: form.startDate || null, endDate: form.endDate || null, orderIndex: nextOrderIndex };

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
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{phase ? "Редактировать фазу" : "Добавить фазу"}</DialogTitle>
        </DialogHeader>
        {conflictMsg && (
          <div className="rounded-lg border border-[var(--danger-border)] bg-[var(--danger-bg)] px-3 py-2 text-[12.5px] text-[var(--danger)]">
            {conflictMsg}
          </div>
        )}
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="phase-name">Название *</Label>
            <Input id="phase-name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="например, Аналитика и проектирование" required />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="phase-desc">Описание</Label>
            <Textarea id="phase-desc" value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} rows={2} />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <Label htmlFor="phase-start">Дата начала</Label>
              <Input id="phase-start" type="date" value={form.startDate} onChange={(e) => setForm({ ...form, startDate: e.target.value })} />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="phase-end">Дата завершения</Label>
              <Input id="phase-end" type="date" value={form.endDate} onChange={(e) => setForm({ ...form, endDate: e.target.value })} />
            </div>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>Отмена</Button>
            <Button type="submit" disabled={loading}>{loading ? "Сохранение..." : phase ? "Сохранить" : "Добавить фазу"}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
