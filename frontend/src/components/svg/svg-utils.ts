export function splitLabel(text: string, maxLen = 18): string[] {
  if (text.length <= maxLen) return [text];
  const words = text.split(" ");
  if (words.length > 1) {
    const lines: string[] = [];
    let cur = "";
    for (const w of words) {
      if ((cur + " " + w).trim().length <= maxLen) {
        cur = (cur + " " + w).trim();
      } else {
        if (cur) lines.push(cur);
        cur = w;
      }
    }
    if (cur) lines.push(cur);
    return lines;
  }
  const lines: string[] = [];
  for (let i = 0; i < text.length; i += maxLen) {
    lines.push(text.slice(i, i + maxLen));
  }
  return lines;
}

export function detectBoundaryType(label: string): 'k8s' | 'monitoring' | 'vm' | 'layer' {
  const low = label.toLowerCase();
  if (/(k8s|kubernetes|cluster)/i.test(low)) return 'k8s';
  if (/(monitor|observability|prometheus|grafana|loki|jaeger)/i.test(low)) return 'monitoring';
  if (/(vm|virtual\s*machine|host|bare\s*metal|server)/i.test(low)) return 'vm';
  return 'layer';
}
