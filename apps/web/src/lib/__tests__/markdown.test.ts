import { describe, expect, it } from 'vitest';
import { matchBlocksTwoPass } from '../markdown';
import type { TiptapNode } from '../../types/global';

describe('matchBlocksTwoPass', () => {
  it('preserves block_id via Pass 1 content match and Pass 2 positional match, and detects orphans', () => {
    const oldDoc: TiptapNode = {
      type: 'doc',
      content: [
        {
          type: 'heading',
          attrs: { id: 'blk-1', level: 1 },
          content: [{ type: 'text', text: 'Pendahuluan' }],
        },
        {
          type: 'paragraph',
          attrs: { id: 'blk-2' },
          content: [{ type: 'text', text: 'Requirement A lama' }],
        },
        {
          type: 'paragraph',
          attrs: { id: 'blk-3' },
          content: [{ type: 'text', text: 'Requirement B yang akan dihapus' }],
        },
      ],
    };

    const newDoc: TiptapNode = {
      type: 'doc',
      content: [
        {
          type: 'heading',
          attrs: { level: 1 },
          content: [{ type: 'text', text: 'Pendahuluan' }],
        },
        {
          type: 'paragraph',
          content: [{ type: 'text', text: 'Requirement A diperbarui' }],
        },
      ],
    };

    const res = matchBlocksTwoPass(oldDoc, newDoc, ['blk-2', 'blk-3']);
    expect(res.mergedDoc.content?.[0].attrs?.id).toBe('blk-1');
    expect(res.mergedDoc.content?.[1].attrs?.id).toBe('blk-2');
    expect(res.orphanedBlockIds).toEqual(['blk-3']);
    expect(res.preservedCount).toBe(2);
  });
});
