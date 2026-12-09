import { describe, expect, it } from 'vitest';
import { computeColumnTotals, formatStoryPoints, tshirtToNumeric } from '../storyPoints';
import type { TaskItem } from '../../types/global';

describe('storyPoints utilities', () => {
  it('maps T-Shirt sizes to canonical integers', () => {
    expect(tshirtToNumeric('XS')).toBe(1);
    expect(tshirtToNumeric('S')).toBe(2);
    expect(tshirtToNumeric('M')).toBe(3);
    expect(tshirtToNumeric('L')).toBe(5);
    expect(tshirtToNumeric('XL')).toBe(8);
    expect(tshirtToNumeric('invalid')).toBeNull();
  });

  it('formats story points according to project scale', () => {
    expect(formatStoryPoints(5, 'tshirt')).toBe('L');
    expect(formatStoryPoints(5, 'fibonacci')).toBe('5 pt');
    expect(formatStoryPoints(null, 'fibonacci')).toBe('-');
  });

  it('computes column count and total points without double-counting subtasks', () => {
    const tasks: TaskItem[] = [
      {
        id: 'p1',
        project_id: 'proj1',
        code: 'RGK-1',
        title: 'Epic',
        description_json: { type: 'doc' },
        description_text: '',
        status_id: 's1',
        priority: 'high',
        story_points: null,
        subtask_points: 5,
        position: 1,
        reporter_id: 'u1',
        created_at: '',
        updated_at: '',
      },
      {
        id: 'sub1',
        project_id: 'proj1',
        parent_task_id: 'p1',
        code: 'RGK-2',
        title: 'Subtask',
        description_json: { type: 'doc' },
        description_text: '',
        status_id: 's1',
        priority: 'medium',
        story_points: 5,
        position: 2,
        reporter_id: 'u1',
        created_at: '',
        updated_at: '',
      },
    ];
    expect(computeColumnTotals(tasks, 's1')).toEqual({ count: 2, totalPoints: 5 });
  });
});
