import { describe, it, expect } from 'vitest';
import { renderHook } from '@testing-library/react';
import { useDerivedData } from './useDerivedData';
import type { NormItem, C4Diagram } from '../types';

const makeNorm = (id: string, baseHours: number, vibecodingHours: number): NormItem => ({
  id,
  title: `Norm ${id}`,
  category: 'backend',
  difficultyLevel: 'medium',
  baseHours,
  vibecodingHours,
  dor: '',
  dod: '',
  risksBlockers: '',
  scaleDescription: '',
  supportHoursMonthly: 0,
  sheetName: '',
  dodItems: [],
  dorItems: [],
});

const c1Diagram: C4Diagram = {
  d2Code: `system: "System" {\n  app.technology: "auth"\n}`,
  summary: 'C1 diagram',
};

describe('useDerivedData', () => {
  const baseParams = {
    activeC4Tab: 'c1' as const,
    diagrams: { c1: c1Diagram } as Partial<Record<string, C4Diagram>>,
    d2Code: '',
    nodePositions: {} as Record<string, { x: number; y: number }>,
    allNorms: [makeNorm('auth', 40, 5)],
    matchedTasks: [],
    selectedNormId: '',
  };

  it('returns currentD2Code from active diagram tab', () => {
    const { result } = renderHook(() => useDerivedData(baseParams));
    expect(result.current.currentD2Code).toBe(c1Diagram.d2Code);
  });

  it('falls back to d2Code when no diagram matches tab', () => {
    const params = { ...baseParams, activeC4Tab: 'c3' as const, diagrams: {} };
    const { result } = renderHook(() => useDerivedData(params));
    expect(result.current.currentD2Code).toBe('');
  });

  it('parses diagram D2 code into nodes and edges', () => {
    const { result } = renderHook(() => useDerivedData(baseParams));
    expect(result.current.parsedGraph.nodes.length).toBeGreaterThan(0);
    expect(result.current.parsedGraph.edges).toBeDefined();
  });

  it('computes layout nodes from flattened parsed graph', () => {
    const { result } = renderHook(() => useDerivedData(baseParams));
    expect(result.current.layoutNodes.length).toBeGreaterThanOrEqual(1);
  });

  it('builds nodes lookup by id', () => {
    const { result } = renderHook(() => useDerivedData(baseParams));
    const node = result.current.layoutNodes[0];
    expect(result.current.nodesLookup[node.id]).toBe(node);
  });

  it('recognizes norms matching technology tags from D2', () => {
    const { result } = renderHook(() => useDerivedData(baseParams));
    expect(result.current.recognizedNorms.length).toBeGreaterThanOrEqual(1);
  });

  it('computes total traditional and vibecoding hours', () => {
    const { result } = renderHook(() => useDerivedData(baseParams));
    expect(result.current.totalTraditional).toBeGreaterThan(0);
    expect(result.current.totalVibecoding).toBeGreaterThan(0);
  });

  it('computes savings percent correctly', () => {
    const { result } = renderHook(() => useDerivedData({
      ...baseParams,
      allNorms: [makeNorm('auth', 100, 25)],
    }));
    expect(result.current.savingsPercent).toBe(75);
  });

  it('computes speed multiplier correctly', () => {
    const { result } = renderHook(() => useDerivedData({
      ...baseParams,
      allNorms: [makeNorm('auth', 80, 20)],
    }));
    expect(result.current.speedMultiplier).toBe('4.0');
  });

  it('returns activeSelectedNorm by id', () => {
    const { result } = renderHook(() => useDerivedData({
      ...baseParams,
      selectedNormId: 'auth',
    }));
    expect(result.current.activeSelectedNorm.id).toBe('auth');
  });

  it('returns fallback norm when none selected', () => {
    const { result } = renderHook(() => useDerivedData({
      ...baseParams,
      allNorms: [],
      selectedNormId: '',
    }));
    expect(result.current.activeSelectedNorm.id).toBe('N/A');
  });
});
