import { ReactNode, useEffect, useRef, useState } from "react";
import { Check, ChevronDown, ChevronRight, Pencil } from "lucide-react";

export interface DropdownOption {
  value: string;
  label: string;
  sub?: string;
  edit?: boolean;
}

export interface DropdownGroup {
  label: string;
  options: DropdownOption[];
  onSelectGroup?: (label: string) => void;
}

interface Props {
  label: string;
  icon?: ReactNode;
  options?: DropdownOption[];
  groups?: DropdownGroup[];
  selected: string[];
  onToggle?: (value: string, checked: boolean) => void;
  single?: boolean;
  onSelectSingle?: (value: string) => void;
  onEditOption?: (value: string) => void;
  emptyText?: string;
}

export function MultiSelectDropdown({
  label,
  icon,
  options,
  groups,
  selected,
  onToggle,
  single,
  onSelectSingle,
  onEditOption,
  emptyText = "Nothing selected",
}: Props) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, [open]);

  const sel = new Set(selected);

  const renderOption = (o: DropdownOption) => {
    const isSel = sel.has(o.value);
    const body = single ? (
      <div
        onClick={() => {
          onSelectSingle?.(o.value);
          setOpen(false);
        }}
        className={`flex items-center gap-2 px-3 py-1.5 text-[11.25px] font-mono cursor-pointer hover:bg-elevated transition-colors ${
          isSel ? "text-cyan-400" : "text-secondary"
        }`}
      >
        <Check className={`w-2.5 h-2.5 shrink-0 ${isSel ? "opacity-100" : "opacity-0"}`} />
        <span className="truncate flex-1">{o.label}</span>
        {o.sub && <span className="text-[8.75px] text-muted truncate max-w-[90px]">{o.sub}</span>}
      </div>
    ) : (
      <label className="flex items-center gap-2 px-3 py-1.5 cursor-pointer hover:bg-elevated transition-colors">
        <input
          type="checkbox"
          checked={isSel}
          onChange={(e) => onToggle?.(o.value, e.target.checked)}
          className="w-2 h-2 accent-cyan-600 shrink-0"
        />
        <span className="text-[11.25px] font-mono text-secondary truncate flex-1">{o.label}</span>
        {o.sub && <span className="text-[8.75px] text-muted truncate max-w-[90px]">{o.sub}</span>}
      </label>
    );
    return (
      <div key={o.value} className="group/item relative">
        {body}
        {o.edit && onEditOption && (
          <button
            onClick={(e) => {
              e.preventDefault();
              e.stopPropagation();
              onEditOption(o.value);
            }}
            className="absolute right-1 top-1/2 -translate-y-1/2 text-muted hover:text-cyan-400 transition-colors cursor-pointer opacity-0 group-hover/item:opacity-100"
            title="Редактировать"
          >
            <Pencil className="w-2.5 h-2.5" />
          </button>
        )}
      </div>
    );
  };

  return (
    <div ref={ref} className="relative">
      <button
        onClick={() => setOpen(!open)}
        className="flex items-center gap-2 w-full px-3 py-1.5 text-[11.25px] font-mono text-muted hover:text-primary transition-colors cursor-pointer"
      >
        {open ? <ChevronDown className="w-2.5 h-2.5 shrink-0" /> : <ChevronRight className="w-2.5 h-2.5 shrink-0" />}
        {icon}
        <span className="truncate flex-1 text-left">{label}</span>
        <span className="text-cyan-400 shrink-0">{selected.length}</span>
      </button>

      {open && (
        <div className="absolute left-0 top-full z-50 w-full min-w-[220px] max-h-56 overflow-y-auto bg-elevated border border-panel rounded-lg shadow-xl">
          {options && options.length === 0 && groups && groups.length === 0 && (
            <div className="px-3 py-2 text-[11.25px] font-mono text-muted">{emptyText}</div>
          )}
          {options?.map(renderOption)}
          {groups?.map((g) => (
            <div key={g.label}>
              <div
                onClick={() => g.onSelectGroup?.(g.label)}
                className="flex items-center gap-2 px-3 py-1.5 text-[12.5px] font-mono uppercase tracking-wider text-muted hover:text-cyan-400 cursor-pointer border-b border-panel/50"
              >
                <span className="truncate flex-1">{g.label}</span>
                <span className="text-cyan-400">{g.options.filter((o) => sel.has(o.value)).length}</span>
              </div>
              {g.options.length === 0 && (
                <div className="px-3 py-1 text-[12.5px] font-mono text-muted">Нет моделей</div>
              )}
              {g.options.map(renderOption)}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
