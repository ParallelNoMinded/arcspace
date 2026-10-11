import { Check } from "lucide-react";

/** Галочка выбранной карточки — в потоке заголовка, чтобы не наезжать на бейджи. */
export function PickMark() {
  return (
    <span
      className="shrink-0 w-5 h-5 rounded-full bg-cyan-500 flex items-center justify-center"
      aria-label="Выбрано"
      data-testid="pick-mark"
    >
      <Check className="w-3 h-3 text-white" />
    </span>
  );
}
