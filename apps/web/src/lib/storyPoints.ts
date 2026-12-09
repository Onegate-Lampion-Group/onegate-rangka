import type { StoryPointScale, TaskItem } from '../types/global';

export const TSHIRT_MAP: Record<string, number> = {
  XS: 1,
  S: 2,
  M: 3,
  L: 5,
  XL: 8,
};

export const POINTS_TO_TSHIRT: Record<number, string> = {
  1: 'XS',
  2: 'S',
  3: 'M',
  5: 'L',
  8: 'XL',
};

export const FIBONACCI_OPTIONS = [1, 2, 3, 5, 8, 13, 21];
export const LINEAR_OPTIONS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10];
export const TSHIRT_OPTIONS = ['XS', 'S', 'M', 'L', 'XL'] as const;

export function formatStoryPoints(
  points: number | null | undefined,
  scale: StoryPointScale,
): string {
  if (points === null || points === undefined) return '-';
  if (scale === 'tshirt') {
    return POINTS_TO_TSHIRT[points] ?? `${points} pt`;
  }
  return `${points} pt`;
}

export function tshirtToNumeric(label: string): number | null {
  return TSHIRT_MAP[label.toUpperCase()] ?? null;
}

export function computeColumnTotals(
  tasks: TaskItem[],
  statusId: string,
): { count: number; totalPoints: number } {
  const filtered = tasks.filter((t) => t.status_id === statusId);
  let totalPoints = 0;
  for (const t of filtered) {
    if (!t.parent_task_id) {
      totalPoints += t.story_points ?? t.subtask_points ?? 0;
    }
  }
  return { count: filtered.length, totalPoints };
}
