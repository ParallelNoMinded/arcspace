import { useEffect } from "react";
import type { ReactNode } from "react";
import { useParams } from "react-router-dom";

// Роут проекта: по прямой ссылке /p/:id (deep link, обновление страницы, шаринг)
// подгружает или переключает проект, затем рендерит дашборд.
export function ProjectRoute({ ensure, children }: { ensure: (id: string) => void; children: ReactNode }) {
  const { id } = useParams<{ id: string }>();
  useEffect(() => {
    if (id) ensure(id);
  }, [id, ensure]);
  return <>{children}</>;
}