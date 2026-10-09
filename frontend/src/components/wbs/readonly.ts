import { createContext, useContext } from "react";

// WBS только для просмотра (ADR-030): генерирует Hermes, правки вносятся в Доле.
// Строки дерева, таблица и вкладка «Риски» прячут действия редактирования.
export const WBSReadOnlyContext = createContext(false);

export function useWBSReadOnly(): boolean {
  return useContext(WBSReadOnlyContext);
}
