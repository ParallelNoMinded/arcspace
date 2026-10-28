import { useEffect, useState } from "react";
import { Clock3, FolderOpen, Plus, Sparkles } from "lucide-react";
import { Header } from "../components/Header";
import { listProjects, type ProjectListItem } from "../services/api";

interface Props {
  onCreate: () => void;
  onProjects: () => void;
  onOpenProject: (id: string) => void;
}

function date(value: string) {
  const parsed = new Date(value);
  return Number.isNaN(parsed.valueOf()) ? "" : parsed.toLocaleDateString("ru-RU", { day: "numeric", month: "short" });
}

export function HomePage({ onCreate, onProjects, onOpenProject }: Props) {
  const [projects, setProjects] = useState<ProjectListItem[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    listProjects().then((items) => setProjects(items.slice(0, 5))).catch(() => setProjects([])).finally(() => setLoading(false));
  }, []);

  return (
    <div className="h-dvh min-h-0 overflow-y-auto bg-page text-primary">
      <Header onGoToLanding={() => window.scrollTo({ top: 0, behavior: "smooth" })} />
      <main className="mx-auto w-full max-w-6xl px-5 py-10 sm:px-8">
        <section className="grid gap-8 rounded-2xl border border-panel bg-panel/60 p-7 shadow-2xl shadow-black/10 lg:grid-cols-[1.4fr_0.8fr] lg:p-10">
          <div>
            <p className="mb-3 inline-flex items-center gap-2 rounded-full border border-cyan-400/25 bg-cyan-950/20 px-3 py-1 text-xs font-mono text-cyan-300"><Sparkles className="h-3.5 w-3.5" /> Рабочее пространство пресейла</p>
            <h1 className="max-w-2xl text-3xl font-semibold tracking-tight text-heading sm:text-4xl">От PRD к архитектуре и готовой выгрузке.</h1>
            <p className="mt-4 max-w-xl text-base leading-7 text-secondary">ArcSpace помогает быстро разобрать требования проекта, согласовать архитектуру и подготовить материалы для передачи в работу.</p>
            <div className="mt-7 flex flex-wrap gap-3">
              <button data-tour="create-project" type="button" onClick={onCreate} className="inline-flex items-center gap-2 rounded-lg bg-cyan-500 px-4 py-2.5 text-sm font-semibold text-slate-950 transition hover:bg-cyan-300"><Plus className="h-4 w-4" />Создать проект</button>
              <button type="button" onClick={onProjects} className="inline-flex items-center gap-2 rounded-lg border border-panel bg-elevated px-4 py-2.5 text-sm text-primary transition hover:border-cyan-500/60"><FolderOpen className="h-4 w-4" />Все проекты</button>
            </div>
          </div>
          <aside className="rounded-xl border border-panel bg-page/50 p-5">
            <p className="text-xs font-mono uppercase tracking-wider text-muted">Базовый путь</p>
            <ol className="mt-4 space-y-4 text-sm">
              {["Загрузите или вставьте PRD", "Проверьте архитектуру", "Выгрузите результат в GitLab или пакет документов"].map((text, index) => (
                <li key={text} className="flex gap-3"><span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-cyan-400/35 text-xs font-mono text-cyan-300">{index + 1}</span><span className="pt-0.5 text-secondary">{text}</span></li>
              ))}
            </ol>
          </aside>
        </section>

        <section className="mt-10">
          <div className="mb-4"><h2 className="text-xl font-semibold text-heading">Недавние проекты</h2><p className="mt-1 text-sm text-muted">Продолжите работу с последним контекстом.</p></div>
          <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
            {loading && <p className="text-sm text-muted">Загружаем проекты…</p>}
            {projects.map((project) => (
              <button key={project.id} type="button" onClick={() => onOpenProject(project.id)} className="group rounded-xl border border-panel bg-panel p-5 text-left transition hover:border-cyan-500/60 hover:bg-elevated">
                <div className="flex items-start justify-between gap-3"><FolderOpen className="h-5 w-5 text-cyan-400" /><span className="inline-flex items-center gap-1 text-xs text-muted"><Clock3 className="h-3.5 w-3.5" />{date(project.updated_at)}</span></div>
                <h3 className="mt-5 truncate text-base font-medium text-heading group-hover:text-cyan-200">{project.title || "Без названия"}</h3>
                <p className="mt-2 line-clamp-2 min-h-10 text-sm text-secondary">{project.summary?.backgroundJob ? "Анализ выполняется" : project.summary?.prdReady ? "PRD обработан, проект готов к продолжению" : "Черновик проекта"}</p>
              </button>
            ))}
          </div>
        </section>
      </main>
    </div>
  );
}
