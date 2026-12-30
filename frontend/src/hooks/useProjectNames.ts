import { useState, useCallback } from "react";

export function useProjectNames() {
  const [projectName, setProjectName] = useState(() => localStorage.getItem("arcspace_project_name") ?? "");
  const [architectName, setArchitectName] = useState(() => localStorage.getItem("arcspace_architect_name") ?? "");

  const storeProjectName = useCallback((name: string) => {
    setProjectName(name);
    localStorage.setItem("arcspace_project_name", name);
  }, []);

  const storeArchitectName = useCallback((name: string) => {
    setArchitectName(name);
    localStorage.setItem("arcspace_architect_name", name);
  }, []);

  return {
    projectName,
    architectName,
    storeProjectName,
    storeArchitectName,
  };
}