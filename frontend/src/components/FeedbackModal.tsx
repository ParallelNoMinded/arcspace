import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { Camera, CheckCircle2, ImagePlus, Loader2, MessageSquarePlus, Trash2, X } from "lucide-react";
import { FEEDBACK_KINDS, submitFeedback, type FeedbackKind } from "../services/feedbackApi";

// Форма «Обратная связь» (ADR-047): тип, текст, скриншот по желанию;
// страница и проект прикладываются автоматически.

interface Props {
  onClose: () => void;
  /** «Мои обращения» — где отправленное и какой у него статус. */
  onOpenMine?: () => void;
  /** Админу — сразу во входящие бэклога. */
  onOpenBacklog?: () => void;
  projectId?: string;
  projectTitle?: string;
}

const MAX_SIDE = 1600;
const MAX_DATA_URL = 3.9 * 1024 * 1024; // ≈3 МБ после декодирования base64

/** Сжать изображение в JPEG: длинная сторона ≤ MAX_SIDE. */
export function shrinkCanvas(src: HTMLCanvasElement | HTMLImageElement, w: number, h: number): string {
  const k = Math.min(1, MAX_SIDE / Math.max(w, h));
  const c = document.createElement("canvas");
  c.width = Math.round(w * k);
  c.height = Math.round(h * k);
  const ctx = c.getContext("2d");
  if (!ctx) throw new Error("canvas недоступен");
  ctx.fillStyle = "#fff";
  ctx.fillRect(0, 0, c.width, c.height);
  ctx.drawImage(src, 0, 0, c.width, c.height);
  return c.toDataURL("image/jpeg", 0.82);
}

function fileToDataUrl(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const img = new Image();
      img.onload = () => {
        try {
          resolve(shrinkCanvas(img, img.naturalWidth, img.naturalHeight));
        } catch (e) {
          reject(e);
        }
      };
      img.onerror = () => reject(new Error("не удалось прочитать изображение"));
      img.src = reader.result as string;
    };
    reader.onerror = () => reject(new Error("не удалось прочитать файл"));
    reader.readAsDataURL(file);
  });
}

// html2canvas 1.4 не разбирает цвета CSS Color 4 (oklab/oklch), которые
// отдаёт Tailwind v4: в клоне документа подменяем их на rgba через canvas.
const MODERN_COLOR = /\b(?:oklab|oklch|lab|lch|color)\([^()]*\)/g;
const COLOR_PROPS = [
  "color", "background-color", "background-image", "border-top-color", "border-right-color",
  "border-bottom-color", "border-left-color", "outline-color", "text-decoration-color",
  "box-shadow", "fill", "stroke", "caret-color", "column-rule-color",
  "-webkit-text-stroke-color", "-webkit-text-fill-color",
];

export function legacyColors(doc: Document) {
  const ctx = doc.createElement("canvas").getContext("2d", { willReadFrequently: true });
  if (!ctx) return;
  const cache = new Map<string, string>();
  const toRgba = (c: string) => {
    let v = cache.get(c);
    if (v === undefined) {
      ctx.clearRect(0, 0, 1, 1);
      ctx.fillStyle = "rgba(0,0,0,0)";
      ctx.fillStyle = c;
      ctx.fillRect(0, 0, 1, 1);
      const [r, g, b, a] = ctx.getImageData(0, 0, 1, 1).data;
      v = `rgba(${r}, ${g}, ${b}, ${+(a / 255).toFixed(3)})`;
      cache.set(c, v);
    }
    return v;
  };
  const view = doc.defaultView;
  if (!view) return;
  // Иначе подмена запускает transition и computed-цвет снова промежуточный oklab.
  const freeze = doc.createElement("style");
  freeze.textContent = "*,*::before,*::after{transition:none!important;animation:none!important}";
  doc.head.appendChild(freeze);
  doc.querySelectorAll<HTMLElement | SVGElement>("*").forEach((el) => {
    const cs = view.getComputedStyle(el);
    for (const prop of COLOR_PROPS) {
      const val = cs.getPropertyValue(prop);
      if (val && MODERN_COLOR.test(val)) {
        el.style.setProperty(prop, val.replace(MODERN_COLOR, toRgba), "important");
      }
      MODERN_COLOR.lastIndex = 0;
    }
  });
}

async function captureScreen(): Promise<string> {
  const { default: html2canvas } = await import("html2canvas");
  // @types/html2canvas описывает 0.5; x/y/ignoreElements есть в 1.4.
  const opts = {
    x: window.scrollX,
    y: window.scrollY,
    width: window.innerWidth,
    height: window.innerHeight,
    logging: false,
    useCORS: true,
    ignoreElements: (el: Element) => el.hasAttribute?.("data-feedback-ignore"),
    onclone: (doc: Document) => legacyColors(doc),
  } as unknown as Parameters<typeof html2canvas>[1];
  const canvas = await html2canvas(document.body, opts);
  return shrinkCanvas(canvas, canvas.width, canvas.height);
}

export function FeedbackModal({ onClose, onOpenMine, onOpenBacklog, projectId, projectTitle }: Props) {
  const [kind, setKind] = useState<FeedbackKind>("idea");
  const [text, setText] = useState("");
  const [shot, setShot] = useState<string | null>(null);
  const [busy, setBusy] = useState<"" | "capture" | "send">("");
  const [error, setError] = useState<string | null>(null);
  const [sent, setSent] = useState(false);
  const page = window.location.pathname + window.location.search;

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const setImage = (url: string) => {
    if (url.length > MAX_DATA_URL) {
      setError("Скриншот больше 3 МБ — обрежьте его или приложите другой");
      return;
    }
    setError(null);
    setShot(url);
  };

  const capture = async () => {
    setBusy("capture");
    try {
      setImage(await captureScreen());
    } catch (e) {
      setError(`Не удалось снять экран: ${e instanceof Error ? e.message : e}`);
    } finally {
      setBusy("");
    }
  };

  const attach = async (file: Blob | null | undefined) => {
    if (!file || !file.type.startsWith("image/")) return;
    try {
      setImage(await fileToDataUrl(file));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const send = async () => {
    if (!text.trim()) return;
    setBusy("send");
    setError(null);
    try {
      await submitFeedback({ kind, text: text.trim(), page, projectId, projectTitle, screenshot: shot ?? undefined });
      setSent(true);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy("");
    }
  };

  return createPortal(
    <div data-feedback-ignore className="fixed inset-0 z-50 overflow-y-auto bg-overlay backdrop-blur-sm" onClick={onClose}>
      <div className="flex min-h-full justify-center p-4">
        <div role="dialog" aria-label="Обратная связь" onClick={(e) => e.stopPropagation()}
          onPaste={(e) => {
            const item = Array.from(e.clipboardData.items).find((i) => i.type.startsWith("image/"));
            if (item) { e.preventDefault(); void attach(item.getAsFile()); }
          }}
          className="m-auto w-full max-w-lg bg-panel border border-panel rounded-xl shadow-2xl">
          <div className="flex items-center justify-between gap-2 p-4 border-b border-panel">
            <h2 className="text-base font-bold text-primary flex items-center gap-2">
              <MessageSquarePlus className="w-4 h-4 text-cyan-400" /> Обратная связь
            </h2>
            <button type="button" onClick={onClose} aria-label="Закрыть" className="p-1 rounded hover:bg-elevated cursor-pointer">
              <X className="w-4 h-4 text-secondary" />
            </button>
          </div>

          {sent ? (
            <div className="p-6 flex flex-col items-center gap-3 text-center">
              <CheckCircle2 className="w-8 h-8 text-emerald-400" />
              <p className="text-sm text-primary">Спасибо! Обращение попало во входящие бэклога ArcSpace.</p>
              <p className="text-xs text-secondary">
                Администратор разберёт его: задаст раздел, приоритет и исполнителя. Статус видно в «Моих обращениях».
              </p>
              <div className="flex flex-wrap justify-center gap-2">
                {onOpenMine && (
                  <button type="button" onClick={() => { onClose(); onOpenMine(); }}
                    className="h-8 px-4 text-xs rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white cursor-pointer">
                    Мои обращения
                  </button>
                )}
                {onOpenBacklog && (
                  <button type="button" onClick={() => { onClose(); onOpenBacklog(); }}
                    className="h-8 px-4 text-xs rounded-lg border border-panel bg-elevated text-primary hover:border-cyan-500/60 cursor-pointer">
                    Бэклог обращений
                  </button>
                )}
                <button type="button" onClick={onClose}
                  className="h-8 px-4 text-xs rounded-lg border border-panel bg-elevated text-secondary hover:border-cyan-500/60 cursor-pointer">
                  Закрыть
                </button>
              </div>
            </div>
          ) : (
            <div className="p-4 flex flex-col gap-3">
              <div className="flex gap-1.5" role="radiogroup" aria-label="Тип обращения">
                {FEEDBACK_KINDS.map((k) => (
                  <button key={k.id} type="button" role="radio" aria-checked={kind === k.id}
                    onClick={() => setKind(k.id)}
                    className={`flex-1 h-8 text-xs rounded-lg border cursor-pointer transition-colors ${
                      kind === k.id
                        ? "border-cyan-400 bg-cyan-950/30 text-cyan-300"
                        : "border-panel bg-elevated text-secondary hover:border-cyan-500/60"
                    }`}>
                    {k.label}
                  </button>
                ))}
              </div>

              <textarea
                autoFocus
                value={text}
                onChange={(e) => setText(e.target.value)}
                maxLength={5000}
                rows={6}
                aria-label="Текст обращения"
                placeholder={kind === "bug"
                  ? "Что делали, что ожидали и что произошло"
                  : kind === "ux" ? "Что неудобно и как было бы удобнее" : "Что стоит добавить или улучшить"}
                className="w-full p-2.5 text-sm rounded-lg bg-elevated border border-panel text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500/60 resize-y"
              />

              <div className="flex flex-col gap-2">
                {shot ? (
                  <div className="relative">
                    <img src={shot} alt="Скриншот" className="w-full max-h-48 object-contain rounded-lg border border-panel bg-elevated" />
                    <button type="button" onClick={() => setShot(null)} aria-label="Убрать скриншот"
                      className="absolute top-1.5 right-1.5 p-1 rounded bg-panel/90 border border-panel hover:border-red-500/60 cursor-pointer">
                      <Trash2 className="w-3.5 h-3.5 text-red-400" />
                    </button>
                  </div>
                ) : (
                  <div className="flex gap-2">
                    <button type="button" onClick={capture} disabled={busy !== ""}
                      className="flex-1 h-8 text-xs rounded-lg border border-panel bg-elevated text-secondary hover:border-cyan-500/60 cursor-pointer flex items-center justify-center gap-1.5 disabled:opacity-50">
                      {busy === "capture" ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Camera className="w-3.5 h-3.5" />}
                      Снимок экрана
                    </button>
                    <label className="flex-1 h-8 text-xs rounded-lg border border-panel bg-elevated text-secondary hover:border-cyan-500/60 cursor-pointer flex items-center justify-center gap-1.5">
                      <ImagePlus className="w-3.5 h-3.5" /> Файл
                      <input type="file" accept="image/*" className="hidden" aria-label="Приложить изображение"
                        onChange={(e) => { void attach(e.target.files?.[0]); e.target.value = ""; }} />
                    </label>
                  </div>
                )}
                <p className="text-[11px] text-muted">Скриншот по желанию — можно вставить из буфера (Ctrl+V).</p>
              </div>

              <div className="text-[11px] font-mono text-muted flex flex-col gap-0.5">
                <span>Страница: {page}</span>
                {(projectTitle || projectId) && <span>Проект: {projectTitle || projectId}</span>}
              </div>

              {error && <p className="text-xs text-red-400">{error}</p>}

              <div className="flex items-center justify-end gap-2">
                {onOpenMine && (
                  <button type="button" onClick={() => { onClose(); onOpenMine(); }}
                    className="mr-auto text-xs text-cyan-400 hover:underline cursor-pointer">
                    Мои обращения
                  </button>
                )}
                <button type="button" onClick={onClose}
                  className="h-8 px-3 text-xs rounded-lg border border-panel bg-elevated text-secondary cursor-pointer">
                  Отмена
                </button>
                <button type="button" onClick={send} disabled={!text.trim() || busy !== ""}
                  className="h-8 px-4 text-xs rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white cursor-pointer flex items-center gap-1.5 disabled:opacity-50 disabled:cursor-not-allowed">
                  {busy === "send" && <Loader2 className="w-3.5 h-3.5 animate-spin" />}
                  Отправить
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
}
