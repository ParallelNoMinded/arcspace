import { useEffect, useRef, useState } from "react";
import { Check, Pencil, X } from "lucide-react";

export const MAX_PROJECT_TITLE = 120;

interface EditableProjectTitleProps {
  title: string;
  /** Сохраняет новое название; ошибка остаётся в режиме редактирования. */
  onRename: (title: string) => Promise<void>;
  disabled?: boolean;
  disabledHint?: string;
  /** Компактный вид для закладки проекта: обрезка по ширине, мелкий шрифт. */
  compact?: boolean;
}

/**
 * Название проекта с карандашом переименования. Enter или ✓ — сохранить,
 * Esc или ✕ — отменить; уход фокуса тоже сохраняет. Клики не всплывают:
 * на закладке клик переключает проект.
 */
export function EditableProjectTitle({ title, onRename, disabled, disabledHint, compact = false }: EditableProjectTitleProps) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(title);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const cancelled = useRef(false);

  useEffect(() => {
    if (!editing) setDraft(title);
  }, [title, editing]);

  useEffect(() => {
    if (editing) {
      cancelled.current = false;
      inputRef.current?.focus();
      inputRef.current?.select();
    }
  }, [editing]);

  const start = () => {
    if (disabled) return;
    setError(null);
    setEditing(true);
  };

  const cancel = () => {
    cancelled.current = true;
    setDraft(title);
    setError(null);
    setEditing(false);
  };

  const commit = async () => {
    if (cancelled.current || saving) return;
    const next = draft.trim();
    if (!next) {
      setError("Название не может быть пустым");
      inputRef.current?.focus();
      return;
    }
    if (next === title) {
      setEditing(false);
      return;
    }
    setSaving(true);
    try {
      await onRename(next);
      setError(null);
      setEditing(false);
    } catch (e) {
      setError(`Не удалось переименовать: ${e instanceof Error ? e.message : String(e)}`);
      inputRef.current?.focus();
    } finally {
      setSaving(false);
    }
  };

  const stop = (e: React.SyntheticEvent) => e.stopPropagation();
  const iconBtn = "p-0.5 rounded transition-colors cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed focus-ring";
  const icon = compact ? "w-3 h-3" : "w-3.5 h-3.5";

  if (editing) {
    return (
      <span className="inline-flex items-center gap-1 min-w-0" onClick={stop} onDoubleClick={stop}>
        <input
          ref={inputRef}
          value={draft}
          maxLength={MAX_PROJECT_TITLE}
          disabled={saving}
          onChange={(e) => { setDraft(e.target.value); setError(null); }}
          onKeyDown={(e) => {
            e.stopPropagation();
            if (e.key === "Enter") { e.preventDefault(); void commit(); }
            if (e.key === "Escape") { e.preventDefault(); cancel(); }
          }}
          onBlur={() => { void commit(); }}
          aria-label="Название проекта"
          aria-invalid={!!error}
          title={error ?? undefined}
          className={`min-w-0 rounded border bg-input text-primary font-mono outline-none focus:border-cyan-500 ${
            error ? "border-red-500" : "border-panel"
          } ${compact ? "w-48 px-1.5 py-0.5 text-xs" : "w-[min(36rem,70vw)] px-2 py-1 text-sm"}`}
        />
        <button
          type="button"
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => { void commit(); }}
          disabled={saving}
          className={`${iconBtn} text-success hover:bg-[var(--success-bg)]`}
          aria-label="Сохранить название"
          title="Сохранить (Enter)"
        >
          <Check className={icon} />
        </button>
        <button
          type="button"
          onMouseDown={(e) => e.preventDefault()}
          onClick={cancel}
          disabled={saving}
          className={`${iconBtn} text-muted hover:text-primary`}
          aria-label="Отменить переименование"
          title="Отменить (Esc)"
        >
          <X className={icon} />
        </button>
        {error && !compact && <span role="alert" className="text-[12px] font-mono text-danger">{error}</span>}
      </span>
    );
  }

  return (
    <span className="inline-flex items-center gap-1.5 min-w-0">
      <span
        className={compact ? "truncate max-w-[220px]" : "text-heading text-[15px] font-semibold leading-snug break-words min-w-0"}
        title={title}
        onDoubleClick={(e) => { e.stopPropagation(); start(); }}
      >
        {title || "Без названия"}
      </span>
      <button
        type="button"
        onClick={(e) => { e.stopPropagation(); start(); }}
        disabled={disabled}
        className={`${iconBtn} shrink-0 text-muted hover:text-accent`}
        aria-label="Переименовать проект"
        title={disabled ? disabledHint ?? "Переименование недоступно" : "Переименовать проект"}
      >
        <Pencil className={icon} />
      </button>
    </span>
  );
}
