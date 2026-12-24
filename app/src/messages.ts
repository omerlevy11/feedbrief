import { ApiError } from './api';

// errorMessage turns a failed request into a sentence for the screen.
export function errorMessage(err: unknown): string {
  if (!(err instanceof ApiError)) return 'Something went wrong. Try again.';
  switch (err.kind) {
    case 'unauthorized':
      return 'The token is wrong. Copy it again from the server settings.';
    case 'not_ready':
      return 'The server just woke up and is fetching the news. Try again in a minute.';
    case 'not_found':
      return 'That story is gone from the digest.';
    case 'network':
      return "Can't reach the server. Check the address and your connection.";
    case 'server':
      return 'The server answered with an error. Try again later.';
  }
}
