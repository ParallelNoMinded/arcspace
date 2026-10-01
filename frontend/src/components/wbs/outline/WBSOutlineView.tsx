import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { RefreshCw, ChevronsDownUp, ChevronsUpDown, PanelRight } from "lucide-react";
import * as store from "../wbs-store";
import {
  buildOutline,
  flattenForRender,
  findNode,
  allExpandableIds,
  type OutlineNode,
} from "./outline-tree";
import { createNode, deleteNode, updateNode } from "./outline-api";
import { OutlineRow } from "./OutlineRow";
import { OutlineDetailPanel } from "./OutlineDetailPanel";

interface WBSOutlineViewProps {
  projectId: string;
  canViewFinancials: boolean;
  /** Fire-and-forget callback после любой mutation (create/delete/update name).
   *  Используется родителем (WBSEditor) для обновления summary в шапке и
   *  данных tree-view (чтобы переключение на «Дерево» не показывало старое). */
  onWBSChanged?: () => void;
}

const SAVE_DEBOUNCE_MS = 700;

/**
 * Имена-плейсхолдеры для создаваемых узлов. /api/* эндпоинты валидируют
 * name через Zod (min 1 символ) — пустую строку не примут. После create
 * фокусируем input + select() чтобы юзер сразу набрал и заменил плейсхолдер.
 */
const DEFAULT_NAMES = {
  phase: "Новая фаза",
  epic: "Новый эпик",
  story: "Новая история",
  task: "Новая задача",
} as const;

/**
 * Outline-вьюха WBS — иерархический список с inline-редактированием.
 *
 * Идея: один UI для всех 4 типов (phase/epic/story/task), где каждая строка =
 * редактируемый name + inline-meta (тип-зависимая) + быстрый доступ к рискам.
 * Полный набор полей (включая «Образ результата» и «Ограничения») — в
 * detail-панели справа, открывается по Ctrl+E или клику на «···».
 *
 * Клавиатура:
 *   Enter        — новая сиблинг-строка (тот же тип)
 *   Tab          — новая дочерняя строка (phase→epic→story→task)
 *   Backspace    — удалить пустую строку
 *   ↑/↓          — переход между видимыми строками
 *   ←/→          — collapse/expand текущей (если есть дети)
 *   Alt+D        — toggle detail-панели (Ctrl+E занят Яндекс-браузером)
 *   Alt+→ / Alt+← — expand / collapse текущей
 *   Alt+E        — expand all / collapse all
 *   Delete       — удалить строку (с confirm) + фокус на соседнюю
 *   Ctrl+Backspace — то же самое (для непустой строки)
 *
 * Все Alt-комбинации проверяются через `e.code` (KeyD, KeyE, ArrowRight) —
 * иначе на русской раскладке клавиша «D» возвращает `e.key === "в"` и шорткат
 * не срабатывает.
 *
 * Сохранение: debounce 700мс на name/inline-поля; на blur — flush немедленно.
 * Создание/удаление — синхронные API-вызовы с последующим refresh.
 */
export function WBSOutlineView({
  projectId,
  canViewFinancials: _canViewFinancials,
  onWBSChanged,
}: WBSOutlineViewProps) {
  const [roots, setRoots] = useState<OutlineNode[]>([]);
  const roles = store.ROLES;
  const [loading, setLoading] = useState(true);
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [focusedId, setFocusedId] = useState<string | null>(null);
  const [detailOpen, setDetailOpen] = useState(false);
  const [pendingFocusId, setPendingFocusId] = useState<string | null>(null);

  const inputRefs = useRef(new Map<string, HTMLInputElement>());
  const debouncedSaves = useRef(new Map<string, ReturnType<typeof setTimeout>>());
  // Ref на актуальный roots — используется в applyPatch чтобы найти node.type
  // без зависимости callback'a от roots (иначе applyPatch reference меняется
  // на каждый setRoots, а вместе с ним handler-ы строк → React.memo не работает).
  const rootsRef = useRef<OutlineNode[]>([]);
  // Stable ref на onWBSChanged — иначе applyPatch [] deps не получит свежего
  // callback'a от parent. Тот же приём что с rootsRef.
  const onWBSChangedRef = useRef(onWBSChanged);
  const projectIdRef = useRef(projectId);
  projectIdRef.current = projectId;
  useEffect(() => {
    onWBSChangedRef.current = onWBSChanged;
  }, [onWBSChanged]);

  // ── Load ─────────────────────────────────────────────────────────────────
  const refresh = useCallback(async (force = false) => {
    setLoading(true);
    try {
      const wbs = await store.getTree(projectId, "", force);
      const tree = buildOutline(wbs.project.phases);
      setRoots(tree);
      // Auto-expand: фазы по умолчанию раскрыты, эпики и ниже — нет.
      // Сохраняем уже раскрытые юзером (не сбрасываем при refresh).
      setExpanded((prev) => {
        const next = new Set(prev);
        for (const p of tree) next.add(p.id);
        return next;
      });
    } finally {
      setLoading(false);
    }
  }, [projectId]);

  useEffect(() => {
    refresh();
  }, [refresh]);

  // ── Focus pending row (после create) ─────────────────────────────────────
  useEffect(() => {
    if (!pendingFocusId) return;
    const el = inputRefs.current.get(pendingFocusId);
    if (el) {
      el.focus();
      el.select();
      setFocusedId(pendingFocusId);
      setPendingFocusId(null);
    }
  }, [pendingFocusId, roots]);

  // ── Автофокус первой строки при первой загрузке ──────────────────────────
  // Без этого юзер заходит и шорткаты не работают, пока он не кликнет в input —
  // потому что DOM-фокус на body, наш onKeyDown на input'е не стреляет.
  const didAutoFocusRef = useRef(false);
  useEffect(() => {
    if (didAutoFocusRef.current) return;
    if (roots.length === 0) return;
    const firstId = roots[0].id;
    const el = inputRefs.current.get(firstId);
    if (el) {
      el.focus();
      setFocusedId(firstId);
      didAutoFocusRef.current = true;
    }
  }, [roots]);

  const flatRows = useMemo(() => flattenForRender(roots, expanded), [roots, expanded]);

  // Sync ref-ы с актуальным roots/flatRows для использования внутри stable callback'ов
  // (deleteRow, moveFocus, applyPatch — все они должны быть stable, чтобы React.memo
  // на OutlineRow реально работал и при ререндере parent'a 80 строк не пересобирались).
  const flatRowsRef = useRef(flatRows);
  const expandedRef = useRef(expanded);
  useEffect(() => {
    rootsRef.current = roots;
    flatRowsRef.current = flatRows;
    expandedRef.current = expanded;
  }, [roots, flatRows, expanded]);

  const focusedNode = useMemo(() => (focusedId ? findNode(roots, focusedId) : null), [focusedId, roots]);

  // ── Optimistic update + debounced save ────────────────────────────────────
  // Stable callback (deps []): node.type достаём через rootsRef, не через roots.
  // Это критично для React.memo на OutlineRow — если applyPatch меняется на
  // каждый setRoots, все строки ререндерятся каскадом.
  const applyPatch = useCallback(
    (id: string, patch: Partial<OutlineNode>) => {
      setRoots((prev) => updateNodeInTree(prev, id, patch));

      // Запланировать debounced save. Сохраняем только поля, которые имеет
      // смысл слать на бек (исключаем roleName, riskCount, children, type, parentId,
      // orderIndex — это либо derived, либо управляется отдельными API).
      const node = findNode(rootsRef.current, id);
      if (!node) return;
      const apiPatch = toApiPatch(patch);
      if (Object.keys(apiPatch).length === 0) return;

      const existing = debouncedSaves.current.get(id);
      if (existing) clearTimeout(existing);
      const timer = setTimeout(() => {
        updateNode(projectIdRef.current, node.type, id, apiPatch)
          .then(() => {
            // После debounced PUT — обновить summary в шапке (стоимость
            // могла измениться от смены estimatedHours/dailyHours/role и т.п.)
            onWBSChangedRef.current?.();
          })
          .catch((err) => {
            console.error("Outline save failed:", err);
          });
        debouncedSaves.current.delete(id);
      }, SAVE_DEBOUNCE_MS);
      debouncedSaves.current.set(id, timer);
    },
    [],
  );

  // ── Toggle expand ─────────────────────────────────────────────────────────
  const toggleExpand = useCallback((id: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, []);

  const expandAll = useCallback(() => {
    // rootsRef → stable callback (без deps на roots)
    setExpanded(new Set(allExpandableIds(rootsRef.current)));
  }, []);

  const collapseAll = useCallback(() => {
    setExpanded(new Set());
  }, []);

  // ── Create operations ─────────────────────────────────────────────────────
  const createSibling = useCallback(
    async (node: OutlineNode) => {
      try {
        const defaultRole = roles.find((r) => r.isActive) ?? roles[0];
        if (node.type === "task" && !defaultRole) return;
        const created = await createNode({
          type: node.type,
          projectId,
          phaseId: node.type === "epic" ? (node.parentId ?? undefined) : undefined,
          epicId: node.type === "story" ? (node.parentId ?? undefined) : undefined,
          storyId: node.type === "task" ? (node.parentId ?? undefined) : undefined,
          name: DEFAULT_NAMES[node.type],
          orderIndex: node.orderIndex + 1,
          roleId: node.type === "task" ? defaultRole?.id : undefined,
          estimatedHours: node.type === "task" ? 1 : undefined,
        });
        await refresh();
        setPendingFocusId(created.id);
        // Уведомить parent (WBSEditor) — обновит summary в шапке и
        // данные tree-view. Fire-and-forget: не await, чтобы не блокировать UX.
        onWBSChanged?.();
      } catch (err) {
        console.error(err);
      }
    },
    [roles, projectId, refresh, onWBSChanged],
  );

  const createChild = useCallback(
    async (node: OutlineNode) => {
      const childTypeMap = { phase: "epic", epic: "story", story: "task" } as const;
      const childType = childTypeMap[node.type as keyof typeof childTypeMap];
      if (!childType) return; // task → no-op
      const defaultRole = roles.find((r) => r.isActive) ?? roles[0];
      if (childType === "task" && !defaultRole) return;
      try {
        const created = await createNode({
          type: childType,
          projectId,
          phaseId: childType === "epic" ? node.id : undefined,
          epicId: childType === "story" ? node.id : undefined,
          storyId: childType === "task" ? node.id : undefined,
          name: DEFAULT_NAMES[childType],
          // orderIndex не передаём — сервер сделает append (max+1).
          // См. DOL-4: раньше передавали 9999, и подряд созданные дети
          // получали одинаковый orderIndex → лотерея сортировки.
          roleId: childType === "task" ? defaultRole?.id : undefined,
          estimatedHours: childType === "task" ? 1 : undefined,
        });
        // Раскрыть родителя чтобы новая строка была видна
        setExpanded((prev) => new Set(prev).add(node.id));
        await refresh();
        setPendingFocusId(created.id);
        onWBSChanged?.();
      } catch (err) {
        console.error(err);
      }
    },
    [roles, projectId, refresh, onWBSChanged],
  );

  // ── Delete ────────────────────────────────────────────────────────────────
  // Запоминаем ID соседней строки ДО удаления, чтобы после refresh фокус
  // переместился на неё (а не отлетал на body, где стрелки начинают скроллить
  // всю таблицу — фидбек от архитектора).
  const deleteRow = useCallback(
    async (node: OutlineNode) => {
      if (!confirm(`Удалить «${node.name || "Без названия"}» со всем содержимым?`)) return;
      const rows = flatRowsRef.current;
      const idx = rows.findIndex((r) => r.node.id === node.id);
      const neighborId =
        (idx > 0 && rows[idx - 1].node.id) ||
        (idx >= 0 && idx < rows.length - 1 && rows[idx + 1].node.id) ||
        null;
      try {
        await deleteNode(projectId, node.type, node.id);
        await refresh();
        if (neighborId) setPendingFocusId(neighborId);
        onWBSChanged?.();
      } catch (err) {
        console.error(err);
      }
    },
    [projectId, refresh, onWBSChanged],
  );

  // ── Focus navigation ──────────────────────────────────────────────────────
  // Через flatRowsRef + useRef для focusedId, чтобы callback оставался stable.
  const focusedIdRef = useRef<string | null>(null);
  useEffect(() => {
    focusedIdRef.current = focusedId;
  }, [focusedId]);

  const moveFocus = useCallback(
    (delta: number) => {
      const rows = flatRowsRef.current;
      if (rows.length === 0) return;
      const currentId = focusedIdRef.current;
      const currentIdx = currentId ? rows.findIndex((r) => r.node.id === currentId) : -1;
      const nextIdx = Math.max(0, Math.min(rows.length - 1, currentIdx + delta));
      const nextNode = rows[nextIdx].node;
      const el = inputRefs.current.get(nextNode.id);
      if (el) {
        el.focus();
      }
      setFocusedId(nextNode.id);
    },
    [],
  );

  // ── Stable row handlers для React.memo OutlineRow ────────────────────────
  // Все handler-ы — стабильные refs (useCallback с пустыми/стабильными deps),
  // чтобы memo OutlineRow реально срабатывал и при изменении roots не было
  // каскадного ререндера всех 80 строк.
  const handleRowClick = useCallback((id: string) => {
    setFocusedId(id);
    inputRefs.current.get(id)?.focus();
  }, []);

  const handleNameChange = useCallback(
    (id: string, newName: string) => {
      applyPatch(id, { name: newName });
    },
    [applyPatch],
  );

  const handleOpenDetail = useCallback((id: string) => {
    setFocusedId(id);
    setDetailOpen(true);
  }, []);

  // В Доле бейдж ⚠N ведёт на /projects/{id}/risks; в arcspace риски узла
  // живут в detail-панели — открываем её на этой строке.
  const handleOpenRisks = useCallback((id: string) => {
    setFocusedId(id);
    setDetailOpen(true);
  }, []);

  const handleRegisterInputRef = useCallback((id: string, el: HTMLInputElement | null) => {
    if (el) inputRefs.current.set(id, el);
    else inputRefs.current.delete(id);
  }, []);

  // ── Keyboard handler на name-input строки ─────────────────────────────────
  // Alt-комбинации проверяются через e.code (KeyD/KeyE/ArrowLeft/ArrowRight) —
  // иначе на RU-раскладке e.key возвращает кириллический символ («в» вместо «d»)
  // и шорткат не срабатывает (фидбек архитектора).
  const handleRowKeyDown = useCallback(
    (e: React.KeyboardEvent<HTMLInputElement>, node: OutlineNode) => {
      const isMod = e.ctrlKey || e.metaKey;

      // Alt+D — toggle detail (через e.code — независимо от раскладки)
      if (e.altKey && e.code === "KeyD") {
        e.preventDefault();
        setDetailOpen((v) => !v);
        return;
      }
      // Alt+E — expand all / collapse all
      if (e.altKey && e.code === "KeyE") {
        e.preventDefault();
        if (expandedRef.current.size === 0) expandAll();
        else collapseAll();
        return;
      }
      // Alt+→ — раскрыть текущую (заменяет старую логику «стрелка на границе текста»,
      // которая требовала возюкать курсор в input'е — было неудобно)
      if (e.altKey && e.code === "ArrowRight") {
        e.preventDefault();
        if (node.children.length > 0 && !expandedRef.current.has(node.id)) toggleExpand(node.id);
        return;
      }
      // Alt+← — свернуть текущую
      if (e.altKey && e.code === "ArrowLeft") {
        e.preventDefault();
        if (expandedRef.current.has(node.id)) toggleExpand(node.id);
        return;
      }
      // Ctrl+/ — toggle expand current (legacy, оставляем)
      if (isMod && e.code === "Slash") {
        e.preventDefault();
        if (node.children.length > 0) toggleExpand(node.id);
        return;
      }

      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        e.currentTarget.blur(); // flush save
        createSibling(node);
        return;
      }
      if (e.key === "Tab" && !e.shiftKey) {
        e.preventDefault();
        e.currentTarget.blur();
        createChild(node);
        return;
      }
      // Delete или Ctrl+Backspace → удалить строку (даже если непустая).
      // Раньше для удаления строки приходилось сначала стирать текст, потом
      // нажимать Backspace на пустой — неудобно (фидбек архитектора).
      if (e.key === "Delete" || (e.key === "Backspace" && isMod)) {
        e.preventDefault();
        deleteRow(node);
        return;
      }
      // Backspace на пустой строке — оставлен как backup-шорткат
      if (e.key === "Backspace" && node.name === "") {
        e.preventDefault();
        deleteRow(node);
        return;
      }
      if (e.key === "ArrowDown" && !e.shiftKey) {
        e.preventDefault();
        moveFocus(1);
        return;
      }
      if (e.key === "ArrowUp" && !e.shiftKey) {
        e.preventDefault();
        moveFocus(-1);
        return;
      }
    },
    [createSibling, createChild, deleteRow, moveFocus, toggleExpand, expandAll, collapseAll],
  );

  // ── Render ────────────────────────────────────────────────────────────────
  if (loading && roots.length === 0) {
    return (
      <div className="flex items-center justify-center h-64">
        <RefreshCw className="h-5 w-5 animate-spin text-gray-400" />
      </div>
    );
  }

  return (
    <div className="flex h-[calc(100vh-220px)] border rounded-lg bg-white overflow-hidden">
      {/* Outline list */}
      <div className="flex-1 flex flex-col overflow-hidden">
        <div className="flex items-center justify-between px-3 py-1.5 border-b bg-gray-50 text-xs text-gray-500">
          <span>
            Enter — сиблинг · Tab — дочерняя · Delete — удалить · ↑↓ — навигация · Alt+→/← — свернуть/раскрыть · Alt+D — детали
          </span>
          <div className="flex items-center gap-1">
            <button
              type="button"
              onClick={expandAll}
              className="px-2 py-1 rounded hover:bg-gray-200 flex items-center gap-1"
              title="Развернуть всё"
            >
              <ChevronsUpDown className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              onClick={collapseAll}
              className="px-2 py-1 rounded hover:bg-gray-200 flex items-center gap-1"
              title="Свернуть всё"
            >
              <ChevronsDownUp className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              onClick={() => refresh(true)}
              className="px-2 py-1 rounded hover:bg-gray-200 flex items-center gap-1"
              title="Обновить"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} />
            </button>
            <button
              type="button"
              onClick={() => setDetailOpen((v) => !v)}
              className={
                "px-2 py-1 rounded flex items-center gap-1 " +
                (detailOpen ? "bg-blue-100 text-blue-700" : "hover:bg-gray-200")
              }
              title="Детали (Alt+D)"
            >
              <PanelRight className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto">
          {flatRows.length === 0 && (
            <div className="p-12 text-center text-gray-400">
              <p className="mb-3">Нет фаз</p>
              <button
                type="button"
                onClick={async () => {
                  const created = await createNode({ type: "phase", projectId, name: DEFAULT_NAMES.phase, orderIndex: 0 });
                  await refresh();
                  setPendingFocusId(created.id);
                  onWBSChanged?.();
                }}
                className="text-sm text-blue-600 hover:underline"
              >
                Добавить первую фазу
              </button>
            </div>
          )}
          {flatRows.map(({ node, depth }) => (
            <OutlineRow
              key={node.id}
              node={node}
              depth={depth}
              isFocused={focusedId === node.id}
              isExpanded={expanded.has(node.id)}
              hasChildren={node.children.length > 0}
              onClick={handleRowClick}
              onToggleExpand={toggleExpand}
              onNameChange={handleNameChange}
              onOpenDetail={handleOpenDetail}
              onOpenRisks={handleOpenRisks}
              registerInputRef={handleRegisterInputRef}
              onKeyDown={handleRowKeyDown}
            />
          ))}
        </div>
      </div>

      {detailOpen && focusedNode && (
        <OutlineDetailPanel
          node={focusedNode}
          projectId={projectId}
          roles={roles}
          onChange={(patch) => applyPatch(focusedNode.id, patch)}
          onClose={() => setDetailOpen(false)}
          onRiskCountDelta={(nodeId, delta) => {
            // Локально обновляем счётчик ⚠N на строке Outline без полного refresh
            setRoots((prev) =>
              prev.map((n) =>
                updateRiskCountRecursive(n, nodeId, delta),
              ),
            );
          }}
        />
      )}
    </div>
  );
}

// ─── Helpers ────────────────────────────────────────────────────────────────

function updateNodeInTree(roots: OutlineNode[], id: string, patch: Partial<OutlineNode>): OutlineNode[] {
  return roots.map((n) => updateRecursive(n, id, patch));
}

function updateRecursive(n: OutlineNode, id: string, patch: Partial<OutlineNode>): OutlineNode {
  if (n.id === id) return { ...n, ...patch };
  if (n.children.length === 0) return n;
  return { ...n, children: n.children.map((c) => updateRecursive(c, id, patch)) };
}

/** Локально инкрементит/декрементит riskCount на узле — для синхронизации
 *  бейджа ⚠N после create/delete риска без полного refresh tree. */
function updateRiskCountRecursive(n: OutlineNode, id: string, delta: number): OutlineNode {
  if (n.id === id) return { ...n, riskCount: Math.max(0, (n.riskCount ?? 0) + delta) };
  if (n.children.length === 0) return n;
  return { ...n, children: n.children.map((c) => updateRiskCountRecursive(c, id, delta)) };
}

/**
 * Из патча для UI выделяем только те поля, которые имеют смысл слать на API.
 * roleName — derived из roleId (бек его не принимает), riskCount/children/type/
 * parentId/orderIndex — derived или мутируется отдельными эндпоинтами.
 */
function toApiPatch(patch: Partial<OutlineNode>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  const keys: (keyof OutlineNode)[] = [
    "name",
    "description",
    "startDate",
    "endDate",
    "businessValue",
    "assumptions",
    "acceptanceCriteria",
    "constraints",
    "complexityLabel",
    "roleId",
    "estimatedHours",
    "dailyHours",
    "customRate",
  ];
  for (const k of keys) {
    if (!(k in patch)) continue;
    const v = patch[k];
    // Спецслучай: name. Бек требует non-empty string. Если юзер стёр всё —
    // НЕ шлём update (юзер либо допишет, либо удалит строку Backspace'ом).
    // Без этого guard auto-save падал в 400 «Expected string, received null».
    if (k === "name" && (v === "" || v == null)) continue;
    out[k] = v === "" ? null : v;
  }
  return out;
}

