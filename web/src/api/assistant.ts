import { getToken, http } from './request';

export interface RecommendQuestion {
  id: string;
  label: string;
  question: string;
}

export interface AssistantStreamPayload {
  conversation_id?: number;
  question: string;
  context?: {
    current_path?: string;
    current_title?: string;
    page_context?: Record<string, Record<string, unknown>>;
  };
}

export interface AssistantFrame {
  event: string;
  data: any;
}

export function fetchRecommendQuestions(): Promise<{ items: RecommendQuestion[] }> {
  return http.get('/recommend/questions');
}

/**
 * POST /api/assistant/stream and parse the SSE envelope (event:/data: blocks)
 * produced by the gateway. Comments (`: ping`) are ignored.
 */
export async function streamAssistant(
  payload: AssistantStreamPayload,
  onFrame: (frame: AssistantFrame) => void,
  signal?: AbortSignal,
): Promise<void> {
  const resp = await fetch('/api/assistant/stream', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream',
      Authorization: `Bearer ${getToken()}`,
    },
    body: JSON.stringify(payload),
    signal,
  });
  if (!resp.ok) {
    let msg = `请求失败（HTTP ${resp.status}）`;
    try {
      const data = await resp.json();
      msg = data.message || data.detail || msg;
    } catch {
      // keep default message
    }
    throw new Error(msg);
  }
  if (!resp.body) {
    throw new Error('当前浏览器不支持流式响应');
  }

  const reader = resp.body.getReader();
  const decoder = new TextDecoder('utf-8');
  let buffer = '';
  let eventName = '';
  let dataLines: string[] = [];

  const dispatch = () => {
    if (!eventName && dataLines.length === 0) {
      return;
    }
    const raw = dataLines.join('\n');
    let data: any = raw;
    try {
      data = raw ? JSON.parse(raw) : {};
    } catch {
      // keep raw string payload
    }
    const frame: AssistantFrame = { event: eventName || 'message', data };
    eventName = '';
    dataLines = [];
    onFrame(frame);
  };

  const consumeBlock = (block: string) => {
    for (const line of block.split(/\r?\n/)) {
      if (line.startsWith(':')) {
        continue;
      }
      if (line.startsWith('event:')) {
        eventName = line.slice(6).trim();
      } else if (line.startsWith('data:')) {
        dataLines.push(line.slice(5).trim());
      }
    }
    dispatch();
  };

  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      break;
    }
    buffer += decoder.decode(value, { stream: true });
    let idx = buffer.indexOf('\n\n');
    while (idx >= 0) {
      const block = buffer.slice(0, idx);
      buffer = buffer.slice(idx + 2);
      consumeBlock(block);
      idx = buffer.indexOf('\n\n');
    }
  }
  if (buffer.trim()) {
    consumeBlock(buffer);
  }
}
