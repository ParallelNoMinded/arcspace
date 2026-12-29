import { useState } from "react";
import type { AnalysisData } from "../types";
import type { ModelPick, ModelChoice } from "../domain/modelPick";
import type { PrdSource } from "../domain/prd";

export interface OpenProjectEntry {
  id: string;
  projectName: string;
  requirements: string;
  data: AnalysisData;
}

export interface AnalysisState {
  analysisActive: boolean;
  setAnalysisActive: (v: boolean) => void;
  requirementsInput: string;
  setRequirementsInput: (v: string) => void;
  prdFileName: string | null;
  setPrdFileName: (v: string | null) => void;
  prdSirinSource: PrdSource | null;
  setPrdSirinSource: (v: PrdSource | null) => void;
  prdBaseProjectId: string | null;
  setPrdBaseProjectId: (v: string | null) => void;
  modelPick: ModelPick | null;
  setModelPick: (v: ModelPick | null) => void;
  projectName: string;
  setProjectName: (v: string) => void;
  architectName: string;
  setArchitectName: (v: string) => void;
  requireProjectFields: boolean;
  setRequireProjectFields: (v: boolean) => void;
  pendingProposal: string | null;
  setPendingProposal: (v: string | null) => void;
  modelPrompt: { title: string; description?: string; onConfirm: (choice: ModelChoice) => void } | null;
  setModelPrompt: (v: { title: string; description?: string; onConfirm: (choice: ModelChoice) => void } | null) => void;
  productionJob: { jobId: string; projectId: string } | null;
  setProductionJob: (v: { jobId: string; projectId: string } | null) => void;
  openProjects: OpenProjectEntry[];
  setOpenProjects: (v: OpenProjectEntry[]) => void;
  activeTabProjectId: string | null;
  setActiveTabProjectId: (v: string | null) => void;
}

export function useAnalysisState() {
  const [analysisActive, setAnalysisActive] = useState(false);
  const [requirementsInput, setRequirementsInput] = useState("");
  const [prdFileName, setPrdFileName] = useState<string | null>(null);
  const [prdSirinSource, setPrdSirinSource] = useState<PrdSource | null>(null);
  const [prdBaseProjectId, setPrdBaseProjectId] = useState<string | null>(null);
  const [modelPick, setModelPick] = useState<ModelPick | null>(null);
  const [projectName, setProjectName] = useState(() => localStorage.getItem("arcspace_project_name") ?? "");
  const [architectName, setArchitectName] = useState(() => localStorage.getItem("arcspace_architect_name") ?? "");
  const [requireProjectFields, setRequireProjectFields] = useState(false);
  const [pendingProposal, setPendingProposal] = useState<string | null>(null);
  const [modelPrompt, setModelPrompt] = useState<{ title: string; description?: string; onConfirm: (choice: ModelChoice) => void } | null>(null);
  const [productionJob, setProductionJob] = useState<{ jobId: string; projectId: string } | null>(null);
  const [openProjects, setOpenProjects] = useState<OpenProjectEntry[]>([]);
  const [activeTabProjectId, setActiveTabProjectId] = useState<string | null>(null);

  return {
    analysisActive,
    setAnalysisActive,
    requirementsInput,
    setRequirementsInput,
    prdFileName,
    setPrdFileName,
    prdSirinSource,
    setPrdSirinSource,
    prdBaseProjectId,
    setPrdBaseProjectId,
    modelPick,
    setModelPick,
    projectName,
    setProjectName,
    architectName,
    setArchitectName,
    requireProjectFields,
    setRequireProjectFields,
    pendingProposal,
    setPendingProposal,
    modelPrompt,
    setModelPrompt,
    productionJob,
    setProductionJob,
    openProjects,
    setOpenProjects,
    activeTabProjectId,
    setActiveTabProjectId,
  };
}