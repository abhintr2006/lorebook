export interface CharacterEntry {
  name: string;
  role: string;
  appearance: string;
  status: string;
}

export interface LocationEntry {
  name: string;
  description: string;
}

export interface StoryMemory {
  characters: CharacterEntry[];
  locations: LocationEntry[];
  threads: string[];
}

export interface Part {
  id: string;
  part_index: number;
  user_input: string;
  ai_text: string;
  created_at: string;
  video_url?: string | null;
  video_status?: string;
  video_error?: string | null;
  recalled_parts?: number[];
}

export interface StoryMeta {
  id: string;
  title: string;
  is_public: boolean;
  characters: string[];
  summary: string;
  summaryThroughPart: number;
  memory: StoryMemory;
}

export interface StoryListItem {
  id: string;
  title: string;
  updated_at: string;
  is_public: boolean;
  characters: string[];
}

export interface VideoStatusResponse {
  partId: string;
  videoStatus: string;
  videoUrl: string | null;
  videoError: string | null;
}

export interface GeneratePartResponse {
  storyId: string;
  part: Part;
  characters: string[];
  summary: string;
  summaryThroughPart: number;
  memory: StoryMemory;
  indexedCount: number;
}

export interface GetStoryResponse {
  story: StoryMeta;
  parts: Part[];
  indexedCount: number;
}

export interface PublicStoryResponse {
  story: {
    id: string;
    title: string;
    is_public: boolean;
    characters: string[];
  } | null;
  parts: Part[];
}

export function emptyStoryMemory(): StoryMemory {
  return {
    characters: [],
    locations: [],
    threads: [],
  };
}
