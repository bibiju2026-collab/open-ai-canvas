import type { CanvasNodeData } from "@/types/canvas";

// Legacy canvas_build_board used a 24px inset, 36px heading and 400x225 slots.
// Only repair intact rows. Do not infer layout from captions, filenames or array order.
export function recoverBoardImageSlots(nodes: CanvasNodeData[]): CanvasNodeData[] {
    const shots = new Set<string>();
    for (const node of nodes) {
        if (node.type !== "script") continue;
        for (const row of node.metadata?.storyboard?.rows ?? []) {
            if (row.imageNodeId) shots.add(row.imageNodeId);
        }
    }
    if (!shots.size) return nodes;
    const refs = new Set<string>();
    const children = new Map<string, CanvasNodeData[]>();
    for (const node of nodes) {
        if (shots.has(node.id)) {
            const ids = (node.metadata as { referenceNodeIds?: unknown } | undefined)?.referenceNodeIds;
            if (Array.isArray(ids)) for (const ref of ids) if (typeof ref === "string") refs.add(ref);
        }
        if (!node.parentId) continue;
        const list = children.get(node.parentId) ?? [];
        list.push(node);
        children.set(node.parentId, list);
    }
    const changes = new Map<string, CanvasNodeData>();
    const near = (a: number, b: number) => Math.abs(a - b) < 1;
    const fixed = (n: CanvasNodeData) => n.metadata?.manualSize || n.metadata?.freeResize || n.metadata?.locked;
    for (const frame of nodes) {
        if (frame.type !== "frame" || fixed(frame) || frame.metadata?.frame?.collapsed) continue;
        const items = children.get(frame.id);
        if (!items?.length || items.some(n => n.type !== "image" || fixed(n) || !n.metadata?.taskId)) continue;
        const left = frame.position.x + 24;
        const top = frame.position.y + 60;
        const pin = (n: CanvasNodeData, width: number, height: number, x: number, y: number) => {
            changes.set(n.id, { ...n, width, height, position: { x, y }, metadata: { ...n.metadata, manualSize: true } });
        };
        if (items.length <= 6 && near(frame.height, 309) && near(frame.width, 16 + items.length * 432)) {
            items.sort((a, b) => a.position.x - b.position.x);
            if (items.every((n, i) => shots.has(n.id) && near(n.position.x, left + i * 432) && near(n.position.y, top))) {
                items.forEach((n, i) => pin(n, 400, 225, left + i * 432, top));
            }
            continue;
        }
        // Only touch the old single-column asset frames referenced by this storyboard.
        if (!/^资产 · (人物|场景|道具)$/.test(frame.title ?? "") || !items.every(n => refs.has(n.id))) continue;
        items.sort((a, b) => a.position.y - b.position.y);
        const first = items[0];
        const last = items[items.length - 1];
        if (!first || !last) continue;
        if (!near(first.position.y, top) || !near(last.position.y + last.height, frame.position.y + frame.height - 24)) continue;
        if (!items.every(n => near(n.position.x, left) && near(n.width + 48, frame.width))) continue;
        if (items.length === 1) {
            pin(first, first.width, first.height, left, top);
        } else if (items.some((n, i) => {
            const prev = items[i - 1];
            return prev && prev.position.y + prev.height > n.position.y;
        })) {
            const stride = (frame.height - 84 - 203) / (items.length - 1);
            if (stride < 303 || frame.width < 408) continue;
            items.forEach((n, i) => pin(n, 360, 203, frame.position.x + (frame.width - 360) / 2, top + stride * i));
        }
    }
    return changes.size ? nodes.map(n => changes.get(n.id) ?? n) : nodes;
}
