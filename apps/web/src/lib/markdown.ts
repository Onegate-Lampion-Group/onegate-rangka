import type { TiptapNode } from '../types/global';

export interface TwoPassMatchResult {
  mergedDoc: TiptapNode;
  orphanedBlockIds: string[];
  preservedCount: number;
}

export function extractNodeText(node: TiptapNode): string {
  if (node.text) return node.text;
  if (!node.content) return '';
  return node.content.map(extractNodeText).join('');
}

function blockSignature(node: TiptapNode): string {
  return `${node.type}::${extractNodeText(node).trim()}`;
}

/**
 * Two-pass block matching for Markdown re-import:
 * Pass 1: Match new blocks to old blocks by exact (type + text) signature.
 * Pass 2: Match remaining unmatched blocks by position + block type.
 * Any linked block_id from oldBlocks that finds no match is returned in orphanedBlockIds.
 */
export function matchBlocksTwoPass(
  oldDoc: TiptapNode,
  newDoc: TiptapNode,
  linkedBlockIds: string[] = [],
): TwoPassMatchResult {
  const oldBlocks = oldDoc.content ?? [];
  const newBlocks = (newDoc.content ?? []).map((b) => ({
    ...b,
    attrs: { ...(b.attrs ?? {}) },
  }));

  const usedOldIndices = new Set<number>();
  const matchedNewIndices = new Set<number>();
  const assignedIds = new Set<string>();

  // Pass 1: Content + type match
  for (let ni = 0; ni < newBlocks.length; ni++) {
    const newSig = blockSignature(newBlocks[ni]);
    for (let oi = 0; oi < oldBlocks.length; oi++) {
      if (usedOldIndices.has(oi)) continue;
      const oldId = oldBlocks[oi].attrs?.id;
      if (typeof oldId !== 'string' || !oldId) continue;
      if (blockSignature(oldBlocks[oi]) === newSig) {
        newBlocks[ni].attrs.id = oldId;
        usedOldIndices.add(oi);
        matchedNewIndices.add(ni);
        assignedIds.add(oldId);
        break;
      }
    }
  }

  // Pass 2: Positional + type match for remaining blocks
  for (let ni = 0; ni < newBlocks.length; ni++) {
    if (matchedNewIndices.has(ni)) continue;
    const oldAtPos = oldBlocks[ni];
    if (
      oldAtPos &&
      !usedOldIndices.has(ni) &&
      oldAtPos.type === newBlocks[ni].type &&
      typeof oldAtPos.attrs?.id === 'string' &&
      oldAtPos.attrs.id
    ) {
      newBlocks[ni].attrs.id = oldAtPos.attrs.id;
      usedOldIndices.add(ni);
      matchedNewIndices.add(ni);
      assignedIds.add(oldAtPos.attrs.id);
      continue;
    }

    // Fallback: generate fresh UUID for brand-new block
    if (!newBlocks[ni].attrs.id) {
      newBlocks[ni].attrs.id = crypto.randomUUID();
    }
  }

  const orphanedBlockIds = linkedBlockIds.filter((id) => !assignedIds.has(id));

  return {
    mergedDoc: {
      type: 'doc',
      content: newBlocks,
    },
    orphanedBlockIds,
    preservedCount: assignedIds.size,
  };
}
