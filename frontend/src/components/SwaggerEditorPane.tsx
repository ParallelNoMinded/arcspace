import { useMemo } from "react";
import bundleUrl from "swagger-editor-dist/swagger-editor-bundle.js?url";
import presetUrl from "swagger-editor-dist/swagger-editor-standalone-preset.js?url";
import cssUrl from "swagger-editor-dist/swagger-editor.css?url";

interface Props {
  spec: string;
}

const DARK_STYLES = `
* { margin: 0; padding: 0; box-sizing: border-box; }
html, body, #swagger-editor { height: 100%; width: 100%; overflow: hidden; }
body { background: #0d1117; color: #e6edf3; }
.TopBar { display: none !important; }
.Pane2 { background: #0d1117; }
.Pane2 .CodeMirror { background: #0d1117; color: #e6edf3; }
.Pane2 .CodeMirror-cursor { border-color: #06b6d4; }
.Pane2 .CodeMirror-gutters { background: #161b22; border-right: 1px solid #30363d; }
.Pane2 .editor-wrapper { background: #0d1117; }
.Pane1 { background: #161b22; overflow-y: auto; }
.Pane1 .response-col_description { color: #e6edf3; }
.Pane1 .opblock-tag { color: #58a6ff; }
.Pane1 .opblock-summary-description { color: #8b949e; }
.Pane1 .opblock-summary-method { font-weight: 600; }
.Pane1 .btn { border-radius: 6px; }
.Pane1 .parameter__name { color: #e6edf3; }
.Pane1 .parameter__type { color: #8b949e; }
.Pane1 .model-box { background: #0d1117; }
.Pane1 .model-title { color: #e6edf3; }
.Pane1 table { background: #0d1117; }
.Pane1 th { background: #161b22; color: #8b949e; }
.Pane1 td { background: #0d1117; color: #e6edf3; border-color: #30363d; }
.Pane1 .response-col_status { color: #e6edf3; }
.Pane1 .responses-inner { background: #0d1117; }
a { color: #58a6ff; }
.scheme-container { background: #161b22 !important; box-shadow: none !important; }
.Pane1 .opblock { background: #161b22; border-color: #30363d; }
.Pane1 .opblock .opblock-summary { border-color: #30363d; }
.Pane1 .opblock .opblock-section-header { background: #0d1117; border-color: #30363d; }
.Pane1 .opblock .opblock-section-header h4 { color: #e6edf3; }
.Pane1 .opblock-description-wrapper p { color: #e6edf3; }
.Pane1 .opblock .tab li { color: #8b949e; }
.Pane1 .opblock .tab li.current { color: #58a6ff; }
.Pane1 input[type=text] { background: #0d1117; color: #e6edf3; border-color: #30363d; }
.Pane1 select { background: #0d1117; color: #e6edf3; border-color: #30363d; }
.Pane1 textarea { background: #0d1117; color: #e6edf3; border-color: #30363d; }
.Pane1 .copy-to-clipboard { display: none; }
.Pane1 .download-url-button { display: none; }
.Pane1 .servers { display: none; }
.Pane1 .information-container { display: none; }
.Pane1 .models { display: none; }
.Pane1 .responses-wrapper .responses-inner h4 { color: #e6edf3; }
::-webkit-scrollbar { width: 8px; height: 8px; }
::-webkit-scrollbar-track { background: #0d1117; }
::-webkit-scrollbar-thumb { background: #30363d; border-radius: 4px; }
::-webkit-scrollbar-thumb:hover { background: #484f58; }
`;

export function SwaggerEditorPane({ spec }: Props) {
  const srcdoc = useMemo(() => {
    const specData = typeof spec === "string" ? spec : JSON.stringify(spec, null, 2);
    const specJSON = JSON.stringify(specData);
    return `<!DOCTYPE html>
<html>
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Swagger Editor</title>
  <link rel="stylesheet" href="${cssUrl}" />
  <style>${DARK_STYLES}</style>
</head>
<body>
  <div id="swagger-editor"></div>
  <script src="${bundleUrl}"></script>
  <script src="${presetUrl}"></script>
  <script>
    window.onload = function() {
      var specData = ${specJSON};
      try {
        SwaggerEditorBundle({
          dom_id: '#swagger-editor',
          spec: specData,
          presets: [SwaggerEditorStandalonePreset],
          layout: 'StandaloneLayout',
        });
        setTimeout(function() {
          var topBar = document.querySelector('.TopBar');
          if (topBar) topBar.style.display = 'none';
        }, 100);
      } catch(e) {
        document.body.innerHTML = '<div style="padding:20px;color:#f85149;font-family:monospace;font-size:14px;">Swagger Editor: ' + e.message + '</div>';
      }
    };
  </script>
</body>
</html>`;
  }, [spec]);

  return (
    <iframe
      title="Swagger Editor"
      srcDoc={srcdoc}
      className="w-full h-full border-2 border-panel rounded-xl bg-card"
      sandbox="allow-scripts allow-same-origin"
    />
  );
}