import type { WBSFlatData, WBSPhaseTree, WBSEpicTree, WBSStoryTree } from "../types";

export function buildTree(data: WBSFlatData): WBSPhaseTree[] {
  const sortedPhases = [...data.phases].sort((a, b) => a.orderIndex - b.orderIndex);

  return sortedPhases.map(phase => {
    const phaseEpics = data.epics
      .filter(e => e.phaseId === phase.id)
      .sort((a, b) => a.orderIndex - b.orderIndex);

    const epics: WBSEpicTree[] = phaseEpics.map(epic => {
      const epicStories = data.stories
        .filter(s => s.epicId === epic.id)
        .sort((a, b) => a.orderIndex - b.orderIndex);

      const stories: WBSStoryTree[] = epicStories.map(story => {
        const storyTasks = data.tasks
          .filter(t => t.storyId === story.id)
          .sort((a, b) => a.orderIndex - b.orderIndex);

        return { ...story, tasks: storyTasks };
      });

      return { ...epic, stories };
    });

    return { ...phase, epics };
  });
}
