// The docs of Gate have moved to https://connect.minekube.com/gate/ (source: github.com/minekube/connect, .web).
// This is where each page of the old site is now. An `#anchor` of an old link needs nothing here: browsers keep it, and
// the headings kept their ids.
const docs = 'https://connect.minekube.com';

const pages = {
  '/': '/gate/',
  '/badges': '/gate/overview',
  '/extensions': '/gate/extensions',
  '/team': '/team',
  '/geyserlite': '/gate/geyserlite',
  '/vialite': '/gate/vialite',

  '/guide': '/gate/overview',
  '/guide/api': '/gate/developers/api/', // never was a page, but the config templates of Gate link to it
  '/guide/bedrock': '/gate/bedrock',
  '/guide/builtin-commands': '/gate/builtin-commands',
  '/guide/compatibility': '/gate/compatibility',
  '/guide/config': '/gate/config/',
  '/guide/config/reload': '/gate/config/reload',
  '/guide/connect': '/gate/connect',
  '/guide/feedback': '/gate/feedback',
  '/guide/forced-hosts': '/gate/forced-hosts',
  '/guide/install': '/gate/install/',
  '/guide/install/binaries': '/gate/install/binaries',
  '/guide/install/docker': '/gate/install/docker',
  '/guide/install/go': '/gate/install/go',
  '/guide/install/kubernetes': '/gate/install/kubernetes',
  '/guide/lite': '/gate/lite',
  '/guide/modded-servers': '/gate/modded-servers',
  '/guide/multi-version': '/gate/multi-version',
  '/guide/otel': '/gate/otel/',
  '/guide/otel/faq': '/gate/otel/faq',
  '/guide/otel/grafana-cloud': '/gate/otel/grafana-cloud/',
  '/guide/otel/honeycomb': '/gate/otel/honeycomb/',
  '/guide/otel/self-hosted/dashboard': '/gate/otel/self-hosted/dashboard',
  '/guide/otel/self-hosted/grafana-dash': '/gate/otel/self-hosted/dashboard',
  '/guide/otel/self-hosted/grafana-stack': '/gate/otel/self-hosted/grafana-stack',
  '/guide/otel/self-hosted/jaeger': '/gate/otel/self-hosted/jaeger',
  '/guide/quick-start': '/gate/quick-start',
  '/guide/rate-limiting': '/gate/rate-limiting',
  '/guide/security': '/gate/security/',
  '/guide/security/ddos': '/gate/security/ddos',
  '/guide/troubleshooting': '/gate/troubleshooting',
  '/guide/why': '/gate/why',

  '/developers': '/gate/developers/',
  '/developers/commands': '/gate/developers/commands',
  '/developers/events': '/gate/developers/events',
  '/developers/examples/simple-proxy': '/gate/developers/examples/simple-proxy',
  '/developers/sound': '/gate/developers/sound',
  '/developers/api': '/gate/developers/api/',
  '/developers/api/definition': '/gate/developers/api/definition',
  '/developers/api/gen/definition.gen': '/gate/developers/api/definition',
  '/developers/api/glossary': '/gate/developers/api/glossary',
  '/developers/api/go': '/gate/developers/api/go/',
  '/developers/api/go/integration-options': '/gate/developers/api/go/integration-options',
  '/developers/api/java': '/gate/developers/api/java/',
  '/developers/api/kotlin': '/gate/developers/api/kotlin/',
  '/developers/api/openapi': '/gate/developers/api/openapi',
  '/developers/api/python': '/gate/developers/api/python/',
  '/developers/api/rust': '/gate/developers/api/rust/',
  '/developers/api/sdks': '/gate/developers/api/sdks',
  '/developers/api/typescript': '/gate/developers/api/typescript/',
  '/developers/api/typescript/README': '/gate/developers/api/typescript/bun/',
  '/developers/api/typescript/bun': '/gate/developers/api/typescript/bun/',
  '/developers/api/typescript/node': '/gate/developers/api/typescript/node/',
  '/developers/api/typescript/web': '/gate/developers/api/typescript/web/',

  '/sitemap.xml': '/sitemap-index.xml',
};

export const redirects = new Map(
  Object.entries(pages).map(([from, to]) => [from, docs + to])
);

/** Where a request goes, or null for a file that stays here and for everything unknown. */
export function redirectOf(url) {
  const { pathname, search } = new URL(url);
  // the old site answered to /guide/lite, /guide/lite/, /guide/lite.html and /guide/index.html
  const page = pathname
    .replace(/\.html$/, '')
    .replace(/\/index$/, '/')
    .replace(/(?<=[^/])\/+$/, '');
  const target = redirects.get(page || '/');
  return target ? target + search : null;
}
