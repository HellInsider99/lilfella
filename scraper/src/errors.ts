// Error codes the service returns as {"error": code}, with their HTTP status.
export const errorStatus = {
  bad_url: 400,
  not_found: 404,
  // Threads hides the post from logged-out visitors ("This content isn't
  // available to everyone"), as it does for age-restricted posts.
  restricted: 403,
  // The site sent the browser to its login page instead of the post.
  login_required: 401,
  timeout: 504,
  internal: 500,
} as const;

export type ErrorCode = keyof typeof errorStatus;

export class ScrapeError extends Error {
  constructor(readonly code: ErrorCode, message: string) {
    super(message);
  }
}
