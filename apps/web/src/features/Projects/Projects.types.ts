import type { StatusCategory, StoryPointScale } from '../../types/global';

export interface ProjectFormInput {
  key: string;
  name: string;
  story_point_scale: StoryPointScale;
}

export interface ProjectUpdateInput {
  name?: string;
  story_point_scale?: StoryPointScale;
}

export interface ProjectStatusFormInput {
  name: string;
  slug?: string;
  category: StatusCategory;
  color: string;
  position?: number;
}
