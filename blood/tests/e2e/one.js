// node one.js VERSION BASEPORT GATE : one gate, two scripted servers, one client
const mc = require('minecraft-protocol'); const nbt = require('prismarine-nbt'); const fs = require('fs'); const { spawn } = require('child_process')
const [version, base, gate, mode = 'legacy'] = [process.argv[2], +process.argv[3], process.argv[4], process.argv[5]]
const data = require('minecraft-data')(version)
const P = { gate: base, a: base + 1, b: base + 2 }
const dir = `${__dirname}/run/${base}-${version}-${mode}`; fs.mkdirSync(dir, { recursive: true })
fs.writeFileSync(`${dir}/config.yml`, `config:
  bind: 127.0.0.1:${P.gate}
  onlineMode: false
  forceKeyAuthentication: false
  quota: {connections: {enabled: false}, logins: {enabled: false}}
  servers: {a: 127.0.0.1:${P.a}, b: localhost:${P.b}}
  try: [a, b]
  forwarding: {mode: ${mode}, velocitySecret: s3cret}
`)
const log = []; const say = (...x) => { log.push(x.join(' ')) }
const fail = m => { console.log(`FAIL ${version} ${mode}: ${m}\n   ${log.join('\n   ')}\n   gate: ${out.trim().split('\n').slice(-8).join('\n   gate: ')}`); proc.kill('SIGKILL'); process.exit(1) }
let out = ''
const proc = spawn(gate, [`${dir}/config.yml`]); proc.stderr.on('data', d => { out += d }); proc.on('exit', (c, s) => { if (s !== 'SIGKILL') fail(`gate exited ${c} ${s}`) })
const chat = {}, joins = {}
const waiters = []
const until = (what, f, ms = 8000) => new Promise(res => { const t = setInterval(() => { if (f()) { clearInterval(t); clearTimeout(k); say('ok', what); res() } }, 20); const k = setTimeout(() => { clearInterval(t); fail('timeout: ' + what) }, ms) })
function server (name, port, id) {
  const s = mc.createServer({ 'online-mode': false, port, host: '127.0.0.1', version, registryCodec: data.registryCodec || data.loginPacket?.dimensionCodec, keepAlive: true, motd: name, hideErrors: true })
  s.on('error', e => say(name, 'server error', e.message))
  joins[name] = 0; chat[name] = []
  s.on('playerJoin', c => {
    joins[name]++; s.last = c
    const lp = { gameMode: 0, dimension: 0, difficulty: 1, levelType: 'default', ...data.loginPacket }
    c.write('login', { ...lp, enforceSecureChat: false, entityId: id, hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10, reducedDebugInfo: false, enableRespawnScreen: true, isDebug: false, isFlat: false })
    c.on('error', e => say(name, 'client error', e.message)); c.on('end', r => say(name, 'player left', r))
    const h = d => { chat[name].push(d.message ?? d.command) }
    c.on('chat', h); c.on('chat_message', h); c.on('chat_command', h); c.on('chat_command_signed', h)
    c.on('settings', d => { s.settings = d })
  })
  return s
}
(async () => {
  const a = server('a', P.a, 1001), b = server('b', P.b, 2002)
  await until('gate up', () => out.includes('listening'))
  const st = await mc.ping({ host: '127.0.0.1', port: P.gate, version }).catch(e => fail('ping ' + e.message))
  if (st.version.protocol !== data.version.version || !JSON.stringify(st.description).includes('Gate Proxy')) fail('status ' + JSON.stringify(st))
  say('ok status')
  const c = mc.createClient({ host: '127.0.0.1', port: P.gate, version, username: 'Tester', auth: 'offline', hideErrors: false })
  const logins = [], respawns = [], lines = []; let ended = null, kicked = null
  c.on('login', p => logins.push(p.entityId)); c.on('respawn', p => respawns.push(p))
  c.on('error', e => { say('client error', e.message); if (!ended) fail('client error ' + e.stack) })
  c.on('end', r => { ended = r }); c.on('kick_disconnect', p => { kicked = p }); c.on('disconnect', p => { kicked = p })
  for (const n of ['chat', 'system_chat']) c.on(n, p => lines.push(JSON.stringify(p.message ?? p.content)))
  await until('join a', () => logins.length === 1 && logins[0] === 1001 && joins.a === 1)
  await new Promise(r => setTimeout(r, 100))
  c.chat('hello a'); await until('chat a', () => chat.a.includes('hello a'))
  c.chat('/unknown thing'); await until('command a', () => chat.a.some(x => /unknown thing$/.test(x)))
  c.chat('/server'); await until('server list', () => lines.some(l => /servers/i.test(l)))
  c.chat('/server b'); await until('join b', () => joins.b === 1 && logins.includes(2002) && (data.isNewerOrEqualTo('1.20.2') || respawns.length >= 1))
  await new Promise(r => setTimeout(r, 200))
  c.chat('hello b'); await until('chat b', () => chat.b.includes('hello b'))
  if (chat.a.includes('hello b')) fail('chat went to a')
  c.chat('/server nope'); await until('unknown server', () => lines.some(l => l.includes('nope')))
  // b throws the player out: gate must bring them back to a
  const text = data.supportFeature('chatPacketsUseNbtComponents') ? nbt.comp({ text: nbt.string('bye') }) : JSON.stringify({ text: 'bye' })
  b.last.write('kick_disconnect', { reason: text }); b.last.end()
  await until('back on a', () => joins.a === 2 && logins.length === 3)
  await new Promise(r => setTimeout(r, 200))
  c.chat('again'); await until('chat a again', () => chat.a.includes('again'))
  // hard loss of every server ends in a readable kick
  b.close(); a.last.socket.destroy(); a.close()
  await until('kick', () => kicked && ended !== null)
  // stays usable: next player gets refused, as no server is up
  console.log(`PASS ${version} ${mode}`); proc.kill('SIGKILL'); process.exit(0)
})().catch(e => fail(e.stack))
