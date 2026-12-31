// node api.js GATE BASEPORT [VERSION] : query, API (JSON, protobuf, gRPC), health check, servers added at runtime
// with a player online, and live reload of a Lite proxy. Scripted servers. Uses 8 ports.
const mc = require('minecraft-protocol'); const fs = require('fs'); const http = require('http'); const http2 = require('http2'); const dgram = require('dgram'); const { spawn } = require('child_process')
const [gate, b0, version = '1.21.4'] = process.argv.slice(2); const base = +b0; const data = require('minecraft-data')(version)
const P = { gate: base, api: base + 1, health: base + 2, query: base + 3, a: base + 4, b: base + 5, lite: base + 6, liteApi: base + 7 }
const dir = `${__dirname}/run/api-${base}`; fs.mkdirSync(dir, { recursive: true })
const kids = []; let out = ''; let steps = 0
const stop = c => { for (const k of kids) k.kill('SIGKILL'); fs.rmSync(dir, { recursive: true, force: true }); process.exit(c) }
const need = (what, ok, extra) => { if (!ok) throw new Error(`${what}: ${JSON.stringify(extra)}`); steps++ }
const sleep = ms => new Promise(r => setTimeout(r, ms))
const until = async (what, f, ms = 8000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) throw new Error('timeout: ' + what); await sleep(20) } steps++ }
const start = (name, text) => { fs.writeFileSync(`${dir}/${name}.yml`, text); const k = spawn(gate, [`${dir}/${name}.yml`]); k.stderr.on('data', d => { out += d }); k.on('exit', (c, s) => { if (s !== 'SIGKILL') { console.log(`FAIL gate exited ${c} ${s}\n${out}`); stop(1) } }); kids.push(k) }
const SVC = '/minekube.gate.v1.GateService/'
const agent = new http.Agent({ keepAlive: true, maxSockets: 8 })
const raw = (port, method, path, headers, chunks) => new Promise((res, rej) => { const r = http.request({ agent, host: '127.0.0.1', port, method, path, headers }, m => { const b = []; m.on('data', d => b.push(d)); m.on('end', () => res({ status: m.statusCode, body: Buffer.concat(b), headers: m.headers })) }); r.on('error', rej); for (const c of chunks) r.write(c); r.end() })
const call = async (name, q = {}, port = P.api) => { const r = await raw(port, 'POST', SVC + name, { 'content-type': 'application/json' }, [JSON.stringify(q)]); return { status: r.status, ...JSON.parse(r.body) } }
const session = {}
const grpc = (port, path, message) => new Promise((res, rej) => {
  const s = session[port] ??= http2.connect(`http://127.0.0.1:${port}`); s.on('error', rej)
  const r = s.request({ ':method': 'POST', ':path': path, 'content-type': 'application/grpc', te: 'trailers' }); const b = []; let status, trailers
  r.on('response', h => { status = h[':status']; if (h['grpc-status']) trailers = h }); r.on('trailers', t => { trailers = t }); r.on('data', d => b.push(d)); r.on('error', rej); r.on('end', () => res({ status, body: Buffer.concat(b).subarray(5), all: Buffer.concat(b), code: trailers?.['grpc-status'], message: trailers?.['grpc-message'] }))
  const head = Buffer.alloc(5); head.writeUInt32BE(message.length, 1); r.end(Buffer.concat([head, message]))
})
async function query () {
  const s = dgram.createSocket('udp4'); const got = []; s.on('message', m => got.push(m)); const send = h => s.send(Buffer.from(h, 'hex'), P.query, '127.0.0.1')
  send('fefd0900000001'); await until('query token', () => got.length); const t = Buffer.alloc(4); t.writeInt32BE(parseInt(got[0].toString('latin1', 5))); got.length = 0
  send('fefd000000000100000000'); await sleep(150); need('wrong token ignored', !got.length)
  send('fefd0000000001' + t.toString('hex')); await until('basic', () => got.length); const basic = got[0].toString('latin1', 5).split('\0'); got.length = 0
  send('fefd0000000001' + t.toString('hex') + '00000000'); await until('full', () => got.length); const full = got[0].toString('latin1'); s.close(); return { basic, full }
}
function server (name, port, id) {
  const s = mc.createServer({ 'online-mode': false, port, host: '127.0.0.1', version, registryCodec: data.registryCodec || data.loginPacket?.dimensionCodec, motd: name, hideErrors: true }); s.chat = []; s.joins = 0
  s.on('playerJoin', c => { s.joins++; c.on('error', () => {}); for (const n of ['chat', 'chat_message', 'chat_command']) c.on(n, d => s.chat.push(d.message ?? d.command))
    c.write('login', { gameMode: 0, dimension: 0, difficulty: 1, levelType: 'default', ...data.loginPacket, enforceSecureChat: false, entityId: id, hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10, reducedDebugInfo: false, enableRespawnScreen: true, isDebug: false, isFlat: false }) })
  return s
}
const join = (name, port) => { const c = mc.createClient({ host: '127.0.0.1', port, version, username: name, auth: 'offline' }); c.logins = []; c.cookies = []; c.on('login', p => c.logins.push(p.entityId)); c.on('store_cookie', p => c.cookies.push(p)); c.on('error', e => { c.failed = e }); c.on('end', r => { c.ended = r ?? 'end' }); for (const n of ['kick_disconnect', 'disconnect']) c.on(n, p => { c.kicked = JSON.stringify(p) }); return c }
const last = c => c.logins[c.logins.length - 1]
const common = `  onlineMode: false\n  forceKeyAuthentication: false\n  quota: {connections: {enabled: false}, logins: {enabled: false}}\n`

async function classic (a, b) {
  start('classic', `config:\n  bind: 127.0.0.1:${P.gate}\n${common}  servers: {a: 127.0.0.1:${P.a}}\n  try: [a]\n  query: {enabled: true, port: ${P.query}, showPlugins: true}\napi: {enabled: true, bind: 'localhost:${P.api}'}\nhealthService: {enabled: true, bind: '127.0.0.1:${P.health}'}\n`)
  await until('listeners', () => (out.match(/answering/g) || []).length === 3 && out.includes('event loops'))
  const c = join('Tester', P.gate); await until('join a', () => last(c) === 1)
  const q = await query(); need('basic query', q.basic[2] === 'Gate' && q.basic[3] === '1' && q.basic[4] === '1000', q.basic); need('full query', q.full.includes('player_\0\0Tester\0') && q.full.includes('plugins\0Gate'), q.full)
  const list = await call('ListPlayers', { servers: ['a'] }); need('ListPlayers', list.players.length === 1 && list.players[0].username === 'Tester', list)
  const p = await call('GetPlayer', { id: list.players[0].id }); need('GetPlayer', p.player.username === 'Tester', p); need('GetPlayer unknown', (await call('GetPlayer', { username: 'x' })).code === 'not_found')
  need('GET refused', (await raw(P.api, 'GET', SVC + 'ListPlayers', {}, [])).status === 405); need('404', (await raw(P.api, 'POST', '/x', { 'content-type': 'application/json' }, ['{}'])).status === 404); need('415', (await raw(P.api, 'POST', SVC + 'ListPlayers', { 'content-type': 'text/plain' }, ['{}'])).status === 415)
  const proto = await raw(P.api, 'POST', SVC + 'GetPlayer', { 'content-type': 'application/proto' }, [Buffer.from([0x12, 6]), 'Tester']); need('chunked protobuf', proto.status === 200 && proto.body.toString('latin1').endsWith('\x12\x06Tester'), proto.body.toString('hex'))
  const h = await grpc(P.health, '/grpc.health.v1.Health/Check', Buffer.alloc(0)); need('health', h.code === '0' && h.body.toString('hex') === '0801', h)
  const g = await grpc(P.api, SVC + 'GetStatus', Buffer.alloc(0)); need('gRPC status', g.code === '0' && g.body.toString('hex').endsWith('10011a0408011001'), g.body.toString('hex')); need('gRPC error', (await grpc(P.api, SVC + 'GetPlayer', Buffer.from('\x12\x01x'))).code === '5')
  // Answers larger than an HTTP/2 window.
  const names = Array.from({ length: 1000 }, (_, i) => `server-${i}-${'x'.repeat(50)}`)
  await Promise.all(names.map(name => call('RegisterServer', { name, address: 'localhost:1' }))); need('1001 servers', (await call('ListServers')).servers.length === 1001)
  const [g1, g2] = await Promise.all([1, 2].map(() => grpc(P.api, SVC + 'ListServers', Buffer.alloc(0)))); need('large gRPC answers', g1.code === '0' && g1.all.length > 70000 && g1.all.readUInt32BE(1) === g1.body.length && g1.body.equals(g2.body), g1.all.length)
  await Promise.all(names.map(name => call('UnregisterServer', { name }))); need('gone again', (await call('ListServers')).servers.length === 1)
  // A server added while the player is online.
  need('unknown server', (await call('ConnectPlayer', { player: 'Tester', server: 'b' })).code === 'not_found')
  need('RegisterServer', (await call('RegisterServer', { name: 'b', address: `127.0.0.1:${P.b}` })).status === 200); need('twice', (await call('RegisterServer', { name: 'B', address: 'x:1' })).code === 'already_exists')
  c.chat('/server b'); await until('player went to b', () => last(c) === 2)
  await sleep(100); need('ListServers', (await call('ListServers')).servers.find(s => s.name === 'b').players === 1)
  need('ConnectPlayer a', (await call('ConnectPlayer', { player: list.players[0].id, server: 'a' })).status === 200); await until('on a', () => last(c) === 1); await sleep(100)
  need('ConnectPlayer b', (await call('ConnectPlayer', { player: 'tester', server: 'b' })).status === 200); await until('on b', () => last(c) === 2); await sleep(100)
  need('UnregisterServer', (await call('UnregisterServer', { name: 'b' })).status === 200); c.chat('still here'); await until('b keeps the player', () => b.chat.includes('still here'))
  c.chat('/server a'); await until('back on a', () => last(c) === 1)
  if (data.version.version >= 766) { need('StoreCookie', (await call('StoreCookie', { player: 'Tester', key: 'x:y', payload: 'aGk=' })).status === 200); await until('cookie', () => c.cookies.length === 1); need('cookie value', c.cookies[0].key === 'x:y' && Buffer.from(c.cookies[0].value).toString() === 'hi', c.cookies[0]) }
  // Everything but Lite routes needs a restart.
  const file = `${dir}/classic.yml`; const text = fs.readFileSync(file, 'utf8'); fs.writeFileSync(file, text.replace('try:', 'motd: x\n  servers: {}\n  tr:')); fs.writeFileSync(file, text.replace('  try: [a]', '  try: []')); await until('rejected', () => /reload rejected: configuration contains restart-required/.test(out)); fs.writeFileSync(file, text)
  const cfg = await call('GetConfig'); need('GetConfig', cfg.payload === text && cfg.version.length === 64, cfg)
  need('player stayed', !c.ended && !c.failed, c.ended); need('DisconnectPlayer', (await call('DisconnectPlayer', { player: 'Tester', reason: 'so long' })).status === 200); await until('kicked', () => c.kicked?.includes('so long') && c.ended)
}
async function lite (a, b) {
  const conf = (backend, more = '') => `config:\n  bind: 127.0.0.1:${P.lite}\n${common}  lite:\n    enabled: true\n    routes:\n    - {host: 127.0.0.1, backend: '127.0.0.1:${backend}', cachePingTTL: 1h}\n${more}api: {enabled: true, bind: '127.0.0.1:${P.liteApi}'}\n`
  const file = `${dir}/lite.yml`; const ping = async () => JSON.stringify((await mc.ping({ host: '127.0.0.1', port: P.lite, version })).description); const count = s => out.split(s).length - 1
  start('lite', conf(P.a)); await until('lite up', () => count('listening on') === 2 && count('answering RPC') === 3)
  need('ping a', (await ping()).includes('a')); const c = join('Liter', P.lite); await until('lite join a', () => last(c) === 1); need('lite status', (await call('GetStatus', {}, P.liteApi)).lite.connections === 1)
  fs.writeFileSync(file, conf(P.b)); await until('reloaded', () => count('config reloaded') === 1); need('ping b', (await ping()).includes('b')); const d = join('Second', P.lite); await until('new player on b', () => last(d) === 2)
  fs.writeFileSync(file, 'config: {lite: {enabled: true}}\n'); await until('bad config refused', () => /reload rejected: config.lite.routes/.test(out)); need('still b', (await ping()).includes('b'))
  const cur = await call('GetConfig', {}, P.liteApi); need('running config', cur.payload === conf(P.b))
  need('stale', (await call('ApplyConfig', { ifMatch: 'x', config: conf(P.a) }, P.liteApi)).code === 'failed_precondition'); need('restart', (await call('ApplyConfig', { ifMatch: cur.version, mergePatch: '{"config":{"onlineMode":true}}' }, P.liteApi)).message.includes('restart-required'))
  need('ValidateConfig', (await call('ValidateConfig', { config: '{' }, P.liteApi)).code === 'invalid_argument')
  const done = await call('ApplyConfig', { ifMatch: cur.version, persist: true, mergePatch: JSON.stringify({ config: { lite: { routes: [{ host: '127.0.0.1', backend: `127.0.0.1:${P.a}` }] } } }) }, P.liteApi); need('ApplyConfig', done.status === 200 && done.version !== cur.version, done)
  need('ping a again', (await ping()).includes('a')); need('saved', JSON.parse(fs.readFileSync(file)).config.lite.routes[0].backend.endsWith(P.a)); await sleep(600); need('not applied twice', count('config reloaded') === 1)
  c.chat('one'); d.chat('two'); await until('both players stayed', () => a.chat.includes('one') && b.chat.includes('two') && !c.ended && !d.ended); c.end(); d.end()
}
(async () => {
  try { const a = server('a', P.a, 1), b = server('b', P.b, 2); await classic(a, b); await lite(a, b); console.log(`PASS api ${version} (${steps} checks)`); stop(0) } catch (e) { console.log(`FAIL api ${version}: ${e.stack}\n${out.split('\n').slice(-15).join('\n')}`); stop(1) }
})()
