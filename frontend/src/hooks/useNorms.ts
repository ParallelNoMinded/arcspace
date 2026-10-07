import { useState, useEffect } from "react";
import { NormItem } from "../types";
import { logger } from "../utils/logger";
import { fetchNormativeTasks } from "../services/api";

export const useNorms = () => {
  const [allNorms, setAllNorms] = useState<NormItem[]>([]);
  const [isDbLoading, setIsDbLoading] = useState(true);

  useEffect(() => {
    (async () => {
      try {
        setIsDbLoading(true);
        const data = await fetchNormativeTasks();
        setAllNorms(data && data.length > 0
          ? data.map((t) => ({
              id: t.id,
              title: t.title,
              category: t.category,
              difficultyLevel: t.difficultyLevel || "",
              baseHours: t.baseHours,
              vibecodingHours: t.vibecodingHours ?? 0,
              dor: t.dor ?? "",
              dod: t.dod ?? "",
              risksBlockers: t.risksBlockers ?? "",
              scaleDescription: t.scaleDescription ?? "",
              supportHoursMonthly: t.supportHoursMonthly ?? 0,
              sheetName: t.sheetName ?? "",
              dodItems: t.dodItems ?? [],
              dorItems: t.dorItems ?? [],
              scalingCoefficients: t.scalingCoefficients ?? [],
            } as NormItem))
          : []);
      } catch (err) {
        logger.error("Failed to load norms", err);
        setAllNorms([]);
      } finally {
        setIsDbLoading(false);
      }
    })();
  }, []);

  return { allNorms, isDbLoading };
};
