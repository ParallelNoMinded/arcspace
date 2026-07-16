import React, { useState, useRef, useCallback } from "react";

export const useDragDrop = () => {
  const [nodePositions, setNodePositions] = useState<{
    [nodeId: string]: { x: number; y: number };
  }>({});
  const [draggingNodeId, setDraggingNodeId] = useState<string | null>(null);
  const dragOffset = useRef({ x: 0, y: 0 });
  const svgContainerRef = useRef<SVGSVGElement | null>(null);

  const handleNodeMouseDown = useCallback(
    (nodeId: string, e: React.MouseEvent<SVGGElement>, node: { x: number; y: number }) => {
      e.preventDefault();
      if (!svgContainerRef.current) return;

      const pt = svgContainerRef.current.createSVGPoint();
      pt.x = e.clientX;
      pt.y = e.clientY;
      const ctm = svgContainerRef.current.getScreenCTM();
      if (!ctm) return;
      const svgPt = pt.matrixTransform(ctm.inverse());

      dragOffset.current = {
        x: svgPt.x - node.x,
        y: svgPt.y - node.y,
      };

      setDraggingNodeId(nodeId);
    },
    []
  );

  const handleSVGMouseMove = useCallback(
    (e: React.MouseEvent<SVGSVGElement>) => {
      if (!draggingNodeId || !svgContainerRef.current) return;

      const pt = svgContainerRef.current.createSVGPoint();
      pt.x = e.clientX;
      pt.y = e.clientY;
      const ctm = svgContainerRef.current.getScreenCTM();
      if (!ctm) return;
      const svgPt = pt.matrixTransform(ctm.inverse());

      const newX = svgPt.x - dragOffset.current.x;
      const newY = svgPt.y - dragOffset.current.y;

      setNodePositions((prev) => ({
        ...prev,
        [draggingNodeId]: { x: newX, y: newY },
      }));
    },
    [draggingNodeId]
  );

  const handleSVGMouseUpOrLeave = useCallback(() => {
    setDraggingNodeId(null);
  }, []);

  return {
    nodePositions,
    setNodePositions,
    draggingNodeId,
    svgContainerRef,
    handleNodeMouseDown,
    handleSVGMouseMove,
    handleSVGMouseUpOrLeave,
  };
};
