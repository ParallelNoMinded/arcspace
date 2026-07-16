interface CsvNormItem {
  id: string;
  title: string;
  category: string;
  baseHours: number;
  vibecodingHours: number;
  recipe?: string[];
}

export const exportCsvFile = (recognizedNorms: CsvNormItem[]): void => {
  const bom = "\ufeff";
  let csvContent = "Ref Code;Architecture Requirement;Category;Description;Traditional Hours;Vibecoding Hours;Recipe Steps\r\n";

  recognizedNorms.forEach((norm) => {
    const escapedSteps = (norm.recipe || []).join(" | ").replace(/"/g, '""');
    csvContent += `${norm.id};"${norm.title}";${norm.category};"";${norm.baseHours};${norm.vibecodingHours};"${escapedSteps}"\r\n`;
  });

  const blob = new Blob([bom + csvContent], { type: "text/csv;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.setAttribute("href", url);
  link.setAttribute("download", `ArcSpace_WBS_Estimation_${new Date().toISOString().slice(0, 10)}.csv`);
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
};