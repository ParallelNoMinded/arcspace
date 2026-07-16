import { describe, it, expect } from 'vitest';
import { customParseD2, flattenTree } from './d2Parser';

describe('customParseD2', () => {
  it('parses simple node definitions', () => {
    const result = customParseD2('backend: "Backend Service"');
    expect(result.nodes).toHaveLength(1);
    expect(result.nodes[0].id).toBe('backend');
    expect(result.nodes[0].label).toBe('Backend Service');
    expect(result.edges).toHaveLength(0);
  });

  it('parses block-style nodes', () => {
    const code = `backend: "Backend" {
  api: "API Gateway"
}`;
    const result = customParseD2(code);
    expect(result.nodes).toHaveLength(1);
    expect(result.nodes[0].id).toBe('backend');
    expect(result.nodes[0].children).toHaveLength(1);
    expect(result.nodes[0].children[0].id).toBe('api');
    expect(result.nodes[0].children[0].parentId).toBe('backend');
  });

  it('parses edges between nodes', () => {
    const code = `frontend -> backend: "HTTP"`;
    const result = customParseD2(code);
    expect(result.edges).toHaveLength(1);
    expect(result.edges[0].from).toBe('frontend');
    expect(result.edges[0].to).toBe('backend');
    expect(result.edges[0].label).toBe('HTTP');
    expect(result.edges[0].direction).toBe('ltr');
  });

  it('parses bidirectional edges', () => {
    const code = `a <-> b`;
    const result = customParseD2(code);
    expect(result.edges[0].direction).toBe('both');
  });

  it('parses inline technology and shape properties', () => {
    const code = `app.technology: "react"`;
    const result = customParseD2(code);
    expect(result.nodes).toHaveLength(1);
    expect(result.nodes[0].id).toBe('app');
    expect(result.nodes[0].technology).toBe('react');
  });

  it('parses nested technology properties inside block', () => {
    const code = `service: "Service" {
  technology: "postgres"
}`;
    const result = customParseD2(code);
    expect(result.nodes).toHaveLength(1);
    expect(result.nodes[0].id).toBe('service');
    expect(result.nodes[0].technology).toBe('postgres');
  });

  it('skips comments and empty lines', () => {
    const code = `# this is a comment

frontend: "Frontend"`;
    const result = customParseD2(code);
    expect(result.nodes).toHaveLength(1);
    expect(result.nodes[0].id).toBe('frontend');
  });

  it('skips D2 directives', () => {
    const code = `direction: right
frontend: "Frontend"`;
    const result = customParseD2(code);
    expect(result.nodes).toHaveLength(1);
  });

  it('creates nodes referenced in edges even if not defined', () => {
    const result = customParseD2('a -> b');
    expect(result.nodes).toHaveLength(2);
    expect(result.nodes.map(n => n.id).sort()).toEqual(['a', 'b']);
  });

  it('parses inline block with technology property', () => {
    const code = 'web: "Web App" { shape: rectangle; technology: "SEC-OP-05" }';
    const result = customParseD2(code);
    expect(result.nodes).toHaveLength(1);
    expect(result.nodes[0].id).toBe('web');
    expect(result.nodes[0].label).toBe('Web App');
    expect(result.nodes[0].technology).toBe('SEC-OP-05');
    expect(result.nodes[0].shape).toBe('rectangle');
  });

  it('parses inline block without pushing to block stack', () => {
    const code = `web: "Web App" { technology: "AUTH-01" }
db: "Database"`;
    const result = customParseD2(code);
    expect(result.nodes).toHaveLength(2);
    expect(result.nodes.find(n => n.id === 'web')?.technology).toBe('AUTH-01');
    expect(result.nodes.find(n => n.id === 'db')?.label).toBe('Database');
  });

  it('extracts technology tags from inline blocks inside parent blocks', () => {
    const code = `system: "System" {
  web: "Web UI" { technology: "SEC-OP-05" }
  api: "API" { technology: "MON-OP-01" }
}`;
    const result = customParseD2(code);
    expect(result.nodes[0].children).toHaveLength(2);
    const allNodes = flattenTree(result.nodes);
    const techs = allNodes.map(n => n.technology).filter(Boolean);
    expect(techs).toContain('SEC-OP-05');
    expect(techs).toContain('MON-OP-01');
  });
});

describe('flattenTree', () => {
  it('flattens nested tree to list', () => {
    const nodes = [{
      id: 'parent',
      label: 'Parent',
      technology: undefined,
      shape: undefined,
      parentId: null,
      children: [
        { id: 'child', label: 'Child', technology: undefined, shape: undefined, parentId: 'parent', children: [] },
      ],
      x: undefined,
      y: undefined,
    }];
    const result = flattenTree(nodes);
    expect(result).toHaveLength(2);
    expect(result[1].id).toBe('child');
  });

  it('returns empty array for empty input', () => {
    expect(flattenTree([])).toEqual([]);
  });
});
