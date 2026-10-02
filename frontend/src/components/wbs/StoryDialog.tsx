import { useState, useEffect } from "react";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from "./ui/dialog";
import { Button } from "./ui/button";
import { Input } from "./ui/input";
import { Label } from "./ui/label";
import { Textarea } from "./ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "./ui/select";
import type { Story } from "@/domain/wbs/types";
import { wbsFetch } from "./wbs-api";

interface StoryDialogProps {
  open: boolean;
  onClose: () => void;
  epicId: string;
  story?: Story;
  onSaved: () => void;
  nextOrderIndex: number;
}

export function StoryDialog({ open, onClose, epicId, story, onSaved, nextOrderIndex }: StoryDialogProps) {
  const [loading, setLoading] = useState(false);
  const [conflictMsg, setConflictMsg] = useState<string | null>(null);
  const [form, setForm] = useState({
    name: "",
    description: "",
    acceptanceCriteria: "",
    constraints: "",
    complexityLabel: "",
  });

  useEffect(() => {
    setConflictMsg(null);
    if (story) {
      setForm({
        name: story.name,
        description: story.description ?? "",
        acceptanceCriteria: story.acceptanceCriteria ?? "",
        constraints: (story as any).constraints ?? "",
        complexityLabel: story.complexityLabel ?? "",
      });
    } else {
      setForm({ name: "", description: "", acceptanceCriteria: "", constraints: "", complexityLabel: "" });
    }
  }, [story, open]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setConflictMsg(null);
    try {
      const url = story ? `/api/stories/${story.id}` : "/api/stories";
      const method = story ? "PUT" : "POST";
      const body = story
        ? { name: form.name, description: form.description || null, acceptanceCriteria: form.acceptanceCriteria || null, constraints: form.constraints || null, complexityLabel: form.complexityLabel || null, updatedAt: story.updatedAt }
        : { epicId, name: form.name, description: form.description || undefined, acceptanceCriteria: form.acceptanceCriteria || undefined, constraints: form.constraints || undefined, complexityLabel: form.complexityLabel || undefined, orderIndex: nextOrderIndex };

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
          <DialogTitle>{story ? "Редактировать историю" : "Добавить историю"}</DialogTitle>
        </DialogHeader>
        {conflictMsg && (
          <div className="rounded-lg border border-[var(--danger-border)] bg-[var(--danger-bg)] px-3 py-2 text-[12.5px] text-[var(--danger)]">
            {conflictMsg}
          </div>
        )}
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <Label>Название *</Label>
            <Input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="например, Пользователь может загрузить документ" required />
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
          <div className="space-y-1.5">
            <Label>Сложность</Label>
            <Select value={form.complexityLabel || "_none"} onValueChange={(v) => setForm({ ...form, complexityLabel: v === "_none" ? "" : v })}>
              <SelectTrigger>
                <SelectValue placeholder="Выберите сложность..." />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="_none">Не указана</SelectItem>
                <SelectItem value="XS">XS — Очень маленькая</SelectItem>
                <SelectItem value="S">S — Маленькая</SelectItem>
                <SelectItem value="M">M — Средняя</SelectItem>
                <SelectItem value="L">L — Большая</SelectItem>
                <SelectItem value="XL">XL — Очень большая</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>Отмена</Button>
            <Button type="submit" disabled={loading}>{loading ? "Сохранение..." : story ? "Сохранить" : "Добавить историю"}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
