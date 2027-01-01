import pagesWorker from './.worker-dist/index.js';
import { redirectOf } from './redirects.mjs';
import { normalizePagesResponse } from './worker-response.mjs';

export default {
  async fetch(request, env, executionContext) {
    const target = redirectOf(request.url);
    if (target) {
      return new Response(null, {
        status: 301,
        // browsers keep a 301 without this for good, and then a mistake in the table would be too
        headers: { location: target, 'cache-control': 'public, max-age=3600' },
      });
    }
    const response = await pagesWorker.fetch(request, env, executionContext);
    return normalizePagesResponse(response);
  },
};
