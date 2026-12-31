// node bungee.js GATE BASEPORT [VERSIONS] : the BungeeCord channel with two scripted servers and two players
const mc = require('minecraft-protocol'); const fs = require('fs'); const { spawn } = require('child_process')
const [gate, base0] = [process.argv[2], +process.argv[3]]; const versions = process.argv.slice(4).length ? process.argv.slice(4) : ['1.8.8', '1.12.2', '1.13.2', '1.20.4', '26.1']
const sleep = ms => new Promise(r => setTimeout(r, ms))
const utf = s => { const d = Buffer.from(s), n = Buffer.alloc(2); n.writeUInt16BE(d.length); return Buffer.concat([n, d]) }
const msg = (...x) => Buffer.concat(x.map(v => typeof v === 'string' ? utf(v) : v))
const i32 = n => { const d = Buffer.alloc(4); d.writeInt32BE(n); return d }; const u16 = n => i32(n).subarray(2)
const clientPort = c => process.platform === 'win32' ? 0 : c.socket.localPort // Blood does not tell it on Windows
let port = base0
async function run (version, enabled) {
  const base = port; port += 10; const data = require('minecraft-data')(version); const modern = data.version.version >= 393
  const CH = modern ? 'bungeecord:main' : 'BungeeCord', dir = `${__dirname}/run/bungee-${base}`, log = [], open = []; let out = ''
  fs.mkdirSync(dir, { recursive: true }); fs.writeFileSync(`${dir}/config.yml`, `config:
  bind: 127.0.0.1:${base}
  onlineMode: false
  forceKeyAuthentication: false
  quota: {connections: {enabled: false}, logins: {enabled: false}}
  servers: {Alpha: 127.0.0.1:${base + 1}, beta: localhost:${base + 2}, empty: 127.0.0.1:${base + 3}}
  try: [Alpha]
${enabled ? '' : '  bungeePluginChannelEnabled: false\n'}`)
  const say = (...x) => log.push(x.join(' ')); const need = (ok, what) => { if (!ok) throw new Error(what); say('ok', what) }
  const until = async (what, f, ms = 6000) => { for (const end = Date.now() + ms; !f();) { if (Date.now() > end) throw new Error('timeout: ' + what); await sleep(10) } say('ok', what) }
  const proc = spawn(gate, [`${dir}/config.yml`]); proc.stderr.on('data', d => { out += d }); let good = false
  const server = (name, id) => {
    const s = mc.createServer({ 'online-mode': false, port: base + id, host: '127.0.0.1', version, registryCodec: data.registryCodec || data.loginPacket?.dimensionCodec, keepAlive: true, hideErrors: true }); open.push(s)
    s.on('error', e => say(name, e.message)); s.on = s.on.bind(s); s.got = []; s.who = {}; s.registered = 0
    s.on('playerJoin', c => {
      const me = c.username; s.who[me] = c; c.on('error', e => say(name, e.message)); c.on('end', () => { if (s.who[me] === c) delete s.who[me] })
      c.on('custom_payload', p => { if (p.channel.toLowerCase() === CH.toLowerCase()) s.got.push([me, p.channel, p.data.toString('latin1')]); if (/register$/i.test(p.channel) && p.data.toString().split('\0').includes(CH)) s.registered++ })
      c.write('login', { gameMode: 0, dimension: 0, difficulty: 1, levelType: 'default', ...data.loginPacket, enforceSecureChat: false, entityId: id, hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10, reducedDebugInfo: false, enableRespawnScreen: true, isDebug: false, isFlat: false })
    })
    return s
  }
  const client = username => {
    const c = mc.createClient({ host: '127.0.0.1', port: base, version, username, auth: 'offline', hideErrors: true }); open.push(c); c.lines = []; c.leaked = []; c.at = 0
    c.on('error', e => say(username, e.message)); c.on('login', p => { c.at = p.entityId }); c.on('end', () => { c.gone = true })
    for (const n of ['chat', 'system_chat']) c.on(n, p => c.lines.push(JSON.stringify(p.message ?? p.content)))
    for (const n of ['disconnect', 'kick_disconnect']) c.on(n, p => { c.kick = JSON.stringify(p) })
    c.on('custom_payload', p => { if (p.channel.toLowerCase() === CH.toLowerCase()) c.leaked.push(p.data.toString('latin1')) })
    return c
  }
  try {
    const a = server('Alpha', 1), b = server('beta', 2)
    await until('gate up', () => out.includes('listening'))
    const ann = client('Ann'); await until('Ann on Alpha', () => ann.at === 1 && a.who.Ann); const bob = client('Bob'); await until('Bob on Alpha', () => bob.at === 1 && a.who.Bob); await sleep(150)
    const send = (s, who, ...x) => s.who[who].write('custom_payload', { channel: CH, data: msg(...x) })
    // Clients: by either name, whatever they say, nobody hears it.
    for (const channel of modern ? ['bungeecord:main'] : ['BungeeCord', 'bungeecord:main', 'BUNGEECORD']) { bob.write('custom_payload', { channel, data: msg('KickPlayer', 'Ann', 'x') }); bob.write('custom_payload', { channel, data: msg('GetServers') }) }
    await sleep(150); need(!ann.gone && a.got.length === 0, 'client messages dropped ' + a.got)
    if (!enabled) {
      send(a, 'Ann', 'GetServers'); await until('message passed on', () => ann.leaked.length === 1); await sleep(100)
      need(a.got.length === 0 && a.registered === 0, 'no answer when disabled')
      console.log(`PASS bungee ${version} disabled`); good = true; return good
    }
    need(a.registered === 2, 'channel registered for each player')
    const ask = async (want, s, who, ...x) => { s.got.length = 0; send(s, who, ...x); await until(x[0] + ' answered', () => s.got.length); await sleep(30); need(s.got.length === 1 && s.got[0][0] === who && s.got[0][1] === CH && s.got[0][2] === msg(...want).toString('latin1'), `${x.filter(v => typeof v === 'string')} -> ${JSON.stringify(s.got)}`) }
    const quiet = async (s, who, ...x) => { a.got.length = b.got.length = 0; send(s, who, ...x); await sleep(80); need(a.got.length + b.got.length === 0, `${x[0]} ignored`) }
    send(a, 'Ann', 'ConnectOther', 'bob', 'BETA'); await until('Bob moved', () => bob.at === 2 && b.who.Bob); await sleep(150)
    await ask(['GetServers', 'Alpha, beta, empty'], a, 'Ann', 'GetServers')
    await ask(['GetServer', 'Alpha'], a, 'Ann', 'GetServer'); await ask(['GetServer', 'beta'], b, 'Bob', 'GetServer')
    await ask(['GetPlayerServer', 'Bob', 'beta'], a, 'Ann', 'GetPlayerServer', 'BOB')
    await ask(['PlayerCount', 'ALL', i32(2)], a, 'Ann', 'PlayerCount', 'ALL'); await ask(['PlayerCount', 'beta', i32(1)], a, 'Ann', 'PlayerCount', 'Beta'); await ask(['PlayerCount', 'empty', i32(0)], a, 'Ann', 'PlayerCount', 'empty')
    await ask(['PlayerList', 'ALL', 'Ann, Bob'], a, 'Ann', 'PlayerList', 'ALL'); await ask(['PlayerList', 'beta', 'Bob'], a, 'Ann', 'PlayerList', 'beta')
    const id = n => mc.states && require('crypto').createHash('md5').update('OfflinePlayer:' + n).digest(); const uuid = n => { const d = id(n); d[6] = (d[6] & 15) | 48; d[8] = (d[8] & 63) | 128; return d.toString('hex') }
    await ask(['UUID', uuid('Ann')], a, 'Ann', 'UUID'); await ask(['UUIDOther', 'Bob', uuid('Bob')], a, 'Ann', 'UUIDOther', 'Bob')
    await ask(['IP', '127.0.0.1', i32(clientPort(ann))], a, 'Ann', 'IP'); await ask(['IPOther', 'Bob', '127.0.0.1', i32(clientPort(bob))], a, 'Ann', 'IPOther', 'Bob')
    await ask(['ServerIP', 'beta', 'localhost', u16(base + 2)], a, 'Ann', 'ServerIP', 'beta')
    for (const x of [['PlayerCount', 'nope'], ['ServerIP', 'nope'], ['UUIDOther', 'Nobody'], ['Connect', 'nope'], ['What'], ['PlayerCount'], ['Forward', 'ALL', 'C', u16(500), Buffer.from('short')]]) await quiet(a, 'Ann', ...x)
    const body = [u16(3), Buffer.from([0, 200, 7])]; const fw = msg('Chan', ...body).toString('latin1')
    for (const x of [['Forward', 'ALL'], ['Forward', 'ONLINE'], ['Forward', 'beta'], ['ForwardToPlayer', 'Bob']]) { a.got.length = b.got.length = 0; send(a, 'Ann', ...x, 'Chan', ...body); await until(x + ' arrived', () => b.got.length); await sleep(50); need(b.got.length === 1 && b.got[0][2] === fw && a.got.length === 0, x + ' once, only there') }
    send(a, 'Ann', 'Message', 'Bob', '§chi & bye'); await until('message', () => bob.lines.some(l => l.includes('hi & bye'))); need(!ann.lines.length, 'only Bob saw it')
    send(a, 'Ann', 'Message', 'ALL', 'everyone'); await until('message to all', () => [ann, bob].every(c => c.lines.some(l => l.includes('everyone'))))
    send(a, 'Ann', 'MessageRaw', 'Bob', '{"text":"rawtext","bold":true}'); await until('raw message', () => bob.lines.some(l => l.includes('rawtext') && l.includes('bold')))
    send(a, 'Ann', 'Connect', 'beta'); await until('Connect', () => ann.at === 2 && b.who.Ann); await sleep(150)
    a.got.length = b.got.length = 0; send(b, 'Ann', 'Forward', 'beta', 'Chan', ...body); await until('forward to a full server', () => b.got.length); await sleep(50); need(b.got.length === 1, 'two players, one copy')
    send(b, 'Bob', 'ConnectOther', 'Ann', 'Alpha'); await until('moved back', () => ann.at === 1 && a.who.Ann); await sleep(100)
    send(a, 'Ann', 'KickPlayer', 'Bob', 'go away'); await until('kick', () => bob.gone && bob.kick?.includes('go away')); await ask(['PlayerCount', 'ALL', i32(1)], a, 'Ann', 'PlayerCount', 'ALL')
    send(a, 'Ann', 'KickPlayerRaw', 'Ann', '{"text":"raw kick"}'); await until('raw kick', () => ann.gone && ann.kick?.includes('raw kick'))
    need(ann.leaked.length + bob.leaked.length === 0, 'clients never saw the channel')
    console.log(`PASS bungee ${version}`); good = true
  } catch (e) { console.log(`FAIL bungee ${version} ${enabled}: ${e.message}\n   ${log.slice(-15).join('\n   ')}\n   gate: ${out.trim().split('\n').slice(-6).join('\n   gate: ')}`) } finally {
    proc.kill('SIGKILL'); for (const o of open) { try { o.end ? o.end() : o.close() } catch {} try { o.close?.() } catch {} } fs.rmSync(dir, { recursive: true, force: true })
  }
  return good
}
Promise.all([...versions.map(v => run(v, true)), run('1.12.2', false), run('1.20.4', false)]).then(r => { console.log(`${r.filter(x => x).length} of ${r.length} passed`); process.exit(r.every(x => x) ? 0 : 1) })
