import { useMemo, useState, useEffect, useRef, useCallback } from "react";
import bundleUrl from "swagger-editor-dist/swagger-editor-bundle.js?url";
import presetUrl from "swagger-editor-dist/swagger-editor-standalone-preset.js?url";
import cssUrl from "swagger-editor-dist/swagger-editor.css?url";

interface Props {
  spec: string;
  theme?: "dark" | "light";
  onValidateErrors?: (errors: string | null) => void;
  /** Вызывается при изменении YAML пользователем внутри редактора (поллинг ~1 сек). */
  onSpecChange?: (yaml: string) => void;
}

const THEMES: Record<string, Record<string, string>> = {
  dark: {
    bgPage: "#0a0e14",
    bgPanel: "#131821",
    bgElevated: "#1a2130",
    border: "#2a3346",
    textPrimary: "#e2e8f0",
    textSecondary: "#94a3b8",
    textMuted: "#64748b",
    accent: "#06b6d4",
    accentText: "#22d3ee",
    danger: "#f87171",
    cmBg: "#0a0e14",
    cmColor: "#e2e8f0",
    cmCursor: "#06b6d4",
    cmGutter: "#131821",
    cmGutterBorder: "#2a3346",
    scrollbarTrack: "#0a0e14",
    scrollbarThumb: "#2a3346",
    scrollbarThumbHover: "#3b4a5e",
    methodGet: "#22d3ee",
    methodPost: "#4ade80",
    methodPut: "#fbbf24",
    methodDelete: "#f87171",
    methodPatch: "#c084fc",
    tagColor: "#22d3ee",
    linkColor: "#22d3ee",
    opblockBg: "#1a2130",
    opblockBorder: "#2a3346",
    inputBg: "#0a0e14",
    highlight: "#06b6d4",
  },
  light: {
    bgPage: "#f8fafc",
    bgPanel: "#ffffff",
    bgElevated: "#f1f5f9",
    border: "#e2e8f0",
    textPrimary: "#0f172a",
    textSecondary: "#334155",
    textMuted: "#475569",
    accent: "#0891b2",
    accentText: "#0e7490",
    danger: "#dc2626",
    cmBg: "#ffffff",
    cmColor: "#0f172a",
    cmCursor: "#0891b2",
    cmGutter: "#f1f5f9",
    cmGutterBorder: "#e2e8f0",
    scrollbarTrack: "#f1f5f9",
    scrollbarThumb: "#cbd5e1",
    scrollbarThumbHover: "#94a3b8",
    methodGet: "#0891b2",
    methodPost: "#16a34a",
    methodPut: "#ca8a04",
    methodDelete: "#dc2626",
    methodPatch: "#9333ea",
    tagColor: "#0891b2",
    linkColor: "#0891b2",
    opblockBg: "#ffffff",
    opblockBorder: "#e2e8f0",
    inputBg: "#ffffff",
    highlight: "#0891b2",
  },
};

function buildStyles(t: Record<string, string>): string {
  return `
* { margin: 0; padding: 0; box-sizing: border-box; }
html, body { height: 100%; width: 100%; overflow: hidden; }
body { background: ${t.bgPage}; color: ${t.textPrimary}; font-family: system-ui, -apple-system, sans-serif; }
#swagger-editor { height: 100vh; width: 100%; display: flex; flex-direction: column; }
.TopBar { display: none !important; }

.Pane2 { background: ${t.bgPanel}; height: 100%; overflow-y: auto; }
.Pane2 .CodeMirror { background: ${t.cmBg}; color: ${t.cmColor}; height: 100% !important; font-family: 'JetBrains Mono', 'Fira Code', monospace; font-size: 12px; }
.Pane2 .CodeMirror-cursor { border-color: ${t.cmCursor} !important; }
.Pane2 .CodeMirror-gutters { background: ${t.cmGutter}; border-right: 1px solid ${t.cmGutterBorder}; }
.Pane2 .editor-wrapper { background: ${t.bgPanel}; height: 100%; }
.Pane2 .SplitPane { height: 100% !important; }
.Pane2 .Pane { height: 100% !important; }

.Pane1 { background: ${t.bgPanel}; height: 100%; overflow-y: auto; }
.Pane1 .response-col_description { color: ${t.textPrimary}; }
.Pane1 .opblock-tag { color: ${t.tagColor}; font-weight: 600; font-size: 14px; }
.Pane1 .opblock-tag:hover { color: ${t.accent}; }
.Pane1 .opblock-summary-description { color: ${t.textMuted}; }
.Pane1 .opblock-summary-method { font-weight: 700; font-size: 11px; min-width: 60px; text-align: center; border-radius: 4px; padding: 2px 6px; }
.Pane1 .opblock-summary-get .opblock-summary-method { background: ${t.methodGet}22; color: ${t.methodGet}; }
.Pane1 .opblock-summary-post .opblock-summary-method { background: ${t.methodPost}22; color: ${t.methodPost}; }
.Pane1 .opblock-summary-put .opblock-summary-method { background: ${t.methodPut}22; color: ${t.methodPut}; }
.Pane1 .opblock-summary-delete .opblock-summary-method { background: ${t.methodDelete}22; color: ${t.methodDelete}; }
.Pane1 .opblock-summary-patch .opblock-summary-method { background: ${t.methodPatch}22; color: ${t.methodPatch}; }
.Pane1 .btn { border-radius: 6px; font-size: 12px; }
.Pane1 .btn.execute { background: ${t.accent}; color: white; border: none; }
.Pane1 .parameter__name { color: ${t.textPrimary}; font-weight: 600; }
.Pane1 .parameter__type { color: ${t.textMuted}; font-size: 11px; }
.Pane1 .model-box { background: ${t.bgPage}; border-radius: 8px; border: 1px solid ${t.border}; }
.Pane1 .model-title { color: ${t.textPrimary}; font-weight: 600; }
.Pane1 table { background: ${t.bgPage}; border-radius: 8px; }
.Pane1 th { background: ${t.bgElevated}; color: ${t.textMuted}; font-size: 11px; text-transform: uppercase; letter-spacing: 0.5px; padding: 8px 12px; }
.Pane1 td { background: ${t.bgPage}; color: ${t.textPrimary}; border-color: ${t.border}; padding: 6px 12px; font-size: 12px; }
.Pane1 .response-col_status { color: ${t.textPrimary}; font-weight: 600; }
.Pane1 .responses-inner { background: ${t.bgPage}; border-radius: 8px; border: 1px solid ${t.border}; }
.Pane1 .response-col_links { color: ${t.linkColor}; }
a { color: ${t.linkColor}; text-decoration: none; }
a:hover { text-decoration: underline; }
.scheme-container { background: ${t.bgElevated} !important; box-shadow: none !important; border-radius: 8px; margin: 8px; }
.Pane1 .opblock { background: ${t.opblockBg}; border-color: ${t.opblockBorder}; border-radius: 8px; margin: 8px; box-shadow: 0 1px 3px rgba(0,0,0,0.08); }
.Pane1 .opblock .opblock-summary { border-color: ${t.opblockBorder}; padding: 8px 12px; }
.Pane1 .opblock .opblock-section-header { background: ${t.bgElevated}; border-color: ${t.opblockBorder}; border-radius: 8px 8px 0 0; padding: 8px 12px; }
.Pane1 .opblock .opblock-section-header h4 { color: ${t.textPrimary}; font-size: 13px; }
.Pane1 .opblock-description-wrapper p { color: ${t.textSecondary}; font-size: 12px; line-height: 1.5; }
.Pane1 .opblock .tab li { color: ${t.textMuted}; font-size: 12px; }
.Pane1 .opblock .tab li.current { color: ${t.accent}; font-weight: 600; border-bottom: 2px solid ${t.accent}; }
.Pane1 input[type=text] { background: ${t.inputBg}; color: ${t.textPrimary}; border-color: ${t.border}; border-radius: 6px; padding: 6px 10px; font-size: 12px; }
.Pane1 select { background: ${t.inputBg}; color: ${t.textPrimary}; border-color: ${t.border}; border-radius: 6px; padding: 6px 10px; font-size: 12px; }
.Pane1 textarea { background: ${t.inputBg}; color: ${t.textPrimary}; border-color: ${t.border}; border-radius: 6px; font-size: 12px; }
.Pane1 .copy-to-clipboard { display: none; }
.Pane1 .download-url-button { display: none; }
.Pane1 .servers { display: none; }
.Pane1 .information-container { display: none; }
.Pane1 .models { display: none; }
.Pane1 .responses-wrapper .responses-inner h4 { color: ${t.textPrimary}; font-size: 14px; }
.Pane1 .response-content-type { color: ${t.textMuted}; font-size: 11px; }
.Pane1 .markdown p { color: ${t.textSecondary}; }
.Pane1 .markdown code { background: ${t.bgElevated}; color: ${t.accent}; padding: 1px 4px; border-radius: 3px; font-size: 11px; }
.Pane1 .highlight-code { background: ${t.bgPage}; }
.Pane1 .loading-container { background: ${t.bgPage}; }
::-webkit-scrollbar { width: 8px; height: 8px; }
::-webkit-scrollbar-track { background: ${t.scrollbarTrack}; }
::-webkit-scrollbar-thumb { background: ${t.scrollbarThumb}; border-radius: 4px; }
::-webkit-scrollbar-thumb:hover { background: ${t.scrollbarThumbHover}; }
.SplitPane { height: 100% !important; }
`;
}

export function SwaggerEditorPane({ spec, theme = "dark", onValidateErrors, onSpecChange }: Props) {
  const styles = useMemo(() => buildStyles(THEMES[theme] || THEMES.dark), [theme]);
  // Последняя спека, отправленная самим редактором через postMessage.
  // Если входящий prop spec совпадает с ней — это результат нашего же автосохранения
  // правок, и пересобирать iframe не нужно (иначе сбросятся курсор и скролл).
  const lastPostedSpecRef = useRef<string | null>(null);
  // Спека, по которой фактически собран текущий iframe; меняется только внешними изменениями.
  const [builtSpec, setBuiltSpec] = useState(spec);
  // Генерационный счётчик: растёт при каждой внешней смене spec. Сообщения из
  // старого iframe (с меньшим gen) игнорируются — не могут «откатить» новую спеку.
  const GENERATION_REF = useRef<number>(0);
  const reportedGenRef = useRef<number>(0);

  useEffect(() => {
    if (spec !== lastPostedSpecRef.current) {
      GENERATION_REF.current += 1;
      setBuiltSpec(spec);
    }
  }, [spec]);

  const srcdoc = useMemo(() => {
    const specData = typeof builtSpec === "string" ? builtSpec : JSON.stringify(builtSpec, null, 2);
    // Экранируем `<`, чтобы конструкция вида "</script>" внутри YAML не могла
    // закрыть инлайновый <script> в srcdoc и сломать редактор.
    const specJSON = JSON.stringify(specData).replace(/</g, "\\u003c");
    return `<!DOCTYPE html>
<html>
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Редактор OpenAPI спецификации</title>
  <link rel="stylesheet" href="${cssUrl}" />
  <style>${styles}</style>
</head>
<body>
  <div id="swagger-editor"></div>
  <script src="${bundleUrl}"></script>
  <script src="${presetUrl}"></script>
  <script>
    window.onload = function() {
      var builtGen = ${GENERATION_REF.current};
      var specData = ${specJSON};
      try {
        var editor = SwaggerEditorBundle({
          dom_id: '#swagger-editor',
          spec: specData,
          presets: [SwaggerEditorStandalonePreset],
          layout: 'StandaloneLayout',
          locale: 'ru',
        });
        if (editor && typeof editor.onValidate === 'function') {
          editor.onValidate(function(obj) {
            var issues = (obj && obj.errors) ? obj.errors : [];
            window.parent.postMessage({
              source: 'arcspace-swagger',
              gen: builtGen,
              errors: issues.map(function(e) {
                return {
                  type: e.level === 'error' ? 'semantic' : (e.type || 'warning'),
                  message: e.message || '',
                  line: e.line || null
                };
              })
            }, '*');
          });
        }
        setTimeout(function() {
          var topBar = document.querySelector('.TopBar');
          if (topBar) topBar.style.display = 'none';
        }, 100);
        // Поллинг содержимого CodeMirror: сообщаем родителю об изменениях YAML.
        // Первый тик только фиксирует базовое значение (без отправки).
        var lastSentSpec = null;
        setInterval(function() {
          try {
            var cmEl = document.querySelector('.Pane2 .CodeMirror');
            var cur = (cmEl && cmEl.CodeMirror) ? cmEl.CodeMirror.getValue() : null;
            if (cur === null || typeof cur !== 'string') return;
            if (lastSentSpec === null) { lastSentSpec = cur; return; }
            if (cur !== lastSentSpec) {
              lastSentSpec = cur;
              window.parent.postMessage({ source: 'arcspace-swagger', gen: builtGen, spec: cur }, '*');
            }
          } catch(e) {}
        }, 1000);
      } catch(e) {
        document.body.innerHTML = '<div style="padding:20px;color:#f87171;font-family:monospace;font-size:14px;">Ошибка Swagger Editor: ' + e.message + '</div>';
      }
    };
  </script>
</body>
</html>`;
  }, [builtSpec, styles]);

  const handleMessage = useCallback((ev: MessageEvent) => {
    const d = ev.data;
    if (!d || d.source !== "arcspace-swagger") return;
    // Сообщения от старого iframe (сгенерированного до последней внешней смены spec)
    // игнорируем — поллинг старого CodeMirror мог прочитать старую спеку и «откатить»
    // новую через автосохранение.
    if (typeof d.gen === "number" && d.gen < GENERATION_REF.current) return;
    if (typeof d.spec === "string") {
      lastPostedSpecRef.current = d.spec;
      reportedGenRef.current = d.gen ?? GENERATION_REF.current;
      onSpecChange?.(d.spec);
    }
    if (!Array.isArray(d.errors) || d.errors.length === 0) {
      onValidateErrors?.(null);
      return;
    }
    const lines = d.errors
      .slice(0, 20)
      .map((e: { type?: string; message?: string; line?: number | null }) => {
        const where = e.line ? ` (строка ${e.line})` : "";
        return `- [${e.type || "semantic"}] ${e.message || ""}${where}`;
      });
    onValidateErrors?.(lines.join("\n"));
  }, [onValidateErrors, onSpecChange]);

  useEffect(() => {
    window.addEventListener("message", handleMessage);
    return () => window.removeEventListener("message", handleMessage);
  }, [handleMessage]);

  return (
    <iframe
      title="Редактор OpenAPI спецификации"
      srcDoc={srcdoc}
      className="w-full h-full border-2 border-panel rounded-xl bg-card"
      sandbox="allow-scripts allow-same-origin"
      key={`swagger-regen-${builtSpec.length}-${GENERATION_REF.current}`}
    />
  );
}
