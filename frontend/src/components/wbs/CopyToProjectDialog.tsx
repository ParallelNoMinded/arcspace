import { useState, useEffect } from "react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from "./ui/dialog";
import { Button } from "./ui/button";
import { Label } from "./ui/label";
import { FIELD } from "./ui/input";
import { wbsFetch } from "./wbs-api";

interface CopyToProjectDialogProps {
  open: boolean;
  onClose: () => void;
  sourceId: string;
  sourceType: "phase" | "epic";
  sourceName: string;
  onCopied?: () => void;
}

interface ProjectOption {
  id: string;
  name: string;
  status: string;
}

interface PhaseOption {
  id: string;
  name: string;
}

export function CopyToProjectDialog({
  open,
  onClose,
  sourceId,
  sourceType,
  sourceName,
  onCopied,
}: CopyToProjectDialogProps) {
  const [projects, setProjects] = useState<ProjectOption[]>([]);
  const [phases, setPhases] = useState<PhaseOption[]>([]);
  const [selectedProjectId, setSelectedProjectId] = useState("");
  const [selectedPhaseId, setSelectedPhaseId] = useState("");
  const [loadingProjects, setLoadingProjects] = useState(false);
  const [loadingPhases, setLoadingPhases] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState(false);

  useEffect(() => {
    if (!open) return;
    setSelectedProjectId("");
    setSelectedPhaseId("");
    setPhases([]);
    setError(null);
    setSuccess(false);
    setLoadingProjects(true);
    wbsFetch("/api/projects")
      .then((r) => r.json())
      .then((data: ProjectOption[]) => {
        // Sort: active first, then by name
        const order: Record<string, number> = { active: 0, draft: 1, on_hold: 2, completed: 3, archived: 4 };
        const sorted = [...data].sort((a, b) => {
          const ao = order[a.status] ?? 99;
          const bo = order[b.status] ?? 99;
          if (ao !== bo) return ao - bo;
          return a.name.localeCompare(b.name, "ru");
        });
        setProjects(sorted);
      })
      .catch(() => setError("Не удалось загрузить список проектов"))
      .finally(() => setLoadingProjects(false));
  }, [open]);

  useEffect(() => {
    if (!selectedProjectId || sourceType !== "epic") return;
    setSelectedPhaseId("");
    setPhases([]);
    setLoadingPhases(true);
    wbsFetch(`/api/projects/${selectedProjectId}/wbs`)
      .then((r) => r.json())
      .then((data: { project: { phases: PhaseOption[] } }) => {
        setPhases(data.project?.phases ?? []);
      })
      .catch(() => setError("Не удалось загрузить фазы проекта"))
      .finally(() => setLoadingPhases(false));
  }, [selectedProjectId, sourceType]);

  const canSubmit =
    !submitting &&
    selectedProjectId !== "" &&
    (sourceType === "phase" || selectedPhaseId !== "");

  const handleSubmit = async () => {
    if (!canSubmit) return;
    setSubmitting(true);
    setError(null);
    try {
      let url: string;
      let bodyData: Record<string, string>;
      if (sourceType === "phase") {
        url = `/api/phases/${sourceId}/clone-to`;
        bodyData = { targetProjectId: selectedProjectId };
      } else {
        url = `/api/epics/${sourceId}/clone-to`;
        bodyData = { targetPhaseId: selectedPhaseId, targetProjectId: selectedProjectId };
      }
      const res = await wbsFetch(url, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(bodyData),
      });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error(data.error ?? "Ошибка при копировании");
      }
      setSuccess(true);
      setTimeout(() => {
        onClose();
        onCopied?.();
      }, 1000);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка при копировании");
    } finally {
      setSubmitting(false);
    }
  };

  const statusLabels: Record<string, string> = {
    active: "Активный",
    draft: "Черновик",
    on_hold: "На паузе",
    completed: "Завершён",
    archived: "В архиве",
  };

  return (
    <Dialog open={open} onOpenChange={(v) => { if (!v) onClose(); }}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>Скопировать в проект</DialogTitle>
          <p className="text-[12.5px] text-muted">
            {sourceType === "phase"
              ? "Фаза будет скопирована со всем содержимым"
              : "Эпик будет скопирован со всем содержимым"}
          </p>
        </DialogHeader>

        <div className="space-y-4">
          <div className="rounded-lg border border-subtle bg-elevated px-3 py-2 text-[13px] text-primary">
            <span className="text-[11.25px] font-mono uppercase tracking-wider text-muted mr-2">Источник</span>{sourceName}
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="copy-project-select">Проект</Label>
            {loadingProjects ? (
              <p className="text-[12.5px] font-mono text-muted">Загрузка...</p>
            ) : (
              <select
                id="copy-project-select"
                value={selectedProjectId}
                onChange={(e) => setSelectedProjectId(e.target.value)}
                className={`h-9 px-3 cursor-pointer ${FIELD}`}
              >
                <option value="">Выберите проект</option>
                {projects.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} ({statusLabels[p.status] ?? p.status})
                  </option>
                ))}
              </select>
            )}
          </div>

          {sourceType === "epic" && selectedProjectId && (
            <div className="space-y-1.5">
              <Label htmlFor="copy-phase-select">Фаза</Label>
              {loadingPhases ? (
                <p className="text-[12.5px] font-mono text-muted">Загрузка...</p>
              ) : (
                <select
                  id="copy-phase-select"
                  value={selectedPhaseId}
                  onChange={(e) => setSelectedPhaseId(e.target.value)}
                  className={`h-9 px-3 cursor-pointer ${FIELD}`}
                >
                  <option value="">Выберите фазу</option>
                  {phases.map((ph) => (
                    <option key={ph.id} value={ph.id}>
                      {ph.name}
                    </option>
                  ))}
                </select>
              )}
              {!loadingPhases && phases.length === 0 && selectedProjectId && (
                <p className="text-[12px] font-mono text-muted">В этом проекте нет фаз</p>
              )}
            </div>
          )}

          {error && <p className="text-[12.5px] text-danger">{error}</p>}
          {success && <p className="text-[12.5px] text-success font-medium">Скопировано!</p>}
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={submitting}>
            Отмена
          </Button>
          <Button onClick={handleSubmit} disabled={!canSubmit || success}>
            {submitting ? "Копирование..." : "Скопировать"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
