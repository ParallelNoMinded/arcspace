import { useState, useEffect, useCallback, useRef } from "react";

export interface Star {
  id: number;
  x: number;
  y: number;
  vx: number;
  vy: number;
  size: number;
  color: string;
  twinkleDelay: number;
  twinkleDuration: number;
}

export interface Ring {
  id: number;
  delay: number;
  duration: number;
}

export interface ParticleState {
  elapsedSec: number;
  forwardCount: number;
  reverseCount: number;
  innerCount: number;
  speedMultiplier: number;
  phase: "orbiting" | "exploding" | "starry";
  flashVisible: boolean;
  stars: Star[];
  rings: Ring[];
}

function genStars(count: number): Star[] {
  return Array.from({ length: count }, (_, i) => {
    const r = Math.random();
    let color: string;
    if (r < 0.5) {
      const b = 75 + Math.random() * 20;
      color = `hsl(0, 0%, ${b}%)`;
    } else if (r < 0.75) {
      color = `hsl(${45 + Math.random() * 25}, ${40 + Math.random() * 30}%, ${60 + Math.random() * 15}%)`;
    } else if (r < 0.9) {
      color = `hsl(${10 + Math.random() * 25}, ${50 + Math.random() * 30}%, ${50 + Math.random() * 20}%)`;
    } else {
      color = `hsl(${200 + Math.random() * 40}, ${30 + Math.random() * 30}%, ${65 + Math.random() * 15}%)`;
    }
    return {
      id: i,
      x: Math.random() * 100,
      y: Math.random() * 100,
      vx: (Math.random() - 0.5) * 0.3,
      vy: (Math.random() - 0.5) * 0.3,
      size: Math.random() * 4 + 1.5,
      color,
      twinkleDelay: Math.random() * 2,
      twinkleDuration: Math.random() * 3 + 2,
    };
  });
}

export function useParticleAnimation(
  initialForward = 20,
  initialReverse = 15,
  initialInner = 10,
) {
  const triggeredRef = useRef(false);
  const [state, setState] = useState<ParticleState>({
    elapsedSec: 0,
    forwardCount: initialForward,
    reverseCount: initialReverse,
    innerCount: initialInner,
    speedMultiplier: 1,
    phase: "orbiting",
    flashVisible: false,
    stars: [],
    rings: [],
  });

  const explode = useCallback(() => {
    if (triggeredRef.current) return;
    triggeredRef.current = true;
    setState((prev) => {
      const totalOrbiting = prev.forwardCount + prev.reverseCount + prev.innerCount;
      return {
        ...prev,
        phase: "exploding",
        flashVisible: true,
        forwardCount: 0,
        reverseCount: 0,
        innerCount: 0,
        stars: genStars(totalOrbiting + 60),
        rings: [
          { id: 0, delay: 0, duration: 2800 },
          { id: 1, delay: 400, duration: 2800 },
          { id: 2, delay: 900, duration: 2800 },
          { id: 3, delay: 1500, duration: 2800 },
          { id: 4, delay: 2200, duration: 2800 },
        ],
      };
    });
    setTimeout(() => {
      setState((prev) => ({
        ...prev,
        flashVisible: false,
        phase: "starry",
        rings: [],
      }));
    }, 5600);
  }, []);

  useEffect(() => {
    const timer = setInterval(() => {
      setState((prev) => {
        if (prev.phase === "starry") {
          return {
            ...prev,
            stars: prev.stars.map((s) => ({
              ...s,
              x: Math.min(98, Math.max(2, s.x + s.vx * 0.05)),
              y: Math.min(98, Math.max(2, s.y + s.vy * 0.05)),
            })),
          };
        }
        if (prev.phase === "exploding") return prev;

        const sec = prev.elapsedSec + 1;
        const mins = Math.floor(sec / 60);
		const fw = initialForward + mins * 4;
		const rv = initialReverse + mins * 2;
		const inn = initialInner + mins;
		const spd = Math.pow(1.3, Math.floor(sec / 120));

        if (sec >= 360) {
          explode();
          return { ...prev, elapsedSec: sec, phase: "exploding" };
        }

        return {
          ...prev,
          elapsedSec: sec,
          forwardCount: fw,
          reverseCount: rv,
          innerCount: inn,
          speedMultiplier: spd,
        };
      });
    }, 1000);
    return () => clearInterval(timer);
  }, [initialForward, initialReverse, explode]);

  return state;
}
