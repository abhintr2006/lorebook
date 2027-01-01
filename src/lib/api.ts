import { supabase } from "@/integrations/supabase/client";
import type {
  GeneratePartResponse,
  GetStoryResponse,
  PublicStoryResponse,
  StoryListItem,
  VideoStatusResponse,
} from "./story-memory";

const API_BASE = (
  (import.meta.env.VITE_API_URL as string | undefined) || "http://localhost:8081"
).replace(/\/+$/, "");

async function getAccessToken(): Promise<string> {
  const {
    data: { session },
  } = await supabase.auth.getSession();
  const token = session?.access_token;
  if (!token) {
    throw new Error("Not authenticated");
  }
  return token;
}

async function parseErrorMessage(res: Response): Promise<string> {
  try {
    const data = (await res.json()) as { error?: unknown };
    if (typeof data?.error === "string" && data.error.trim() !== "") {
      return data.error;
    }
  } catch {
    // Fall back to HTTP status text when response body is not valid JSON.
  }
  return res.statusText || `Request failed with status ${res.status}`;
}

interface RequestOptions {
  method?: "GET" | "POST" | "PATCH" | "DELETE";
  body?: unknown;
  auth?: boolean;
}

async function apiFetch(path: string, options: RequestOptions = {}): Promise<Response> {
  const { method = "GET", body, auth = true } = options;
  const headers: Record<string, string> = {};

  if (auth) {
    const token = await getAccessToken();
    headers.Authorization = `Bearer ${token}`;
  }
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
  }

  return fetch(`${API_BASE}${path}`, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
}

async function requestJSON<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const res = await apiFetch(path, options);
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res));
  }
  return (await res.json()) as T;
}

export async function listStories(): Promise<{ stories: StoryListItem[] }> {
  return requestJSON<{ stories: StoryListItem[] }>("/api/stories");
}

export async function getStory(storyId: string): Promise<GetStoryResponse> {
  return requestJSON<GetStoryResponse>(`/api/stories/${encodeURIComponent(storyId)}`);
}

export async function generateStoryPart(input: {
  storyId: string | null;
  userInput: string;
}): Promise<GeneratePartResponse> {
  return requestJSON<GeneratePartResponse>("/api/stories/generate", {
    method: "POST",
    body: input,
  });
}

export async function setStoryPublic(
  storyId: string,
  isPublic: boolean,
): Promise<{ ok: true; isPublic: boolean }> {
  return requestJSON<{ ok: true; isPublic: boolean }>(
    `/api/stories/${encodeURIComponent(storyId)}/visibility`,
    {
      method: "PATCH",
      body: { isPublic },
    },
  );
}

export async function deleteStory(storyId: string): Promise<{ ok: true }> {
  return requestJSON<{ ok: true }>(`/api/stories/${encodeURIComponent(storyId)}`, {
    method: "DELETE",
  });
}

export async function getPublicStory(storyId: string): Promise<PublicStoryResponse> {
  const res = await apiFetch(`/api/public/stories/${encodeURIComponent(storyId)}`, {
    auth: false,
  });
  if (res.status === 404) {
    return { story: null, parts: [] };
  }
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res));
  }
  return (await res.json()) as PublicStoryResponse;
}

export async function startChapterVideo(
  partId: string,
): Promise<{ partId?: string; videoUrl?: string; status: "processing" | "ready" }> {
  return requestJSON<{ partId?: string; videoUrl?: string; status: "processing" | "ready" }>(
    `/api/parts/${encodeURIComponent(partId)}/video`,
    {
      method: "POST",
    },
  );
}

export async function getChapterVideoStatus(partId: string): Promise<VideoStatusResponse> {
  return requestJSON<VideoStatusResponse>(`/api/parts/${encodeURIComponent(partId)}/video`);
}
