// Helpers for the JSON that Meta's pages embed and their GraphQL responses.

// parseJSON reads a JSON body, dropping the "for (;;);" guard Meta sometimes
// puts in front.
export function parseJSON(text: string): unknown {
  return JSON.parse(text.replace(/^for \(;;\);/, ''));
}

// parseJSONLines reads a response that may hold several JSON documents, one
// per line, as Facebook's streamed GraphQL responses do. Lines that aren't
// JSON are skipped.
export function parseJSONLines(text: string): unknown[] {
  const documents: unknown[] = [];
  for (const line of text.replace(/^for \(;;\);/, '').split('\n')) {
    if (!line.trim()) continue;
    try {
      documents.push(JSON.parse(line));
    } catch {
      // Not a JSON line.
    }
  }
  return documents;
}

export type JSONObject = Record<string, unknown>;

// findObject returns the first object inside data, in document order, for
// which match returns true.
export function findObject(data: unknown, match: (value: JSONObject) => boolean): JSONObject | null {
  const stack: unknown[] = [data];
  while (stack.length > 0) {
    const value = stack.pop();
    if (Array.isArray(value)) {
      for (let i = value.length - 1; i >= 0; i--) stack.push(value[i]);
    } else if (value && typeof value === 'object') {
      const record = value as JSONObject;
      if (match(record)) return record;
      const children = Object.values(record);
      for (let i = children.length - 1; i >= 0; i--) stack.push(children[i]);
    }
  }
  return null;
}

export function isObject(value: unknown): value is JSONObject {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
