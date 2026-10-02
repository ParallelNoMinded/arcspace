import { useState, useEffect } from "react";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from "./ui/dialog";
import { Button } from "./ui/button";
import { Input } from "./ui/input";
import { Label } from "./ui/label";
import { Textarea } from "./ui/textarea";
import type { Epic } from "@/domain/wbs/types";
import { wbsFetch } from "./wbs-api";

interface EpicDialogProps {
  open: boolean;
  onClose: () => void;
  phaseId: string;
  epic?: Epic;
  onSaved: () => void;
  nextOrderIndex: number;
}

export function EpicDialog({ open, onClose, phaseId, epic, onSaved, nextOrderIndex }: EpicDialogProps) {
  const [loading, setLoading] = useState(false);
  const [conflictMsg, setConflictMsg] = useState<string | null>(null);
  const [form, setForm] = useState({ name: "", description: "", businessValue: "", assumptions: "" });

  useEffect(() => {
    setConflictMsg(null);
    if (epic) {
      setForm({
        name: epic.name,
        description: epic.description ?? "",
        businessValue: epic.businessValue ?? "",
        assumptions: epic.assumptions ?? "",
      });
    } else {
      setForm({ name: "", description: "", businessValue: "", assumptions: "" });
    }
  }, [epic, open]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setConflictMsg(null);
    try {
      const url = epic ? `/api/epics/${epic.id}` : "/api/epics";
      const method = epic ? "PUT" : "POST";
      const body = epic
        ? { name: form.name, description: form.description || null, businessValue: form.businessValue || null, assumptions: form.assumptions || null, updatedAt: epic.updatedAt }
        : { phaseId, name: form.name, description: form.description || undefined, businessValue: form.businessValue || undefined, assumptions: form.assumptions || undefined, orderIndex: nextOrderIndex };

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
          <DialogTitle>{epic ? "Редактировать эпик" : "Добавить эпик"}</DialogTitle>
        </DialogHeader>
        {conflictMsg && (
          <div className="rounded-lg border border-[var(--danger-border)] bg-[var(--danger-bg)] px-3 py-2 text-[12.5px] text-[var(--danger)]">
            {conflictMsg}
          </div>
        )}
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <Label>Название *</Label>
            <Input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="например, Загрузка данных" required />
          </div>
          <div className="space-y-1.5">
            <Label>Описание</Label>
            <Textarea value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} rows={2} />
          </div>
          <div className="space-y-1.5">
            <Label>Бизнес-ценность</Label>
            <Input value={form.businessValue} onChange={(e) => setForm({ ...form, businessValue: e.target.value })} placeholder="Какую ценность это даёт?" />
          </div>
          <div className="space-y-1.5">
            <Label>Допущения</Label>
            <Textarea value={form.assumptions} onChange={(e) => setForm({ ...form, assumptions: e.target.value })} rows={2} placeholder="Ключевые допущения..." />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>Отмена</Button>
            <Button type="submit" disabled={loading}>{loading ? "Сохранение..." : epic ? "Сохранить" : "Добавить эпик"}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
