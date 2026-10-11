import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { X, Plus, Upload, ClipboardList, Trash2 } from "lucide-react";
import { useAuth } from "../hooks/useAuth";
import {
  fetchAdminUsers,
  addUsersToWhitelist,
  setUserRole,
  deleteUserAccess,
  fetchRoleJournal,
  type AdminUserInfo,
  type RoleJournalEntry,
} from "../services/api";

interface AccessModalProps {
  onClose: () => void;
}

const ROLE_LABEL: Record<string, string> = {
  developer: "Разработчик",
  admin: "Администратор",
};

function roleLabel(role: string): string {
  return ROLE_LABEL[role] ?? role;
}

export function AccessModal({ onClose }: AccessModalProps) {
  const { auth } = useAuth();
  const [users, setUsers] = useState<AdminUserInfo[]>([]);
  const [journal, setJournal] = useState<RoleJournalEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [email, setEmail] = useState("");
  const [adding, setAdding] = useState(false);
  const [showPaste, setShowPaste] = useState(false);
  const [pasteText, setPasteText] = useState("");
  const [savingRoles, setSavingRoles] = useState<Record<string, boolean>>({});
  const fileRef = useRef<HTMLInputElement>(null);

  const load = async () => {
    try {
      setLoading(true);
      setError(null);
      const [list, log] = await Promise.all([fetchAdminUsers(), fetchRoleJournal()]);
      setUsers(list);
      setJournal(log);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const handleAdd = async (rawLines: string[]) => {
    if (adding) return;
    setAdding(true);
    setError(null);
    try {
      await addUsersToWhitelist(rawLines);
      setEmail("");
      setPasteText("");
      setShowPaste(false);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setAdding(false);
    }
  };

  const handleFile = async (file: File | undefined) => {
    if (!file) return;
    const text = await file.text();
    if (fileRef.current) fileRef.current.value = "";
    await handleAdd(text.split("\n"));
  };

  const handleRoleChange = async (userEmail: string, role: string) => {
    setSavingRoles((s) => ({ ...s, [userEmail]: true }));
    setError(null);
    try {
      await setUserRole(userEmail, role);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSavingRoles((s) => ({ ...s, [userEmail]: false }));
    }
  };

  const handleDelete = async (userEmail: string) => {
    if (!window.confirm(`Удалить доступ ${userEmail}?`)) return;
    setError(null);
    try {
      await deleteUserAccess(userEmail);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  // Портал в body: модалка монтируется из Header (sticky + backdrop-blur),
  // без портала fixed-оверлей позиционируется относительно шапки, а не
  // вьюпорта — окно «уезжает» и перекрывается навигацией.
  return createPortal(
    <div
      className="fixed inset-0 z-50 overflow-y-auto bg-overlay backdrop-blur-sm"
      onClick={onClose}
    >
      {/* m-auto вместо items-center: окно по центру, но при переполнении
          верх не обрезается — оверлей скроллится, шапка доступна. */}
      <div className="flex min-h-full justify-center p-4">
        <div
          className="m-auto w-full max-w-3xl max-h-[90vh] overflow-y-auto bg-panel border border-panel rounded-xl shadow-2xl"
          onClick={(e) => e.stopPropagation()}
        >
        <div className="flex items-center justify-between p-4 border-b border-panel sticky top-0 bg-panel z-10">
          <h2 className="text-base font-bold text-primary">Управление доступами</h2>
          <button
            onClick={onClose}
            className="w-9 h-9 flex items-center justify-center rounded-lg bg-elevated border border-panel text-primary hover:text-red-400 hover:border-red-500/50 transition-colors cursor-pointer"
            title="Закрыть"
            aria-label="Закрыть"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <div className="p-4 space-y-4">
          {error && (
            <div className="text-xs font-mono text-red-400 bg-red-950/20 border border-red-800/30 rounded-lg px-3 py-2">
              {error}
            </div>
          )}

          <div>
            <div className="text-[11px] font-mono uppercase tracking-wider text-muted mb-2">
              Добавить в белый список
            </div>
            <div className="flex gap-2">
              <input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && email.trim()) handleAdd([email]);
                }}
                placeholder="name@raftds.com"
                className="flex-1 max-w-xs bg-input border border-panel/80 rounded-lg px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
              />
              <button
                onClick={() => email.trim() && handleAdd([email])}
                disabled={adding || !email.trim()}
                title="Добавить"
                className="w-9 h-9 flex items-center justify-center rounded-lg border border-cyan-500/50 text-cyan-300 hover:bg-cyan-500/10 disabled:opacity-40 cursor-pointer"
              >
                <Plus className="w-4 h-4" />
              </button>
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
            <button
              onClick={() => fileRef.current?.click()}
              className="px-3 py-2.5 bg-elevated border border-panel text-primary text-xs font-mono rounded-lg hover:border-cyan-500/50 transition-colors cursor-pointer flex items-center justify-center gap-2"
            >
              <Upload className="w-3.5 h-3.5" />
                Загрузить файл (.csv / .txt)
            </button>
            <input
              ref={fileRef}
              type="file"
              accept=".csv,.txt,text/plain,text/csv"
              className="hidden"
              onChange={(e) => handleFile(e.target.files?.[0])}
            />
            <button
              onClick={() => setShowPaste((s) => !s)}
              className="px-3 py-2.5 bg-elevated border border-panel text-primary text-xs font-mono rounded-lg hover:border-cyan-500/50 transition-colors cursor-pointer flex items-center justify-center gap-2"
            >
              <ClipboardList className="w-3.5 h-3.5" />
              Вставить списком
            </button>
          </div>

          {showPaste && (
            <div className="space-y-2">
              <textarea
                value={pasteText}
                onChange={(e) => setPasteText(e.target.value)}
                placeholder={"ivan@raftds.com\ndaria@raftds.com"}
                rows={4}
                className="w-full bg-input border border-panel/80 rounded-lg px-3 py-2 text-xs font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
              />
              <button
                onClick={() => pasteText.trim() && handleAdd(pasteText.split("\n"))}
                disabled={adding || !pasteText.trim()}
                className="px-4 py-2 bg-cyan-600 hover:bg-cyan-500 disabled:opacity-50 text-white text-xs font-mono rounded-lg transition-colors cursor-pointer"
              >
                {adding ? "Добавление..." : "Добавить"}
              </button>
            </div>
          )}

          {loading ? (
            <div className="text-xs font-mono text-muted py-6 text-center">Загрузка...</div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left">
                <thead>
                  <tr className="text-[10px] font-mono uppercase tracking-wider text-muted border-b border-panel">
                    <th className="py-2 pr-3 font-medium">Email</th>
                    <th className="py-2 pr-3 font-medium">Роль</th>
                    <th className="py-2 pr-3 font-medium">Статус</th>
                    <th className="py-2 font-medium">Действия</th>
                  </tr>
                </thead>
                <tbody>
                  {users.map((u) => {
                    const isSelf = auth?.email?.toLowerCase() === u.email.toLowerCase();
                    return (
                      <tr key={u.email} className="border-b border-panel/50 text-xs font-mono">
                        <td className="py-2 pr-3 text-primary break-all">{u.email}</td>
                        <td className="py-2 pr-3">
                          <select
                            value={u.role}
                            disabled={isSelf || savingRoles[u.email]}
                            title={isSelf ? "Свою роль снять нельзя" : undefined}
                            onChange={(e) => handleRoleChange(u.email, e.target.value)}
                            className="bg-input border border-panel/80 rounded-lg px-2 py-1.5 text-[11px] font-mono text-primary focus:outline-none focus:border-cyan-500 disabled:opacity-60"
                          >
                            <option value="developer">Разработчик</option>
                            <option value="admin">Администратор</option>
                          </select>
                        </td>
                        <td className="py-2 pr-3">
                          {u.last_login_at ? (
                            <span className="text-[10px] px-2 py-0.5 rounded-full bg-emerald-950/40 text-emerald-400 border border-emerald-800/30">
                              Активен
                            </span>
                          ) : (
                            <span className="text-[10px] px-2 py-0.5 rounded-full bg-amber-950/40 text-amber-300 border border-amber-800/30">
                              Ожидает регистрации
                            </span>
                          )}
                        </td>
                        <td className="py-2">
                          {!isSelf ? (
                            <button
                              onClick={() => handleDelete(u.email)}
                              title="Удалить доступ"
                              className="px-2.5 py-1.5 border border-red-500/40 hover:bg-red-500/10 text-red-400 text-[11px] rounded-lg cursor-pointer flex items-center gap-1.5"
                            >
                              <Trash2 className="w-3 h-3" />
                              Удалить доступ
                            </button>
                          ) : (
                            <span className="text-[10px] text-muted">это вы</span>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
              {users.length === 0 && (
                <div className="text-xs font-mono text-muted py-4 text-center">Нет пользователей</div>
              )}
            </div>
          )}

          <div>
            <h3 className="text-xs font-mono font-semibold text-primary mb-2">Журнал смены ролей</h3>
            {journal.length === 0 ? (
              <div className="text-[11px] font-mono text-muted">Пока пусто</div>
            ) : (
              <ul className="space-y-1.5 max-h-48 overflow-y-auto">
                {journal.map((e, i) => (
                  <li
                    key={`${e.created_at}-${e.email}-${i}`}
                    className="flex items-center justify-between gap-3 text-[11px] font-mono text-secondary"
                  >
                    <span className="truncate">
                      <span className="text-primary">{e.actor || "—"}</span>
                      {" → "}
                      <span className="text-primary">{e.email}</span>
                      {": "}
                      {roleLabel(e.old_role)} → {roleLabel(e.new_role)}
                    </span>
                    <span className="text-muted whitespace-nowrap">
                      {new Date(e.created_at).toLocaleString("ru-RU", {
                        day: "2-digit",
                        month: "2-digit",
                        year: "numeric",
                        hour: "2-digit",
                        minute: "2-digit",
                      })}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>

        <div className="flex justify-end p-4 border-t border-panel sticky bottom-0 bg-panel">
          <button
            onClick={onClose}
            className="px-5 py-2 bg-elevated border border-panel text-primary text-xs font-mono rounded-lg hover:border-cyan-500/60 transition-colors cursor-pointer"
          >
            Закрыть
          </button>
        </div>
        </div>
      </div>
    </div>,
    document.body
  );
}
