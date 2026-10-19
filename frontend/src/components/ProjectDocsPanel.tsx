import { useEffect, useState } from "react";
import { ExternalLink, FolderGit2, RefreshCw } from "lucide-react";
import { Button } from "./wbs/ui/button";
import { Input } from "./wbs/ui/input";
import { getDocsIntegration, initialDocsSync, linkDocsIntegration, syncDocs, type DocsIntegration } from "../services/projectDocsApi";

export function ProjectDocsPanel({ projectId, projectName }: { projectId: string; projectName: string }) {
  const [data, setData] = useState<DocsIntegration | null>(null);
  const [groupPath, setGroupPath] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const reload = () => getDocsIntegration(projectId).then(setData).catch((e) => setMessage(String(e)));
  useEffect(() => { reload(); }, [projectId]); // eslint-disable-line react-hooks/exhaustive-deps
  const link = async (createGroup: boolean) => {
    setBusy(true); setMessage("");
    try { await linkDocsIntegration(projectId, { groupPath, groupName: projectName, displayName: projectName, createGroup }); await reload(); setMessage("GitLab Docs привязан."); }
    catch (e) { setMessage(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const initial = async () => { setBusy(true); setMessage(""); try { await initialDocsSync(projectId); await reload(); setMessage("Репозиторий заполнен шаблоном и данными ArcSpace."); } catch (e) { setMessage(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); } };
  const sync = async () => { setBusy(true); setMessage(""); try { const r = await syncDocs(projectId); await reload(); setMessage(r.status === "unchanged" ? "Источник не изменился." : "Создан MR для обновления документации."); } catch (e) { setMessage(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); } };
  return <main className="flex-1 overflow-auto p-5 max-w-4xl mx-auto w-full">
    <div className="rounded-xl border border-panel bg-panel p-5 space-y-5">
      <div><h1 className="text-lg font-semibold flex items-center gap-2"><FolderGit2 className="w-5 h-5 text-cyan-400" /> Документация проекта</h1><p className="text-sm text-muted mt-1">ArcSpace — источник PRD и диаграмм PlantUML. GitLab хранит публикуемую проекцию и GitLab Pages.</p></div>
      {!data?.linked ? <div className="space-y-3"><label className="block text-sm">Путь GitLab-группы<Input value={groupPath} onChange={(e) => setGroupPath(e.target.value)} placeholder="products/my-project" className="mt-1 font-mono" /></label><div className="flex gap-2 flex-wrap"><Button onClick={() => link(true)} disabled={busy || !groupPath}>Создать GitLab-группу</Button><Button variant="outline" onClick={() => link(false)} disabled={busy || !groupPath}>Привязать GitLab-группу</Button></div><p className="text-xs text-muted">Будет создан или найден репозиторий <code>&lt;project&gt;-docs</code>.</p></div> : <div className="space-y-4"><div className="rounded-lg bg-elevated border border-panel p-4 text-sm space-y-1"><div>Группа: <code>{data.gitlabGroupPath}</code></div><div>Репозиторий: <a className="text-cyan-400 hover:underline" href={data.gitlabProjectUrl} target="_blank" rel="noreferrer">{data.gitlabProjectPath} <ExternalLink className="w-3 h-3 inline" /></a></div>{data.pagesUrl && <div>Pages: <a className="text-cyan-400 hover:underline" href={data.pagesUrl} target="_blank" rel="noreferrer">открыть <ExternalLink className="w-3 h-3 inline" /></a></div>}{data.lastMrUrl && <div>Последний MR: <a className="text-cyan-400 hover:underline" href={data.lastMrUrl} target="_blank" rel="noreferrer">открыть</a></div>}</div><div className="flex gap-2 flex-wrap">{!data.lastSyncedAt && <Button onClick={initial} disabled={busy}>Первичная синхронизация</Button>}<Button variant="outline" onClick={sync} disabled={busy}><RefreshCw className={busy ? "w-4 h-4 animate-spin" : "w-4 h-4"} /> Синхронизировать сейчас</Button></div>{data.lastError && <p className="text-sm text-red-400">Последняя ошибка: {data.lastError}</p>}</div>}
      {message && <p className="text-sm text-muted" role="status">{message}</p>}
    </div>
  </main>;
}
