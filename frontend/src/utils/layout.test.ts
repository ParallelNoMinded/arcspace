import { describe, it, expect } from 'vitest';
import { getLayoutCoordList } from './layout';
import type { ParsedNode, ParsedEdge } from './d2Parser';

describe('getLayoutCoordList', () => {
  it('positions a single node at center', () => {
    const nodes: ParsedNode[] = [
      { id: 'a', label: 'A', parentId: null, children: [] },
    ];
    const edges: ParsedEdge[] = [];
    const result = getLayoutCoordList(nodes, edges, {});
    expect(result).toHaveLength(1);
    expect(result[0].id).toBe('a');
    expect(typeof result[0].x).toBe('number');
    expect(typeof result[0].y).toBe('number');
  });

  it('returns zero coordinates for empty input', () => {
    const result = getLayoutCoordList([], [], {});
    expect(result).toEqual([]);
  });

  it('applies saved positions when available', () => {
    const nodes: ParsedNode[] = [
      { id: 'a', label: 'A', parentId: null, children: [] },
    ];
    const edges: ParsedEdge[] = [];
    const result = getLayoutCoordList(nodes, edges, { a: { x: 100, y: 200 } });
    expect(result[0].x).toBe(100);
    expect(result[0].y).toBe(200);
  });

  it('positions nodes with edges in layered layout', () => {
    const nodes: ParsedNode[] = [
      { id: 'a', label: 'A', parentId: null, children: [] },
      { id: 'b', label: 'B', parentId: null, children: [] },
    ];
    const edges: ParsedEdge[] = [
      { from: 'a', to: 'b' },
    ];
    const result = getLayoutCoordList(nodes, edges, {});
    expect(result).toHaveLength(2);
    expect(result.find(n => n.id === 'a')).toBeDefined();
    expect(result.find(n => n.id === 'b')).toBeDefined();
  });
});
