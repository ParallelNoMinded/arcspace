import { request } from "./http";

// Файловые инструменты агента (admin+): доступ к файловой системе сервера
// через /api/tools/*.

export async function writeFile(path: string, content: string): Promise<void> {
  await request("/api/tools/write-file", {
    method: "POST",
    body: JSON.stringify({ path, content }),
  });
}

export async function createDir(path: string): Promise<void> {
  await request("/api/tools/create-dir", {
    method: "POST",
    body: JSON.stringify({ path }),
  });
}

export async function renameFile(from: string, to: string): Promise<void> {
  await request("/api/tools/rename", {
    method: "POST",
    body: JSON.stringify({ from, to }),
  });
}

export async function deleteFile(path: string): Promise<void> {
  await request("/api/tools/delete", {
    method: "POST",
    body: JSON.stringify({ path }),
  });
}
