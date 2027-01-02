// node online.js VERSION PORT GATE : encryption and the session check, against a local session server
const mc = require('minecraft-protocol'); const http = require('http'); const fs = require('fs'); const { spawn } = require('child_process')
const [version, base, gate] = [process.argv[2], +process.argv[3], process.argv[4]]
const data = require('minecraft-data')(version); const dir = `${__dirname}/run/online-${version}`; fs.mkdirSync(dir, { recursive: true })
const ID = '069a79f444e94726a5befca90e38aaf5'
fs.writeFileSync(`${dir}/config.yml`, `config:
  bind: 127.0.0.1:${base}
  onlineMode: true
  forceKeyAuthentication: false
  quota: {connections: {enabled: false}, logins: {enabled: false}}
  servers: {a: 127.0.0.1:${base + 1}}
  try: [a]
  auth: {sessionServerUrl: 'http://127.0.0.1:${base + 2}/hasJoined'}
`)
let out = ''; const joined = {}; const asked = []
const proc = spawn(gate, [`${dir}/config.yml`]); proc.stderr.on('data', d => { out += d })
const done = (c, m) => { console.log(m + (c ? '\n   ' + out.trim().split('\n').slice(-6).join('\n   ') : '')); proc.kill('SIGKILL'); process.exit(c) }
const fail = m => done(1, `FAIL online ${version}: ${m}`)
proc.on('exit', c => { if (c !== null) fail('gate exited ' + c) }); setTimeout(() => fail('timeout'), 15000)
// yggdrasil's join, then hasJoined for whoever joined with that server id
http.createServer((q, r) => {
  const u = new URL(q.url, 'http://x'); let b = ''
  q.on('data', d => { b += d }); q.on('end', () => {
    if (u.pathname.endsWith('/join')) { const j = JSON.parse(b); joined[j.serverId] = true; r.writeHead(204).end(); return }
    asked.push(q.url)
    if (joined[u.searchParams.get('serverId')] && u.searchParams.get('username') === 'Notch') r.setHeader('content-type', 'application/json').end(JSON.stringify({ id: ID, name: 'Notch', properties: [{ name: 'textures', value: 'dGV4', signature: 'c2ln' }] }))
    else r.writeHead(204).end()
  })
}).listen(base + 2, '127.0.0.1')
const s = mc.createServer({ 'online-mode': false, port: base + 1, host: '127.0.0.1', version, registryCodec: data.registryCodec || data.loginPacket?.dimensionCodec, hideErrors: true })
let host; s.on('connection', c => c.on('set_protocol', p => { host = p.serverHost }))
s.on('playerJoin', c => c.write('login', { gameMode: 0, dimension: 0, difficulty: 1, levelType: 'default', ...data.loginPacket, enforceSecureChat: false, entityId: 5, hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10, reducedDebugInfo: false, enableRespawnScreen: true, isDebug: false, isFlat: false }))
const client = (username, cb) => {
  const c = mc.createClient({ host: '127.0.0.1', port: base, version, username, auth: (cl, o) => { cl.session = { accessToken: 'x', selectedProfile: { id: ID, name: username } }; cl.username = username; o.accessToken = 'x'; o.haveCredentials = true; cl.emit('session', cl.session); o.connect(cl) }, sessionServer: username === 'Cracked' ? 'http://127.0.0.1:1' : `http://127.0.0.1:${base + 2}` })
  return c
}
const wait = async f => { while (!f()) await new Promise(r => setTimeout(r, 20)) }
;(async () => {
  await wait(() => out.includes('listening'))
  const c = client('Notch'); let success; c.on('success', p => { success = p }); c.on('error', e => fail(e.stack)); c.on('disconnect', p => fail('refused ' + JSON.stringify(p)))
  await new Promise(r => c.on('login', r))
  if (String(success.uuid).replace(/-/g, '') !== ID && !Array.isArray(success.uuid)) fail('uuid ' + JSON.stringify(success))
  if (!host.includes(ID) || !host.includes('"textures"')) fail('forwarded ' + JSON.stringify(host))
  // someone the session server does not know
  const d = client('Stranger'); d.on('error', () => {}); let why; d.on('disconnect', p => { why = p.reason })
  Object.defineProperty(joined, 'none', { value: 1 }); const real = s; void real
  await new Promise(r => d.on('end', r)); if (!/online-mode/.test(why)) fail('stranger got ' + why)
  done(0, `PASS online ${version}`)
})().catch(e => fail(e.stack))
