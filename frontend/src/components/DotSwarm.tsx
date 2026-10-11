import { useEffect, useRef } from "react";

interface DotSwarmProps {
  /** swarm — рой точек в круге (сплэш); vortex — вихри на весь фон. */
  variant: "swarm" | "vortex";
  className?: string;
}

interface Dot {
  x: number;
  y: number;
  vx: number;
  vy: number;
  r: number;
  phase: number;
  speed: number;
  // vortex
  ci?: number;
  angle?: number;
  orbitR?: number;
  spin?: number;
}

const FALLBACK_COLORS = ["6,182,212", "59,130,246", "34,211,238", "96,165,250"];

// Цвет точек из акцента текущей темы (getComputedStyle): чтобы рой и вихрь
// были видны и на тёмном, и на белом фоне.
function themeColors(): string[] {
  try {
    const v = getComputedStyle(document.documentElement).getPropertyValue("--accent").trim();
    const m = v.match(/#([0-9a-fA-F]{6})/);
    if (m) {
      const n = parseInt(m[1], 16);
      const r = (n >> 16) & 255;
      const g = (n >> 8) & 255;
      const b = n & 255;
      const dim = (f: number) => `${Math.round(r * f)},${Math.round(g * f)},${Math.round(b * f)}`;
      return [`${r},${g},${b}`, dim(0.75), dim(1.15), dim(0.55)];
    }
  } catch {
    // ignore — fallback ниже
  }
  return FALLBACK_COLORS;
}

// DotSwarm — канвас-анимация без вращающихся по орбитам точек:
// рой с отражением от границы круга (swarm) или дрейфующие вихри (vortex).
export function DotSwarm({ variant, className }: DotSwarmProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    let w = 0;
    let h = 0;
    let raf = 0;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);

    const rand = (a: number, b: number) => a + Math.random() * (b - a);
    let dots: Dot[] = [];
    const COLORS = themeColors();
    const swarm = { cx: 0, cy: 0, R: 0 };
    let centers: { x: number; y: number; amp: number; f1: number; f2: number }[] = [];

    const seed = () => {
      dots = [];
      if (variant === "swarm") {
        const R = Math.min(w, h) / 2 - 12;
        const cx = w / 2;
        const cy = h / 2;
        const n = Math.max(60, Math.floor((R * R) / 220));
        for (let i = 0; i < n; i++) {
          const a = Math.random() * Math.PI * 2;
          const rr = Math.sqrt(Math.random()) * R;
          const sp = rand(0.15, 0.55);
          const va = Math.random() * Math.PI * 2;
          dots.push({
            x: cx + Math.cos(a) * rr,
            y: cy + Math.sin(a) * rr,
            vx: Math.cos(va) * sp,
            vy: Math.sin(va) * sp,
            r: rand(1, 2.4),
            phase: Math.random() * Math.PI * 2,
            speed: rand(0.008, 0.03),
          });
        }
        // центр роя для слабого притяжения
        swarm.cx = cx;
        swarm.cy = cy;
        swarm.R = R;
      } else {
        // Вихри на весь экран: центры по всей площади, радиусы от размера.
        const bigR = Math.min(w, h);
        const spanR = Math.max(120, bigR * 0.32);
        centers = [
          { x: w * 0.16, y: h * 0.28, amp: 26, f1: 0.00021, f2: 0.00017 },
          { x: w * 0.5, y: h * 0.62, amp: 34, f1: 0.00016, f2: 0.00023 },
          { x: w * 0.84, y: h * 0.3, amp: 20, f1: 0.00026, f2: 0.00019 },
          { x: w * 0.32, y: h * 0.82, amp: 24, f1: 0.00019, f2: 0.00025 },
          { x: w * 0.7, y: h * 0.85, amp: 22, f1: 0.00024, f2: 0.00018 },
        ];
        const total = Math.max(120, Math.min(320, Math.floor((w * h) / 9000)));
        const per = Math.max(24, Math.floor(total / centers.length));
        centers.forEach((_c, ci) => {
          for (let i = 0; i < per; i++) {
            dots.push({
              x: 0, y: 0, vx: 0, vy: 0,
              r: rand(0.8, 2),
              phase: Math.random() * Math.PI * 2,
              speed: rand(0.004, 0.012) * (ci % 2 === 0 ? 1 : -1),
              ci, angle: Math.random() * Math.PI * 2,
              orbitR: rand(14, spanR), spin: rand(0.5, 1),
            });
          }
        });
      }
    };

    const resize = () => {
      // ВАЖНО: размер берём у РОДИТЕЛЯ, а не у канваса. Канвас — replaced
      // element: без явного CSS-размера его box равен bitmap-атрибутам, и запись
      // canvas.width = rect*dpr при dpr>1 давала положительную обратную связь
      // (×1.25 за тик → 26М px, белый слой на весь вьюпорт). Наблюдаем родителя,
      // атрибуты пишем только при реальном изменении, store клампим.
      const host = canvas.parentElement ?? canvas;
      const rect = host.getBoundingClientRect();
      if (!Number.isFinite(rect.width) || !Number.isFinite(rect.height)) return;
      if (rect.width <= 0 || rect.height <= 0 || rect.width > 8192 || rect.height > 8192) return;
      w = Math.max(1, Math.floor(rect.width));
      h = Math.max(1, Math.floor(rect.height));
      const bw = Math.min(Math.floor(w * dpr), 2048);
      const bh = Math.min(Math.floor(h * dpr), 2048);
      // Seed при КАЖДОМ валидном ресайзе безусловно: условный seed ломается
      // при повторном монте без смены размера (StrictMode dev: второй эффект
      // видит уже выставленные атрибуты и пропускает seed → пустой рой).
      canvas.width = bw;
      canvas.height = bh;
      seed();
      ctx.setTransform(canvas.width / w, 0, 0, canvas.height / h, 0, 0);
    };

    let t = 0;
    const tick = () => {
      t += 1;
      ctx.clearRect(0, 0, w, h);
      if (variant === "swarm") {
        const s = swarm;
        for (const d of dots) {
          // лёгкое блуждание + слабое притяжение к центру роя
          d.phase += d.speed;
          d.vx += Math.cos(d.phase) * 0.008 + (s.cx - d.x) * 0.00004;
          d.vy += Math.sin(d.phase * 1.3) * 0.008 + (s.cy - d.y) * 0.00004;
          // трение, чтобы рой не разлетался
          d.vx *= 0.995;
          d.vy *= 0.995;
          d.x += d.vx;
          d.y += d.vy;
          // отражение от границы окружности
          const dx = d.x - s.cx;
          const dy = d.y - s.cy;
          const dist = Math.hypot(dx, dy);
          if (dist > s.R && dist > 0) {
            const nx = dx / dist;
            const ny = dy / dist;
            const dot = d.vx * nx + d.vy * ny;
            d.vx -= 2 * dot * nx;
            d.vy -= 2 * dot * ny;
            d.x = s.cx + nx * s.R;
            d.y = s.cy + ny * s.R;
          }
          const tw = 0.35 + 0.35 * Math.sin(d.phase * 2);
          ctx.beginPath();
          ctx.fillStyle = `rgba(${COLORS[Math.floor(d.phase * 10) % COLORS.length]},${tw.toFixed(3)})`;
          ctx.arc(d.x, d.y, d.r, 0, Math.PI * 2);
          ctx.fill();
        }
      } else {
        for (const d of dots) {
          const c = centers[d.ci ?? 0];
          const now = t;
          const ccx = c.x + Math.sin(now * c.f1) * c.amp;
          const ccy = c.y + Math.cos(now * c.f2) * c.amp;
          d.angle = (d.angle ?? 0) + (d.speed ?? 0.008) * (d.spin ?? 1);
          const rr = (d.orbitR ?? 40) * (1 + 0.18 * Math.sin(now * 0.004 + d.phase));
          d.x = ccx + Math.cos(d.angle) * rr;
          d.y = ccy + Math.sin(d.angle) * rr * 0.8;
          const tw = 0.22 + 0.3 * (0.5 + 0.5 * Math.sin(now * 0.01 + d.phase));
          ctx.beginPath();
          ctx.fillStyle = `rgba(${COLORS[Math.floor(d.phase * 7) % COLORS.length]},${tw.toFixed(3)})`;
          ctx.arc(d.x, d.y, d.r, 0, Math.PI * 2);
          ctx.fill();
        }
      }
      raf = requestAnimationFrame(tick);
    };

    const ro = new ResizeObserver(resize);
    ro.observe(canvas.parentElement ?? canvas);
    resize();
    raf = requestAnimationFrame(tick);
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
    };
  }, [variant]);

  // Явный размер через style: без него box канваса (replaced element)
  // следует за bitmap-атрибутами — см. комментарий в resize.
  return (
    <canvas
      ref={canvasRef}
      className={className}
      style={{ width: "100%", height: "100%", display: "block" }}
      aria-hidden
    />
  );
}
