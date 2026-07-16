import { useState } from "react";
import { EpicItem, StoryItem, TaskItem } from "../types";
import { ChevronRight, ChevronDown, FolderOpen, FileText, CheckSquare, ListChecks } from "lucide-react";

interface WBSTreeViewProps {
  epics: EpicItem[];
  stories: StoryItem[];
  tasks: TaskItem[];
}

export function WBSTreeView({ epics, stories, tasks }: WBSTreeViewProps) {
  const [expandedEpics, setExpandedEpics] = useState<Set<string>>(new Set());
  const [expandedStories, setExpandedStories] = useState<Set<string>>(new Set());

  if (!epics?.length && !stories?.length && !tasks?.length) return null;

  const toggleEpic = (id: string) => {
    setExpandedEpics(prev => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id); else next.add(id);
      return next;
    });
  };

  const toggleStory = (id: string) => {
    setExpandedStories(prev => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id); else next.add(id);
      return next;
    });
  };

  const tasksByStory = (storyId: string) => tasks.filter(t => t.storyId === storyId);
  const tasksByEpic = (epicId: string) => tasks.filter(t => t.epicId === epicId && !t.storyId);
  const storiesByEpic = (epicId: string) => stories.filter(s => s.epicId === epicId);

  return (
    <div className="bg-panel/40 border border-panel rounded-xl p-4 mb-4">
      <div className="flex items-center gap-2 mb-3">
        <FolderOpen className="w-4 h-4 text-cyan-400" />
        <span className="text-[10px] uppercase tracking-wider text-primary font-mono font-bold">
          Декомпозиция WBS
        </span>
        <span className="text-[9px] text-muted font-mono ml-auto">
          {epics.length} эпиков · {stories.length} стори · {tasks.length} задач
        </span>
      </div>

      <div className="space-y-1">
        {epics.map(epic => {
          const isEpicOpen = expandedEpics.has(epic.id);
          const epicStories = storiesByEpic(epic.id);
          const epicTasks = tasksByEpic(epic.id);

          return (
            <div key={epic.id} className="border border-panel rounded-lg overflow-hidden">
              <button
                onClick={() => toggleEpic(epic.id)}
                className="w-full flex items-center gap-2 px-3 py-2 bg-elevated/50 hover:bg-elevated text-left transition-colors cursor-pointer"
              >
                {isEpicOpen ? <ChevronDown className="w-3.5 h-3.5 text-cyan-400 shrink-0" /> : <ChevronRight className="w-3.5 h-3.5 text-muted shrink-0" />}
                <span className="text-[9px] font-mono text-cyan-400 font-bold shrink-0">{epic.id}</span>
                <span className="text-xs text-primary font-medium truncate">{epic.title}</span>
                <span className={`ml-auto text-[9px] px-1.5 py-0.5 rounded font-mono ${
                  epic.priority === "high" ? "bg-red-950/50 text-red-400" :
                  epic.priority === "medium" ? "bg-amber-950/50 text-amber-400" :
                  "bg-blue-950/50 text-blue-400"
                }`}>
                  {epic.priority}
                </span>
              </button>

              {isEpicOpen && (
                <div className="pl-4 pr-3 pb-2 space-y-1">
                  {epicStories.map(story => {
                    const isStoryOpen = expandedStories.has(story.id);
                    const storyTasks = tasksByStory(story.id);

                    return (
                      <div key={story.id} className="border-l-2 border-cyan-900/40 pl-3 mt-1">
                        <button
                          onClick={() => toggleStory(story.id)}
                          className="w-full flex items-center gap-2 py-1.5 text-left cursor-pointer hover:bg-panel/60 rounded px-2 transition-colors"
                        >
                          {isStoryOpen ? <ChevronDown className="w-3 h-3 text-emerald-400 shrink-0" /> : <ChevronRight className="w-3 h-3 text-muted shrink-0" />}
                          <FileText className="w-3 h-3 text-emerald-400 shrink-0" />
                          <span className="text-[9px] font-mono text-emerald-400 shrink-0">{story.id}</span>
                          <span className="text-[10px] text-secondary truncate">
                            As a <span className="text-primary font-medium">{story.role}</span>, I want {story.goal}
                          </span>
                        </button>

                        {isStoryOpen && (
                          <div className="pl-6 space-y-0.5 mt-1">
                            {storyTasks.map((task, idx) => (
                              <div key={idx} className="flex items-start gap-2 py-1 px-2 rounded hover:bg-panel/40 transition-colors">
                                <CheckSquare className="w-3 h-3 text-cyan-500 mt-0.5 shrink-0" />
                                <div className="flex-1 min-w-0">
                                  <div className="flex items-center gap-2">
                                    <span className="text-[10px] text-primary truncate">{task.title}</span>
                                    <span className="text-[8px] font-mono text-muted shrink-0">{task.baseHours}ч</span>
                                    {task.normative && (
                                      <span className="text-[8px] font-mono text-blue-400 shrink-0">{task.normative}</span>
                                    )}
                                    <span className={`text-[8px] px-1 py-0.5 rounded shrink-0 ${
                                      task.difficulty === "Сложный" ? "bg-red-950/50 text-red-400" :
                                      task.difficulty === "Средний" ? "bg-amber-950/50 text-amber-400" :
                                      "bg-emerald-950/50 text-emerald-400"
                                    }`}>
                                      {task.difficulty}
                                    </span>
                                    <span className="text-[8px] text-muted font-mono shrink-0">{task.category}</span>
                                  </div>
                                  {(task.dor?.length > 0 || task.dod?.length > 0) && (
                                    <div className="flex gap-3 mt-0.5">
                                      {task.dor?.length > 0 && (
                                        <div className="flex items-center gap-1">
                                          <ListChecks className="w-2.5 h-2.5 text-amber-400" />
                                          <span className="text-[8px] text-amber-400/80 font-mono">DoR: {task.dor.length}</span>
                                        </div>
                                      )}
                                      {task.dod?.length > 0 && (
                                        <div className="flex items-center gap-1">
                                          <CheckSquare className="w-2.5 h-2.5 text-emerald-400" />
                                          <span className="text-[8px] text-emerald-400/80 font-mono">DoD: {task.dod.length}</span>
                                        </div>
                                      )}
                                    </div>
                                  )}
                                </div>
                              </div>
                            ))}
                            {storyTasks.length === 0 && (
                              <div className="text-[9px] text-muted italic pl-2 py-1">Нет задач для этой стори</div>
                            )}
                          </div>
                        )}
                      </div>
                    );
                  })}
                  {epicTasks.map((task, idx) => (
                    <div key={idx} className="flex items-start gap-2 py-1 px-2 ml-3 mt-1 rounded hover:bg-panel/40 transition-colors border-l-2 border-cyan-900/40">
                      <CheckSquare className="w-3 h-3 text-cyan-500 mt-0.5 shrink-0" />
                      <div className="flex-1 min-w-0">
                        <span className="text-[10px] text-primary truncate">{task.title}</span>
                        <span className="text-[8px] text-muted font-mono ml-2">{task.baseHours}ч</span>
                      </div>
                    </div>
                  ))}
                  {epicStories.length === 0 && epicTasks.length === 0 && (
                    <div className="text-[9px] text-muted italic pl-3 py-1">Нет декомпозиции для этого эпика</div>
                  )}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
